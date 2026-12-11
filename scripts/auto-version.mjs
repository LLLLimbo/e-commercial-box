import { execFileSync } from 'node:child_process';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

import {
  DEFAULT_ROOT_DIR,
  isValidTag,
  isValidVersion,
  readRootVersion,
  tagToVersion,
} from './version.mjs';

const BUMP_RANK = { none: 0, patch: 1, minor: 2, major: 3 };
const PRERELEASE_RANK = { alpha: 1, beta: 2, rc: 3 };
const RELEASE_COMMIT_RE = /^chore\(release\)(?:!)?:/i;
const SKIP_RELEASE_RE = /\[(?:skip release|release skip)\]/i;
const CONVENTIONAL_SUBJECT_RE = /^([a-z][a-z0-9-]*)(?:\(([^)]+)\))?(!)?:\s+.+$/i;
const BREAKING_BODY_RE = /(?:^|\r?\n)BREAKING[- ]CHANGE:\s*/;

export function parseSemVer(version) {
  const raw = typeof version === 'string' ? version.trim() : '';
  const normalized = raw.startsWith('v') ? raw.slice(1) : raw;
  if (!isValidVersion(normalized)) {
    throw new Error(`Invalid SemVer version "${version}".`);
  }
  const [core, pre] = normalized.split('-');
  const [major, minor, patch] = core.split('.').map(Number);
  if (!pre) {
    return { major, minor, patch, prerelease: null };
  }
  const [label, numStr] = pre.split('.');
  return {
    major,
    minor,
    patch,
    prerelease: { label, num: Number(numStr) },
  };
}

export function compareSemVer(a, b) {
  const pa = parseSemVer(a);
  const pb = parseSemVer(b);

  for (const field of ['major', 'minor', 'patch']) {
    if (pa[field] !== pb[field]) {
      return pa[field] < pb[field] ? -1 : 1;
    }
  }
  if (!pa.prerelease && !pb.prerelease) {
    return 0;
  }
  if (!pa.prerelease) {
    return 1;
  }
  if (!pb.prerelease) {
    return -1;
  }
  const rankA = PRERELEASE_RANK[pa.prerelease.label] ?? 0;
  const rankB = PRERELEASE_RANK[pb.prerelease.label] ?? 0;
  if (rankA !== rankB) {
    return rankA < rankB ? -1 : 1;
  }
  if (pa.prerelease.num === pb.prerelease.num) {
    return 0;
  }
  return pa.prerelease.num < pb.prerelease.num ? -1 : 1;
}

export function isReleaseCommit(subject) {
  return typeof subject === 'string' && RELEASE_COMMIT_RE.test(subject.trim());
}

export function hasSkipReleaseMarker(subject, body = '') {
  const combined = `${subject || ''}\n${body || ''}`;
  return SKIP_RELEASE_RE.test(combined);
}

export function classifyCommitBump({ subject = '', body = '' } = {}) {
  const cleanSubject = String(subject).trim();
  const cleanBody = String(body || '');
  if (!cleanSubject || isReleaseCommit(cleanSubject) || hasSkipReleaseMarker(cleanSubject, cleanBody)) {
    return null;
  }

  if (BREAKING_BODY_RE.test(cleanBody)) {
    return 'major';
  }

  const match = cleanSubject.match(CONVENTIONAL_SUBJECT_RE);
  if (!match) {
    return null;
  }

  const type = match[1].toLowerCase();
  const breakingBang = Boolean(match[3]);
  if (breakingBang) {
    return 'major';
  }
  if (type === 'feat') {
    return 'minor';
  }
  if (type === 'fix' || type === 'perf' || type === 'refactor') {
    return 'patch';
  }
  return null;
}

