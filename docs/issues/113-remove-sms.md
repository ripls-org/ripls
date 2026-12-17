# Issue #113: Remove SMS notifications and the Twilio dependency

**Source:** https://code.ripls.org/ripls-org/ripls/issues/113
**Filed:** 2026-12-17 | **Last activity:** 2026-12-17
**Labels:** none | **Assignees:** unassigned
**Context docs:** `independence.md`, `proto_conventions.md`, `server/architecture.md`, `server/conventions.md`, `server/l10n.md`, `server/observability.md`, `client/architecture.md`, `client/conventions.md`, `sms_notifications.md`, `push_notifications.md`, `registration_and_login.md`, `infra/server/README.md`

References such as #2492 and #2596 are to the old private tracker.

## Decisions (2026-12-17)

These override the phases below where they differ.

- **No soak periods.** The app is dormant, so each change ships when its code is
  ready. The release waits and the two-week watch are dropped.
- **Order:** remove SMS first (Phases 2 to 4 together), then add an email
  (Phase 1). The count in Phase 0 is no longer needed to choose the order; the
  duplicate-address check still comes before the unique index.
- **The table and column are dropped in the same release as the code.** The
  host's config must stop enabling SMS before the change is merged, because
  merging deploys dev at once and a failed deploy rolls back by itself. Otherwise
  the old server could send texts with an empty opt-out list.
- **No export of the opt-out records.** The owner has saved them separately.
- **The owner approves the new terms page** before it is merged.

## Problem Statement

Ripls texts people who have no app installed, through Twilio. That takes a paid
account, a registered sender and a carrier campaign, for messages that email can
carry. The channel is live in dev and prod (`PLATFORM_SMS_ENABLED: "true"` in
`infra/server/common.yaml`), so removing it changes what people receive.

Removing the code is mostly mechanical. The hard part is the people for whom a
text is the only way to hear from us: they signed up by phone on the web, have no
app, and have no email on file. No RPC lets them add one.

Phone sign-up and sign-in stay. Firebase sends those codes, not Twilio.

### What the research added to the issue

1. **The add-phone screen promises texts.** `phoneAuthAddSubtitle` reads "Sign in
   faster next time, and get text reminders." It has to change along with the
   consent text, in both languages.
2. **Email addresses are not unique in the database.** There is no index on
   `user.email`, and `GetUserByEmail` returns an error when two rows match. If
   two requests claim one address at the same moment, neither account can sign
   in by email afterwards. Registration already has this gap; a second writer
   makes it easier to hit.
3. **Claiming invitations by email lives in the login service.**
   `promoteProvisionalByEmail` is a private method there, while the phone version
   is shared in `server/provisional`. Services may not call each other, so it
   must move before the user service can use it.
4. **`phone_auth_screen.dart` is 998 lines long**, against a limit of 1,000.
   Nothing can be added to it without a split.
5. **The reason for dropping the table later is rollback, not overlap.** The
   issue says the server being replaced still writes to it. `deploy.sh` recreates
   a single container, so the two don't run side by side. But `deploy.sh` also
   rolls back by itself when the new version is unhealthy. The old server would
   recreate an empty opt-out table and could text people who had said STOP.

## Context from Comments

There are no comments. The direction comes from the issue body and from
`docs/independence.md`: dropping a feature that isn't worth its dependency is a
valid answer. The two open decisions below still need an owner's call.

## Potential Solutions

### Option A: Give people another channel, switch off, then delete
- **Approach:** Count who is affected. Ship "add an email". Turn the flag off and
  let it run. Delete the code, then the data, then the Twilio account.
- **Pros:** Nobody loses their only channel without being offered another.
  Switching off is a one-line change that can be reversed. Each step ships alone.
- **Cons:** Twilio stays for a few weeks longer. "Add an email" is new work on
  server and client.
- **Effort:** Medium.

### Option B: Delete it all now
- **Approach:** One server change and one client change, with no new feature.
- **Pros:** Fastest. Least code.
- **Cons:** Phone-only people go silent and can't fix it. Undoing it means
  reverting a large change.
- **Effort:** Small to medium.

