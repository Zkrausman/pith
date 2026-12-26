'use strict';
const fs = require('node:fs');
const path = require('node:path');
const crypto = require('node:crypto');
const digest = (data) => crypto.createHash('sha256').update(data).digest('hex');
const root = process.env.PITH_EVAL_RUN;
const cases = JSON.parse(fs.readFileSync(path.join(root, 'cases.json'), 'utf8'));
module.exports = (out, context) => {
  const r = typeof out === 'string' ? JSON.parse(out) : out;
  const c = cases[context.vars.caseId];
  const errors = [];
  const check = (ok, why) => {
    if (!ok) errors.push(why);
  };
  check(r.id === c.id && ['raw', 'legacy', 'v4', 'rtk'].includes(r.arm), 'wrong case or arm');
  if (r.error) return { pass: false, score: 0, reason: r.error };
  const v4 = r.arm === 'v4';
  check(r.eventValid && r.optionsPreserved, 'invalid hook protocol or lost tool options');
  if (v4) {
    check(r.wrapped === c.wraps > 0, 'updatedInput mismatch');
    check(r.insertions === c.wraps && r.commandIntact, 'wrong segment or changed command');
  }
  if (c.execute) {
    const raw = fs.readFileSync(path.join(root, c.id, 'raw.out'));
    const data = fs.readFileSync(path.join(root, c.id, r.arm + '.out'));
    const s = data.toString('utf8');
    check(r.exit === c.exit && r.exit === r.rawExit, 'exit code mismatch');
    check(r.rawLines >= c.min_lines, 'fixture shorter than specified');
    check(r.bytes === data.length && r.rawBytes === raw.length, 'byte count mismatch');
    // RTK has its own output contract. Compare its protocol, exit status,
    // pipeline count and costs here. Use the same exact JSON grader for all
    // arms in the separate comprehension evaluation.
    if (r.arm !== 'rtk') {
      for (const fact of c.keep) check(s.includes(fact), 'lost required evidence: ' + fact.slice(0, 80));
      if (c.exact || r.arm === 'raw') check(data.equals(raw), 'byte-exact case changed');
    }
    if (c.id === 'chain-pipe') check(s === '406\n', 'wrong producer count');
    if (c.id === 'bundle') check(raw.length >= 1100000, 'bundle too small');
    if (v4) {
      for (const marker of c.remove) check(!s.includes(marker), 'passing noise retained: ' + marker);
      const pointers = [...s.matchAll(/^\[pith: \d+ -> \d+ tok \(-[\d.]+%\) \| raw: (.+)\]$/gm)];
      check(pointers.length === c.tee, 'wrong recovery count: ' + pointers.length + ' expected ' + c.tee);
      if (!pointers.length) check(data.equals(raw), 'unrecoverable omission');
      let offset = 0;
      const segments = [];
      for (const [, file] of pointers) {
        check(path.dirname(file) === path.join(root, c.id, 'tee'), 'recovery directory');
        const recovery = fs.readFileSync(file);
        segments.push(recovery);
        const start = raw.indexOf(recovery, offset);
        check(start !== -1 && recovery.length > 0, 'recovery bytes differ from raw control');
        if (c.tee === 1 && c.group !== 'chains')
          check(digest(recovery) === digest(raw), 'full capture SHA-256');
        offset = start + recovery.length;
        check(
          /^\d{13}-[0-9a-f]{8}\.log$/.test(path.basename(file)) &&
            file.endsWith('-' + digest(recovery).slice(0, 8) + '.log'),
          'recovery hash or file format',
        );
        check(
          (fs.statSync(file).mode & 0o777) === 0o600 &&
            (fs.statSync(path.dirname(file)).mode & 0o777) === 0o700,
          'recovery permissions',
        );
      }
      if (segments.length && c.group === 'chains') {
        // Reconstruct the complete chain. Only these four fixtures have an
        // unchanged, nonempty neighbor next to a compressed command.
        if (c.id === 'chain-read') {
          const prefix = fs.readFileSync(path.join(root, 'short.go'));
          check(data.subarray(0, prefix.length).equals(prefix), 'raw prefix changed');
          segments.unshift(prefix);
        } else if (['chain-env', 'chain-grep', 'chain-redirect'].includes(c.id)) {
          const end = pointers[0].index + pointers[0][0].length + 1;
          const suffix = Buffer.from(s.slice(end));
          check(suffix.length > 0, 'raw suffix missing');
          segments.push(suffix);
        }
        check(digest(Buffer.concat(segments)) === digest(raw), 'chain reconstruction SHA-256');
      }
      if (c.tee && c.group !== 'chains') {
        check(data.length <= raw.length * 0.85 && raw.length - data.length >= 80, 'below savings threshold');
      }
      if (c.id === 'outline' || c.id === 'show-blob')
        check(
          s.includes('620: func BalanceAfterFee') &&
            s.includes('627: func FeeLabel') &&
            s.includes('950: // Example 950') &&
            s.includes('70: // Example 70') &&
            s.includes('911: // Example 911') &&
            s.includes(
              c.id === 'show-blob'
                ? "[pith: inspect with git -C repo show 'HEAD:history.go' | sed -n 'START,ENDp']"
                : "[pith: inspect with sed -n 'START,ENDp' 'ledger.go']",
            ) &&
            !s.includes('400: // Example'),
          'source boundaries',
        );
      if (c.id === 'lock' || c.id === 'bundle') check(data.length < raw.length * 0.05, 'bundle reduction');
      if (c.id === 'search')
        check(s.includes('290 more matches') && s.includes('matches):'), 'missing search summary');
      if (c.id === 'show-lock')
        check(s.startsWith('[pith: lockfile/bundle, 400 lines,'), 'missing blob lockfile guard');
      if (c.id === 'diff' || c.id === 'show')
        check(s.includes('go.sum: +400/-400 lines') && !s.includes('thirdparty/module'), 'dependency churn');
      if (c.id === 'log') check(s.split(' | Alex Example | ').length === 31, 'missing commit');
      if (c.id === 'status')
        check(
          ['Staged:', 'Modified:', 'Untracked:'].every((x) => s.includes(x)),
          'status sections',
        );
      if (c.id === 'vitest-pass' || c.id === 'npm-pass')
        check(
          s.includes('480 passed (480)') && !s.includes('30 tests passed'),
          'file rows miscounted as tests',
        );
      if (c.id === 'go-verbose') check(s.includes('40 pkgs passed'), 'package count');
    }
    check(
      [r.tokens, r.commandTokens, r.outputTokens].every(Number.isSafeInteger) &&
        r.tokens === r.commandTokens + r.outputTokens,
      'token accounting',
    );
  } else check(!r.executed, 'proposal-only command executed');
  return { pass: !errors.length, score: errors.length ? 0 : 1, reason: errors.join(' / ') || 'verified' };
};
