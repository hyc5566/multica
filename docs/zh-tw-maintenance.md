# Taiwan Traditional Chinese maintenance

The `zh-tw` branch is the long-lived integration branch for the Taiwan
Traditional Chinese edition. `upstream/main` remains the source of truth for
product behavior. Taiwan-only changes should stay in small, purpose-specific
commits so the edition can be rebuilt when an upstream rebase becomes more
expensive than replaying the customization.

## Server deployment procedure

For Taiwan-edition Server updates, follow the canonical
[繁體中文版 Server 平順切換維運程序](server-handoff.zh-tw.md).
Preserve that document, the `CLAUDE.md` reading requirement and `scripts/deploy/`
when rebuilding this edition. Deployment state and authorization must be checked
for each operation; a tested candidate is not proof of production initialization.

## Customization layers

The current Taiwan update contract is [unified App/CLI/daemon updating](unified-update.zh-tw.md).
HYC-26 supersedes the new-install recommendation for independent pinned macOS daemons.
Rebuild the coordinated updater, daemon attestations, and release packaging as one feature layer.
Keep the legacy App channel empty; only protocol-aware clients consume `coordinated_desktop`.

Apply these layers in order when rebuilding the branch:

1. UI copy: keep the upstream `zh-Hans` and `zh-Hant` locale files unchanged and
   put Taiwan wording in the overlay (`packages/core/i18n/zh-tw-glossary.json`,
   `packages/views/locales/zh-tw/`, `apps/mobile/locales/zh-tw/`). Every Chinese
   preference, including a stored `zh-Hans`, resolves to `zh-Hant`; HTML and
   platform metadata expose `zh-TW`. Landing-page copy, web metadata, and
   generated workspace names are still edited in place.
2. Desktop identity: use `apps/desktop/electron-builder.zh-tw.yml` to give the
   local edition its own product name, bundle identifier, executable name,
   and user-data directory. Use the upstream `multica://` protocol for Web
   login handoff, with the same scheme in the main handler and package config.
   Both editions can be installed, but the OS chooses one application for
   shared protocol links; they no longer have separate deep-link handlers.
3. Generated backend copy: localize Mika and onboarding content created by the
   server. Code comments remain English.
4. Local build tooling: use `scripts/build-desktop-zh-tw-macos.sh` for an
   Apple-Silicon, ad-hoc-signed build. Build from a checkout below
   `/mnt/data-home/hungyu/multica-zh-tw` so dependencies, caches, binaries, and
   packaging outputs do not pollute the primary source checkout.
5. CLI copy and regression tests: keep user-visible daemon hints and assertions
   aligned with the Taiwan locale.
6. LAN trust: pass the daemon's `MULTICA_CA_CERT_FILE` into the explicit task
   environment so macOS agent CLIs and Codex shell tools retain the bundled CA;
   keep agent `custom_env` overrides of the `MULTICA_*` namespace blocked.

Do not fold unrelated local product features into the localization commits.
Develop each feature from `zh-tw` on its own branch, review it through a PR, and
merge it back into `zh-tw` only after verification.

## Agent CLI and model catalog maintenance

Keep HYCLV-159 as a separate feature layer: startup/local midnight-noon CLI
maintenance, installation provenance checks, idle claim barrier, and proactive
per-runtime model catalog refresh. See [behavior, limits and rebuilding](agent-cli-maintenance.zh-tw.md).
This layer updates third-party CLIs, not the Taiwan-edition Multica binary.

Managed Multica CLI/daemon updates use the persistent profile claim gate and
verified rollback procedure in [daemon maintenance](daemon-maintenance.zh-tw.md).
Keep its offline updater, capability checks and isolated Linux rehearsal together.

The macOS independent-daemon layer adds a persistent profile reservation marker,
`launchd-pinned` lifecycle ownership and local `desktop_protocol=1`. Replay the
Desktop lifecycle/credential guards together with the daemon's internal update
and trust-restart refusals, immutable staging and gate-aware LaunchAgent manager.
Preserve the [macOS owner procedure and acceptance checklist](macos-pinned-daemon.zh-tw.md).
It permits different App/daemon binaries under the tested local contract; it
does not certify arbitrary Server versions or authorize live migration.

## Provider usage feature layer

Provider quota display is a Taiwan-edition feature, not part of the locale
patch. Rebuild it as two small commits after the localization layers:

1. Direct daemon probes: replay the self-contained provider probe files under
   `server/pkg/agent/`, the narrow daemon dispatch hook, and their fixture-only
   tests. Codex and Claude read local OAuth credentials and call fixed
   endpoints; Antigravity runs the official `agy usage` command. None of them
   starts an agent task. See
   `server/pkg/agent/provider_usage_probe.md` for the credential and rate-limit
   boundary.
