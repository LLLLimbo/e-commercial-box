import assert from 'node:assert/strict';
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { afterEach, describe, it } from 'node:test';
import { fileURLToPath } from 'node:url';

import {
  bumpVersion,
  classifyCommitBump,
  collectGitReleasePlan,
  compareSemVer,
  hasSkipReleaseMarker,
  isReleaseCommit,
  parseGitLogOutput,
  parseSemVer,
  planAutoRelease,
  selectLatestReleaseTag,
} from './auto-version.mjs';

const tempDirs = [];

function makeTempDir(prefix) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), prefix));
  tempDirs.push(dir);
  return dir;
}

function runGit(cwd, args) {
  return execFileSync('git', args, { cwd, encoding: 'utf8' }).trim();
}

function initTempGitRepo(initialVersion = '1.0.0') {
  const repoDir = makeTempDir('ecb-autover-git-');
  runGit(repoDir, ['-c', 'init.defaultBranch=main', 'init']);
  runGit(repoDir, ['config', 'user.name', 'Test User']);
  runGit(repoDir, ['config', 'user.email', 'test@example.com']);
  fs.writeFileSync(path.join(repoDir, 'VERSION'), `${initialVersion}\n`, 'utf8');
  runGit(repoDir, ['add', 'VERSION']);
  runGit(repoDir, ['commit', '-m', `chore(release): initial ${initialVersion}`]);
  runGit(repoDir, ['tag', '-a', `v${initialVersion}`, '-m', `Release v${initialVersion}`]);
  return repoDir;
}

function commitChange(repoDir, filename, content, subject, body = '') {
  fs.writeFileSync(path.join(repoDir, filename), content, 'utf8');
  runGit(repoDir, ['add', filename]);
  const args = ['commit', '-m', subject];
  if (body) {
    args.push('-m', body);
  }
  runGit(repoDir, args);
}

afterEach(() => {
  while (tempDirs.length > 0) {
    const dir = tempDirs.pop();
    fs.rmSync(dir, { recursive: true, force: true });
  }
});

describe('auto-version SemVer helpers', () => {
  it('parses and compares stable and prerelease SemVer versions', () => {
    assert.deepEqual(parseSemVer('1.2.3'), {
      major: 1,
      minor: 2,
      patch: 3,
      prerelease: null,
    });
    assert.deepEqual(parseSemVer('v2.0.0-rc.4'), {
      major: 2,
      minor: 0,
      patch: 0,
      prerelease: { label: 'rc', num: 4 },
    });

    assert.equal(compareSemVer('1.0.0', '1.0.1'), -1);
    assert.equal(compareSemVer('1.2.0', '1.1.9'), 1);
    assert.equal(compareSemVer('1.1.0', '1.1.0'), 0);
    assert.equal(compareSemVer('1.1.0-alpha.1', '1.1.0-beta.1'), -1);
    assert.equal(compareSemVer('1.1.0-beta.2', '1.1.0-rc.1'), -1);
    assert.equal(compareSemVer('1.1.0-rc.2', '1.1.0-rc.10'), -1);
    assert.equal(compareSemVer('1.1.0-rc.10', '1.1.0'), -1);
    assert.equal(compareSemVer('1.1.0', '1.1.0-rc.1'), 1);
  });

  it('bumps stable and prerelease versions accurately', () => {
    assert.equal(bumpVersion('1.0.1', 'patch'), '1.0.2');
    assert.equal(bumpVersion('1.0.1', 'minor'), '1.1.0');
    assert.equal(bumpVersion('1.0.1', 'major'), '2.0.0');

    assert.equal(bumpVersion('1.1.0-rc.1', 'patch'), '1.1.0');
    assert.equal(bumpVersion('1.1.0-rc.1', 'minor'), '1.1.0');
    assert.equal(bumpVersion('1.1.0-rc.1', 'major'), '2.0.0');
    assert.equal(bumpVersion('2.0.0-alpha.1', 'major'), '2.0.0');
  });

  it('selects the highest valid SemVer release tag and ignores non-release tags', () => {
    const selected = selectLatestReleaseTag([
      'nightly',
      'v1.0.0',
      'v1.1.0-rc.1',
      'v1.0.1',
      'release-2026',
      'v1.1.0-alpha.2',
    ]);
    assert.equal(selected, 'v1.1.0-rc.1');
    assert.equal(selectLatestReleaseTag(['nightly', 'dev-1']), null);
  });
});

