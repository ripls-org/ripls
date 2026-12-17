---
# Doc-context metadata for docs/llms.txt — update when this doc changes.
# How it works + schema: docs/context_map.md
context:
  description: Design intent that Ripls stands on its own — how to judge any outside service, SDK or vendor before adding one, what is acceptable when a platform leaves no choice, and the inventory of services still depended on with the issue tracking each way out.
  globs: [go.mod, app/pubspec.yaml, infra/**, terraform/**]
  triggers: [third-party, vendor, saas, external-service, dependency, self-host, provider, sdk, lock-in, independence, firebase, twilio, google]
  lens: [architecture]
  alwaysApply: true
  domain: architecture
---
# Standing on our own

Ripls should run without depending on other companies wherever that is
possible. Someone should be able to take this repository, a machine and a
domain name, and have a working community, without signing a contract or opening
an account with a vendor for each feature.

This is a goal, not a description of today. The inventory below lists what is
left. New work must not make that list longer without a good reason, and work
that touches an item on it should leave it easier to remove.

## Choosing how to build something

Prefer the first of these that does the job:

1. **Do it ourselves**, in the server or the app, with open-source libraries.
2. **Run an open-source service** next to the server.
3. **Use an open protocol** where the other end is replaceable, such as Web
   Push or SMTP.
4. **Call an outside service**, behind an interface, as an optional feature.

An open-source client library does not make a service independent. What counts
is whether someone else can switch the feature off, charge for it or see the
data that goes through it.

Sometimes a feature is not worth its dependency. Dropping it is a valid answer:
SMS notifications are being removed for this reason (#113).

## When an outside service is used

- **The server still starts without it, and core features still work.** A
  missing credential turns one feature off. The root `docker-compose.yaml` is
  the test: it runs the server and its database with no cloud account.
- **It sits behind an interface we own.** No vendor type, identifier or error
  appears outside the package that talks to the vendor.
- **It gets as little user data as possible.**
- **The way out is written down**: an entry in the inventory, with an issue if
  there is a realistic replacement.

## When the platform leaves no choice

Some dependencies come with the platform. An iPhone only receives push through
Apple, and app stores have owners. Accept those, but talk to the platform
directly and don't add a second company in between.

## Inventory

| Service | Used for | Way out |
|---|---|---|
| Twilio | SMS notifications | Being removed: #113 |
| Firebase Cloud Messaging | App notifications | Web Push, UnifiedPush and direct APNs: #114 |
| Firebase Phone Auth | Phone sign-up and sign-in | Stays for now: #115 |
| Firebase Crashlytics | Crash reports | Self-hosted Sentry-protocol server: #65 |
| Firebase Analytics, Performance | Usage and performance data | Part of the question in #65 |
| Cloud Logging, Monitoring, Functions | Logs and alerts | Self-hosted stack: #64 |
| Google Cloud Storage | Media | `BucketStorage` already has a local-disk implementation |
| Secret Manager | Server credentials | The server already accepts a directory of files ([secrets.md](secrets.md)) |
| Gemini / Vertex AI, OpenAI, Anthropic | AI features | Behind `ai.Provider`; no issue yet |
| Google Maps Platform | Maps, geocoding, place search | Geocoding and search are behind interfaces; the map widget is not. No issue yet |
| Mailgun | Email, including sign-in codes | Behind `email.Service`; no issue yet |
| Google and Apple sign-in | Optional sign-in | Email codes work without them |
| Pexels, Unsplash, Pixabay | Stock images and video | Behind provider interfaces; no issue yet |
| Open-Meteo | Weather | Behind `weather.Provider`; open source and can be self-hosted |

Update the table in the same change that adds, replaces or removes a service.