2. Refresh coordinator and presentation: add the provider-usage snapshot
   migrations, `server/internal/handler/runtime_provider_usage_snapshot.go`,
   `server/cmd/server/provider_usage_refresh_job.go`, the one pending-work
   protocol value, the cache-only GET route, and the Agent usage component.

Keep these invariants when replaying onto a newer upstream:

- the Claude probe reads `~/.claude/.credentials.json` first and, on macOS
  only, falls back to the `Claude Code-credentials` Keychain item when the file
  is missing or expired; it never deletes or rewrites credentials (HYCLV-292:
  without the fallback every macOS runtime stays `auth_required`);

- a daemon reconnect and the five-minute Server scheduler may request a probe,
  but both pass through the same database bucket reservation;
- one built-in provider account is keyed by daemon plus provider, while a
  custom runtime profile has its own key;
- provider failures update attempt/error metadata but never replace the last
  successful snapshot;
- opening an Agent page and periodic reads use only the Server snapshot; the
  usage card refresh button posts the existing throttled provider-usage request
  and polls completion, then reads the durable result without creating a task;
- manual refresh bypasses the five-minute scheduling bucket but shares a rolling
  60-second database cooldown per probe target with all callers. Honor longer
  provider Retry-After deadlines. Return `refresh_available_at` on cache reads;
  show an inline countdown and keep the last successful quota visible during
  cooldown or refresh. Do not auto-submit when the countdown ends. A completed
  request is not proof of a new observation. Show full observation dates,
  stale/error metadata, and hide percentages for expired reset windows;
- the external provider HTTPS probe adds OpenSSL public roots when daemon
  SSL_CERT_FILE supplies a private Server CA. Preserve that private CA and keep
  hostname/CERT_REQUIRED verification; never disable TLS to recover quota;
- reject Codex responses without a usable percentage window instead of replacing
  the last-known-good snapshot with an empty partial result;
- the page can show the last successful snapshot while a runtime is offline;
- all provider payloads are normalized and validated before persistence, and
  no OAuth material is sent to the Server.

The handwritten coordinator queries are intentionally kept in the Taiwan-only
handler file. Upstream integration points are limited to scheduler
registration, reconnect notification, route registration, one protocol kind,
and the Agent usage component. During a future rebuild, prefer adapting those
small seams to the latest upstream contracts over copying old surrounding
files.

### Antigravity official usage layer

Replay `antigravity_usage.go`, the Antigravity UI pool helper, translations and
the task checkpoint pool selection together. Upstream's
`probeAntigravityRateLimits` calls the shared `runAntigravityUsage`, so port any
upstream change to its version floor, environment defaults, timeouts or
model-turn guard there.
Preserve explicit five-hour/weekly windows, unknown values and
provider-confirmed shared bucket IDs. Do not bring back the direct
`retrieveUserQuotaSummary` request, per-model pool estimates, reset-time
inference or missing-value defaults. Compare every window with
`agy usage --output-format json` on a real runtime with some usage: fixture
tests, HTTP 200 or a uniform 100% do not show that the numbers are right.
See [source, display rules and verification](agy-quota.zh-tw.md).

### Task quota checkpoint layer

Replay the task checkpoint feature after the two provider-usage commits above:

1. Add the append-only `provider_quota_observation`, `task_quota_checkpoint`,
   and `provider_quota_rollup` migrations and their concurrent indexes.
2. Reconnect the two narrow runner hooks around `runner.run`, the daemon
   coordinator in `server/internal/daemon/task_quota.go`, and the daemon report
   route. Probe timeout, cache and report failures are all fail-open; none may
   alter the task result.
3. Reconnect checkpoint hydration to the full issue task-history response and
   the quota section in the issue usage dialog. The UI comparison helper is the
   authority for same-observation, stale and reset-crossing semantics.
4. Register the hourly maintenance job after migrations. It retains raw
   observations for 180 days, hourly rollups for 13 months, and daily rollups
   plus task checkpoint boundaries for 25 months.

Task token rows are exact run accounting. Quota checkpoints are account-level
observations and must never be labelled as the task's own consumption. Keep the
overlap count and external-activity warning in every report/export. Model
matching is exact only when the provider supplies a stable model identifier
(currently Antigravity); Claude is account-shared and Codex named buckets stay
`unknown` rather than being guessed from display text.
## Desktop icon assets

