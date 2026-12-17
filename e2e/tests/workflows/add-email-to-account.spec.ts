// e2e/tests/workflows/add-email-to-account.spec.ts
//
// Adding an email address to an account that signed up by phone (#113): the
// inverse of add-phone-to-account. Someone with no email sees a prompt on Home,
// proves an address with a mailed code, and the address lands on the SAME
// account. They can then sign in with it.

import { test, expect } from '../../lib/fixtures.js';
import { LoginService } from '../../gen/ripls/api/login_service_pb.js';
import { UserService } from '../../gen/ripls/api/user_service_pb.js';
import { createTestClient } from '../../lib/connect.js';
import { registerPhoneUser } from '../../lib/seed/phone-user.js';
import { injectAuth } from '../../lib/auth.js';
import { dismissDataConsent } from '../../lib/ui/consent.js';
import { completeEmailAttach, readDevCode } from '../../lib/ui/email-register.js';

const SPEC_SLUG = 'add-email-to-account';
const PHONE = '+15551234601';

function requireBaseUrl(): string {
  const url = process.env.E2E_BASE_URL;
  if (!url) throw new Error('E2E_BASE_URL not set (globalSetup should have set it)');
  return url;
}

test('a phone-only member adds an email from Home and can sign in with it', async ({
  page,
  browserName,
}) => {
  test.skip(browserName === 'webkit', 'typed auth flows are validated on chromium only');
  const baseUrl = requireBaseUrl();
  const email = `${SPEC_SLUG}-${Date.now()}@example.com`;

  const user = await registerPhoneUser({
    baseUrl,
    specSlug: SPEC_SLUG,
    phoneNumber: PHONE,
    name: 'Parker Phoneonly',
  });
  await injectAuth(page, {
    accessToken: user.accessToken,
    refreshToken: user.refreshToken,
    user: { id: user.userId, name: user.name },
    serverUrl: baseUrl,
  });

  await page.goto(baseUrl);
  await dismissDataConsent(page);

  // ---- The Home prompt → address → code. ----
  const prompt = page.locator('[flt-semantics-identifier="add-email-prompt"]');
  await prompt.waitFor({ timeout: 30_000 });
  await prompt.getByRole('button', { name: /^add email$/i }).click();
  await completeEmailAttach(page, { baseUrl, specSlug: SPEC_SLUG, email });

  // Back on Home, with nothing left to ask.
  await expect(prompt).toHaveCount(0, { timeout: 20_000 });

  // ---- The address is on the same account, next to the phone. ----
  const userClient = createTestClient(UserService, {
    baseUrl,
    specSlug: SPEC_SLUG,
    accessToken: user.accessToken,
  });
  const profile = await userClient.getUser({ userId: user.userId });
  expect(profile.email).toBe(email);
  expect(profile.phoneNumber).toBe(PHONE);

  // ---- And it signs in to that account. ----
  const login = createTestClient(LoginService, { baseUrl, specSlug: SPEC_SLUG });
  const code = await readDevCode({ baseUrl, specSlug: SPEC_SLUG, email });
  const { emailProofToken } = await login.verifyEmailCode({ email, code });
  const signedIn = await login.emailLogin({ email, emailProofToken });
  expect(signedIn.user?.id).toBe(user.userId);
});
