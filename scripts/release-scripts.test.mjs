import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { afterEach, describe, it } from 'node:test';

import {
  checkVersions,
  isPrerelease,
  isValidTag,
  isValidVersion,
  setVersion,
  tagToVersion,
} from './version.mjs';
import { stageToolboxAssets } from './stage-release-assets.mjs';

const tempDirs = [];

function makeTempDir(prefix) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), prefix));
  tempDirs.push(dir);
  return dir;
}

function createMockRepo(version = '1.0.0') {
  const root = makeTempDir('ecb-ver-');
  fs.writeFileSync(path.join(root, 'VERSION'), `${version}\n`, 'utf8');

  fs.mkdirSync(path.join(root, 'toolbox', 'src-tauri'), { recursive: true });
  fs.mkdirSync(path.join(root, 'server', 'admin'), { recursive: true });
  fs.writeFileSync(path.join(root, 'toolbox', 'Cargo.toml'),
    '[workspace.package]\nversion = "' + version + '"\n[workspace.dependencies]\nserde = "1"\n');
  const packages = ['toolbox-core', 'toolbox-desktop', 'third-party'].map(name =>
    '[[package]]\nname = "' + name + '"\nversion = "' + version + '"\n');
  fs.writeFileSync(path.join(root, 'toolbox', 'Cargo.lock'), packages.join('\n'));

  fs.writeFileSync(
    path.join(root, 'toolbox', 'package.json'),
    JSON.stringify({ name: 'ozon-toolbox-ui', version, private: true }, null, 2) + '\n',
    'utf8',
  );
  fs.writeFileSync(
    path.join(root, 'toolbox', 'src-tauri', 'Cargo.toml'),
    [
      '[package]',
      'name = "ozon_toolbox"',
      `version = "${version}"`,
      'edition = "2021"',
      '',
      '[dependencies]',
      'serde = { version = "1", features = ["derive"] }',
      'tokio = { version = "1", features = ["rt-multi-thread"] }',
      '',
    ].join('\n'),
    'utf8',
  );
  fs.writeFileSync(
    path.join(root, 'toolbox', 'src-tauri', 'tauri.conf.json'),
    JSON.stringify({ productName: '熊掌柜Ozon工具箱', version, identifier: 'com.xiongzhanggui.ozontoolbox' }, null, 2) + '\n',
    'utf8',
  );
  fs.writeFileSync(
    path.join(root, 'server', 'admin', 'package.json'),
    JSON.stringify({ name: 'ozon-toolbox-admin', version, private: true }, null, 2) + '\n',
    'utf8',
  );
  return root;
}

afterEach(() => {
  while (tempDirs.length > 0) {
    const dir = tempDirs.pop();
    fs.rmSync(dir, { recursive: true, force: true });
  }
});

describe('version.mjs validation helpers', () => {
  it('validates stable and prerelease SemVer strings', () => {
    for (const v of ['0.1.0', '1.0.0', '2.10.3', '1.1.0-alpha.1', '1.1.0-beta.2', '1.1.0-rc.10']) {
      assert.equal(isValidVersion(v), true, `expected valid version: ${v}`);
    }
    for (const v of ['1.0', '01.0.0', 'v1.0.0', '1.0.0-rc.0', '1.0.0-dev.1', '1.0.0+build1', '1.0.0-alpha', '']) {
      assert.equal(isValidVersion(v), false, `expected invalid version: ${v}`);
    }
  });

  it('validates tags, extracts versions, and detects prereleases', () => {
    assert.equal(isValidTag('v1.0.0'), true);
    assert.equal(isValidTag('v1.2.0-rc.1'), true);
    assert.equal(isValidTag('1.0.0'), false);
    assert.equal(isValidTag('v1.0.0-rc.0'), false);

    assert.equal(tagToVersion('v1.2.3-beta.4'), '1.2.3-beta.4');
    assert.throws(() => tagToVersion('1.2.3'), /Invalid release tag/);

    assert.equal(isPrerelease('1.0.0'), false);
    assert.equal(isPrerelease('1.1.0-alpha.1'), true);
    assert.equal(isPrerelease('1.1.0-rc.2'), true);
  });
});

describe('version.mjs manifest sync and verification', () => {
  it('updates the desktop workspace and both lock entries without changing dependencies', () => {
    const root = createMockRepo('1.0.0');
    const updated = setVersion('1.2.0-rc.1', root);
    assert.equal(updated, '1.2.0-rc.1');
    const workspace = fs.readFileSync(path.join(root, 'toolbox', 'Cargo.toml'), 'utf8');
    const lock = fs.readFileSync(path.join(root, 'toolbox', 'Cargo.lock'), 'utf8');
    assert.match(workspace, /version = "1\.2\.0-rc\.1"/);
    assert.equal(lock.match(/version = "1\.2\.0-rc\.1"/g)?.length, 2);
    assert.match(lock, /name = "third-party"\nversion = "1\.0\.0"/);

    const cargoText = fs.readFileSync(path.join(root, 'toolbox', 'src-tauri', 'Cargo.toml'), 'utf8');
    assert.match(cargoText, /\[package\][\s\S]*version = "1\.2\.0-rc\.1"/);
    assert.match(cargoText, /serde = \{ version = "1", features = \["derive"\] \}/);
    assert.match(cargoText, /tokio = \{ version = "1", features = \["rt-multi-thread"\] \}/);

    const checkRes = checkVersions({ rootDir: root, expectedTag: 'v1.2.0-rc.1' });
    assert.equal(checkRes.version, '1.2.0-rc.1');
    assert.equal(checkRes.prerelease, true);
    fs.writeFileSync(path.join(root, 'toolbox', 'Cargo.lock'), lock.replace('1.2.0-rc.1', '1.2.0'));
    assert.throws(() => checkVersions({ rootDir: root }), /Version mismatch/);
  });

  it('fails checkVersions on manifest drift or tag mismatch', () => {
    const root = createMockRepo('1.0.0');
    const adminPkgPath = path.join(root, 'server', 'admin', 'package.json');
    const adminPkg = JSON.parse(fs.readFileSync(adminPkgPath, 'utf8'));
    adminPkg.version = '1.0.1';
    fs.writeFileSync(adminPkgPath, JSON.stringify(adminPkg, null, 2), 'utf8');

    assert.throws(() => checkVersions({ rootDir: root }), /Version mismatch/);

    setVersion('1.0.1', root);
    assert.throws(() => checkVersions({ rootDir: root, expectedTag: 'v1.0.0' }), /does not match/);
  });
});