macOS uses `apps/desktop/build/icon.icns` for the packaged app. Development and
the runtime Dock override use `apps/desktop/resources/icon.png`; the 1024px
`apps/desktop/build/icon.png` and the files below `build/icons/` must remain
visually aligned with them. Both electron-builder configurations pin the ICNS
path explicitly so packaging cannot silently select a stale PNG instead.

The September 2026 correction aligns the artwork with Apple Human Interface Guidelines (HIG):
in a 1024x1024 canvas, the standard squircle grid is 824x824 with 100px margins on all sides,
centered precisely at (512, 512). This aligns Multica seamlessly with macOS system apps
(Finder, System Settings, Safari, etc.) in Command-Tab, Dock, and Launchpad.

To rebuild the complete PNG and ICNS set on macOS, run the generator with `--hig-standard`:

```bash
scripts/generate-desktop-macos-icons.sh ./multica-icon-source.png --hig-standard
```

The generator preserves the 1024px canvas, writes every standard and Retina
ICNS representation, refreshes the packaged/runtime PNGs and Linux raster
sizes, and losslessly optimizes each PNG. Inspect the resulting icon beside
system apps in Dock, Finder, and Launchpad before committing. At minimum, also
verify the 128px and 256px PNGs for clipping and compare the ICNS 1x/2x frames.
The Windows ICO is intentionally not regenerated by this macOS-only alignment
workflow.
## Upstream update workflow

Verify the host, remotes, clean source state and production path isolation first.
Record the old local/remote tips and create non-overwriting backup refs. Fetch
upstream and pin its full commit. Fast-forward local `main` only when ancestry
allows it; updating remote `main` also requires task authorization. Rebase a new,
unpublished candidate in an isolated worktree, keeping the original `zh-tw`
and backups untouched. Record the old/new bases and compare every replayed
feature, including merge-only resolutions. Never rewrite shared `zh-tw` merely
because a local rebase succeeded; obtain human review and explicit history
rewrite authorization before a push bound to the expected remote OID.

### September 14, 2026 integration baseline (HYCLV-88)

The candidate moves from `d8fa885d26acbdecde49010276e905cc9de5a056` to
`aac85ab263a6080d577fa62f02c08cf61c9fd7d6`, replaying the 52 non-merge Taiwan
commits through `2e1c0a33343325232c09f63453b235e48789e789`.

- Preserve the published Taiwan quota migration stems 451–462. The ledger uses
  full filename stems, so renaming these non-idempotent migrations would rerun
  them against installed databases. The numbering lint permits only the 12
  exact historical Taiwan/upstream pairs; new collisions remain errors. Fresh
  installations and old Taiwan ledger upgrades must both be tested.
- Preserve upstream's four lifecycle categories and seven fixed status keys.
  Compact-board preferences remain a separate presentation setting; retain
  upstream sorting normalization and catalog/archive guards.
- Preserve explicit description saves together with upstream annotation
  selection/wrappers. Selecting a quote must not implicitly save a draft.
- Upstream now owns the Antigravity stream token parser (see below). Keep
  Taiwan quota snapshots/checkpoints, activity signals and input-format guard.
- Desktop machine-token ownership, isolated identity, CA trust, installer and
  provider refresh layers still apply; upstream has not replaced them.

This baseline is **not a same-schema deployment**: upstream migrations 469/470
rewrite lifecycle categories and icons; 475–477 reserve `triage`, including
renaming existing custom keys and saved filters. Some down migrations refuse
reversal. The existing same-schema handoff tool cannot establish rollback safety
for this candidate. Before deployment, separately review the upstream
[status rollout](issue-status-lifecycle-rollout.md), migration SQL, real data
impact, database backup/restore and application compatibility. No production
migration or deployment is authorized by candidate preparation.

### October 16, 2026 integration baseline (HYCLV-342)

The candidate moves from `e31da86c90794b5c488279a3ead13ac2f31ac269` to
`9f82479231b2d34544cd1193cd0b4fd386f6e7bc` (v0.6.2 plus later main) and
replaces the merge-based `zh-tw` history at
`1836dd618a38ed6ec776f8b01fc472601c93ca1d` with a linear replay.

- `zh-tw` carried two equivalent Taiwan lineages: the HYCLV-179 rebased line
  ending at `3e7afa1b19` and the older line merged into it (`3e7afa1b19` and
  the merge `2ca7196c3b` have identical trees). Replay only the rebased line,
  the first-parent commits through `45b5f5aa63`, and every commit after
  `d99cd5ad94`; drop the cherry-picked upstream `ca6d042b05`. Verify that
  every non-conflicting file matches a direct three-way merge of the old
  `zh-tw` and the new upstream.
