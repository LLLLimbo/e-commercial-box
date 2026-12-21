import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

export const VERSION_RE = /^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(-(alpha|beta|rc)\.[1-9]\d*)?$/;
export const TAG_RE = /^v(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(-(alpha|beta|rc)\.[1-9]\d*)?$/;

const __dirname = path.dirname(fileURLToPath(import.meta.url));
export const DEFAULT_ROOT_DIR = path.resolve(__dirname, '..');

export function isValidVersion(version) {
  return typeof version === 'string' && VERSION_RE.test(version.trim());
}

export function isValidTag(tag) {
  return typeof tag === 'string' && TAG_RE.test(tag.trim());
}

export function tagToVersion(tag) {
  const trimmed = typeof tag === 'string' ? tag.trim() : '';
  if (!TAG_RE.test(trimmed)) {
    throw new Error(`Invalid release tag "${tag}". Expected vMAJOR.MINOR.PATCH[-(alpha|beta|rc).N].`);
  }
  return trimmed.slice(1);
}

export function isPrerelease(version) {
  if (!isValidVersion(version)) {
    throw new Error(`Invalid SemVer version "${version}".`);
  }
  return version.trim().includes('-');
}

function readJsonVersion(filePath) {
  const parsed = JSON.parse(fs.readFileSync(filePath, 'utf8'));
  return typeof parsed.version === 'string' ? parsed.version.trim() : '';
}

function writeJsonVersion(filePath, version) {
  const raw = fs.readFileSync(filePath, 'utf8');
  const eol = raw.includes('\r\n') ? '\r\n' : '\n';
  const parsed = JSON.parse(raw);
  parsed.version = version;
  const formatted = JSON.stringify(parsed, null, 2).replaceAll('\n', eol) + eol;
  fs.writeFileSync(filePath, formatted, 'utf8');
}

function findCargoPackageSectionRange(lines) {
  const pkgStart = lines.findIndex((line) => /^\s*\[(?:workspace\.)?package\]\s*$/.test(line));
  if (pkgStart === -1) {
    throw new Error('Cargo.toml is missing a package version section.');
  }
  let pkgEnd = lines.length;
  for (let i = pkgStart + 1; i < lines.length; i += 1) {
    if (/^\s*\[/.test(lines[i])) {
      pkgEnd = i;
      break;
    }
  }
  return { pkgStart, pkgEnd };
}

function readCargoVersion(filePath) {
  const lines = fs.readFileSync(filePath, 'utf8').split(/\r?\n/);
  const { pkgStart, pkgEnd } = findCargoPackageSectionRange(lines);
  for (let i = pkgStart + 1; i < pkgEnd; i += 1) {
    const match = lines[i].match(/^\s*version\s*=\s*"([^"]+)"\s*$/);
    if (match) {
      return match[1].trim();
    }
  }
  throw new Error(`Could not find package version in ${filePath}.`);
}

function writeCargoVersion(filePath, version) {
  const raw = fs.readFileSync(filePath, 'utf8');
  const eol = raw.includes('\r\n') ? '\r\n' : '\n';
  const lines = raw.split(/\r?\n/);
  const { pkgStart, pkgEnd } = findCargoPackageSectionRange(lines);

  let replaced = false;
  for (let i = pkgStart + 1; i < pkgEnd; i += 1) {
    if (/^\s*version\s*=\s*"[^"]+"\s*$/.test(lines[i])) {
      lines[i] = `version = "${version}"`;
      replaced = true;
      break;
    }
  }
  if (!replaced) {
    throw new Error(`Could not find package version line in ${filePath}.`);
  }
  fs.writeFileSync(filePath, lines.join(eol), 'utf8');
}

function desktopLockEntry(rootDir, name) {
  const pattern = new RegExp(String.raw`(^name = "${name}"\r?\nversion = ")([^"]+)"`, 'm');
  function readEntry(filePath) {
    const raw = fs.readFileSync(filePath, 'utf8');
    const match = raw.match(pattern);
    if (!match) throw new Error(`Missing lock entry for ${name} in ${filePath}`);
    return { raw, version: match[2] };
  }
  return {
    label: `toolbox/Cargo.lock (${name})`,
    path: path.join(rootDir, 'toolbox', 'Cargo.lock'),
    read: filePath => readEntry(filePath).version,
    write: (filePath, version) => {
      const { raw } = readEntry(filePath);
      fs.writeFileSync(filePath, raw.replace(pattern, (_, start) => `${start}${version}"`), 'utf8');
    },
  };
}