### Option C: Keep the SMS interface and drop only Twilio
- **Approach:** Delete the Twilio sender but keep `SMSSender`, the opt-out store
  and the copy, for a self-hosted gateway or another provider.
- **Pros:** Leaves room for someone running their own server to add texting.
- **Cons:** Any sender still needs a carrier and registration, which is the
  dependency we want to lose. It leaves unused code and phone numbers to look
  after.
- **Effort:** Small.

## Recommendation

**Option A.** "Add an email" is worth having by itself: today, losing a phone
number means losing a phone-only account. If the count in Phase 0 is close to
zero, do Phase 2 before Phase 1 and the plan becomes nearly as quick as Option B.

Option C keeps the cost and drops the benefit. Git history keeps the code.

## Open Questions

- **Does "add an email" have to come first?** — Recommendation: yes if Phase 0
  finds anyone recently active who would go silent; otherwise do it after the
  switch-off. *Needs the count.*
- **Keep the opt-out records?** — Recommendation: export them once to private
  storage before dropping the table, so we can show a STOP was honoured. Choose a
  deletion date when exporting. I have not checked what the law requires; that is
  a question for a lawyer.
- **How long should SMS stay off before deletion?** — Recommendation: two weeks,
  with no rise in failed or suppressed emails and no complaints.
- **Should sign-up ask for an email?** — Recommendation: no extra step. The
  phone-first flows exist to get a guest to their RSVP quickly. Show a prompt
  that can be dismissed afterwards.
- **Can someone change an email they already have?** — Recommendation: not here.
  Replacing a sign-in method raises recovery and takeover questions that adding
  one to an empty field does not.
- **What if the email belongs to another account?** — Recommendation: say so and
  stop, as add-phone does. Merging two accounts is a separate feature.

## Implementation Plan

### Phase 0: Count who is affected
**Goal:** Decide the order of Phases 1 and 2.
**Tasks:**
- [ ] Run the query below on prod as the read-only `ripls_reader` role
  (`infra/server/README.md`, *Read-only database access*). It returns totals
  only. It was written from the schema and has not been run.
- [x] Check for duplicate emails, which would block the unique index in Phase 1.
  None in dev or prod on 2026-12-17.
- [ ] Record the totals here. Never record names, numbers or addresses.

```sql
WITH live AS (
  SELECT id FROM "user"
  WHERE COALESCE(deleted_deleted_at_unix_sec, 0) = 0
    AND COALESCE(simulation_id, '') = ''
    AND COALESCE(phone_number, '') <> ''
    AND COALESCE(email, '') = ''
), unreachable AS (
  SELECT id FROM live l
  WHERE NOT EXISTS (SELECT 1 FROM user_device d WHERE d.user_id = l.id)
)
SELECT
  (SELECT COUNT(*) FROM live) AS phone_without_email,
  (SELECT COUNT(*) FROM unreachable) AS text_only,
  (SELECT COUNT(*) FROM unreachable u WHERE EXISTS (
     SELECT 1 FROM refresh_token t
     WHERE t.user_id = u.id
       AND t.created_at_unix_sec > EXTRACT(EPOCH FROM NOW()) - 30 * 86400
  )) AS text_only_active_30d;

SELECT COUNT(*) AS duplicated_addresses FROM (
  SELECT email FROM "user"
  WHERE COALESCE(email, '') <> ''
    AND COALESCE(deleted_deleted_at_unix_sec, 0) = 0
  GROUP BY email HAVING COUNT(*) > 1
) d;
```

**Validates:** Whether anyone would go silent.

### Phase 1: Add an email to an account
**Goal:** A phone-only person can give us another way to reach them, and gains a
second way to sign in.

**Server tasks:**
- [x] Move `promoteProvisionalByEmail` to `provisional.PromoteByEmail`, beside
  `PromoteByPhone`. Keep its check that the email has been verified. Login calls
  the shared version.
- [x] Add `UserService.AddEmailAddress` (the name `registration_and_login.md`
  already reserves for it) with its own messages: `AddEmailAddressRequest` holds
  `email_proof_token`, `AddEmailAddressResponse` holds `email`. The address is read from
  the token, so the request can't disagree with it. The account is always the
  caller's.
