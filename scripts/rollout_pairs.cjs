// Internal reader. The only output is a pipe to the aggregate-only replay.
// Never evaluate a recorded program or interpolate a recorded shell command.
'use strict';
const fs = require('node:fs');
const path = require('node:path');
const readline = require('node:readline');
const acorn = require('acorn');
const { once } = require('node:events');
const seen = new Set();
const before = process.env.PITH_REPLAY_BEFORE ? Date.parse(process.env.PITH_REPLAY_BEFORE) : Infinity;

function literal(node) {
  if (node?.type === 'Literal' && typeof node.value === 'string') return node.value;
  if (node?.type === 'TemplateLiteral' && !node.expressions.length) return node.quasis[0].value.cooked;
  if (node?.type === 'BinaryExpression' && node.operator === '+') {
    const a = literal(node.left),
      b = literal(node.right);
    if (a != null && b != null) return a + b;
  }
}
function command(source) {
  let calls = [];
  function visit(node) {
    if (!node || typeof node !== 'object') return;
    if (
      node.type === 'CallExpression' &&
      node.callee?.object?.name === 'tools' &&
      node.callee.property?.name === 'exec_command'
    ) {
      const props = node.arguments[0]?.properties || [];
      const cmds = props.filter((p) => p.key?.name === 'cmd' || p.key?.value === 'cmd');
      calls.push(
        cmds.length === 1 && !props.some((p) => p.type === 'SpreadElement' || p.computed)
          ? literal(cmds[0].value)
          : undefined,
      );
    }
    for (const child of Object.values(node)) visit(child);
  }
  if (!source.includes('exec_command')) return;
  visit(acorn.parse(source, { ecmaVersion: 'latest', sourceType: 'module', allowAwaitOutsideFunction: true }));
  if (calls.length === 1) return calls[0];
}

function completed(out) {
  const text = typeof out === 'string' ? out : out.map((x) => x.text || '').join('');
  if (text.startsWith('Script running')) return;
  let body = text.replace(/^Script completed[^\n]*\n(?:Wall time:?[^\n]*\n)?(?:Output:\n)?/, '').trim();
  const r = JSON.parse(body);
  if (!Number.isInteger(r.exit_code) || r.session_id != null || typeof r.output !== 'string') return;
  if (/\b(?:tokens truncated|output truncated)\b/i.test(r.output)) return;
  return r;
}
async function read(file, pipe) {
  const pending = new Map();
  const stream = readline.createInterface({ input: fs.createReadStream(file), crlfDelay: Infinity });
  for await (const line of stream) {
    if (!line.slice(0, 140).includes('"response_item"')) continue;
    let result;
    try {
      const { payload: p, timestamp } = JSON.parse(line);
      if (!p.call_id || seen.has(p.call_id) || !(Date.parse(timestamp) < before)) continue;
      if (p.type === 'custom_tool_call' && p.name === 'exec') {
        const cmd = command(p.input);
        if (cmd) pending.set(p.call_id, cmd);
      } else if (p.type === 'function_call' && ['exec_command', 'shell_command'].includes(p.name)) {
        const a = JSON.parse(p.arguments);
        const cmd = a.cmd || a.command;
        if (typeof cmd === 'string') pending.set(p.call_id, cmd);
      } else if (
        ['custom_tool_call_output', 'function_call_output'].includes(p.type) &&
        pending.has(p.call_id)
      ) {
        const cmd = pending.get(p.call_id);
        pending.delete(p.call_id);
        const r = completed(p.output);
        if (r) {
          seen.add(p.call_id);
          result = JSON.stringify({ cmd, output: r.output, exit: r.exit_code }) + '\n';
        }
      }
    } catch {
      continue;
    } // malformed or ambiguous pair
    if (result && !pipe.write(result)) await once(pipe, 'drain');
  }
}
async function main() {
  const fd = Number(process.env.PITH_REPLAY_FD);
  if (!(fd > 2) || !fs.fstatSync(fd).isFIFO()) throw new Error('private pipe required');
  const pipe = fs.createWriteStream(null, { fd });
  for (const dir of process.argv.slice(2)) {
    if (!fs.existsSync(dir)) continue;
    for (const f of fs.readdirSync(dir, { recursive: true }).sort()) {
      if (path.basename(f).startsWith('rollout-') && f.endsWith('.jsonl')) await read(path.join(dir, f), pipe);
    }
  }
  pipe.end();
  await once(pipe, 'finish');
}
main().catch(() => {
  console.error('Private input reader failed');
  process.exitCode = 1;
});
