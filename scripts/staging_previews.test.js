'use strict';

// Tests for scripts/staging_previews.js: the slug a preview is deployed under,
// and which deployed previews the cleanup may delete.

const test = require('node:test');
const assert = require('node:assert');
const fs = require('fs');
const os = require('os');
const path = require('path');
const { spawnSync } = require('child_process');

const { slugFor, deployedSlugs, orphanSlugs, MAX_SLUG_LENGTH } = require('./staging_previews.js');

const SCRIPT = path.join(__dirname, 'staging_previews.js');

// The pipeline both workflows ran before the slug moved here. Previews already
// on the host are named by it, so slugFor has to keep agreeing with it.
function shellSlug(headRef, prNumber) {
  const script = `slug=$(printf '%s' "$HEAD_REF" \\
    | tr '[:upper:]' '[:lower:]' \\
    | tr -c 'a-z0-9-' '-' \\
    | sed -E 's/-+/-/g; s/^-+|-+$//g' \\
    | cut -c1-30 \\
    | sed -E 's/-+$//')
  if [ -z "$slug" ]; then slug="pr-$PR_NUMBER"; fi
  printf '%s' "$slug"`;
  const r = spawnSync('bash', ['-c', script], {
    encoding: 'utf8',
    env: { ...process.env, HEAD_REF: headRef, PR_NUMBER: String(prNumber), LC_ALL: 'C' },
  });
  assert.strictEqual(r.status, 0, r.stderr);
  return r.stdout;
}

test('slugFor matches the names of previews already deployed', () => {
  assert.strictEqual(slugFor('renovate/flutter_local_notifications-23.x', 85), 'renovate-flutter-local-notific');
  assert.strictEqual(slugFor('renovate/code.forgejo.org-forgejo-runner-13.x', 70), 'renovate-code-forgejo-org-forg');
  assert.strictEqual(slugFor('renovate/go-modules', 74), 'renovate-go-modules');
  assert.strictEqual(slugFor('bump-version-0.33.2', 86), 'bump-version-0-33-2');
});

test('slugFor agrees with the shell pipeline it replaced', () => {
  const refs = [
    'main', 'Fix/Thing', 'fcm_fid_registration', '--lead--and--trail--', 'a'.repeat(40),
    `${'a'.repeat(29)}-bcd`, `${'a'.repeat(28)}--b`, 'UPPER_case.Mixed', '___', '', 'ünïcödé-branch', 'a/b/c',
  ];
  for (const ref of refs) {
    assert.strictEqual(slugFor(ref, 7), shellSlug(ref, 7), `for ${JSON.stringify(ref)}`);
  }
});

test('slugFor never ends in a dash and never exceeds the limit', () => {
  const slug = slugFor(`${'a'.repeat(29)}-bcd`, 1);
  assert.strictEqual(slug, 'a'.repeat(29));
  assert.ok(slugFor('x'.repeat(100), 1).length === MAX_SLUG_LENGTH);
});

test('slugFor falls back to the pull request number', () => {
  assert.strictEqual(slugFor('___', 12), 'pr-12');
  assert.strictEqual(slugFor('', 12), 'pr-12');
});

test('deployedSlugs finds a preview from any of its three pieces', () => {
  const slugs = deployedSlugs(
    ['old-content-only', 'complete'],
    ['default.conf', 'locations.include', 'site-complete.conf', 'locations-complete.include',
      'site-conf-only.conf', 'locations-include-only.include'],
  );
  assert.deepStrictEqual(slugs, ['complete', 'conf-only', 'include-only', 'old-content-only']);
});

test('deployedSlugs leaves the shared fallback and unrecognized names alone', () => {
  const slugs = deployedSlugs(
    ['.hidden', 'Has Space', 'lost+found'],
    ['default.conf', 'locations.include', 'site-.conf', 'site-Bad_Name.conf', 'notes.txt', 'site-ok.conf.bak'],
  );
  assert.deepStrictEqual(slugs, []);
});

