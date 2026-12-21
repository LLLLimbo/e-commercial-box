import { strict as assert } from 'node:assert';
import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import { existsSync, mkdtempSync, readFileSync, readdirSync } from 'node:fs';
import { join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { artifacts } from './package-gpui.mjs';

const sha256 = path => createHash('sha256').update(readFileSync(path)).digest('hex');
const run = (command, ...args) => execFileSync(command, args, {
  stdio: 'inherit', timeout: 120_000, windowsHide: true,
});

export function verifyManifest(dir, platform, version) {
  const { files } = artifacts(platform, version);
  const lines = readFileSync(join(dir, platform + '-SHA256SUMS'), 'utf8').trim().split(/\r?\n/);
  for (const name of files) {
    const expected = sha256(join(dir, name)) + '  ' + name;
    assert(lines.includes(expected), 'Missing or mismatched checksum for ' + name);
  }
  return files.map(name => join(dir, name));
}

function windows([setup, msi], temp, binary) {
  const expected = sha256(binary);
  const nsisDir = join(temp, 'nsis');
  const installed = join(nsisDir, 'toolbox-desktop.exe');
  for (let i = 0; i < 2; i++) {
    run(setup, '/S', '/D=' + nsisDir);
    assert.equal(sha256(installed), expected, 'NSIS install and in-place reinstall');
  }
  run(join(nsisDir, 'uninstall.exe'), '/S', '_?=' + nsisDir);
  assert(!existsSync(installed), 'NSIS uninstall did not remove the app');

  const msiDir = join(temp, 'msi');
  const product = join(msiDir, 'toolbox-desktop.exe');
  const msiexec = (...args) => run('msiexec.exe', ...args, '/qn', '/norestart');
  msiexec('/i', msi, 'INSTALLDIR=' + msiDir);
  try {
    assert.equal(sha256(product), expected, 'MSI installation');
    msiexec('/fa', msi);
    assert.equal(sha256(product), expected, 'MSI repair');
  } finally {
    msiexec('/x', msi);
  }
  assert(!existsSync(product), 'MSI uninstall did not remove the app');
}

function mac([archive, image, pkg], temp, platform) {
  const bundle = '熊掌柜Ozon工具箱.app';
  const executable = app => join(app, 'Contents', 'MacOS', 'toolbox-desktop');
  const app = join(temp, bundle);
  run('tar', '-xzf', archive, '-C', temp);
  run('codesign', '--verify', '--strict', app);
  run('lipo', executable(app), '-verify_arch', platform === 'macos-aarch64' ? 'arm64' : 'x86_64');
  run('hdiutil', 'verify', image);
  const dir = join(temp, 'pkg');
  run('pkgutil', '--expand-full', pkg, dir);
  const apps = readdirSync(dir, { recursive: true }).filter(path => path.endsWith('/' + bundle));
  assert.equal(apps.length, 1, 'Expected one app in the installer payload');
  const payload = join(dir, apps[0]);
  run('codesign', '--verify', '--strict', payload);
  assert.equal(sha256(executable(payload)), sha256(executable(app)), 'App archive and PKG differ');
}

function main([platform, output, binary]) {
  const { GITHUB_ACTIONS, GPUI_VERIFY_HOST, RUNNER_TEMP } = process.env;
  assert(GITHUB_ACTIONS === 'true' && GPUI_VERIFY_HOST === 'github-hosted' && RUNNER_TEMP,
    'Installer checks require a disposable GitHub-hosted runner');
  const version = readFileSync(new URL('../VERSION', import.meta.url), 'utf8').trim();
  const paths = verifyManifest(resolve(output), platform, version);
  const temp = mkdtempSync(join(RUNNER_TEMP, 'gpui-verify-'));
  if (process.platform === 'win32') windows(paths, temp, binary);
  else if (process.platform === 'darwin') mac(paths, temp, platform);
  else throw new Error('Unsupported runner');
  console.log('Verified ' + platform + ' native packages');
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  main(process.argv.slice(2));
}