describe('auto-version commit classification', () => {
  it('detects release commits and skip-release markers', () => {
    assert.equal(isReleaseCommit('chore(release): bump version to v1.1.0'), true);
    assert.equal(isReleaseCommit('CHORE(RELEASE)!: v2.0.0'), true);
    assert.equal(isReleaseCommit('chore(ci): update cache'), false);

    assert.equal(hasSkipReleaseMarker('feat: experimental [skip release]', ''), true);
    assert.equal(hasSkipReleaseMarker('fix: typo', 'Notes\n[release skip]'), true);
    assert.equal(hasSkipReleaseMarker('feat: normal feature', ''), false);
  });

  it('classifies Conventional Commits according to SemVer rules', () => {
    assert.equal(classifyCommitBump({ subject: 'feat!: drop legacy api', body: '' }), 'major');
    assert.equal(classifyCommitBump({ subject: 'fix(api)!: change payload', body: '' }), 'major');
    assert.equal(classifyCommitBump({ subject: 'refactor(core)!: rewrite', body: '' }), 'major');
    assert.equal(
      classifyCommitBump({ subject: 'feat: new protocol', body: 'Details\n\nBREAKING CHANGE: incompatible' }),
      'major',
    );
    assert.equal(
      classifyCommitBump({ subject: 'fix: adjust schema', body: 'BREAKING-CHANGE: removed column' }),
      'major',
    );

    assert.equal(classifyCommitBump({ subject: 'feat: add auto release', body: '' }), 'minor');
    assert.equal(classifyCommitBump({ subject: 'feat(ozon): support batch sync', body: '' }), 'minor');

    assert.equal(classifyCommitBump({ subject: 'fix: handle timeout', body: '' }), 'patch');
    assert.equal(classifyCommitBump({ subject: 'fix(toolbox): avoid crash', body: '' }), 'patch');
    assert.equal(classifyCommitBump({ subject: 'perf: cache queries', body: '' }), 'patch');
    assert.equal(classifyCommitBump({ subject: 'perf(db): index task queue', body: '' }), 'patch');
    assert.equal(classifyCommitBump({ subject: 'refactor: extract helper', body: '' }), 'patch');
    assert.equal(classifyCommitBump({ subject: 'refactor(ui): simplify header', body: '' }), 'patch');

    for (const subject of [
      'docs: update readme',
      'style: format imports',
      'test: add unit tests',
      'chore: tidy scripts',
      'ci: speed up cache',
      'build: bump action',
      'Merge pull request #12 from org/feat-x',
      'chore(release): bump version to v1.0.2',
      'feat: wip [skip release]',
      'feat!: wip [skip release]',
    ]) {
      assert.equal(classifyCommitBump({ subject, body: '' }), null, `expected null for: ${subject}`);
    }
  });

  it('parses git log records separated by ASCII record/unit separators', () => {
    const raw = [
      'abc123\x1ffix: first\x1fline1\nline2\x1e',
      'def456\x1fchore: second\x1f\x1e',
    ].join('');
    assert.deepEqual(parseGitLogOutput(raw), [
      { hash: 'abc123', subject: 'fix: first', body: 'line1\nline2' },
      { hash: 'def456', subject: 'chore: second', body: '' },
    ]);
  });
});

describe('planAutoRelease decision matrix', () => {
  it('picks highest bump precedence (major > minor > patch)', () => {
    const plan = planAutoRelease({
      currentVersion: '1.0.1',
      lastTag: 'v1.0.1',
      headHasReleaseTag: false,
      commits: [
        { hash: '3', subject: 'fix: minor bug', body: '' },
        { hash: '2', subject: 'feat(ozon): new tool', body: '' },
        { hash: '1', subject: 'refactor!: breaking change', body: '' },
      ],
    });
    assert.equal(plan.shouldRelease, true);
    assert.equal(plan.bump, 'major');
    assert.equal(plan.nextVersion, '2.0.0');
    assert.equal(plan.nextTag, 'v2.0.0');
  });

  it('ignores skipped commits so they do not leak into subsequent bump calculation', () => {
    const plan = planAutoRelease({
      currentVersion: '1.0.1',
      lastTag: 'v1.0.1',
      headHasReleaseTag: false,
      commits: [
        { hash: '2', subject: 'fix: real patch fix', body: '' },
        { hash: '1', subject: 'feat: draft work [skip release]', body: '' },
      ],
    });
    assert.equal(plan.shouldRelease, true);
    assert.equal(plan.bump, 'patch');
    assert.equal(plan.nextVersion, '1.0.2');
    assert.equal(plan.nextTag, 'v1.0.2');
  });

  it('skips release when HEAD is already tagged, empty, chore(release), [skip release], or non-releasable only', () => {
    const tagged = planAutoRelease({
      currentVersion: '1.0.1',
      lastTag: 'v1.0.1',
      headHasReleaseTag: true,
      commits: [{ hash: '1', subject: 'feat: something', body: '' }],
    });
    assert.equal(tagged.shouldRelease, false);

    const empty = planAutoRelease({
      currentVersion: '1.0.1',
      lastTag: 'v1.0.1',
      headHasReleaseTag: false,
      commits: [],
    });
    assert.equal(empty.shouldRelease, false);

    const botReleaseHead = planAutoRelease({
      currentVersion: '1.1.0',
      lastTag: 'v1.0.1',
      headHasReleaseTag: false,
      commits: [
        { hash: '2', subject: 'chore(release): bump version to v1.1.0', body: '' },
        { hash: '1', subject: 'feat: feature', body: '' },
      ],
    });
    assert.equal(botReleaseHead.shouldRelease, false);

    const skipHead = planAutoRelease({
      currentVersion: '1.0.1',
      lastTag: 'v1.0.1',
      headHasReleaseTag: false,
      commits: [
        { hash: '2', subject: 'docs: notes [skip release]', body: '' },
        { hash: '1', subject: 'feat: earlier feature', body: '' },
      ],
    });
    assert.equal(skipHead.shouldRelease, false);

    const docsOnly = planAutoRelease({
      currentVersion: '1.0.1',
      lastTag: 'v1.0.1',
      headHasReleaseTag: false,
      commits: [
        { hash: '3', subject: 'docs: guide', body: '' },
        { hash: '2', subject: 'test: add specs', body: '' },
        { hash: '1', subject: 'ci: tweak workflow', body: '' },
      ],
    });
    assert.equal(docsOnly.shouldRelease, false);
  });
});

