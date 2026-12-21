import test from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { createHash } from 'node:crypto';
import { artifacts, renderTemplate, trustedComment, localizeTable } from './package-gpui.mjs';

const read = file => readFileSync(new URL('../' + file, import.meta.url), 'utf8');
const version = read('VERSION').trim();

test('missing text in cross-built MSI tables is restored without changing identifiers', () => {
  const source = 'Property\tValue\r\ns72\tl0\r\nProperty\tProperty\r\nProductName\t\r\nProductVersion\t1.1.2\r\n';
  const restored = localizeTable(source, { ProductName: ['Value', '熊掌柜'] });
  assert.equal(restored, source.replace('ProductName\t', 'ProductName\t熊掌柜'));
  assert.throws(() => localizeTable(source, { WrongKey: ['Value', 'label'] }));
});

test('native outputs never reuse a WebView updater name or the other architecture', () => {
  const keys = new Set();
  for (const platform of ['windows-x86_64', 'macos-x86_64', 'macos-aarch64']) {
    const { files, installer } = artifacts(platform, version);
    assert.deepEqual(files, (platform.startsWith('windows') ? ['-setup.exe', '.msi'] :
      ['.app.tar.gz', '.dmg', '.pkg']).map(ext => 'ozon-toolbox-gpui-' + version + '-' + platform + ext));
    assert.equal(installer, platform.startsWith('windows') ? files[0] : files[2]);
    for (const file of files) {
      assert(!keys.has(file));
      keys.add(file);
    }
    assert.equal(trustedComment(platform, version), 'toolbox-desktop ' + platform + ' ' + version);
  }
  assert.throws(() => artifacts('darwin-arm64', version));
  assert.throws(() => artifacts('windows-x86_64', '../oops'));
  assert.throws(() => artifacts('windows-x86_64', '2.0.0-rc1'));
});

test('Windows setup, MSI and macOS application keep their upgrade identities', () => {
  const template = path => renderTemplate(read('toolbox/packaging/' + path), version);
  const setup = template('windows/setup.nsi');
  const msi = template('windows/toolbox.wxs');
  const plist = template('macos/Info.plist');
  assert.match(setup, /RequestExecutionLevel user/i);
  assert.match(setup, /toolbox-desktop\.exe/);
  assert.doesNotMatch(setup, /RMDir\s+\/r|webview|toolbox\.db/i);
  assert.match(msi, /MajorUpgrade/);
  assert.match(msi, /Source="managed-msi.txt"/);
  assert.doesNotMatch(setup, /File "managed-msi.txt"/);
  assert.match(msi, /UpgradeCode="[0-9A-F-]{36}"/i);
  assert.match(plist, /<string>com\.xiongzhanggui\.ozontoolbox<\/string>/);
  assert.match(plist, /<string>toolbox-desktop<\/string>/);
  for (const data of [plist, msi, setup]) {
    assert(data.includes(version));
    assert(!data.includes('@VERSION@'));
  }
});

test('native bundle workflow only builds isolated verification artifacts', () => {
  const ci = read('.github/workflows/gpui.yml');
  for (const target of ['x86_64-pc-windows-msvc', 'x86_64-apple-darwin', 'aarch64-apple-darwin']) {
    assert(ci.includes(target));
  }
  assert.match(ci, /Test, lint and compile desktop\s+shell: bash/);
  assert.match(ci, /cargo test --workspace --locked/);
  assert.match(ci, /cargo build --release --locked/);
  assert.match(ci, /upload-artifact/);
  assert.match(ci, /node scripts\/verify-gpui-bundle\.mjs/);
  assert.doesNotMatch(ci, /tauri-action|gh release|contents: write/);
});

test('verification requires the exact payloads and hashes for the requested platform', async t => {
  const { verifyManifest } = await import('./verify-gpui-bundle.mjs');
  const dest = mkdtempSync(join(tmpdir(), 'gpui-fixture-'));
  t.after(() => rmSync(dest, { recursive: true, force: true }));
  const platform = 'windows-x86_64';
  const { files } = artifacts(platform, version);
  const manifest = join(dest, platform + '-SHA256SUMS');
  const lines = files.map(file => {
    writeFileSync(join(dest, file), file);
    return createHash('sha256').update(file).digest('hex') + '  ' + file;
  });
  writeFileSync(manifest, lines.slice(0, 1).join('\n'));
  assert.throws(() => verifyManifest(dest, platform, version));
  writeFileSync(manifest, lines.join('\n') + '\n');
  assert.doesNotThrow(() => verifyManifest(dest, platform, version));
  writeFileSync(join(dest, files[1]), 'changed');
  assert.throws(() => verifyManifest(dest, platform, version));
});

