# Direct provider usage probe

The Multica daemon uses `provider_usage_probe.py` to fetch account quota data
without starting an agent CLI or creating a model request. The Python source is
embedded in the daemon binary and executed with the runtime user's environment.

Supported providers:

| Provider | Local credential | Direct endpoint |
|---|---|---|
| Claude Code | `~/.claude/.credentials.json` (or `CLAUDE_CONFIG_DIR`), then macOS Keychain `Claude Code-credentials` | `https://api.anthropic.com/api/oauth/usage` |
| Antigravity | macOS Keychain `gemini` / `antigravity-unified` (then `antigravity`), `~/.gemini/antigravity-cli/agy-hud-token.json`, then `~/.gemini/antigravity-cli/antigravity-oauth-token*` | `https://daily-cloudcode-pa.googleapis.com/v1internal:retrieveUserQuotaSummary` |
| Codex | `~/.codex/auth.json` (or `CODEX_HOME`) | `https://chatgpt.com/backend-api/wham/usage` |

These endpoints are provider-owned client backends rather than a stable public
quota API contract. Schema changes fail closed with a credential-free error;
the probe never substitutes a local usage cache and labels it fresh.

Antigravity credentials: agy 1.5.30 renamed its native credential to
`antigravity-oauth-token-unified` (Keychain account `antigravity-unified`).
The probe considers every `antigravity-oauth-token*` file but only selects one
whose JSON holds an OAuth access token, preferring `-unified` over the legacy
name; files such as `antigravity-oauth-token-unified-session` are ignored. The
renewal hint reads the same selected file.

Antigravity publishes two summary formats:

- Per-model (current): one "All Models" group whose buckets are individual
  models with only `remainingFraction`. The group description names three pools (Gemini
  Pro, Gemini Flash, Claude/GPT), each with a 5-hour and a weekly cap, and
  says each model shows the cap closest to being reached. The probe groups
  `claude-*` / `gpt-*` into `pool-3p`, Gemini IDs containing `flash` into
  `pool-gemini-flash`, other Gemini IDs into `pool-gemini-pro`, and reports
  each pool's lowest remaining value with the member display names as
  `models`. A model outside these families stays an independent window and
  marks the snapshot partial. When the closest bucket has a `resetTime`, a
  reset within 5 hours is reported as the 5-hour cap and one within a week as
  the weekly cap; without it no period is invented.
- Legacy explicit windows: Google `gemini-5h` / `gemini-weekly`, the shared
  Claude/GPT pool `3p-5h` / `3p-weekly`, and the weekly-only Argon group
  (`gemini-argon-*`). A group's `Models within this group: ...` description
  becomes the window's `models` list; any other description is a plan note and
  is dropped. `window` identifies the period. This parser is kept in case
  Google returns to this format.

`remainingFraction` is remaining, not used. Disabled, missing, invalid or
amount-based values never become percentages, and a missing window is never
filled with 100%.
See [source evidence and rebuild rules](../../../docs/agy-quota.zh-tw.md).

Send the agy CLI User-Agent (`antigravity/cli/<version> (aidev_client; ...)`),
where `<version>` comes from `--version` of the daemon's registered agy
executable (`MULTICA_ANTIGRAVITY_CLI_PATH`, else `agy` on `PATH`) and falls
back to the bundled default when it cannot be read,
to the `daily-cloudcode-pa.googleapis.com` host. Google omits every Gemini
group for a generic IDE identity on either host, returning only the 3p group.
agy itself only calls the daily host, so the production host's summary never
reflects agy's consumption. An authenticated partial response is not evidence
that the account lacks Gemini quota. Do not merge responses from the two hosts.

## Standalone use

From a source checkout:

```bash
scripts/provider-usage.sh claude
scripts/provider-usage.sh antigravity
scripts/provider-usage.sh codex
scripts/provider-usage.sh all
```

Standard output is normalized JSON compatible with `ProviderUsage`. Known auth,
network, provider-rate-limit, and local-rate-limit failures are also emitted as
normalized snapshots. Raw provider responses, OAuth tokens, refresh tokens,
account IDs, and credential file contents are never returned or logged.

When the daemon's `SSL_CERT_FILE` contains a private Multica Server CA, the
provider HTTPS context retains it and additionally loads existing OpenSSL
public CA defaults. Hostname verification and `CERT_REQUIRED` stay enabled;
missing public roots fail normally rather than disabling TLS. This applies to
the fixed provider HTTPS endpoints, not to the daemon's Server transport.

Codex responses without any usable numeric quota window are probe errors, not
successful empty snapshots, so callers retain the last successful observation.

The probe requires Python 3. It uses only the Python standard library. Apart
from `agy --version` (bounded to 5 seconds, no sign-in, no network, no model
turn), it does not execute `claude`, `agy`, `codex`, or any other agent
executable.