- `8d16290b11` (task quota checkpoints) historically committed a conflict
  marker in `server/internal/daemon/daemon.go`; `47c33aa306` removes it. The
  commits between them do not compile, as in the original history.
- Upstream MUL-7988 (`daemon.port` records, a profile lifetime lock and a
  fallback health port) partly supersedes the installer's dynamic-port layer.
  Keep `MULTICA_DAEMON_DYNAMIC_PORT`: the foreground daemon reserves its
  OS-assigned listener with `reserveDaemonEndpoint`, still writes
  `daemon.endpoint.json` for older Taiwan CLIs, and also publishes
  `daemon.port`; other profiles use upstream `bindDaemonHealthPort`. Desktop
  token rotation and CA trust refresh probe through `fetchProfileHealth` and
  post `/restart/idle` to the port that answered.
- Upstream Windows TMP/TEMP task policy and the Taiwan `MULTICA_CA_CERT_FILE`
  task environment both apply; copy the CA before the non-Windows early return.
- Upstream MUL-7776 forbids raw error text in 500 responses; Taiwan
  provider-usage handlers log the cause and return stable copy.
- The landing changelog had lost the upstream 0.4.44–0.6.0 entries because an
  earlier integration kept the Taiwan `zh.ts` wholesale. Follow the upstream
  entry list and translate new entries; never keep that file wholesale.
- Upstream migrations 564–572 add list property types and Lark typing cleanup;
  569 rewrites existing rows and clears snapshots, and its down migration
  cannot restore them. This is not a same-schema deployment.
- Upstream MUL-7488 local worktree normalization needs Git 2.40 or later. s90
  has Git 2.34.1: those execenv tests fail there on pure upstream too, and a
  daemon using that Git cannot normalize resumed local worktrees.

### November 13, 2026 integration candidate (HYC-92)

The candidate builds on upstream `250ecacf4ab17a4bdaa7bde3a3cec2ed14ce15bb`
(v0.8.2), with version `0.8.2-zh-tw.1+up.250ecac`. The preceding rebuild's
actual upstream base is `a9434451e1c7c5a72798e0b65fdfb769a9249dab`; the
range to the pinned upstream contains 246 commits. Replay the eight rebuilt
Taiwan commits, then the 21 remaining non-merge changes through old head
`21eb4d59b35ac31bf215b0fda6e745a34695ba01`. The Gemini quota endpoint fix
`57a4c60a242604b81e582326cf58ba0b1fbc0f67` is already present in the rebuilt
backend and must not be applied a second time. The four later old-line merge
nodes have empty remerge diffs; their branch changes still need the replay.

Keep the exact published Taiwan migration stems and contents 451–462. The
ledger identifies full stems and the migration lint permits only their known
upstream prefix collisions: renumbering an installed stem can rerun its SQL.
Upstream adds migrations 617–656; 617 copies old allowlisted app data into the
new agent-app table. Several down migrations delete new tables or columns, and
652/656 restrict future Droid/Amp writes when downgraded. This is not a
same-schema deployment: test fresh and upgrade paths, verify database and upload
backups, and plan data restoration separately from application rollback.

For release, pin the upstream commit and complete release-tag snapshot, then
run `MULTICA_UPSTREAM_REF=<full-upstream-commit> node scripts/zh-tw-version.mjs
--json` in the candidate checkout. The resolver derives the upstream tag and
merge base from HEAD, checks the working-tree Desktop package version and the
existing Taiwan release tags, and rejects mismatched `VERSION` or
`MULTICA_BUILD_VERSION`. Equal-version rebuilds require the release tag to
resolve to the same commit. Record the resolved version, HEAD, merge base and
tag snapshot; coordinate concurrent release numbers. Make build/multica, LAN
and Desktop entrypoints must use the same result. Validate macOS packaging and
URL consumers for the `+up.<sha>` suffix on their target platforms.

Candidate preparation and candidate-branch publication do not constitute
acceptance or production deployment. The shared `zh-tw` replacement remains
gated on review and the authorized expected remote OID; verify tests and
release artifacts before any separately authorized service or data change.

### November 14, 2026 integration candidate (HYC-101)

Pin upstream to `013be7700bb44fe835ded79b96bb07c0b13cdf19` (v0.9.0 plus
three commits). Replay all 49 Taiwan commits from
`250ecacf4ab17a4bdaa7bde3a3cec2ed14ce15bb..cacb97a74a6cc5f8cf17329730e7d4cff1ee3d2f`.
Derive the package version with `deriveVersion` from
`scripts/zh-tw-version.mjs`, then verify the strict CLI resolver with
`MULTICA_UPSTREAM_REF=013be7700bb44fe835ded79b96bb07c0b13cdf19 node
scripts/zh-tw-version.mjs --json`. The first candidate resolves to
`0.9.0-zh-tw.1+up.013be77`; do not copy that value into a future release.
Keep upstream's requester attribution, Amp configuration and Codex GC changes
when resolving Taiwan copy; the removed `MULTICA_THEME_STORE` switch stays removed.
This upstream range adds no migrations. Preserve the published Taiwan migration
stems and use the existing backup/restore deployment procedure for later rollout.