- [x] Implement it in `server/services/user/add_email_address.go`, modelled on
  `add_phone.go`: validate the proof, check for another account, set `email` and
  `email_verified_at_unix_sec`, leave `auth_method` alone, then promote. Pass the
  token configuration to the user service.
- [x] Errors: missing, bad or expired token `InvalidArgument` (not
  `Unauthenticated`, on which the app signs the person out); address on another account `AlreadyExists`; caller already
  has a different email `FailedPrecondition`. Adding the same address again
  succeeds and changes nothing.
- [x] Add a unique index on `user.email` for live rows with an email, in
  `schemaIndexStatements()`. Do this only once Phase 0 shows no duplicates: with
  duplicates the index is not created, the server starts anyway and logs an
  error, and the protection is silently missing. Return `AlreadyExists` when the
  index rejects a write, in registration too. There is no helper for recognising
  that database error yet; add a typed one in `server/storage`.
- [x] Rate-limit it like `AddPhoneNumber`. `RequestEmailCode` already has its own
  limits.
- [x] Log success and rejection with the address masked. This adds a way to sign
  in, so it belongs in the security log.
- [x] Tests: success, bad proof, a session token used as a proof, address on
  another account, different email already set, repeat call, two callers racing
  for one address, invitations claimed, and sign-in by email code afterwards.

**Client tasks:**
- [x] Give `EmailAuthScreen` an attach mode, as `PhoneAuthScreen` has: address,
  code, done, with no name step. Then refresh the access token. The call goes
  through a Notifier and `UserRepository`, which also refreshes the cached user;
  the older phone flow calls the service from the widget, and that should not be
  copied. Show localized messages chosen by error code, not the server's text.
- [x] Add an email row to `profile_edit_screen.dart` beside the phone row. Put
  both in a shared widget rather than copying it.
- [x] Show signed-in people with no email a prompt that can be dismissed: "Add an
  email so we can reach you." Place it outside `phone_auth_screen.dart`. It
  appears after the RSVP or join finishes, never before.
- [x] English and Spanish strings, screen-reader labels, and announcements for
  errors and success.
- [x] Tests: viewmodel or widget tests for attach mode, the row and the prompt,
  and one e2e test from phone sign-up to an added email.
- [x] Update `docs/registration_and_login.md`, including its list of the only
  paths allowed to write an email or phone, and the READMEs of the directories
  touched.

**Validates:** Phone-only people can move to email. Run the count again after
release to see how many did.

### Phase 2: Switch it off
**Goal:** Stop sending texts, with a one-line way back.
**Tasks:**
- [ ] Replace the consent text under **Send Code** with one fixed sentence: "We'll
  text you a code to verify your number. Msg & data rates may apply." Remove the
  four `phoneAuthConsentUpdates*` strings and `PhoneConsentContext`. Keep the
  Terms and Privacy links.
- [ ] Change `phoneAuthAddSubtitle` to drop "and get text reminders", in both
  languages.
- [ ] Add a general `terms.html` to the website and point `TERMS_URL` at it in the
  `env.*.json` files. Its wording needs the owner's approval.
- [ ] Release the app with the new text, then set `PLATFORM_SMS_ENABLED` to
  `"false"` in dev, then in prod. Leave the webhooks running so a STOP is still
  recorded.
- [ ] Watch `outcome="suppressed_no_handle"` (nobody to email), the email failure
  alert and support mail for two weeks.

`TestDispatch_SMSDisabledUsesEmail` already covers a person with a phone and an
email getting the email when SMS is off.

**Validates:** Email carries the load and no one depends on texts.

### Phase 3: Delete the code
**Goal:** No Twilio or SMS code in the server, CI or infrastructure.
**Tasks:**
- [ ] Remove the Twilio console's webhook and status URLs first, so it doesn't
  call routes that are gone.
- [ ] Delete `server/notifications/sms/`, `off_app_sms.go`, `welcome.go` and their
  tests. Remove `SendPhoneOptInWelcome` from the `Service` interface, the shared
  mock, and the fakes in `dispatch_test.go`, `chat_subscriber` and
  `community_subscriber`. Remove the call in `phone_auth.go`.
