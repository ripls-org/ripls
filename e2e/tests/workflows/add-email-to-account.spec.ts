// e2e/tests/workflows/add-email-to-account.spec.ts
//
// Adding an email address to an account that signed up by phone (#113): the
// inverse of add-phone-to-account.
//
// What this spec proves:
//   - The Home prompt reaches a person with no email, leads through address →
//     code with no name step, and goes away afterwards. The added address then
//     signs them in from the login screen.
//   - Dismissing the prompt survives a reload.
//   - From profile settings, an address on another account is refused without
//     signing the person out or touching their account, and they can go on to
//     add a different one from the same screen.
//
// What this spec does NOT prove:
//   - The server's refusal codes, the race for one address, and claiming
//     invitations: server/services/user/add_email_address_test.go.
//
// Error text is drawn on the canvas and does not reach the DOM, so a refusal is
// asserted by what stays on screen plus the account's state over RPC.

import { test, expect, type Page } from '../../lib/fixtures.js';
import { UserService } from '../../gen/ripls/api/user_service_pb.js';
import { createTestClient } from '../../lib/connect.js';
import { registerPhoneUser, type SeededPhoneUser } from '../../lib/seed/phone-user.js';
import { registerUser } from '../../lib/seed/users.js';
import { injectAuth } from '../../lib/auth.js';
import { dismissDataConsent } from '../../lib/ui/consent.js';
import {
  completeEmailAttach,
  completeEmailRegister,
  submitEmailAttach,
} from '../../lib/ui/email-register.js';

const SPEC_SLUG = 'add-email-to-account';

function requireBaseUrl(): string {
  const url = process.env.E2E_BASE_URL;
  if (!url) throw new Error('E2E_BASE_URL not set (globalSetup should have set it)');
  return url;
}

const uniqueEmail = (label: string) => `${SPEC_SLUG}-${label}-${Date.now()}@example.com`;

const promptButton = (page: Page) => page.getByRole('button', { name: /^add email$/i });
const accountMenu = (page: Page) => page.getByRole('button', { name: /open account menu/i });

/** Seed a phone-only member and open Home signed in as them. */
async function openHomeAsPhoneUser(
  page: Page,
  opts: { baseUrl: string; phoneNumber: string; name: string },
): Promise<SeededPhoneUser> {
  const user = await registerPhoneUser({ ...opts, specSlug: SPEC_SLUG });
  await injectAuth(page, {
    accessToken: user.accessToken,
    refreshToken: user.refreshToken,
    user: { id: user.userId, name: user.name },
    serverUrl: opts.baseUrl,
  });
  await page.goto(opts.baseUrl);
  await dismissDataConsent(page);
  return user;
}

/** The signed-in person's own profile: the only read that returns the email. */
async function ownProfile(baseUrl: string, user: SeededPhoneUser) {
  const client = createTestClient(UserService, {
    baseUrl,
    specSlug: SPEC_SLUG,
    accessToken: user.accessToken,
  });
  return client.getUser({ userId: user.userId });
}

test.beforeEach(({ browserName }) => {
  test.skip(browserName === 'webkit', 'typed auth flows are validated on chromium only');
});

test('a phone-only member adds an email from Home, then signs in with it', async ({
  page,
  browser,
}) => {
  const baseUrl = requireBaseUrl();
  const email = uniqueEmail('home');
  const name = 'Parker Phoneonly';
  const phoneNumber = '+15551234601';
  const user = await openHomeAsPhoneUser(page, { baseUrl, phoneNumber, name });

  await promptButton(page).click({ timeout: 30_000 });
  await completeEmailAttach(page, { baseUrl, specSlug: SPEC_SLUG, email });

  // Back on Home, with nothing left to ask.
  await expect(accountMenu(page)).toBeVisible();
  await expect(promptButton(page)).toHaveCount(0);

  const profile = await ownProfile(baseUrl, user);
  expect(profile.email).toBe(email);
  expect(profile.phoneNumber, 'the phone stays on the account').toBe(phoneNumber);

  // A clean browser: the email alone gets them back in. Being asked for a name
  // would mean the address was treated as a new person.
  const context = await browser.newContext();
  try {
    const signIn = await context.newPage();
    await signIn.goto(`${baseUrl}/login`);
    await dismissDataConsent(signIn);
    await signIn.getByText(/login with email/i).waitFor({ timeout: 20_000 });
    await completeEmailRegister(signIn, {
      baseUrl,
      specSlug: SPEC_SLUG,
      email,
      name,
      submitLabel: /^log in$/i,
      expectNameStep: false,
    });
    await signIn.waitForURL((url) => !url.pathname.includes('/login'), { timeout: 30_000 });
  } finally {
    await context.close();
  }
});

test('dismissing the Home prompt survives a reload', async ({ page }) => {
  const baseUrl = requireBaseUrl();
  const user = await openHomeAsPhoneUser(page, {
    baseUrl,
    phoneNumber: '+15551234602',
    name: 'Dana Dismisser',
  });

  await promptButton(page).waitFor({ timeout: 30_000 });
  // Not anchored at the end: an IconAction has a label and a tooltip, and Flutter
  // Web joins the two into one name ("Dismiss Dismiss").
  await page.getByRole('button', { name: /^dismiss\b/i }).click({ timeout: 15_000 });
  await expect(promptButton(page)).toHaveCount(0);

  // The prompt appears a moment after Home does, once the profile has loaded, so
  // give it that moment: checking at once would pass whatever the app does.
  // There is no event to wait for, because a dismissed prompt reads nothing.
  await page.reload();
  await accountMenu(page).waitFor({ timeout: 30_000 });
  await page.waitForTimeout(5_000);
  await expect(promptButton(page)).toHaveCount(0);

  expect((await ownProfile(baseUrl, user)).email).toBe('');
});

test('profile settings refuses an address on another account, then takes a different one', async ({
  page,
}) => {
  const baseUrl = requireBaseUrl();
  const other = await registerUser({
    baseUrl,
    specSlug: SPEC_SLUG,
    name: 'Olive Owner',
    email: uniqueEmail('taken'),
  });
  const name = 'Casey Claimant';
  const user = await openHomeAsPhoneUser(page, {
    baseUrl,
    phoneNumber: '+15551234603',
    name,
  });

  // Home → account menu → Settings → Profile → Edit profile → the email row.
  await accountMenu(page).waitFor({ timeout: 30_000 });
  await accountMenu(page).click();
  await page.getByRole('button', { name: /^settings$/i }).click();
  await page.getByRole('button', { name }).click();
  await page.getByRole('button', { name: /update profile/i }).click();
  await page.getByRole('button', { name: /^add email address$/i }).click({ timeout: 20_000 });

  // Refused: still on the code step, still signed in, nothing saved.
  const refused = page.waitForResponse((r) => r.url().includes('UserService/AddEmailAddress'));
  await submitEmailAttach(page, { baseUrl, specSlug: SPEC_SLUG, email: other.email });
  await refused;
  const changeEmail = page.getByRole('button', { name: /use a different email/i });
  await expect(changeEmail).toBeVisible();
  expect(new URL(page.url()).pathname).not.toContain('/login');
  expect((await ownProfile(baseUrl, user)).email).toBe('');

  // The same screen then accepts an address that is free.
  const email = uniqueEmail('free');
  await changeEmail.click();
  await completeEmailAttach(page, { baseUrl, specSlug: SPEC_SLUG, email });
  await expect(
    page.getByRole('button', { name: /^add email address$/i }),
    'the row now shows the address instead of offering to add one',
  ).toHaveCount(0);
  expect((await ownProfile(baseUrl, user)).email).toBe(email);
});