The web download page reads server-side `MULTICA_DOWNLOAD_REPO` at runtime
(`owner/repo`, default `hyc5566/multica`). The default fork filters `zh-tw-v`
tags; an overridden repository exposes its non-draft, non-prerelease releases.
The newest release with any recognized App or CLI asset wins, even when it
only has one platform. Never combine files from different releases or fill
an API failure with the historical static mirror. All-releases and installer
links follow the same configured repository; `GITHUB_TOKEN` remains server-only.

The self-hosted web UI offers only the Apple Silicon Mac App (DMG or ZIP)
and retains the actual CLI/daemon archive list. The bootstrap command uses
`https://10.1.24.90:45671/downloads/selfhost/install.sh`, deployed from
`scripts/install-selfhost.sh`. It installs the checksum-pinned Linux amd64
CLI into a new prefix only; it never replaces an existing launcher, config,
or daemon and does not publish to the App update channel. The CLI remains at
its own published version when a Web-only build receives a newer version.

Deploy `docs/selfhost-guideline.md` as `selfhost/guideline.md` in the existing
Web public downloads directory bind, together with `selfhost/install.sh` and
the verified public `selfhost/s90-ca.crt`. The exact files are served by Web,
not the Caddy `/downloads/latest/*` or versioned asset routes. The fixed
guideline URL can be updated atomically in that directory without rebuilding
Web; preserve a backup and compare the HTTP response hash. Web sends
`Cache-Control: no-store` and Markdown's UTF-8 content type. Existing App
channel assets and `latest.json` are independent and remain untouched.
The guideline's update procedure does not authorize any machine update.

Keep Mac ZIP-only download support and the separate CLI/daemon archive list.
Recognized CLI filenames are `multica-cli[-daemon]-<version>-<os>-<arch>`
(`darwin`/`linux` tar.gz or `windows` zip; `amd64`/`arm64`). Download entries
come from the actual release asset list; no Windows, Intel Mac or Linux ARM
file is implied by a Mac arm64 or Linux amd64 release. Full App-channel and
GitHub Release publication remain separate authorization steps.

### November 7, 2026 integration candidate (HYCLV-481)

The candidate rebuilds the cumulative Taiwan layers from
`d681658b19e04de67794e3346fbdd38e416db5e7` on upstream
`a9434451e1c7c5a72798e0b65fdfb769a9249dab` (0.8.1). Replaying the
111 historical Taiwan commits repeats obsolete translation conflicts; instead,
reconcile the cumulative three-way delta by customization layer. Shared branch
history remains unchanged until the candidate is reviewed and its replacement
is explicitly authorized.

- Keep upstream's workflow/status validation, runtime access and daemon token
  ownership, task cleanup confirmation, live usage accumulation, multi-window
  Desktop, conversation starter editor location, and shared icon exports.
  Taiwan auth recovery must not retry cancelled or cleanup-unconfirmed tasks.
- Keep explicit profile/issue description saves, quota snapshots/checkpoints,
  the board layout preference, LAN trust and isolated Desktop identity. Attach
  quota controls to the new upstream page/header structure rather than restoring
  retired layouts. Do not restore the deleted onboarding bootstrap shim.
- Upstream now supports `zh-Hant` and `es`. Accept a stored `zh-Hans` as
  Taiwan Chinese and load `zh-Hant` for it, preserve both new supported locales, and translate Taiwan
  feature keys for every locale. HTML language maps must include the full locale
  catalog. Resolve operator installer settings through the upstream setup-target
  readiness contract; missing configuration must not fall back to Cloud setup.
- Keep the exact upstream dependency resolutions. Moving Desktop runtime
  dependencies between manifest sections does not justify upgrading unrelated
  peers. Stamp `main.buildCommit` in both bundled and container CLI builds.
- Electron 44 requires macOS 13; retain that floor in the Taiwan builder config.
  Build all release components from the same clean commit with Go 1.27.3 or later.
- Preserve the published Taiwan migrations 451–462 byte-for-byte. The 42 new
  upstream pairs are 573–616 excluding 580 and 609. An isolated old-image
  database upgrades its ledger from 610 to 652 entries; fresh installation,
  existing fixture contents, and a pre-upgrade dump restore are checked separately.