## Local request limit

Every outbound provider HTTP request reserves a local request slot before the
usage query starts. An expired Claude credential returns `auth_required` without
contacting the provider or reserving a slot. The state file contains request timestamps only and defaults to
`~/.multica/provider-usage/request-history.json` with mode `0600`; its directory
and lock file use restrictive permissions too.

Defaults:

- minimum interval: 30 seconds per provider;
- maximum: 60 logical refreshes per provider per hour.

Controlled deployments may override them:

```bash
MULTICA_PROVIDER_USAGE_MIN_INTERVAL_SECONDS=60
MULTICA_PROVIDER_USAGE_MAX_REQUESTS_PER_HOUR=30
MULTICA_PROVIDER_USAGE_STATE_DIR=/var/lib/multica/provider-usage
```

Manual refreshes and daemon-driven refreshes share the same state when they run
as the same OS user and use the same state directory. A locally rejected request
does not contact the provider and returns `status: "rate_limited"` with
`retry_after_seconds`.

## Credential boundary

- Credentials are read only on the runtime host and kept in process memory.
- Claude token renewal belongs to the native Claude Code CLI. The helper never
  exchanges refresh tokens or rewrites credentials: discarding a rotated refresh
  token could invalidate the CLI session. Expired or unknown expiry returns
  `auth_required`; renew the session in Claude Code before refreshing quota.
  This observation failure does not block agent task execution.
- Claude credential order: the credentials file is used when it holds an
  unexpired access token (the only source on Linux). On macOS, Claude Code keeps
  its login in the Keychain item `Claude Code-credentials` and usually has no
  file, so when the file is missing, unreadable or expired the helper reads that
  item with `security find-generic-password -w` (5-second timeout, stdin and
  stderr detached). Claude Code writes the item through `/usr/bin/security`, so
  this read normally shows no access prompt; a locked Keychain or a prompt
  makes the read fail and the probe returns the file's `auth_required` result
  instead of stalling the daemon. The Keychain is only consulted for the
  default config dir, because `CLAUDE_CONFIG_DIR` uses a suffixed service name.
- The helper never deletes, renames or rewrites an expired Claude credential.
  An expired access token usually still has a valid refresh token, and the
  Claude CLI renews it on its next run; removing the file would sign the CLI
  out and block agent tasks. A stale file is also not a reason to skip the
  Keychain, which is why an expired file falls through to it.
- The daemon discards helper stderr and exposes only validated normalized JSON.
- Client input cannot select an endpoint, credential path, or command.
- Do not enable shell tracing around the helper or copy credentials into
  Multica configuration.

## Deterministic tests

Normalizer and limiter tests use fixtures only and make no network requests:

```bash
python3 -m unittest server/pkg/agent/provider_usage_probe_test.py
```

The script also exposes `--normalize <provider>` for fixture-driven parsing on
stdin. The daemon never uses that mode.

## Antigravity native renewal

The direct Python probe remains read-only and never executes an agent CLI.
If all access-token sources are unusable and the native Keychain/file credential
has a parseable expired token and a refresh token, it emits the non-secret
`credential_refresh_needed` hint. HUD mirrors alone cannot authorize renewal.

Only the daemon's manual/scheduled built-in Antigravity refresh can then run
its already registered executable with the fixed `models` argument (uncached,
10-second deadline, no prompt/model turn, stdout/stderr discarded). The native
client owns Google renewal and credential persistence; Multica does not copy a
Google client secret, rewrite credentials, or use another provider's login.
A subsequent direct quota query must succeed before the Server gets fresh data.
A command failure, revoked grant, missing executable or custom profile retains
the failed observation; it is not reported as a successful refresh.

Manual/scheduled observations have a 45-second total budget (below the Server's
60-second running-request timeout), including a possible native renewal.
Task checkpoints retain their 3-second limit even while waiting for a shared
refresh, and never initiate credential renewal. Native renewal therefore requires
an installed client version that supports noninteractive `models`; agy 1.2.2
was observed renewing its own credential in the earlier HYCLV-92 operation.
This candidate still requires authorized expiry/reconnect acceptance on both Macs.

## Task checkpoint consumers

The daemon may call this probe immediately before and after an agent backend
run. Those callers coalesce requests by provider account, reuse a successful
observation for at most 30 seconds, and impose a shorter outer deadline than
the probe's standalone deadline. A timeout, authentication failure, local rate
limit, schema mismatch, or report failure is observation metadata only and must
not prevent the task from starting or reaching its original terminal state.

The Server persists only this normalized structure. It does not persist the
credential file path, OAuth material, provider account identifiers, raw
responses, or raw error bodies. Task reports may annotate normalized windows
with `scope` and `model_match`; those annotations are derived locally and are
never treated as provider payload fields.
