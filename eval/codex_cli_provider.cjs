'use strict';
// Promptfoo exec provider. Never forward provider keys, overrides or prompts
// from other runs. The sole credential source is the local ChatGPT login.
const fs = require('node:fs');
const path = require('node:path');
const { spawnSync } = require('node:child_process');
const [arm, id] = process.argv.slice(2);
if (!['raw', 'v4', 'rtk'].includes(arm) || !/^[a-z0-9-]+$/.test(id)) throw Error('invalid task');
const root = process.env.PITH_EVAL_RUN;
const env = {};
for (const k of [
  'PATH',
  'HOME',
  'LANG',
  'LC_ALL',
  'CODEX_HOME',
  'PITH_STORAGE_PATH',
  'PITH_TEE_DIR',
  'XDG_CONFIG_HOME',
  'XDG_CACHE_HOME',
]) {
  if (process.env[k]) env[k] = process.env[k];
}
const task = JSON.parse(fs.readFileSync(path.join(root, id + '-' + arm + '.task'), 'utf8'));
const cwd = fs.mkdtempSync(path.join(root, 'solver-'));
const answer = path.join(cwd, 'answer.json');
const schema = path.join(cwd, 'schema.json');
fs.writeFileSync(schema, JSON.stringify(task.schema), { mode: 0o600 });
const result = spawnSync(
  'codex',
  [
    'exec',
    '--sandbox',
    'read-only',
    '--ephemeral',
    '--skip-git-repo-check',
    '--ignore-user-config',
    '--disable',
    'hooks',
    '--disable',
    'shell_tool',
    '-c',
    'forced_login_method="chatgpt"',
    '--color',
    'never',
    '--output-schema',
    schema,
    '--output-last-message',
    answer,
    '-',
  ],
  { env, cwd, input: task.prompt, encoding: 'utf8', timeout: 240000, maxBuffer: 4 * 1024 * 1024 },
);
if (result.status !== 0 || !fs.existsSync(answer)) {
  // No model answers or terminal text in an error log.
  const error = result.stderr
    ?.split('\n')
    .filter((s) => /^(?:ERROR|error:|Error:|WARNING:)/.test(s))
    .pop();
  console.error('Codex provider failed', result.status, result.error?.code || '', error?.slice(0, 240) || '');
  process.exit(1);
}
const response = fs.readFileSync(answer, 'utf8').trim();
JSON.parse(response);
const model = result.stderr.match(/^model:\s+([A-Za-z0-9._-]+)\s*$/m)?.[1] || 'CLI default';
fs.writeFileSync(path.join(root, id + '-' + arm + '.completed'), JSON.stringify({ model }), {
  flag: 'wx',
  mode: 0o600,
});
process.stdout.write(response);