This is **not a same-schema deployment**. Migration 585 backfills workflow
ownership, 588 changes daemon-token authorization, 584 down may refuse existing
targetless quick actions, and several down migrations drop newly collected data.
Do not use the same-schema handoff tool or automatic down migrations for rollback.
Prepare a write-stop window, verified pre-migration database/upload backups,
matching old images/configuration, and an explicit restore decision before
changing production data. Candidate preparation does not authorize those changes.

Resolve locale conflicts semantically:

- preserve the newest upstream JSON shape, keys, interpolation variables, and
  product meaning;
- retain existing natural Taiwan wording when the source meaning is unchanged;
- translate newly added or materially changed values into Taiwan Traditional
  Chinese;
- never restore keys or code paths deleted upstream;
- run JSON parsing, conflict-marker checks, focused i18n tests, typecheck, and
  build checks before deployment.

If the rebase is no longer economical, create a fresh `zh-tw` from the updated
`main` and replay the customization layers above as atomic commits. The old
branch is a reference, not an authority over the new upstream schema.

## Feature and release workflow

Create local features from the integration branch:

```bash
git switch zh-tw
git switch -c feature/<short-name>
```

After implementation and review, open a PR targeting `zh-tw`. Following merge,
build the server/CLI and macOS client from the resulting `zh-tw` commit. Record
the source commit, artifact checksum, target host, installed path, service or
LaunchAgent identity, and rollback artifact in the deployment record.

## Deployment boundaries

### Chat per-run usage (HYCLV-27)

Chat message list and pagination endpoints hydrate each assistant reply with
its task's `usage` and `quota_checkpoints` after session authorization.
Reuse `hydrateAgentTaskUsage` for batched provider/model token rows and
`summarizeTaskUsage` for totals, including input, output, cache read and cache
write tokens. Missing usage stays unknown rather than zero.
`ChatTaskQuota` in shared Views renders token details alongside the existing
account-level quota comparison. Chat completion already refetches message
queries; session quota summaries also need their detail query invalidated.
Session detail also exposes chronological `task_usage` entries so the summary
reuses `ChatTaskQuota`, including runs with missing usage or checkpoints.
Antigravity task/chat checkpoint projections select only the recorded
`requested_model`: exact IDs first, then Gemini effort variants' advertised
`-tiered` bucket (marked shared). Missing identities produce no model window;
do not guess from equal percentages. Shared account observations stay intact.

The Antigravity adapter requests `--output-format stream-json`. As of upstream
`24e200dca` in the integration baseline above, preserve its DONE-step usage
aggregation, deduplicated by step index; use terminal usage only as the fallback
when step usage is unavailable. Resumed terminal results can include prior
conversation totals. Map the provider's input/output/cache buckets directly;
do not subtract cache reads or add thinking again. Stream only agent-response
text, preserve structured failure/trailing-network handling, and retain the
Taiwan activity signal for textless step updates and the `--input-format` guard.
The older Taiwan terminal-only/input-minus-cache parser is superseded. Its
replacement is covered by the upstream Antigravity tests and Taiwan activity
and custom-argument assertions, without running an authenticated agent.
Earlier plain-text daemon runs have no persisted token usage and cannot be
backfilled from quota percentages. Server and Web/Desktop must also be updated;
there is no new dependency or database migration.

- Linux server binaries and the running development/self-host environment are
  separate from the Apple-Silicon desktop artifact.
- The desktop app bundles its matching `multica` CLI/daemon binary; keep their
  source commit identical.
- Stage M2 artifacts in `~/hyc-workspace/multica-zh-tw` before installation.
- Keep service definitions under the user's home-backed deployment tree and
  expose them through explicit symlinks only when the host's service manager
  requires a conventional location.
- Never overwrite a running deployment without first recording its executable,
  process identity, version, and rollback path.

### Taiwan coordinated App updates (HYC-26)

Rebuild the Desktop updater, bundled CLI coordinator, persistent daemon claim
gate, process attestations and release packager together. The contract is in
[unified updating](unified-update.zh-tw.md). An old UI-only helper cannot safely
replace a coordinated transaction.

- Only packaged macOS arm64 Taiwan releases use this channel. Keep the
  verified HTTPS origin, immutable asset URLs, bounded download size, SHA-256,
  bundle ID/version and codesign checks. Ad-hoc signing verifies integrity;
  publisher trust still comes from the approved HTTPS channel and hashes.
- Preserve the existing update preferences and scheduling: startup after 30
  seconds, then every 24 hours; manual checks remain available. An explicit
  restart or ordinary quit may install. Minimization and focus loss may not.
