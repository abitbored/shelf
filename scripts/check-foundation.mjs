import assert from 'node:assert/strict';
import { readFileSync, readdirSync } from 'node:fs';
import { dirname, resolve } from 'node:path';

const read = path => readFileSync(path, 'utf8');
const { titles, scenarios } = JSON.parse(read('fixtures/catalog.json'));
const unique = values => new Set(values).size === values.length;
assert.deepEqual(new Set(titles.map(t => t.kind)), new Set(['movie', 'series', 'book', 'game']));
assert.ok(unique(titles.map(t => t.id)));
assert.ok(unique(titles.map(({ reference: r }) => JSON.stringify([r.provider, r.namespace, r.externalId]))));
for (const t of titles) {
  assert.match(t.id, /^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i);
  assert.match(t.reference.provider, /^fixture-/);
}
assert.ok(titles.some(a => titles.some(b => a.title === b.title && a.kind === b.kind && a.year !== b.year)));
assert.ok(titles.some(a => titles.some(b => a.reference.provider === b.reference.provider &&
  a.reference.externalId === b.reference.externalId && a.reference.namespace !== b.reference.namespace)));
assert.ok(titles.some(t => t.cover === null));
assert.ok(scenarios.length > 0);
for (const s of scenarios) {
  const local = new Set(s.localIds);
  const down = new Set(s.unavailable);
  const matches = titles.filter(t => t.title.toLowerCase().includes(s.query.toLowerCase()));
  assert.ok(matches.some(t => !down.has(t.reference.provider)));
  assert.ok(matches.some(t => down.has(t.reference.provider) && !local.has(t.id)));
  assert.ok(matches.some(t => t.id === s.editableLocalId && local.has(t.id) && down.has(t.reference.provider)));
  assert.deepEqual(new Set(matches.filter(t => local.has(t.id) || !down.has(t.reference.provider)).map(t => t.id)),
    new Set(s.expectedVisibleIds));
}

const contract = JSON.parse(read('api/openapi.json'));
assert.equal(contract.openapi, '3.1.0');
const ids = [];
for (const item of Object.values(contract.paths)) {
  for (const [method, op] of Object.entries(item)) {
    if (method === 'parameters') continue;
    ids.push(op.operationId);
    assert.ok(Object.keys(op.responses).some(code => /^2\d\d$/.test(code)), op.operationId);
  }
}
assert.ok(unique(ids));
function checkRefs(value) {
  if (!value || typeof value !== 'object') return;
  if (value.$ref) {
    assert.ok(value.$ref.startsWith('#/'));
    assert.ok(value.$ref.slice(2).split('/').reduce((node, key) => node?.[key], contract), value.$ref);
  }
  Object.values(value).forEach(checkRefs);
}
checkRefs(contract);
for (const file of ['README.md', 'AGENTS.md', ...readdirSync('docs').filter(f => f.endsWith('.md')).map(f => 'docs/' + f)]) {
  for (const [, link] of read(file).matchAll(/\]\(([^)\s]+)\)/g)) {
    if (!/^https?:\/\//.test(link) && !link.startsWith('#')) {
      read(resolve(dirname(file), link));
    }
  }
}
console.log('Verified catalog coverage, outage expectations, API references and local document links.');
