import { execFileSync } from 'node:child_process';
import { createHash } from 'node:crypto';
import {
  chmodSync, copyFileSync, existsSync, mkdirSync, mkdtempSync, readFileSync,
  renameSync, rmSync, statSync, symlinkSync, writeFileSync,
} from 'node:fs';
import { basename, dirname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

const here = fileURLToPath(import.meta.url);
const root = resolve(dirname(here), '..');
const packaging = join(root, 'toolbox', 'packaging');
const icons = join(root, 'toolbox', 'src-tauri', 'icons');
const { env } = process;

export function artifacts(platform, version) {
  if (!['windows-x86_64', 'macos-aarch64', 'macos-x86_64'].includes(platform)) {
    throw new Error('Unsupported desktop target');
  }
  if (!/^\d+\.\d+\.\d+$/.test(version)) throw new Error('Expected a release version');
  const windows = platform === 'windows-x86_64';
  const suffixes = windows ? ['-setup.exe', '.msi'] : ['.app.tar.gz', '.dmg', '.pkg'];
  const files = suffixes.map(ext => 'ozon-toolbox-gpui-' + version + '-' + platform + ext);
  return { files, installer: windows ? files[0] : files[2] };
}

export const renderTemplate = (data, version) => data.replaceAll('@VERSION@', version);
export const trustedComment = (platform, version) => ['toolbox-desktop', platform, version].join(' ');

export function localizeTable(data, replacements) {
  const rows = data.split(/\r?\n/).map(line => line.split('\t'));
  for (const [key, [field, text]] of Object.entries(replacements)) {
    const row = rows.slice(3).find(item => item[0] === key);
    const index = rows[0].indexOf(field);
    if (!row || index < 0) throw new Error('Missing MSI entry ' + key + '.' + field);
    row[index] = text;
  }
  return rows.map(row => row.join('\t')).join('\r\n');
}

// wixl emits code page 0, even with Product/@Codepage set.
function restoreWixlStrings(run, msi) {
  const product = '熊掌柜Ozon工具箱 (GPUI)';
  const tables = {
    Property: { ProductName: ['Value', product], Manufacturer: ['Value', '熊掌柜'] },
    Shortcut: { StartMenuApp: ['Name', product] },
    Feature: { Main: ['Title', '熊掌柜Ozon工具箱'] },
    LaunchCondition: { 'NOT WIX_DOWNGRADE_DETECTED': ['Description', '已安装更新版本的工具箱。'] },
  };
  const read = table => execFileSync('msiinfo', ['export', msi, table], { encoding: 'utf8' });
  writeFileSync('_ForceCodepage.idt', '\r\n\r\n936\t_ForceCodepage\r\n\0');
  run('msibuild', msi, '-i', '_ForceCodepage.idt');
  for (const [table, edits] of Object.entries(tables)) {
    const file = table + '.idt';
    writeFileSync(file, localizeTable(read(table), edits));
    run('msibuild', msi, '-i', file);
    const result = read(table);
    if (result !== localizeTable(result, edits)) throw new Error('Invalid MSI strings in ' + table);
  }
}

function windowsBundle({ run, binary, template, files }) {
  copyFileSync(binary, 'toolbox-desktop.exe');
  copyFileSync(join(icons, 'icon.ico'), 'icon.ico');
  copyFileSync(join(packaging, 'windows', 'managed-msi.txt'), 'managed-msi.txt');
  template('windows/setup.nsi', 'setup.nsi');
  template('windows/toolbox.wxs', 'toolbox.wxs');
  const sign = file => {
    if (!env.TOOLBOX_WINDOWS_CERT_SHA1) return;
    run('signtool', 'sign', '/sha1', env.TOOLBOX_WINDOWS_CERT_SHA1, '/fd', 'SHA256',
      '/tr', 'http://timestamp.digicert.com', '/td', 'SHA256', file);
    run('signtool', 'verify', '/pa', file);
  };
  sign('toolbox-desktop.exe');
  run('makensis', process.platform === 'win32' ? '/INPUTCHARSET' : '-INPUTCHARSET', 'UTF8', 'setup.nsi');
  renameSync('ozon-toolbox-gpui.exe', files[0]);
  if (process.platform === 'win32') {
    run('candle.exe', '-arch', 'x64', 'toolbox.wxs');
    run('light.exe', '-out', files[1], 'toolbox.wixobj');
  } else {
    run('wixl', '-a', 'x64', '-o', files[1], 'toolbox.wxs');
    restoreWixlStrings(run, files[1]);
  }
  files.forEach(sign);
}

function macBundle({ run, binary, template, files, version, platform }) {
  const name = '熊掌柜Ozon工具箱';
  const app = name + '.app';
  const target = join(app, 'Contents', 'MacOS', 'toolbox-desktop');
  const appId = env.TOOLBOX_APPLE_APP_IDENTITY;
  const pkgId = env.TOOLBOX_APPLE_INSTALLER_IDENTITY;
  const profile = env.TOOLBOX_NOTARY_PROFILE;
  if ((appId || pkgId || profile) && !(appId && pkgId && profile)) {
    throw new Error('Incomplete Apple signing settings');
  }
  mkdirSync(dirname(target), { recursive: true });
  mkdirSync(join(app, 'Contents', 'Resources'), { recursive: true });
  copyFileSync(binary, target);
  chmodSync(target, 0o755);
  copyFileSync(join(icons, 'icon.icns'), join(app, 'Contents', 'Resources', 'icon.icns'));
  template('macos/Info.plist', join(app, 'Contents', 'Info.plist'));
  run('plutil', '-lint', join(app, 'Contents', 'Info.plist'));
  run('lipo', target, '-verify_arch', platform === 'macos-aarch64' ? 'arm64' : 'x86_64');
  const sign = file => run('codesign', '--force', ...(appId ? ['--options', 'runtime', '--timestamp'] : []),
    '--sign', appId || '-', file);
  const notarize = (file, staple) => {
    if (!profile) return;
    run('xcrun', 'notarytool', 'submit', file, '--keychain-profile', profile, '--wait');
    run('xcrun', 'stapler', 'staple', staple);
    run('xcrun', 'stapler', 'validate', staple);
  };
  sign(app);
  if (profile) {
    run('ditto', '-c', '-k', '--keepParent', app, 'notary.zip');
    notarize('notary.zip', app);
  }
  run('codesign', '--verify', '--strict', app);
  run('tar', '-czf', files[0], app);
  mkdirSync('dmg');
  run('ditto', app, join('dmg', app));
  symlinkSync('/Applications', 'dmg/Applications');
  run('hdiutil', 'create', '-format', 'UDZO', '-volname', name, '-srcfolder', 'dmg', files[1]);
  if (appId) sign(files[1]);
  run('pkgbuild', '--component', app, '--install-location', '/Applications',
    '--identifier', 'com.xiongzhanggui.ozontoolbox.pkg', '--version', version,
    ...(pkgId ? ['--sign', pkgId, '--timestamp'] : []), files[2]);
  for (const file of files.slice(1)) notarize(file, file);
}

function signUpdate({ run, installer, platform, version }) {
  if (!env.TOOLBOX_MINISIGN_KEY_FILE) return [];
  if (!env.TOOLBOX_UPDATE_PUBLIC_KEY) throw new Error('Missing update public key');
  const name = installer + '.sig';
  writeFileSync('update.pub', Buffer.from(env.TOOLBOX_UPDATE_PUBLIC_KEY, 'base64'));
  run('minisign', '-Sm', installer, '-s', env.TOOLBOX_MINISIGN_KEY_FILE,
    '-x', 'update.minisig', '-t', trustedComment(platform, version));
  run('minisign', '-Vm', installer, '-p', 'update.pub', '-x', 'update.minisig');
  writeFileSync(name, readFileSync('update.minisig').toString('base64'));
  return [name];
}

function main([platform, input, output]) {
  const version = readFileSync(join(root, 'VERSION'), 'utf8').trim();
  const { files, installer } = artifacts(platform, version);
  const binary = resolve(input);
  if (!statSync(binary).isFile()) throw new Error('Missing executable');
  const dest = resolve(output);
  mkdirSync(dest, { recursive: true });
  const stage = mkdtempSync(join(dest, '.gpui-'));
  const prev = process.cwd();
  try {
    process.chdir(stage);
    const run = (command, ...args) => execFileSync(command, args, { stdio: 'inherit' });
    const template = (path, to) => {
      const data = readFileSync(join(packaging, path), 'utf8');
      writeFileSync(to, renderTemplate(data, version));
    };
    const bundle = platform.startsWith('macos') ? macBundle : windowsBundle;
    bundle({ run, platform, binary, version, template, files });
    const outputs = [...files, ...signUpdate({ run, installer, platform, version })];
    const checksums = outputs.map(file => {
      if (!existsSync(file) || !statSync(file).size) throw new Error('Empty artifact ' + file);
      return createHash('sha256').update(readFileSync(file)).digest('hex') + '  ' + basename(file);
    });
    const checksumFile = platform + '-SHA256SUMS';
    writeFileSync(checksumFile, checksums.join('\n') + '\n');
    for (const file of [...outputs, checksumFile]) copyFileSync(file, join(dest, file));
  } finally {
    process.chdir(prev);
    rmSync(stage, { recursive: true, force: true });
  }
}

if (process.argv[1] && resolve(process.argv[1]) === here) main(process.argv.slice(2));