- [ ] Reduce `dispatchOffApp` to email. Rename `suppressedForSimulation`'s channel
  argument away if email is the only caller left.
- [ ] Delete `sms_webhook.go`, `sms_status.go`, their routes and
  `SetSMSAuthToken`.
- [ ] Delete `server/smsoptout/` and `contact.IsDialableE164`. Stop registering
  the `sms_opt_out` table and index, but don't drop them yet.
- [ ] Remove `RenderSMS`, `Mechanism`/`Relay`, the `sms.*` strings in both
  catalogs, the SMS cards in `notification_examples` (then regenerate its page),
  and the two entries in `check_no_inline_user_strings.js`. Keep
  `notif.offapp.*`, which push and email use.
- [ ] Remove the `-twilio-*` and `-platform-sms-enabled` flags, the
  `entrypoint.sh` fetches, the `Dockerfile` comment and `PLATFORM_SMS_ENABLED`.
  Flags and entrypoint ship in the same image, so they can't get out of step.
  Change the `fetch-secrets` tests to another example secret.
- [ ] Remove the CI credential step and the two npm scripts.
- [ ] Remove the metric, alert and variables in `terraform/modules/monitoring`,
  and the three secret grants in each environment. A person applies Terraform.
- [ ] Fix the comment in `item_share_sheet.dart`. `invite_members_sheet.dart`
  tells people that inviting someone who isn't on Ripls "is coming soon"; that
  was waiting on SMS. Point them to sharing a link instead.
- [ ] Delete `docs/sms_notifications.md`, update the docs that mention SMS
  (`push_notifications.md`, `registration_and_login.md`, `secrets.md`,
  `invitations.md`, `server/l10n.md`, `server/observability.md`,
  `server/architecture.md`, `server/scheduled_notifications.md`,
  `client/create.md`, `workflows/item_sharing.md`, the phone-first workflows), and
  run `npm run generate:context-map`.

**Validates:** `git grep -i twilio` finds only history: plans, release notes and
the fictional-number rule in `oss_scan.js`.

### Phase 4: Delete the data and the account
**Goal:** The business relationship ends.
**Tasks:**
- [ ] Wait until Phase 3 has been healthy in prod for a release, so a rollback
  can't bring texting back with an empty opt-out list.
- [ ] Export `sms_opt_out` to private storage, if that is the decision.
- [ ] Drop the table and the `user.sms_optout_disclosed_at_unix_sec` column with an
  idempotent startup helper, following `server/storage/user_media_id_drop.go`.
  Reserve field 22 and delete `sms_opt_out.proto`.
- [ ] Website: remove `sms-opt-in.html`, redirect `sms-terms.html` to
  `terms.html` (installed apps still link to it), and update the privacy policy,
  sitemap and README.
- [ ] Outside the repository, by the account owner: end the campaign, release the
  numbers, delete the secrets in both projects (after the Terraform change is
  applied), close the account.
- [ ] Remove Twilio from the inventory in `docs/independence.md` and close #113.

**Validates:** No bill, no credentials, no vendor.

## Related Issues
- #114 — Push without FCM. Browser push would later reach web users who have
  neither the app nor an email.
- #115 — Phone accounts without Firebase. An added email is also the way out for
  phone-only accounts, so Phase 1 helps it.

## Audit notes

Audited with `/ripls-audit` on 2026-12-17. Changes made:

- **API naming:** the RPC is `AddEmailAddress`, the name the docs already use.
- **Storage:** corrected a claim that a failed index stops the server. It does
  not, which makes checking for duplicates first more important.
- **Client layers:** the new flow uses a Notifier and repository, and localized
  errors.
- **Security:** adding an email adds a way to sign in. It stays limited to the
  caller, needs proof of the address, is rate-limited and is logged.
- **Testing:** removed a task for a test that already exists.
- **Leftovers:** added the "coming soon" message and two docs the first draft
  missed.
- **Independence:** no new outside service. Email goes through Mailgun, which is
  already in the inventory, so this moves some traffic to it. It sits behind
  `email.Service`.

Docs consulted: those in the header, plus `testing/architecture.md` (headings
only) and the review checklists for API design, error handling, observability,
testing, code quality, security, tech debt and accessibility.
