#!/usr/bin/env node
'use strict';

/**
 * staging_previews — names for the per-PR website previews at
 * https://<slug>.staging.ripls.org/, and which deployed ones nobody owns.
 *
 *   staging_previews.js slug <head ref> <pr number>
 *       Print the slug a pull request's preview is deployed under.
 *
 *   staging_previews.js orphans --sites <file> --config <file> --pulls <file>
 *                               [--closed-pr <number>]
 *       Print, one per line, each deployed slug that no open pull request
 *       owns. --sites and --config are `ls -1` of the staging host's sites/
 *       and config/ directories; --pulls is the output of
 *       `scripts/forge pr list --state open --json number,headRefName`.
 *       --closed-pr names a pull request to count as closed even if the list
 *       still shows it open (the one whose close event started the run).
 *
 * deploy_staging_website.yaml uses `slug` to name what it deploys and
 * cleanup_staging_website.yaml uses `orphans` to decide what to delete, so the
 * two cannot disagree about a name. Nothing here touches the network or the
 * host: the workflows do that, and this stays testable.
 *
 * See infra/staging-web/README.md for the layout these names refer to.
 */

const fs = require('fs');

// A slug is a DNS label and a directory name, and is interpolated into remote
// shell commands, so this pattern is also the safety check.
const SLUG_PATTERN = /^[a-z0-9-]+$/;

// Longest slug. The hostname it makes (<slug>.staging.ripls.org) has to fit
// nginx's server_names hash bucket: raise this only together with
// server_names_hash_bucket_size in infra/staging-web/config/default.conf.
const MAX_SLUG_LENGTH = 30;

/** The slug for a pull request's head branch; `pr-<number>` if nothing is left of the name. */
function slugFor(headRef, prNumber) {
  const slug = String(headRef)
    // ASCII only, so that a letter outside it becomes a dash like every other
    // character the slug cannot hold, rather than being folded into one it can.
    .replace(/[A-Z]/g, (c) => c.toLowerCase())
    .replace(/[^a-z0-9-]+/g, '-')
    .replace(/-+/g, '-')
    .replace(/^-|-$/g, '')
    .slice(0, MAX_SLUG_LENGTH)
    .replace(/-$/, '');
  return slug || `pr-${prNumber}`;
}

/**
 * Every slug that has something deployed: a sites/<slug>/ directory, a
 * config/site-<slug>.conf, or a config/locations-<slug>.include. A preview
 * whose cleanup was interrupted may have only one of the three, so all count.
 * config/default.conf and config/locations.include are the shared fallback and
 * match neither pattern. A name that is not a valid slug is left alone: nothing
 * this repo deploys could have created it.
 */
function deployedSlugs(siteNames, configNames) {
  const slugs = new Set();
  for (const name of siteNames) {
    if (SLUG_PATTERN.test(name)) slugs.add(name);
  }
  for (const name of configNames) {
    const m = /^site-(.+)\.conf$/.exec(name) || /^locations-(.+)\.include$/.exec(name);
    if (m && SLUG_PATTERN.test(m[1])) slugs.add(m[1]);
  }
  return [...slugs].sort();
}

/**
 * The deployed slugs that no open pull request owns.
 *
 * Ownership is by slug, not by pull request number, because that is all the
 * host records. Two open pull requests whose branches share a slug share a
 * preview, and it stays until both are closed.
 */
function orphanSlugs(deployed, openPulls, closedPr) {
  if (!Array.isArray(openPulls)) {
    throw new Error('the open pull request list is not an array');
  }
  const owned = new Set();
  for (const pull of openPulls) {
    if (!Number.isInteger(pull.number) || typeof pull.headRefName !== 'string') {
      throw new Error(`a pull request in the list has no number or headRefName: ${JSON.stringify(pull)}`);
    }
    if (pull.number !== closedPr) owned.add(slugFor(pull.headRefName, pull.number));
  }
  return deployed.filter((slug) => !owned.has(slug));
}

function lines(file) {
  return fs.readFileSync(file, 'utf8').split('\n').filter((line) => line !== '');
}

function main(argv) {
  const [command, ...rest] = argv;
  if (command === 'slug' && rest.length === 2) {
    console.log(slugFor(rest[0], rest[1]));
    return 0;
  }
  if (command === 'orphans') {
    const opts = {};
    for (let i = 0; i < rest.length; i += 2) {
      const flag = rest[i];
      if (!['--sites', '--config', '--pulls', '--closed-pr'].includes(flag) || rest[i + 1] === undefined) {
        console.error(`staging_previews.js: unexpected argument '${flag}'`);
        return 2;
      }
      opts[flag.slice(2)] = rest[i + 1];
    }
    if (!opts.sites || !opts.config || !opts.pulls) {
      console.error('staging_previews.js: orphans needs --sites, --config and --pulls');
      return 2;
    }
    let closedPr;
    if (opts['closed-pr'] !== undefined) {
      if (!/^[0-9]+$/.test(opts['closed-pr'])) {
        console.error(`staging_previews.js: --closed-pr must be a number, got '${opts['closed-pr']}'`);
        return 2;
      }
      closedPr = Number(opts['closed-pr']);
    }
    const deployed = deployedSlugs(lines(opts.sites), lines(opts.config));
    const orphans = orphanSlugs(deployed, JSON.parse(fs.readFileSync(opts.pulls, 'utf8')), closedPr);
    if (orphans.length) console.log(orphans.join('\n'));
    return 0;
  }
  console.error('usage: staging_previews.js slug <head ref> <pr number>\n' +
    '       staging_previews.js orphans --sites <file> --config <file> --pulls <file> [--closed-pr <number>]');
  return 2;
}

if (require.main === module) {
  try {
    process.exitCode = main(process.argv.slice(2));
  } catch (err) {
    console.error(`staging_previews.js: ${err.message}`);
    process.exitCode = 1;
  }
}

module.exports = { slugFor, deployedSlugs, orphanSlugs, MAX_SLUG_LENGTH };