export function bumpVersion(currentVersion, bump) {
  if (!['patch', 'minor', 'major'].includes(bump)) {
    throw new Error(`Unsupported bump level "${bump}".`);
  }
  const { major, minor, patch, prerelease } = parseSemVer(currentVersion);
  if (prerelease) {
    if (bump === 'major') {
      return minor === 0 && patch === 0 ? `${major}.0.0` : `${major + 1}.0.0`;
    }
    if (bump === 'minor') {
      return patch === 0 ? `${major}.${minor}.0` : `${major}.${minor + 1}.0`;
    }
    return `${major}.${minor}.${patch}`;
  }
  if (bump === 'major') {
    return `${major + 1}.0.0`;
  }
  if (bump === 'minor') {
    return `${major}.${minor + 1}.0`;
  }
  return `${major}.${minor}.${patch + 1}`;
}

export function parseGitLogOutput(raw) {
  if (!raw || !raw.trim()) {
    return [];
  }
  return raw
    .split('\x1e')
    .map((record) => record.replace(/^\r?\n+/, ''))
    .filter(Boolean)
    .map((record) => {
      const [hash = '', subject = '', body = ''] = record.split('\x1f');
      return {
        hash: hash.trim(),
        subject: subject.trim(),
        body: body.trim(),
      };
    })
    .filter((entry) => entry.hash.length > 0 || entry.subject.length > 0);
}

export function selectLatestReleaseTag(tags) {
  const validTags = (Array.isArray(tags) ? tags : [])
    .map((tag) => String(tag).trim())
    .filter((tag) => isValidTag(tag));
  if (validTags.length === 0) {
    return null;
  }
  validTags.sort((a, b) => compareSemVer(tagToVersion(b), tagToVersion(a)));
  return validTags[0];
}

function buildSkippedPlan({ currentVersion, lastTag, commitCount, reason }) {
  return {
    shouldRelease: false,
    bump: 'none',
    currentVersion,
    nextVersion: '',
    nextTag: '',
    lastTag: lastTag || '',
    commitCount,
    reason,
  };
}

export function planAutoRelease({
  currentVersion,
  lastTag = null,
  commits = [],
  headHasReleaseTag = false,
} = {}) {
  const cleanCurrent = String(currentVersion || '').trim();
  if (!isValidVersion(cleanCurrent)) {
    throw new Error(`Invalid currentVersion "${currentVersion}".`);
  }
  const list = Array.isArray(commits) ? commits : [];

  if (headHasReleaseTag) {
    return buildSkippedPlan({
      currentVersion: cleanCurrent,
      lastTag,
      commitCount: list.length,
      reason: 'HEAD already points to a release tag',
    });
  }
  if (list.length === 0) {
    return buildSkippedPlan({
      currentVersion: cleanCurrent,
      lastTag,
      commitCount: 0,
      reason: 'No new commits since the last release tag',
    });
  }

  const headCommit = list[0];
  if (isReleaseCommit(headCommit.subject)) {
    return buildSkippedPlan({
      currentVersion: cleanCurrent,
      lastTag,
      commitCount: list.length,
      reason: 'HEAD is a release bump commit (chore(release))',
    });
  }
  if (hasSkipReleaseMarker(headCommit.subject, headCommit.body)) {
    return buildSkippedPlan({
      currentVersion: cleanCurrent,
      lastTag,
      commitCount: list.length,
      reason: 'HEAD commit contains [skip release]',
    });
  }

  let bestBump = null;
  for (const commit of list) {
    const candidate = classifyCommitBump(commit);
    if (candidate && (!bestBump || BUMP_RANK[candidate] > BUMP_RANK[bestBump])) {
      bestBump = candidate;
    }
  }

  if (!bestBump) {
    return buildSkippedPlan({
      currentVersion: cleanCurrent,
      lastTag,
      commitCount: list.length,
      reason: 'Only non-releasable commits (docs/style/test/chore/ci or skipped) since last tag',
    });
  }

  const nextVersion = bumpVersion(cleanCurrent, bestBump);
  return {
    shouldRelease: true,
    bump: bestBump,
    currentVersion: cleanCurrent,
    nextVersion,
    nextTag: `v${nextVersion}`,
    lastTag: lastTag || '',
    commitCount: list.length,
    reason: `Detected ${bestBump} change across ${list.length} commit(s) since ${lastTag || 'repository root'}`,
  };
}

