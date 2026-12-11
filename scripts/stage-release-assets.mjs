import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

function listMatchingFiles(dirPath, filterFn) {
  if (!fs.existsSync(dirPath)) {
    return [];
  }
  return fs
    .readdirSync(dirPath, { withFileTypes: true })
    .filter((entry) => entry.isFile() && filterFn(entry.name))
    .map((entry) => path.join(dirPath, entry.name))
    .sort();
}

function pickSingleFile(dirPath, filterFn, label, required) {
  const matches = listMatchingFiles(dirPath, filterFn);
  if (matches.length === 0) {
    if (required) {
      throw new Error(`Missing required ${label} artifact in ${dirPath}`);
    }
    return null;
  }
  if (matches.length > 1) {
    throw new Error(`Ambiguous ${label} artifacts in ${dirPath}: ${matches.map((m) => path.basename(m)).join(', ')}`);
  }
  return matches[0];
}

function copyAsset(srcPath, outDir, targetName, staged) {
  const destPath = path.join(outDir, targetName);
  fs.copyFileSync(srcPath, destPath);
  staged.push(destPath);
}

function copyMatchingSig(primaryPath, outDir, targetPrimaryName, staged) {
  const sigPath = `${primaryPath}.sig`;
  if (fs.existsSync(sigPath)) {
    copyAsset(sigPath, outDir, `${targetPrimaryName}.sig`, staged);
  }
}

function stageWindowsAssets({ version, bundleDir, outDir, prerelease }, staged) {
  const nsisDir = path.join(bundleDir, 'nsis');
  const exePath = pickSingleFile(nsisDir, (name) => name.endsWith('.exe'), 'Windows NSIS (.exe)', true);
  const exeName = `ozon-toolbox-${version}-windows-x86_64-setup.exe`;
  copyAsset(exePath, outDir, exeName, staged);
  copyMatchingSig(exePath, outDir, exeName, staged);

  const msiDir = path.join(bundleDir, 'msi');
  const msiPath = pickSingleFile(msiDir, (name) => name.endsWith('.msi'), 'Windows MSI (.msi)', !prerelease);
  if (msiPath) {
    const msiName = `ozon-toolbox-${version}-windows-x86_64.msi`;
    copyAsset(msiPath, outDir, msiName, staged);
    copyMatchingSig(msiPath, outDir, msiName, staged);
  }
}

function stageMacOSAssets({ platform, version, bundleDir, outDir }, staged) {
  const dmgDir = path.join(bundleDir, 'dmg');
  const dmgPath = pickSingleFile(dmgDir, (name) => name.endsWith('.dmg'), `${platform} DMG (.dmg)`, true);
  copyAsset(dmgPath, outDir, `ozon-toolbox-${version}-${platform}.dmg`, staged);

  const macosDir = path.join(bundleDir, 'macos');
  const tarPath = pickSingleFile(
    macosDir,
    (name) => name.endsWith('.app.tar.gz'),
    `${platform} updater archive (.app.tar.gz)`,
    false,
  );
  if (tarPath) {
    const tarName = `ozon-toolbox-${version}-${platform}.app.tar.gz`;
    copyAsset(tarPath, outDir, tarName, staged);
    copyMatchingSig(tarPath, outDir, tarName, staged);
  }
}

export function stageToolboxAssets({ platform, version, bundleDir, outDir, prerelease = false }) {
  if (!platform || !version || !bundleDir || !outDir) {
    throw new Error('platform, version, bundleDir, and outDir are all required.');
  }
  fs.mkdirSync(outDir, { recursive: true });
  const staged = [];

  if (platform === 'windows-x86_64') {
    stageWindowsAssets({ version, bundleDir, outDir, prerelease }, staged);
  } else if (platform === 'macos-aarch64' || platform === 'macos-x86_64') {
    stageMacOSAssets({ platform, version, bundleDir, outDir }, staged);
  } else {
    throw new Error(`Unsupported platform "${platform}".`);
  }
  return staged;
}

function parseStageCliArgs(argv) {
  const opts = { prerelease: false };
  for (let i = 0; i < argv.length; i += 1) {
    const arg = argv[i];
    if (arg === '--prerelease') {
      opts.prerelease = true;
    } else if (arg === '--platform' || arg === '--version' || arg === '--bundle-dir' || arg === '--out-dir') {
      const val = argv[i + 1];
      if (!val) {
        throw new Error(`${arg} requires a value.`);
      }
      const key = arg === '--bundle-dir' ? 'bundleDir' : arg === '--out-dir' ? 'outDir' : arg.slice(2);
      opts[key] = val;
      i += 1;
    } else {
      throw new Error(`Unknown argument "${arg}".`);
    }
  }
  return opts;
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  try {
    const opts = parseStageCliArgs(process.argv.slice(2));
    const staged = stageToolboxAssets(opts);
    for (const file of staged) {
      process.stdout.write(`Staged: ${path.basename(file)}\n`);
    }
  } catch (err) {
    process.stderr.write(`${err instanceof Error ? err.message : String(err)}\n`);
    process.exit(1);
  }
}
