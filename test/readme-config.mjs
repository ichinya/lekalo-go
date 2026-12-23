// Invoked after the host and candidate executables have been built in the parity job.
import assert from 'node:assert/strict';
import { spawnSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, readFileSync, realpathSync, rmSync, writeFileSync } from 'node:fs';
import { delimiter, join, resolve } from 'node:path';
import { tmpdir } from 'node:os';
import { fileURLToPath } from 'node:url';

const docs = readFileSync(fileURLToPath(new URL('../README.md', import.meta.url)), 'utf8');
const configs = [...docs.matchAll(/```yaml\r?\n([\s\S]*?)```/g)]
  .map(match => match[1]).filter(block => block.includes('schema: lekalo/runtime-config/v1'));
assert.equal(configs.length, 2, 'expected both README service configurations');

const scratch = mkdtempSync(join(realpathSync(tmpdir()), 'lekalo-go-docs-'));
const env = { ...process.env, PATH: resolve('target/external-services/debug') + delimiter + process.env.PATH, LEKALO_PACKAGE_HOME: join(scratch, 'cache') };
delete env.LEKALO_SERVICES;
delete env.LEKALO_PROJECT;
try {
  for (const [index, config] of configs.entries()) {
    const project = join(scratch, String(index));
    mkdirSync(project);
    writeFileSync(join(project, 'lekalo.yaml'), config);
    const run = spawnSync(resolve('target/debug/lekalo'), ['--json', 'runtime', 'lock'], {
      cwd: project, env, encoding: 'utf8', timeout: 120_000,
    });
    assert.ifError(run.error);
    assert.equal(run.status, 0, run.stderr || run.stdout);
  }
  console.log('Both README service configurations locked');
} finally {
  rmSync(scratch, { recursive: true, force: true });
}
