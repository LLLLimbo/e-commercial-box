import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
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
  assert.match(ci, /cargo test --workspace --locked/);
  assert.match(ci, /cargo build --release --locked/);
  assert.match(ci, /upload-artifact/);
  assert.doesNotMatch(ci, /tauri-action|gh release|contents: write/);
});