- Before exchange, bind the App, CLI entry and running daemon to the accepted
  ledger. Block new claims and drain in-flight work. The coordinator outlives
  the old App and owns the journal, gate and atomic bundle exchange.
- Verify the candidate's actual executable, full commit, original daemon,
  profile, Server identity, workspace/runtime set and three new heartbeat
  cycles while the gate remains held. Opening a window alone is insufficient.
- Resume claims only after those checks. Wait for a successful task receipt
  before accepting and cleaning older managed assets. Missing receipts remain
  pending; cleanup errors must not report complete success.
- Restore the full previous bundle and its CLI/daemon pairing on a verified
  failure. Never move a live unknown App or signal a replacement PID. An
  uncertain gate-release outcome requires recovery without a blind stop.
- First adoption from a daemon without a gate uses its separate approved
  inventory and process hashes. It does not stop the central Server or invent
  old build metadata. Preserve the actual old installation and record that
  interrupted or missed work must be re-driven by the user.

The channel publishes `coordinated_desktop` and leaves legacy `desktop` empty.
Old clients must first complete the explicit adoption transaction. Do not
remove fail-closed installation protection until the real adapter and failure
recovery tests pass. Fixtures and cross-builds do not establish macOS installed
update, login, restart, task delivery or rollback acceptance.

### Managed artifact retention

The installed transaction ledger identifies current and immediate previous by
actual update order. Same-version runs do not rotate them; initial adoption has
no invented predecessor. Keep recovery assets until every acceptance check
passes. Only then remove older ledger-owned program assets after rechecking
their paths and hashes. Never delete state, profiles, workspaces, settings,
credentials or unowned files. Release archives and historical issue evidence
are separate from installed program retention and are not pruned by a build.

Use `stage-latest.mjs` and `publish-latest.sh` as described in
[the publishing procedure](getting-started-publishing.zh-tw.md). Publish the
page, operation guide, fixed updater and checksums together; switch the channel
last. Keep automatic-update URLs immutable. Verify HTTPS, Markdown charset,
download hashes and a protocol-aware App receiving latest after publication.

# 介面用語與入口語系（HYCLV-64）

繁中介面中的 agent 一律保留英文 `Agent`，列表標題可用 `Agents`；不翻成「智能體」「智慧體」「助理」或「代理」。此規則包含 Web／Desktop 共用 locale、入口頁、內建上手引導、CLI 顯示文案及分支內相關說明文件；網路 proxy 的「代理」與使用者自行命名的內容不在替換範圍。

未儲存語系偏好的 Web 新訪客預設繁體中文；明確選擇英文等既有語系時保留 cookie 偏好。入口頁和登入頁透過 `apps/web/lib/locale-routing.ts` 共用這項決策。已儲存的 `zh-Hans` 偏好會載入 `zh-Hant` 的繁中資源，不更動 API／資料庫語系 enum。重建時檢查首頁、登入頁、導航與 Agent 頁，並核對翻譯 key 和插值不變。

## Uniform board layout layer (HYCLV-43)

To rebuild this optional Taiwan-edition UI feature on a fresh upstream:

1. Add `boardLayout: "compact" | "default"` (default: `"default"`) and its setter
   to `packages/core/issues/stores/view-store.ts`. Persist it through the existing
   view-store partializer; restore missing or invalid values as `"default"`.
   The existing surface registry isolates the preference by workspace and view.
2. Keep the shared width mapping in that store: compact 220px, default 280px.
   220px is the compact preset's lower bound; there is no per-column resizing.
3. Add the two pressed-state buttons under Display in `issues-header.tsx`, only
   for board and swimlane. Localize `display.layout_*` in all four issue bundles;
   the Taiwan overlay (`zh-tw/additions.json`) reads `版面`, `緊緻`, `預設`.
4. Use the width in `board-column.tsx`, the board drag overlay (subtract 24px for
   existing column/card padding), and `swimlane-view.tsx` (grid, track and overlay).
   Keep all columns equal, even when grouping by assignee/project/property.

This changes only shared Web/Desktop presentation. It does not change table/list
widths, server data, filters, migrations or deployment configuration. The hidden
columns panel is a separate control and keeps its existing width. Revert the
feature commit to remove it; stale persisted layout values are harmless to older
clients. Validate with the layout/store, board interaction and swimlane suites,
locale parity, and `pnpm typecheck`. Before release, visually check long titles,
large counts, horizontal scrolling and drag/drop at both widths.

## Movable chat launcher (HYCLV-162)

