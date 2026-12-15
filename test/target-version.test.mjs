import assert from 'node:assert/strict';
import {spawnSync} from 'node:child_process';
import {cpSync, existsSync, mkdtempSync, readFileSync, rmSync, symlinkSync} from 'node:fs';
import {tmpdir} from 'node:os';
import {join, resolve} from 'node:path';
import test from 'node:test';
import {fileURLToPath} from 'node:url';

const repoRoot = fileURLToPath(new URL('..', import.meta.url));
const grammar = JSON.parse(readFileSync(join(repoRoot, 'runtime/grammar.json'), 'utf8'));

function resolveSdkRoot() {
  const candidates = [
    process.env.LEKALO_ADAPTER_SDK,
    resolve(repoRoot, '../lekalo-adapter-sdk'),
  ].filter(Boolean);
  for (const dir of candidates) {
    if (existsSync(join(dir, 'runtime/tree-sitter/index.cjs'))) {
      return resolve(dir);
    }
  }
  return null;
}

test('grammar.json configures Go target_versions and binding_apis', () => {
  assert.deepEqual(grammar.target_versions, {min: '1.18', max: '1.26'});
  assert.deepEqual(grammar.binding_apis, ['lekalo-go.queries/v1']);
});

test('runtime advertises and evaluates target.version for Go versions', t => {
  const sdkRoot = resolveSdkRoot();
  assert.ok(sdkRoot, 'set LEKALO_ADAPTER_SDK or place lekalo-adapter-sdk alongside lekalo-go');

  const scratch = mkdtempSync(join(tmpdir(), 'lekalo-go-target-version-'));
  t.after(() => rmSync(scratch, {recursive: true, force: true}));
  cpSync(join(repoRoot, 'runtime'), join(scratch, 'runtime'), {recursive: true});
  symlinkSync(sdkRoot, join(scratch, 'parser'), 'dir');

  const entry = join(scratch, 'runtime/entry.cjs');
  const invoke = (operation, input) => spawnSync(process.execPath, [entry], {
    input: JSON.stringify({
      protocol: 'lekalo/runtime/v1',
      request_id: 'go-target-version-test',
      operation,
      input,
    }),
    encoding: 'utf8',
  });
  const call = (operation, input) => {
    const proc = invoke(operation, input);
    assert.equal(proc.status, 0, proc.stderr);
    const reply = JSON.parse(proc.stdout);
    assert.equal(reply.protocol, 'lekalo/runtime/v1');
    assert.equal(reply.request_id, 'go-target-version-test');
    return reply.result;
  };

  const description = call('describe', {});
  assert.deepEqual(Object.keys(description).sort(), [
    'binding_apis',
    'capabilities',
    'id',
    'operations',
    'rules_api',
    'version',
  ]);
  assert.equal(description.id, 'lekalo-go');
  assert.deepEqual(description.operations, ['check', 'target.version']);
  assert.deepEqual(description.binding_apis, ['lekalo-go.queries/v1']);

  for (const version of ['1.18', '1.21', '1.22', '1.23', '1.24', '1.26', '1.26.9']) {
    assert.deepEqual(call('target.version', {version}), {version, supported: true}, version);
  }
  for (const version of ['1.10', '1.17.9', '2.0', '1', 'go1.22']) {
    assert.deepEqual(call('target.version', {version}), {version, supported: false}, version);
  }

  const invalid = invoke('target.version', {});
  assert.notEqual(invalid.status, 0);
  assert.equal(invalid.stdout, '');
});