describe('stage-release-assets.mjs', () => {
  it('normalizes Windows CJK installer filenames for stable releases (NSIS + MSI)', () => {
    const base = makeTempDir('ecb-win-stable-');
    const bundleDir = path.join(base, 'bundle');
    const outDir = path.join(base, 'out');
    fs.mkdirSync(path.join(bundleDir, 'nsis'), { recursive: true });
    fs.mkdirSync(path.join(bundleDir, 'msi'), { recursive: true });

    fs.writeFileSync(path.join(bundleDir, 'nsis', '熊掌柜Ozon工具箱_1.0.0_x64-setup.exe'), 'exe');
    fs.writeFileSync(path.join(bundleDir, 'nsis', '熊掌柜Ozon工具箱_1.0.0_x64-setup.exe.sig'), 'exe-sig');
    fs.writeFileSync(path.join(bundleDir, 'msi', '熊掌柜Ozon工具箱_1.0.0_x64_zh-CN.msi'), 'msi');
    fs.writeFileSync(path.join(bundleDir, 'msi', '熊掌柜Ozon工具箱_1.0.0_x64_zh-CN.msi.sig'), 'msi-sig');

    const staged = stageToolboxAssets({
      platform: 'windows-x86_64',
      version: '1.0.0',
      bundleDir,
      outDir,
      prerelease: false,
    });

    assert.deepEqual(staged.map((f) => path.basename(f)).sort(), [
      'ozon-toolbox-1.0.0-windows-x86_64-setup.exe',
      'ozon-toolbox-1.0.0-windows-x86_64-setup.exe.sig',
      'ozon-toolbox-1.0.0-windows-x86_64.msi',
      'ozon-toolbox-1.0.0-windows-x86_64.msi.sig',
    ]);
  });

  it('requires MSI on stable Windows build but makes MSI optional on prerelease', () => {
    const base = makeTempDir('ecb-win-pre-');
    const bundleDir = path.join(base, 'bundle');
    const outDir = path.join(base, 'out');
    fs.mkdirSync(path.join(bundleDir, 'nsis'), { recursive: true });
    fs.writeFileSync(path.join(bundleDir, 'nsis', '熊掌柜Ozon工具箱_1.1.0-rc.1_x64-setup.exe'), 'exe');

    assert.throws(
      () =>
        stageToolboxAssets({
          platform: 'windows-x86_64',
          version: '1.1.0-rc.1',
          bundleDir,
          outDir,
          prerelease: false,
        }),
      /msi/i,
    );

    const staged = stageToolboxAssets({
      platform: 'windows-x86_64',
      version: '1.1.0-rc.1',
      bundleDir,
      outDir,
      prerelease: true,
    });
    assert.deepEqual(staged.map((f) => path.basename(f)), [
      'ozon-toolbox-1.1.0-rc.1-windows-x86_64-setup.exe',
    ]);
  });

  it('normalizes macOS DMG and updater artifacts for macos-aarch64 and macos-x86_64', () => {
    for (const platform of ['macos-aarch64', 'macos-x86_64']) {
      const base = makeTempDir(`ecb-${platform}-`);
      const bundleDir = path.join(base, 'bundle');
      const outDir = path.join(base, 'out');
      fs.mkdirSync(path.join(bundleDir, 'dmg'), { recursive: true });
      fs.mkdirSync(path.join(bundleDir, 'macos'), { recursive: true });

      fs.writeFileSync(path.join(bundleDir, 'dmg', '熊掌柜Ozon工具箱_1.0.0_aarch64.dmg'), 'dmg');
      fs.writeFileSync(path.join(bundleDir, 'macos', '熊掌柜Ozon工具箱.app.tar.gz'), 'tar');
      fs.writeFileSync(path.join(bundleDir, 'macos', '熊掌柜Ozon工具箱.app.tar.gz.sig'), 'sig');

      const staged = stageToolboxAssets({
        platform,
        version: '1.0.0',
        bundleDir,
        outDir,
        prerelease: false,
      });

      assert.deepEqual(staged.map((f) => path.basename(f)).sort(), [
        `ozon-toolbox-1.0.0-${platform}.app.tar.gz`,
        `ozon-toolbox-1.0.0-${platform}.app.tar.gz.sig`,
        `ozon-toolbox-1.0.0-${platform}.dmg`,
      ]);
    }
  });

  it('throws when required macOS DMG is missing', () => {
    const base = makeTempDir('ecb-mac-missing-');
    const bundleDir = path.join(base, 'bundle');
    const outDir = path.join(base, 'out');
    fs.mkdirSync(path.join(bundleDir, 'macos'), { recursive: true });

    assert.throws(
      () =>
        stageToolboxAssets({
          platform: 'macos-aarch64',
          version: '1.0.0',
          bundleDir,
          outDir,
          prerelease: false,
        }),
      /dmg/i,
    );
  });
});
