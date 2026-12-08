#!/usr/bin/env node
// Decides whether a pull request event should start the review agent.
// `claude_review_pr.yaml` calls this before dispatching, so no agent run (and
// no Opus tokens) is spent on a pull request that should not be reviewed.
//
// The policy, in the order it is applied:
//
//   1. A manual run always reviews. Everything below is for events.
//   2. Only open, non-draft pull requests from this repository.
//   3. Never: a `skip-review` label, a plan pull request or one being
//      implemented (their own agents own those), Renovate branches, release
//      bumps, and a `claude/*` branch that is not yet `claude-implemented`.
//   4. Once per pull request, and again on a person's push. A push by a bot
//      (the agent addressing feedback, fixing CI, or pushing its own review
//      fixes) never starts a review, which is also what keeps the reviewer
//      from reviewing itself in a loop. Any other event (opened, reopened,
//      edited, labelled) starts one only if the pull request has never been
//      reviewed.
//   5. Only non-trivial changes: at least MIN_LINES changed outside docs,
//      lockfiles and generated code.
//
// "Reviewed" is recorded by the agent as a comment carrying
// `<!-- claude-review: <head sha> -->`. Only comments from the accounts in
// BOT_LOGINS count: the repository is public, and anyone can write a comment.
// The agent repeats the per-commit check under its own lock; this copy only
// saves the dispatch.
//
// Usage (in the workflow):
//   node scripts/review_gate.js --pr 12 [--manual]
// Reads GITHUB_EVENT_PATH (the action), GITHUB_ACTOR and BOT_LOGINS (a JSON
// array), asks `scripts/forge` for the pull request, and writes `run` and
// `reason` to $GITHUB_OUTPUT. A workflow_dispatch event (GITHUB_EVENT_NAME)
// is a manual run, as is --manual. Exits 2 on bad input.

'use strict';

const fs = require('node:fs');
const path = require('node:path');
const { spawnSync } = require('node:child_process');

// Below this many changed lines of reviewable code, a review costs more than
// it finds.
const MIN_LINES = 10;

const SKIP_LABEL = 'skip-review';
const MARKER = /<!-- claude-review: ([0-9a-f]{40}) -->/g;

// Prose, lockfiles and generated code: read by nobody as code, so they
// neither make a change worth reviewing nor count toward its size.
const NOT_REVIEWABLE = [
  /\.md$/i,
  /^docs\//,
  /(^|\/)(go\.sum|package-lock\.json|pubspec\.lock|Podfile\.lock|Gemfile\.lock)$/,
  /\.(g|freezed)\.dart$/,
  /(^|\/)gen\//,
  /^app\/lib\/l10n\/app_localizations.*\.dart$/,
];

const isReviewable = (file) => !NOT_REVIEWABLE.some((re) => re.test(file));

/** Lines changed in files a reviewer would read as code. */
function reviewableLines(files) {
  return (files ?? [])
    .filter((f) => isReviewable(f.path))
    .reduce((sum, f) => sum + (f.additions ?? 0) + (f.deletions ?? 0), 0);
}

/** Head SHAs the agent has recorded a review of. */
function reviewedShas(comments, bots) {
  const out = new Set();
  for (const c of comments ?? []) {
    if (!bots.includes(c.author?.login)) continue;
    for (const m of (c.body ?? '').matchAll(MARKER)) out.add(m[1]);
  }
  return out;
}

/**
 * @param {object} input
 * @param {boolean} input.manual  started by hand
 * @param {string} input.action   the pull request event's action
 * @param {string} input.actor    who caused the event
 * @param {string[]} input.bots   bot account logins
 * @param {object} input.pr       `forge pr view` output
 * @returns {{run: boolean, reason: string}}
 */
function decide({ manual, action, actor, bots, pr }) {
  const no = (reason) => ({ run: false, reason });
  if (manual) return { run: true, reason: 'manual run' };

  if (pr.state !== 'OPEN') return no('pull request is not open');
  if (pr.isCrossRepository) return no('pull request comes from a fork');
  if (pr.isDraft) return no('pull request is a draft');

  const labels = (pr.labels ?? []).map((l) => l.name);
  if (labels.includes(SKIP_LABEL)) return no(`labelled ${SKIP_LABEL}`);
  if (labels.includes('claude-plan-pr')) return no('plan pull request');
  if (labels.includes('claude-implementing')) return no('implementation in progress');

  const branch = pr.headRefName ?? '';
  if (branch.startsWith('renovate/')) return no('Renovate branch');
  if (branch.startsWith('bump-version-')) return no('release bump');
  if (branch.startsWith('claude/') && !labels.includes('claude-implemented')) {
    return no('claude/* branch not yet implemented');
  }

  const reviewed = reviewedShas(pr.comments, bots);
  // Forgejo spells the action "synchronized", GitHub "synchronize".
  if (/^synchronize/.test(action ?? '')) {
    if (bots.includes(actor)) return no(`push by bot ${actor}`);
    if (reviewed.has(pr.headRefOid)) return no('this commit is already reviewed');
  } else if (reviewed.size > 0) {
    return no('already reviewed once; only a push starts another');
  }

  const lines = reviewableLines(pr.files);
  if (lines < MIN_LINES) {
    return no(`trivial change (${lines} reviewable lines, under ${MIN_LINES})`);
  }
  return { run: true, reason: `${lines} reviewable lines` };
}

function parseBots(raw) {
  if (!raw) return [];
  const bots = JSON.parse(raw);
  if (!Array.isArray(bots)) throw new Error('BOT_LOGINS is not a JSON array');
  return bots;
}

function main(argv) {
  const prAt = argv.indexOf('--pr');
  const number = prAt >= 0 ? argv[prAt + 1] : '';
  if (!/^[1-9][0-9]*$/.test(number ?? '')) {
    console.error('usage: review_gate.js --pr <number> [--manual]');
    return 2;
  }
  const manual = argv.includes('--manual') || process.env.GITHUB_EVENT_NAME === 'workflow_dispatch';

  let result;
  try {
    let pr = {};
    let action = '';
    if (!manual) {
      const event = JSON.parse(fs.readFileSync(process.env.GITHUB_EVENT_PATH, 'utf8'));
      action = event.action ?? '';
      const res = spawnSync(
        path.join(__dirname, 'forge'),
        ['pr', 'view', number, '--json',
          'state,isDraft,isCrossRepository,headRefName,headRefOid,labels,files,comments'],
        { encoding: 'utf8', stdio: ['ignore', 'pipe', 'inherit'] },
      );
      if (res.status !== 0) throw new Error(`forge pr view ${number} failed`);
      pr = JSON.parse(res.stdout);
    }
    result = decide({
      manual,
      action,
      actor: process.env.GITHUB_ACTOR ?? '',
      bots: parseBots(process.env.BOT_LOGINS),
      pr,
    });
  } catch (err) {
    console.error(`review_gate: ${err.message}`);
    return 2;
  }

  console.log(`::notice::${result.run ? 'Reviewing' : 'Not reviewing'} #${number}: ${result.reason}.`);
  if (process.env.GITHUB_OUTPUT) {
    fs.appendFileSync(process.env.GITHUB_OUTPUT, `run=${result.run}\nreason=${result.reason}\n`);
  }
  return 0;
}

if (require.main === module) {
  process.exit(main(process.argv.slice(2)));
}

module.exports = { decide, reviewableLines, reviewedShas, isReviewable, MIN_LINES };