test('orphanSlugs keeps what an open pull request owns', () => {
  const open = [
    { number: 85, headRefName: 'renovate/flutter_local_notifications-23.x' },
    { number: 57, headRefName: 'fcm_fid_registration' },
  ];
  const deployed = ['rcs-demo-video', 'renovate-flutter-local-notific', 'renovate-go-modules'];
  assert.deepStrictEqual(orphanSlugs(deployed, open), ['rcs-demo-video', 'renovate-go-modules']);
});

test('orphanSlugs treats the pull request being closed as closed', () => {
  const open = [{ number: 85, headRefName: 'renovate/flutter_local_notifications-23.x' }];
  assert.deepStrictEqual(orphanSlugs(['renovate-flutter-local-notific'], open, 85), ['renovate-flutter-local-notific']);
});

test('orphanSlugs keeps a slug that a second open pull request shares', () => {
  // Renovate reopens a branch under a new number once the old one closes.
  const open = [
    { number: 71, headRefName: 'renovate/flutter-3.x' },
    { number: 91, headRefName: 'renovate/flutter-3.x' },
  ];
  assert.deepStrictEqual(orphanSlugs(['renovate-flutter-3-x'], open, 71), []);
});

test('orphanSlugs keeps a pull request named by its number', () => {
  assert.deepStrictEqual(orphanSlugs(['pr-12', 'pr-13'], [{ number: 12, headRefName: '___' }]), ['pr-13']);
});

test('orphanSlugs refuses a list it cannot read, rather than deleting everything', () => {
  assert.throws(() => orphanSlugs(['a'], { message: 'unauthorized' }), /not an array/);
  assert.throws(() => orphanSlugs(['a'], [{ number: 1 }]), /no number or headRefName/);
  assert.throws(() => orphanSlugs(['a'], [{ number: 1, head: { ref: 'a' } }]), /no number or headRefName/);
});

function runOrphans(files, extra = []) {
  const dir = fs.mkdtempSync(path.join(os.tmpdir(), 'staging-previews-'));
  const args = ['orphans'];
  for (const [flag, content] of Object.entries(files)) {
    const file = path.join(dir, flag);
    fs.writeFileSync(file, content);
    args.push(`--${flag}`, file);
  }
  return spawnSync('node', [SCRIPT, ...args, ...extra], { encoding: 'utf8' });
}

test('the orphans command prints one slug per line', () => {
  const r = runOrphans({
    sites: 'kept\nstale\n',
    config: 'default.conf\nlocations.include\nsite-kept.conf\nlocations-kept.include\nsite-gone.conf\n',
    pulls: JSON.stringify([{ number: 3, headRefName: 'kept' }]),
  });
  assert.strictEqual(r.status, 0, r.stderr);
  assert.strictEqual(r.stdout, 'gone\nstale\n');
});

test('the orphans command prints nothing when every preview is owned', () => {
  const r = runOrphans({ sites: 'kept\n', config: 'default.conf\n', pulls: JSON.stringify([{ number: 3, headRefName: 'kept' }]) });
  assert.strictEqual(r.status, 0, r.stderr);
  assert.strictEqual(r.stdout, '');
});

test('the orphans command fails on an unreadable pull request list', () => {
  for (const pulls of ['', 'not json', '{"message":"unauthorized"}']) {
    const r = runOrphans({ sites: 'a\n', config: '', pulls });
    assert.strictEqual(r.status, 1, `for ${JSON.stringify(pulls)}`);
    assert.strictEqual(r.stdout, '');
  }
});

test('the orphans command rejects a missing or malformed argument', () => {
  assert.strictEqual(runOrphans({ sites: '', config: '' }).status, 2);
  assert.strictEqual(runOrphans({ sites: '', config: '', pulls: '[]' }, ['--closed-pr', 'x']).status, 2);
});

test('the slug command prints the slug', () => {
  const r = spawnSync('node', [SCRIPT, 'slug', 'renovate/go-modules', '74'], { encoding: 'utf8' });
  assert.strictEqual(r.status, 0, r.stderr);
  assert.strictEqual(r.stdout, 'renovate-go-modules\n');
});
