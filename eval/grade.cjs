'use strict';
const fs = require('node:fs');
const path = require('node:path');
const { isDeepStrictEqual } = require('node:util');
const root = process.env.PITH_EVAL_RUN;
const expected = JSON.parse(fs.readFileSync(path.join(root, 'expected.json'), 'utf8'));
function matches(schema, v) {
  if (schema.type === 'integer') return Number.isSafeInteger(v);
  if (schema.type === 'string') return typeof v === 'string';
  if (schema.type === 'array') return Array.isArray(v) && v.every((item) => matches(schema.items, item));
  return (
    schema.type === 'object' &&
    v &&
    typeof v === 'object' &&
    !Array.isArray(v) &&
    Object.keys(v).length === schema.required.length &&
    schema.required.every((k) => Object.hasOwn(v, k) && matches(schema.properties[k], v[k]))
  );
}
module.exports = (out, ctx) => {
  const id = ctx.vars.caseId;
  const arm = ctx.provider.label;
  const { schema } = JSON.parse(fs.readFileSync(path.join(root, id + '-' + arm + '.task'), 'utf8'));
  const got = typeof out === 'string' ? JSON.parse(out) : out;
  const truth = expected[id][arm];
  const wrong = Object.keys(truth).filter((k) => !isDeepStrictEqual(truth[k], got?.[k]));
  const pass = matches(schema, got) && isDeepStrictEqual(truth, got);
  return {
    pass,
    score: pass ? 1 : 0,
    reason: pass ? 'exact JSON match' : 'schema or fields: ' + wrong.join(', '),
  };
};
