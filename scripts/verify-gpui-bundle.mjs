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
    assert(!existsSync(join(nsisDir, 'managed-msi.txt')), 'NSIS cannot claim MSI ownership');
  }
  run(join(nsisDir, 'uninstall.exe'), '/S', '_?=' + nsisDir);
  assert(!existsSync(installed), 'NSIS uninstall did not remove the app');

  const msiDir = join(temp, 'msi');
  const product = join(msiDir, 'toolbox-desktop.exe');
  const marker = join(msiDir, 'managed-msi.txt');
  const msiexec = (...args) => run('msiexec.exe', ...args, '/qn', '/norestart');
  msiexec('/i', msi, 'INSTALLDIR=' + msiDir);
  try {
    assert.equal(sha256(product), expected, 'MSI installation');
    assert(existsSync(marker), 'MSI must identify the machine-wide install');
    msiexec('/fa', msi);
    assert.equal(sha256(product), expected, 'MSI repair');
  } finally {
    msiexec('/x', msi);
  }
  assert(!existsSync(product) && !existsSync(marker), 'MSI uninstall did not remove the app');
}

export function withMountedImage(image, temp, inspect, execute = run) {
  const mount = mkdtempSync(join(temp, 'mount-'));
  execute('hdiutil', 'attach', '-readonly', '-nobrowse', '-mountpoint', mount, image);
  try {
    inspect(mount);
  } finally {
    execute('hdiutil', 'detach', mount);
  }
}

function mac([archive, image, pkg], temp, platform) {
  const bundle = '熊掌柜Ozon工具箱.app';
  const executable = app => join(app, 'Contents', 'MacOS', 'toolbox-desktop');
  const installed = join('/Applications', bundle);
  assert(!existsSync(installed), 'Expected a clean hosted macOS runner');
  // Install before unpacking other copies so Installer can only find the intended app.
  for (let i = 0; i < 2; i++) {
    run('sudo', '-n', '/usr/sbin/installer', '-pkg', pkg, '-target', '/');
    run('codesign', '--verify', '--strict', installed);
  }
  const expected = sha256(executable(installed));
  const app = join(temp, bundle);
  run('tar', '-xzf', archive, '-C', temp);
  run('codesign', '--verify', '--strict', app);
  run('lipo', executable(app), '-verify_arch', platform === 'macos-aarch64' ? 'arm64' : 'x86_64');
  assert.equal(sha256(executable(app)), expected, 'App archive and installed app differ');
  run('hdiutil', 'verify', image);
  withMountedImage(image, temp, mount => {
    const mounted = join(mount, bundle);
    run('codesign', '--verify', '--strict', mounted);
    assert.equal(sha256(executable(mounted)), expected, 'DMG and installed app differ');
  });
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
