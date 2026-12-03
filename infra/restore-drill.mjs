// Rehearse a logical restore into a separate database using original synthetic records.
import assert from 'node:assert/strict';
import { randomBytes } from 'node:crypto';
import { execFileSync } from 'node:child_process';
import { mkdtempSync, rmSync, rmdirSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';
import { performance } from 'node:perf_hooks';

const admin = new URL(process.env.SHELF_DRILL_DATABASE_URL);
const exe = resolve(process.argv[2]);
const id = randomBytes(8).toString('hex');
const source = 'shelf_drill_source_' + id;
const target = 'shelf_drill_restore_' + id;
const dir = mkdtempSync(join(tmpdir(), 'shelf-restore-'));
const archive = join(dir, 'backup.dump');
const created = [];
const env = {
  ...process.env, PGHOST: admin.hostname, PGPORT: admin.port || '5432',
  PGUSER: decodeURIComponent(admin.username), PGPASSWORD: decodeURIComponent(admin.password),
  PGDATABASE: decodeURIComponent(admin.pathname.slice(1)), PGCONNECT_TIMEOUT: '5',
};
for (const [arg, key] of [['sslmode','PGSSLMODE'], ['sslrootcert','PGSSLROOTCERT']]) {
  if (admin.searchParams.has(arg)) env[key] = admin.searchParams.get(arg);
}
function run(program, args, additions = {}) {
  return execFileSync(program, args, { env: {...env, ...additions}, encoding: 'utf8', stdio: ['ignore','pipe','inherit'] }).trim();
}
const query = (database, sql) => run('psql', ['-X', '-A', '-t', '-q', '-v', 'ON_ERROR_STOP=1', '-c', sql], { PGDATABASE: database });
try {
  for (const database of [source, target]) {
    run('createdb', [database]);
    created.push(database);
  }
  const uri = new URL(admin);
  uri.pathname = '/' + source;
  run(exe, ['migrate'], { DATABASE_URL: uri.href });
  query(source, `WITH u AS (INSERT INTO users(handle) VALUES ('restore-reader') RETURNING id),
    m AS (INSERT INTO media_items(kind,title) VALUES ('book','Synthetic Restore Book') RETURNING id)
    INSERT INTO library_entries(user_id,media_id,status) SELECT u.id,m.id,'paused' FROM u,m`);
  const fingerprint = `SELECT jsonb_build_array(u.id,m.id,u.handle,m.title,e.status,e.revision)::text
    FROM library_entries e JOIN users u ON u.id=e.user_id JOIN media_items m ON m.id=e.media_id`;
  const expected = query(source, fingerprint);
  assert.ok(expected.includes('restore-reader'));
  run('pg_dump', ['--format=custom','--no-owner','--no-privileges','--file',archive,source]);
  const start = performance.now();
  run('pg_restore', ['--exit-on-error','--single-transaction','--no-owner','--no-privileges','--dbname',target,archive]);
  assert.equal(query(target, fingerprint), expected);
  console.log(JSON.stringify({scenario:'synthetic logical restore',verifiedEntries:1,restoreAndVerifyMs:Math.round(performance.now()-start)}));
} finally {
  try {
    for (const database of created.reverse()) run('dropdb',[database]);
  } finally {
    rmSync(archive,{force:true});
    rmdirSync(dir);
  }
}