function getManifestSpecs(rootDir) {
  return [
    {
      label: 'VERSION',
      path: path.join(rootDir, 'VERSION'),
      read: (p) => fs.readFileSync(p, 'utf8').trim(),
      write: (p, v) => fs.writeFileSync(p, `${v}\n`, 'utf8'),
    },
    {
      label: 'toolbox/package.json',
      path: path.join(rootDir, 'toolbox', 'package.json'),
      read: readJsonVersion,
      write: writeJsonVersion,
    },
    {
      label: 'toolbox/Cargo.toml',
      path: path.join(rootDir, 'toolbox', 'Cargo.toml'),
      read: readCargoVersion,
      write: writeCargoVersion,
    },
    desktopLockEntry(rootDir, 'toolbox-core'),
    desktopLockEntry(rootDir, 'toolbox-desktop'),
    {
      label: 'toolbox/src-tauri/Cargo.toml',
      path: path.join(rootDir, 'toolbox', 'src-tauri', 'Cargo.toml'),
      read: readCargoVersion,
      write: writeCargoVersion,
    },
    {
      label: 'toolbox/src-tauri/tauri.conf.json',
      path: path.join(rootDir, 'toolbox', 'src-tauri', 'tauri.conf.json'),
      read: readJsonVersion,
      write: writeJsonVersion,
    },
    {
      label: 'server/admin/package.json',
      path: path.join(rootDir, 'server', 'admin', 'package.json'),
      read: readJsonVersion,
      write: writeJsonVersion,
    },
  ];
}

export function readRootVersion(rootDir = DEFAULT_ROOT_DIR) {
  const version = fs.readFileSync(path.join(rootDir, 'VERSION'), 'utf8').trim();
  if (!isValidVersion(version)) {
    throw new Error(`Invalid version in VERSION file: "${version}".`);
  }
  return version;
}

export function checkVersions({ rootDir = DEFAULT_ROOT_DIR, expectedTag } = {}) {
  const specs = getManifestSpecs(rootDir);
  const versions = specs.map((spec) => ({
    label: spec.label,
    version: spec.read(spec.path),
  }));

  const canonical = versions[0].version;
  if (!isValidVersion(canonical)) {
    throw new Error(`Invalid SemVer in VERSION: "${canonical}".`);
  }

  const mismatched = versions.filter((entry) => entry.version !== canonical);
  if (mismatched.length > 0) {
    const details = versions.map((entry) => `  ${entry.label}: ${entry.version}`).join('\n');
    throw new Error(`Version mismatch across manifests (expected ${canonical}):\n${details}`);
  }

  if (expectedTag !== undefined) {
    const tagVersion = tagToVersion(expectedTag);
    if (tagVersion !== canonical) {
      throw new Error(`Git tag ${expectedTag} (${tagVersion}) does not match VERSION (${canonical}).`);
    }
  }

  return {
    version: canonical,
    prerelease: isPrerelease(canonical),
    manifests: versions,
  };
}

export function setVersion(nextVersion, rootDir = DEFAULT_ROOT_DIR) {
  const trimmed = typeof nextVersion === 'string' ? nextVersion.trim() : '';
  if (!isValidVersion(trimmed)) {
    throw new Error(`Invalid version "${nextVersion}". Expected MAJOR.MINOR.PATCH[-(alpha|beta|rc).N].`);
  }
  for (const spec of getManifestSpecs(rootDir)) {
    spec.write(spec.path, trimmed);
  }
  return trimmed;
}

function parseCliArgs(argv) {
  const [command, ...rest] = argv;
  const opts = { command, positional: [], tag: undefined };
  for (let i = 0; i < rest.length; i += 1) {
    if (rest[i] === '--tag') {
      opts.tag = rest[i + 1];
      if (!opts.tag) {
        throw new Error('--tag requires a value.');
      }
      i += 1;
    } else {
      opts.positional.push(rest[i]);
    }
  }
  return opts;
}

function runCli(argv) {
  const { command, positional, tag } = parseCliArgs(argv);
  if (command === 'print') {
    process.stdout.write(`${readRootVersion()}\n`);
    return;
  }
  if (command === 'check') {
    const result = checkVersions({ expectedTag: tag });
    process.stdout.write(`OK: version ${result.version} (prerelease=${result.prerelease})\n`);
    return;
  }
  if (command === 'set') {
    const target = positional[0];
    if (!target) {
      throw new Error('Usage: node scripts/version.mjs set <version>');
    }
    const updated = setVersion(target);
    process.stdout.write(`Updated all manifests to ${updated}\n`);
    return;
  }
  throw new Error('Usage: node scripts/version.mjs <print|check [--tag vX.Y.Z]|set <version>>');
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  try {
    runCli(process.argv.slice(2));
  } catch (err) {
    process.stderr.write(`${err instanceof Error ? err.message : String(err)}\n`);
    process.exit(1);
  }
}
