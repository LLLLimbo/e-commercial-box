import { strict as assert } from 'node:assert';
import { createHash } from 'node:crypto';
import { copyFileSync, mkdirSync, readFileSync, statSync, writeFileSync } from 'node:fs';
import { basename, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { verifyManifest } from './verify-gpui-bundle.mjs';

const targets = ['windows-x86_64', 'macos-aarch64', 'macos-x86_64'];

export function stage(source, destination, version) {
  const desktop = targets.flatMap(target => verifyManifest(source, target, version));
  const files = [
    ...desktop,
    join(source, 'ozon-admin-' + version + '-web.tar.gz'),
    ...['amd64', 'arm64'].map(arch => join(source, 'ozon-server-' + version + '-linux-' + arch + '.tar.gz')),
  ].sort();
  for (const file of files) {
    const stat = statSync(file);
    assert(stat.isFile() && stat.size > 0, 'Empty or invalid artifact ' + basename(file));
  }

  mkdirSync(destination);
  const sums = files.map(file => {
    const out = join(destination, basename(file));
    copyFileSync(file, out);
    return createHash('sha256').update(readFileSync(out)).digest('hex') + '  ' + basename(file);
  });
  writeFileSync(join(destination, 'SHA256SUMS.txt'), sums.join('\n') + '\n');
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const version = readFileSync(new URL('../VERSION', import.meta.url), 'utf8').trim();
  stage(process.argv[2], process.argv[3], version);
}
