// Ten synthetic signed-in users. Tokens come from an untracked, operator-supplied file.
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { performance } from 'node:perf_hooks';
import { setTimeout as delay } from 'node:timers/promises';

const origin = new URL(process.env.SHELF_LOAD_ORIGIN).origin;
const tokens = JSON.parse(readFileSync(process.env.SHELF_LOAD_SESSIONS, 'utf8'));
assert.ok(Array.isArray(tokens) && tokens.length === 10 && new Set(tokens).size === 10 &&
  tokens.every(token => typeof token === 'string' && /^[\w-]+$/.test(token)), 'Provide ten distinct synthetic session tokens.');
const results = {library:[], search:[]};
const failures = {};
const end = performance.now() + 300_000;
async function exercise(token, index) {
  let call = index;
  while (performance.now() < end) {
    const name = call++ % 2 ? 'library' : 'search';
    const path = name === 'library' ? '/api/v1/library' : '/api/v1/search?q=loom';
    const start = performance.now();
    try {
      const response = await fetch(origin + path, {headers:{Cookie:'shelf_session=' + token}, signal:AbortSignal.timeout(10000), redirect:'error'});
      await response.arrayBuffer();
      results[name].push(performance.now() - start);
      if (response.status !== 200) failures[response.status] = (failures[response.status] || 0) + 1;
    } catch {
      failures.transport = (failures.transport || 0) + 1;
    }
    await delay(1000);
  }
}
await Promise.all(tokens.map(exercise));
const p95 = xs => xs.sort((a,b)=>a-b)[Math.ceil(xs.length*0.95)-1] ?? Infinity;
const libraryP95Ms = Math.round(p95(results.library));
const searchP95Ms = Math.round(p95(results.search));
const passed = !Object.keys(failures).length && libraryP95Ms < 300 && searchP95Ms < 2000;
console.log(JSON.stringify({users:10,durationSeconds:300,libraryRequests:results.library.length,searchRequests:results.search.length,libraryP95Ms,searchP95Ms,failures,passed},null,2));
process.exitCode = passed ? 0 : 1;