function runGit(repoDir, args) {
  return execFileSync('git', args, {
    cwd: repoDir,
    encoding: 'utf8',
    stdio: ['ignore', 'pipe', 'pipe'],
  });
}

export function collectGitReleasePlan({ repoDir = DEFAULT_ROOT_DIR, headRef = 'HEAD' } = {}) {
  const rootVersion = readRootVersion(repoDir);
  const headTagsRaw = runGit(repoDir, ['tag', '--points-at', headRef]);
  const headHasReleaseTag = headTagsRaw
    .split(/\r?\n/)
    .map((line) => line.trim())
    .some((tag) => isValidTag(tag));

  const mergedTagsRaw = runGit(repoDir, ['tag', '--merged', headRef]);
  const lastTag = selectLatestReleaseTag(mergedTagsRaw.split(/\r?\n/));

  let baseVersion = rootVersion;
  if (lastTag) {
    const tagVersion = tagToVersion(lastTag);
    if (compareSemVer(tagVersion, rootVersion) > 0) {
      baseVersion = tagVersion;
    }
  }

  const range = lastTag ? `${lastTag}..${headRef}` : headRef;
  const logRaw = runGit(repoDir, ['log', range, '--format=%H%x1f%s%x1f%b%x1e']);
  const commits = parseGitLogOutput(logRaw);

  return planAutoRelease({
    currentVersion: baseVersion,
    lastTag,
    commits,
    headHasReleaseTag,
  });
}

function sanitizeSingleLine(value) {
  return String(value ?? '').replace(/[\r\n]+/g, ' ').trim();
}

function formatPlanOutput(plan, format) {
  if (format === 'json') {
    return `${JSON.stringify(plan, null, 2)}\n`;
  }
  if (format === 'github-output') {
    return [
      `should_release=${plan.shouldRelease}`,
      `bump=${plan.bump}`,
      `current_version=${plan.currentVersion}`,
      `next_version=${plan.nextVersion}`,
      `next_tag=${plan.nextTag}`,
      `last_tag=${plan.lastTag}`,
      `commit_count=${plan.commitCount}`,
      `reason=${sanitizeSingleLine(plan.reason)}`,
      '',
    ].join('\n');
  }
  if (format === 'text') {
    return [
      `shouldRelease: ${plan.shouldRelease}`,
      `bump: ${plan.bump}`,
      `currentVersion: ${plan.currentVersion}`,
      `nextVersion: ${plan.nextVersion || '(none)'}`,
      `nextTag: ${plan.nextTag || '(none)'}`,
      `lastTag: ${plan.lastTag || '(none)'}`,
      `commitCount: ${plan.commitCount}`,
      `reason: ${plan.reason}`,
      '',
    ].join('\n');
  }
  throw new Error(`Unsupported format "${format}". Expected json, github-output, or text.`);
}

function parsePlanCliArgs(argv) {
  const [command, ...rest] = argv;
  if (command !== 'plan') {
    throw new Error('Usage: node scripts/auto-version.mjs plan [--format json|github-output|text] [--repo <dir>] [--head <ref>]');
  }
  const opts = {
    format: 'text',
    repoDir: DEFAULT_ROOT_DIR,
    headRef: 'HEAD',
  };
  for (let i = 0; i < rest.length; i += 1) {
    const arg = rest[i];
    const val = rest[i + 1];
    if (arg === '--format' || arg === '--repo' || arg === '--head') {
      if (!val) {
        throw new Error(`${arg} requires a value.`);
      }
      if (arg === '--format') {
        opts.format = val;
      } else if (arg === '--repo') {
        opts.repoDir = path.resolve(val);
      } else {
        opts.headRef = val;
      }
      i += 1;
    } else {
      throw new Error(`Unknown argument "${arg}".`);
    }
  }
  return opts;
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  try {
    const opts = parsePlanCliArgs(process.argv.slice(2));
    const plan = collectGitReleasePlan({ repoDir: opts.repoDir, headRef: opts.headRef });
    process.stdout.write(formatPlanOutput(plan, opts.format));
  } catch (err) {
    process.stderr.write(`${err instanceof Error ? err.message : String(err)}\n`);
    process.exit(1);
  }
}