describe('collectGitReleasePlan end-to-end with real git repositories', () => {
  it('detects minor bump after tag and supports CLI json/github-output formats', () => {
    const repoDir = initTempGitRepo('1.0.0');
    commitChange(repoDir, 'a.txt', '1', 'fix: initial patch');
    runGit(repoDir, ['tag', '-a', 'v1.0.1', '-m', 'Release v1.0.1']);
    fs.writeFileSync(path.join(repoDir, 'VERSION'), '1.0.1\n', 'utf8');
    commitChange(repoDir, 'VERSION', '1.0.1\n', 'chore(release): bump version to v1.0.1');
    commitChange(repoDir, 'b.txt', '2', 'feat(ozon): add product sync');
    commitChange(repoDir, 'c.txt', '3', 'docs: update handbook');

    const plan = collectGitReleasePlan({ repoDir });
    assert.equal(plan.shouldRelease, true);
    assert.equal(plan.bump, 'minor');
    assert.equal(plan.currentVersion, '1.0.1');
    assert.equal(plan.nextVersion, '1.1.0');
    assert.equal(plan.nextTag, 'v1.1.0');
    assert.equal(plan.lastTag, 'v1.0.1');
    assert.equal(plan.commitCount, 3);

    const scriptPath = path.resolve(path.dirname(fileURLToPath(import.meta.url)), 'auto-version.mjs');
    const jsonOut = execFileSync(process.execPath, [scriptPath, 'plan', '--format', 'json', '--repo', repoDir], {
      encoding: 'utf8',
    });
    const parsed = JSON.parse(jsonOut);
    assert.equal(parsed.nextTag, 'v1.1.0');
    assert.equal(parsed.shouldRelease, true);

    const ghOut = execFileSync(process.execPath, [scriptPath, 'plan', '--format', 'github-output', '--repo', repoDir], {
      encoding: 'utf8',
    });
    assert.match(ghOut, /^should_release=true$/m);
    assert.match(ghOut, /^bump=minor$/m);
    assert.match(ghOut, /^next_version=1\.1\.0$/m);
    assert.match(ghOut, /^next_tag=v1\.1\.0$/m);
    assert.match(ghOut, /^last_tag=v1\.0\.1$/m);
  });

  it('skips release when HEAD commit carries [skip release] or chore(release)', () => {
    const repoDir = initTempGitRepo('1.0.1');
    commitChange(repoDir, 'feat.txt', '1', 'feat: add capability');
    commitChange(repoDir, 'doc.txt', '2', 'docs: batch note [skip release]');

    const skipped = collectGitReleasePlan({ repoDir });
    assert.equal(skipped.shouldRelease, false);

    commitChange(repoDir, 'fix.txt', '3', 'fix: follow up fix');
    const released = collectGitReleasePlan({ repoDir });
    assert.equal(released.shouldRelease, true);
    assert.equal(released.bump, 'minor');
    assert.equal(released.nextVersion, '1.1.0');

    commitChange(repoDir, 'VERSION', '1.1.0\n', 'chore(release): bump version to v1.1.0');
    const releaseCommitSkipped = collectGitReleasePlan({ repoDir });
    assert.equal(releaseCommitSkipped.shouldRelease, false);
  });
});
