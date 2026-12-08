'use strict';

const test = require('node:test');
const assert = require('node:assert');

const { decide, reviewableLines, reviewedShas, isReviewable, MIN_LINES } = require('./review_gate.js');

const BOTS = ['ripls-agent', 'ripls-renovate'];
const SHA_A = 'a'.repeat(40);
const SHA_B = 'b'.repeat(40);
const marker = (sha) => `Reviewed.\n<!-- claude-review: ${sha} -->`;

// An ordinary, reviewable pull request; each test overrides what it is about.
const pr = (over = {}) => ({
  state: 'OPEN',
  isDraft: false,
  isCrossRepository: false,
  headRefName: 'fix_loans',
  headRefOid: SHA_A,
  labels: [],
  files: [{ path: 'server/services/loan/service.go', additions: 30, deletions: 5 }],
  comments: [],
  ...over,
});
const gate = (over = {}, prOver = {}) =>
  decide({ manual: false, action: 'opened', actor: 'alice', bots: BOTS, pr: pr(prOver), ...over });

test('an ordinary opened pull request is reviewed', () => {
  assert.strictEqual(gate().run, true);
});

test('a manual run reviews whatever the pull request looks like', () => {
  const res = decide({ manual: true, action: '', actor: 'alice', bots: BOTS, pr: {} });
  assert.strictEqual(res.run, true);
});

test('closed, fork and draft pull requests are not reviewed', () => {
  assert.strictEqual(gate({}, { state: 'MERGED' }).run, false);
  assert.strictEqual(gate({}, { isCrossRepository: true }).run, false);
  assert.strictEqual(gate({}, { isDraft: true }).run, false);
});

test('skip-review and the plan-stage labels opt a pull request out', () => {
  for (const name of ['skip-review', 'claude-plan-pr', 'claude-implementing']) {
    assert.strictEqual(gate({}, { labels: [{ name }] }).run, false, name);
  }
});

test('Renovate branches and release bumps are not reviewed', () => {
  assert.strictEqual(gate({}, { headRefName: 'renovate/go-1.x' }).run, false);
  assert.strictEqual(gate({}, { headRefName: 'bump-version-0.33.3' }).run, false);
});

test('a claude/* branch is reviewed only once it is implemented', () => {
  const branch = { headRefName: 'claude/issue-7' };
  assert.strictEqual(gate({ actor: 'ripls-agent', action: 'labeled' }, branch).run, false);
  const done = { ...branch, labels: [{ name: 'claude-implemented' }] };
  assert.strictEqual(gate({ actor: 'ripls-agent', action: 'labeled' }, done).run, true);
});

test('a push by a bot never starts a review', () => {
  for (const action of ['synchronize', 'synchronized']) {
    assert.strictEqual(gate({ action, actor: 'ripls-agent' }).run, false, action);
  }
});

test("a person's push is reviewed unless that commit already was", () => {
  const reviewedOther = { comments: [{ author: { login: 'ripls-agent' }, body: marker(SHA_B) }] };
  assert.strictEqual(gate({ action: 'synchronized' }, reviewedOther).run, true);
  const reviewedThis = { comments: [{ author: { login: 'ripls-agent' }, body: marker(SHA_A) }] };
  assert.strictEqual(gate({ action: 'synchronized' }, reviewedThis).run, false);
});

test('events other than a push review a pull request only once', () => {
  const reviewed = { comments: [{ author: { login: 'ripls-agent' }, body: marker(SHA_B) }] };
  for (const action of ['opened', 'reopened', 'edited', 'labeled']) {
    assert.strictEqual(gate({ action }, reviewed).run, false, action);
  }
});

test('a marker written by someone who is not a bot does not count', () => {
  const forged = { comments: [{ author: { login: 'mallory' }, body: marker(SHA_A) }] };
  assert.strictEqual(gate({ action: 'synchronized' }, forged).run, true);
  assert.strictEqual(gate({ action: 'edited' }, forged).run, true);
});

test('reviewedShas collects every marker in a comment', () => {
  const shas = reviewedShas(
    [{ author: { login: 'ripls-agent' }, body: `${marker(SHA_A)}\n${marker(SHA_B)}` }],
    BOTS,
  );
  assert.deepStrictEqual([...shas].sort(), [SHA_A, SHA_B]);
});

test('docs, lockfiles and generated code are not reviewable', () => {
  for (const p of [
    'README.md',
    'docs/server/architecture.md',
    'docs/diagram.svg',
    'server/go.sum',
    'package-lock.json',
    'app/pubspec.lock',
    'app/lib/data/models/user.g.dart',
    'app/lib/data/gen/ripls/api/user.pb.dart',
    'server/gen/ripls/api/user.pb.go',
    'app/lib/l10n/app_localizations_en.dart',
  ]) {
    assert.strictEqual(isReviewable(p), false, p);
  }
  for (const p of ['server/services/loan/service.go', 'app/lib/main.dart', 'proto/ripls/api/user.proto', '.github/workflows/test_go.yaml']) {
    assert.strictEqual(isReviewable(p), true, p);
  }
});

test('a change is trivial when too little reviewable code moved', () => {
  const docsOnly = { files: [{ path: 'docs/a.md', additions: 400, deletions: 10 }] };
  assert.strictEqual(gate({}, docsOnly).run, false);

  const small = { files: [{ path: 'server/a.go', additions: MIN_LINES - 1, deletions: 0 }] };
  assert.strictEqual(gate({}, small).run, false);

  const enough = {
    files: [
      { path: 'server/a.go', additions: MIN_LINES - 1, deletions: 1 },
      { path: 'server/go.sum', additions: 900, deletions: 0 },
    ],
  };
  assert.strictEqual(gate({}, enough).run, true);
  assert.strictEqual(reviewableLines(enough.files), MIN_LINES);
});