The floating chat launcher can be dragged with a finger or mouse to avoid
covering the issue comment send button. A 6px movement threshold preserves taps;
releasing a drag does not open chat. Focused arrow keys move it by 24px, and Home
restores the bottom-right corner. Chat window placement is unchanged.

Rebuild this layer after localization from the HYCLV-162 base
`e26c9f821644672501bfded8397077eecc660a15`: preserve the shared
`packages/views/chat/components/use-chat-fab-position.ts` hook, its wiring in
`chat-fab.tsx`, the `fab.move_hint` locale keys, and the `fabPosition` slice in
`packages/core/chat/store.ts`. This layer needs no new dependencies or backend
changes. If upstream adds its own movable launcher, compare its tap suppression,
keyboard access, resize bounds, and persistence before retaining this layer.

The client preference `multica:chat:fabPosition` uses the existing StorageAdapter
and stores normalized x/y travel fractions globally per client. It is independent
of workspace/server data. CSS derives the available travel area from the existing
launcher size/inset tokens, so container resizing keeps the button inside its
bounds. Invalid preferences fall back to the default corner. An old build ignores
this key; rollback requires no data migration. Web and Desktop share the UI;
the native mobile app is outside this change.

Verify with `pnpm --filter @multica/core exec vitest run chat/store.test.ts`,
`pnpm --filter @multica/views exec vitest run chat/components/use-chat-fab-position.test.tsx`,
and the core/views typecheck scripts. Also check drag-versus-tap in a browser,
reload persistence, resized containers, and iPhone Safari with the software
keyboard visible before production acceptance. Build through the existing Web
or Desktop scripts and use the Server handoff runbook for an authorized release;
this feature does not authorize deployment.

## HYCLV-202：任務側邊面板與 artifacts 用語

用語現由 `packages/views/locales/zh-tw/` 疊加層維護，範圍包含 `issues.json` 的 PR 顯示、`pr_automation`、
`execution_log`、`runs_timeline`、`wakeups`、`deliverables`，以及 `editor.json`
的附件預覽。產物名稱統一為小寫 `artifacts`；Run 使用「執行」，時間線使用
「時間軸」，Agent 保留英文。額度觀測與 CSV 匯出的 20 個缺漏 key 也須保留。
此修改只影響 Web／Desktop 共用字串，不改 API、資料庫或執行行為。

重建時按語意翻譯新增 key，不直接覆蓋整份舊 locale。OpenCC 只作草稿：
「檢查通過」不能變成「檢查透過」，Agent 前後留空格，檔案表格使用列／欄，
插值變數與 `_other` 規則維持原樣。同步更新既有元件測試中的文字預期。
檢查右側 PR、喚醒、artifacts 清單，並點開時間軸及附件預覽；全 locale parity
仍有其他既存缺漏時應記錄基底比較，不將其宣稱通過。

Desktop 桌面權限的原始碼調查與待驗證條件見
[Desktop 資料夾權限調查](desktop-permissions.zh-tw.md)。

### 繁中版 CI 契約維護

下載頁的本版更新簡介由 `scripts/lan-release/render-download-page.sh` 讀取同版
`RELEASE-NOTES.md` 的第一個正文段落，與 `latest.json` 的版本一起產生。
每版發行說明必須提供簡短正文（可先放 Markdown 標題）；缺少正文時停止產生，
不能在模板留下固定的舊版簡介。發布驗證除了版本、下載連結與 checksum，
也要核對正式 `/download` 顯示的簡介符合本版變更。以
`node --test scripts/lan-release/stage-latest.test.mjs` 驗證連續兩版的簡介更新與安全輸出。

CI 的 push／PR base 同時涵蓋 `main` 和 `zh-tw`，繁中修正以獨立分支對
`zh-tw` 開 PR。維持既有 gate，不以跳過測試或移除 CI 工作來處理失敗。

- 翻譯新的共用功能時，要完成目前支援語系的 key 與插值對應；
  附帶功能新增的 EN key 也需同步法文、日文、韓文與繁中資源。
- 上游已更新設定頁的文案與插值時，EN 既有值沿用目前上游，避免用舊字典
  覆蓋新值。退休 key 先檢查目前 source 引用再刪，不刪仍在使用的繁中功能。
- locale parity 與 MCP contract tests 須通過，不能把缺少翻譯填英文作為修復。
- Go middleware 簽章改動，也要同步 `agentintegration` tag 下的測試呼叫；
  `go vet -race -tags agentintegration ./...` 可驗證編譯契約而不執行真實 agent。
- 新增 schema／quota models 後使用鎖定版本 `make sqlc` 重新產生；再次產生
  不應有 diff。生成步驟不必連到正式資料庫，可用 `ENV_FILE=/dev/null`。