test('a failed app check still detaches the mounted DMG', async t => {
  const { withMountedImage } = await import('./verify-gpui-bundle.mjs');
  const temp = mkdtempSync(join(tmpdir(), 'gpui-mount-'));
  t.after(() => rmSync(temp, { recursive: true, force: true }));
  const calls = [];
  assert.throws(() => withMountedImage('sample.dmg', temp, () => {
    throw new Error('invalid bundle');
  }, (...args) => calls.push(args)), /invalid bundle/);
  const [[tool, operation, ...args], detach] = calls;
  assert.equal(tool, 'hdiutil');
  assert.equal(operation, 'attach');
  assert(args.includes('-readonly'));
  assert(args.includes('-nobrowse'));
  assert.deepEqual(detach, ['hdiutil', 'detach', args[args.indexOf('-mountpoint') + 1]]);
});

test('the tagged release packages the verified GPUI ref and keeps legacy downloads separate', () => {
  const ci = read('.github/workflows/gpui.yml');
  const release = read('.github/workflows/release.yml');
  assert.match(release, /uses: \.\/\.github\/workflows\/gpui\.yml\s+with:\s+release_ref: \$\{\{ needs\.verify-version\.outputs\.checkout_ref \}\}/);
  assert.match(ci, /ref: \$\{\{ inputs\.release_ref \|\| github\.sha \}\}/);
  assert.match(ci, /inputs\.release_ref && 'release-gpui'/);
  assert.match(release, /node scripts\/stage-gpui-release\.mjs/);
  assert.match(release, /actions\/attest@/);
  assert.match(release, /--verify-tag/);
  assert.match(release, /assets\/releases\/gpui-\$\{platform\}/);
  assert.doesNotMatch(release, /tauri-action|tauri build|src-tauri\/target|stage-release-assets\.mjs/);
});

test('stable release contains eight native files, server archives, admin and one checksum list', async t => {
  const { stage } = await import('./stage-gpui-release.mjs');
  const dir = mkdtempSync(join(tmpdir(), 'gpui-release-'));
  t.after(() => rmSync(dir, { recursive: true, force: true }));
  const dest = join(dir, 'result');
  const files = [
    'ozon-server-' + version + '-linux-amd64.tar.gz',
    'ozon-server-' + version + '-linux-arm64.tar.gz',
    'ozon-admin-' + version + '-web.tar.gz',
  ];
  const line = name => createHash('sha256').update(name).digest('hex') + '  ' + name;
  for (const platform of ['windows-x86_64', 'macos-x86_64', 'macos-aarch64']) {
    const group = artifacts(platform, version).files;
    files.push(...group);
    writeFileSync(join(dir, platform + '-SHA256SUMS'), group.map(line).join('\n') + '\n');
  }
  const legacy = 'ozon-toolbox-' + version + '-windows-x86_64-setup.exe';
  writeFileSync(join(dir, legacy), 'legacy');
  for (const name of files) writeFileSync(join(dir, name), name);
  const check = () => stage(dir, dest, version);
  rmSync(join(dir, files[0]));
  assert.throws(check);
  writeFileSync(join(dir, files[0]), '');
  assert.throws(check);
  writeFileSync(join(dir, files[0]), files[0]);
  writeFileSync(join(dir, files[5]), 'tampered');
  assert.throws(check, /mismatched checksum/);
  writeFileSync(join(dir, files[5]), files[5]);
  check();
  const { readdirSync } = await import('node:fs');
  assert.deepEqual(readdirSync(dest).sort(), ['SHA256SUMS.txt', ...files].sort());
  assert.equal(readFileSync(join(dest, 'SHA256SUMS.txt'), 'utf8'), files.sort().map(line).join('\n') + '\n');
});
