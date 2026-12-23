# Contango patches on upstream multica

Every change our fork carries on top of upstream `multica-ai/multica`, one entry per patch.
Read this before each rebase onto a new upstream tag: for every entry, check the upstream release
notes for the same fix and drop the patch when its "Drop when" holds.

**Base:** upstream `v0.17.1` (rebased 2026-12-23 from `v0.15.0`, one commit per patch; see
"Last rebase"). Branch `contango/main`. Upgrade runbook: [UPGRADE.md](UPGRADE.md).

Commits are named by subject, not hash: hashes change on every rebase. Find one with
`git log --oneline v0.17.1..contango/main --grep '(contango patch N)'`.

## Rules

- **Prefer upstream (owner 2026-12-04).** Our code exists only because upstream lacked the feature. When upstream ships
  it, move onto upstream's version and keep only the delta it lacks, never a parallel system. Same for our tooling
  outside the fork. Ask the owner only when adopting upstream changes live behaviour.
- Since the v0.14.1 rebase each patch is ONE commit, subject `<type>(<area>): <what> (contango patch N)`.
- Every fork commit's subject ends in `(contango patch N)`, so `git log --grep '(contango'` lists them.
- A new patch gets an entry here in the same PR.
- Fork migrations keep their own filenames. Migration versions are the whole filename stem
  (`564_push_device`), so ours can share a number with upstream's. A fork migration that has run in
  production can never be dropped, only followed by a new migration.

## Rebase checklist

1. `git fetch upstream --tags`, read the release notes since the base above.
2. Go through each entry below: is it fixed or replaced upstream? Drop it, or note the overlap.
3. Start a new `contango/rebase-<tag>` branch at the tag and port each patch as one commit
   (`git cherry-pick -n` of the patch's commit, resolve, commit with the same subject); record the conflicts
   in "Last rebase".
4. Lockfile: resolve with upstream's, then regenerate under the 4-day release age. Put
   `minimumReleaseAge: 5760` (and, only for packages upstream itself pinned and we don't ship, a
   `minimumReleaseAgeExclude` list) in `pnpm-workspace.yaml` temporarily — list settings don't work as
   `--config` flags — run `pnpm install --lockfile-only`, revert the yaml, and check that
   `pnpm install --frozen-lockfile` passes. Stop the rebase if pnpm errors; don't commit upstream's
   lockfile as-is, it lacks our mobile packages.
5. `go test ./...` against a scratch Postgres — a clean rebase can still break our tests; also migrate a DB at the old `contango/main` schema up
   to the new one (the production path).
6. Update **Base** and "Last rebase" here.

## Patches

### 0. Fork docs and image workflows

- **What:** this folder, the workflows that build our images, and a retry around `go mod download` in the Dockerfile
  (the proxy dropped a zip, 2026-11-02).
- **The `ee` code is in our builds since v0.15.0.** Before that we left it out (`-tags oss`, no `registerEE()`),
  because its placeholder licence granted no rights. The v0.15.0 licence (`server/ee/LICENSE`, `packages/ee/LICENSE`)
  allows use within one organization at no cost. It does not allow offering it to third parties as a hosted service,
  and whoever distributes it must ship its licence file, which upstream's Dockerfiles and desktop build already do.
  Read both files again at each upgrade.
- **Touches:** `Dockerfile` (the retry); `.github/workflows/contango-{backend,web}-image.yml`.
- **Drop when:** never; drop the retry if upstream adds one.
- **v0.17.1 port:** Ported as one commit from the patch-0 commits and the drop notes of 8, 20, 42 and 44. `server/ee/LICENSE` and `packages/ee/LICENSE` are unchanged from v0.15.0, so the `ee` code stays in our builds. The `ee` build now also brings `secretscan` (comment secret scanning, default notify mode; owner: keep it).

### 1. iOS push notifications (server + mobile)

- **What:** native APNs push for inbox items and chat replies. `push_device` table,
  `POST/DELETE /api/push/devices`, APNs token-auth client, dispatcher that follows the desktop
  notification preferences (`system_notifications`; chat replies also `chat_replies`); skips devices
  silent for 30 days and IM-channel chats. Push text: ticket id + what happened, issue title as
  subtitle (CTG-823). Mobile registers, routes taps (once per tap across workspace switches), syncs
  the badge. Inert unless `MULTICA_APNS_*` is set.
- **Commit:** `feat(push): iOS push notifications for inbox items and chat replies (contango patch 1)`.
- **Touches:** `server/internal/push/*` (ours), `server/cmd/server/{main,router}.go`,
  `server/internal/handler/push_device.go`, `account_deletion_cleanup.go` (one call),
  `server/pkg/db/queries/push_device.sql`, `apps/mobile/*`,
  `apps/mobile/package.json` (`expo-application`, `expo-notifications`), `pnpm-lock.yaml`; tests
  `cmd/server/contango_push_device_routes_test.go`, `handler/contango_push_device_account_deletion_test.go`,
  one entry each in upstream's `private_project_routes_test.go` and `workspace_delete_manifest_test.go`.
- **Migrations:** `564_push_device`, `565_push_device_token_index`, `566_push_device_user_index`
  (applied in production; permanent). Upstream also uses 564–566, so
  `server/internal/migrations/migrations_lint_test.go` exempts these stems (`contangoMigrationStems`,
  added in this commit) from `TestMigrationNumericPrefixesAreUnique`. Number new fork migrations after
  upstream's highest (813 at v0.15.0, so ≥ 814) to avoid adding to that list.
- **Also carries:** `docs/contango/push-rollout.md` (the backend image workflow moved to patch 0).
- **Upstream status:** none as of v0.14.1 (no APNs or device push). Upstream's snoozed rows publish
  `inbox:snoozed`, not `inbox:new`, so a snoozed notification is not pushed.
- **v0.14.1 port:** `/api/push/devices` routes take upstream's `RequireHumanActor` (a run's task token
  authenticates as its owner and must not register or remove the owner's phone); a chat reply push
  honours the new `chat_replies` preference like desktop's banner; upstream's account deletion
  (MUL-10578) now also deletes the account's push devices (`DeletePushDevicesByUser`).
- **Drop when:** upstream ships mobile push. Then migrate our `push_device` rows or drop the table
  in a new migration.
- **v0.17.1 port:** settings screen import next to upstream's handoff-fold and steer/queue toggles. Push text for upstream's `agent_question` ("<actor> asked you" / "Waiting for your answer") and `issue_snoozed` ("Snooze reminder") added with 39's mapping (owner decision, v0.17.0). A push carries a comment's text before any secret-scan redaction.

### 2. Saved issue views on mobile

- **What:** the mobile Issues tab shows "All" plus the workspace's saved views (web order, server-side
  filters via `POST /api/issues/table/rows`), collapsible status sections remembered per view; view
  pins open the Issues tab; More→Issues retired.
- **Commit:** `feat(mobile): saved issue views on the Issues tab (contango patch 2)`.
- **Touches:** `apps/mobile/app/(app)/[workspace]/(tabs)/my-issues.tsx` (rewritten),
  `apps/mobile/data/*`, `apps/mobile/lib/view-table-query.ts`, `packages/core` view-bar prefs
  (`issue-views/view-bar-prefs.ts`).
- **Upstream status:** none as of v0.14.1 (mobile still has the fixed Assigned/Created/Agents scopes).
- **v0.14.1 port:** upstream's `buildMyIssuesFilter` change (MUL-3806: "Created" = `created_by_user_id`,
  issues you asked an agent to create) lives in the deleted scope code, so the view mapping now sends a
  view's `relationFilters` as `relations` (the server applies the same requester rule). It also learned
  the saved-view conditions upstream added since v0.8.1: `dateFilter` (MUL-10472, presets resolved
  against the viewer's day), `agentIdleFilter` (MUL-7703, `idle_only`) and `dueDateFilters`
  (`due_dates` + `today`). "Agent running" and "unread" need client-held id sets and stay web-only.
- **Drop when:** upstream mobile shows saved views.

### 3. Mobile export-compliance declaration

- **What:** `ITSAppUsesNonExemptEncryption = false`, so each TestFlight build skips the export
  compliance question.
- **Commit:** `chore(mobile): declare exempt-only encryption (contango patch 3)`.
- **Touches:** `apps/mobile/app.config.ts` (`ios.config.usesNonExemptEncryption`).
- **Upstream status:** none as of v0.14.1. **Drop when:** upstream declares it in `app.config.ts`.

### 4. An agent's answer to a human who named it does not wake the squad leader (CTG-839)

- **What:** an untagged agent reply under a live human comment that mentions that agent no longer
  falls back to waking the squad's leader (assigned or guest squad). Narrow on purpose:
  worker→leader replies under a comment that did not name the worker still wake the leader. Members in
  `MULTICA_BOT_USER_IDS` (comma-separated UUIDs, e.g. a bot account that posts automated PR prompts) count as
  automation, not people, so an agent's reply to their post still wakes the leader.
- **Commit:** `fix(server): an agent's answer to a human who named it does not wake the squad leader
  (contango patch 4)`.
- **Touches:** `server/internal/handler/comment.go` (one guard in `computeCommentAgentTriggers`),
  `contango_bot_members.go`, `contango_agent_reply_to_member_test.go`.
- **Config:** `MULTICA_BOT_USER_IDS` in the backend env.
- **Upstream status:** as of v0.14.1 upstream rebuilt the agent fallback (guest-squad leader fallback
  GH-8301, direct member-handoff mode MUL-9986, agents who mention people still fall back MUL-9436) but
  still has no "answering the human who named me" exemption and no bot members.
- **v0.14.1 port:** the guard sits first in the `actorType != "member"` block, before
  `routeGuestSquadLeaderFallback`. In direct handoff mode such an answer records no squad handoff and
  wakes nobody; any other reply naming no next owner still goes back to the leader (tested in
  `TestDirectHandoffMemberAnswerToHumanWhoNamedIt`). Upstream deleted
  `shouldEnqueueSquadLeaderOnReplyForTest` (MUL-9128), so our test file defines it.
- **Drop when:** upstream stops the squad-leader fallback for replies to a human who addressed the
  agent, and has a notion of bot members.

### 5. @mentions in a completion-fallback comment start their targets (CTG-281)

- **What:** when a run posts nothing itself, completion posts its final output as a comment. That
  comment skipped the create-time trigger path, so its @agent / @squad mentions woke nobody. `TaskService.FallbackCommentPosted` now dispatches them with the same
  guards as a posted comment. An untagged final message still starts nobody.
- **Commit:** `fix(server): explicit @mentions in a run's completion-fallback comment start their
  targets (contango patch 5)`.
- **Touches:** `server/internal/handler/daemon.go` (`dispatchFallbackCommentMentions`), `handler.go`
  (wiring line next to `taskSvc.PRSnapshotsEnabled`), `server/internal/service/task.go` (`TaskService`
  field; `createAgentComment` returns the comment), `contango_fallback_mentions_test.go`.
- **Upstream status:** not fixed as of v0.14.1 (`createAgentComment` still returns nothing and the
  fallback skips the trigger path).
- **v0.14.1 port:** the dispatch passes a `squadHandoffPlan` and calls `recordSquadHandoffs`, so in
  upstream's direct handoff mode (MUL-9986) a member's fallback handoff is recorded and round-limited
  like a posted comment's (`TestFallbackCommentDirectHandoffIsRecorded`).
- **Drop when:** upstream's fallback comment goes through the mention trigger path.
- **v0.17.1 port:** clean merge, but `enqueueCommentAgentTriggers` now takes a `commentDeliverySource` (upstream's comment delivery obligations): the fallback passes the run's agent as actor and the originator, so its mentions also get an obligation.

### 6. PR review and comment webhooks refresh the PR snapshot

- **What:** `pull_request_review`, `pull_request_review_comment`, `pull_request_review_thread` and
  `issue_comment` on a PR enqueue the same snapshot refresh as CI events. That bumps the PR row's
  `updated_at`, which our PR-watching ops job uses to see approvals and comments within a minute.
- **Commit:** `feat(server): review and PR-comment webhooks trigger the PR snapshot refresh
  (contango patch 6)`.
- **Touches:** `server/internal/handler/github.go` (one `case` plus two functions at the end),
  `github_review_event_test.go`. Needs those events enabled on the GitHub App.
- **Upstream status:** as of v0.14.1 upstream still ignores review/comment events; its periodic sweep
  (4b3be67ea) adds refreshes of its own. Ported without changes.
- **v0.15.0 port:** uses upstream's new `EnqueueIfConsumed`, so a review or comment refreshes only a PR that is linked
  to an issue or watched by a chat wakeup, like upstream's CI events.
- **Drop when:** upstream refreshes on review events.
- **v0.17.1 port:** upstream 233e259972 writes the PR row only when the refreshed snapshot changed, and a comment changes nothing it stores, so the review/comment event now bumps the rows at its address itself (`TouchGitHubPRRowsByAddress`, in `github_review.sql`) before enqueueing the refresh (owner decision, v0.17.0). Test `TestReviewEventBumpsPRRow`.

### 7. Refuse a wakeup that waits for the run creating it

- **What:** wakeup capture ignores the registering run's own events, so an event wakeup filtered on
  that run could only fire at expiry (its timeout). It
  is now rejected with `ErrWakeupInput` and a reason.
- **Commit:** `fix(server): refuse a wakeup that waits for the run creating it (contango patch 7)`.
- **Touches:** `server/internal/service/issue_wakeup.go` (`save`), `issue_wakeup_test.go`.
- **Upstream status:** not covered as of v0.14.1. d0b587eed (a run's own events leave a once-rule
  waiting) is related but still accepts a wait on the run's own events. Ported without changes.
- **Drop when:** upstream rejects it, or lets a run's own completion satisfy the wakeup.

### 9. Dependency graph on upstream blockers (patches 9 + 10 merged at v0.14.1)

- **What:** since v0.14.1 issue dependencies are upstream's issue blockers (MUL-8860, `issue_blocker`;
  owner decision 2026-12-04). The fork keeps only the workspace dependency graph: page
  `/{slug}/dependencies` (a row at the bottom of the Work panel, web and desktop) drawing every issue on a
  blocker edge as a layered left-to-right graph, blockers on the left, coloured by status, the "Critical
  path" number property as a badge and nodes at 3 or more outlined; filters hide done/cancelled (on by
  default) and show only the critical path; stage waits are dashed. Read-only. Server:
  `GET /api/issues/dependency-graph` returns `{nodes, edges}` in one call, read from
  `effective_issue_blocker` (manual edges, and sub-issue stage waits between neighbouring stages only).
  Nodes carry `id, identifier, number, title, status, critical_path` (the workspace property named
  "Critical path"); edges are `{from: blocker, to: waiting issue, via: "manual" | "stage"}`. Issues in a
  private project the caller cannot see are dropped with their edges, and a node is listed only with a
  visible edge.
- **What changed for users, agents and scripts at v0.14.1:**
  - Removed fork API: `GET/POST /api/issues/{id}/dependencies`, `DELETE /api/issues/{id}/dependencies/{blockerId}`,
    the `blocks` field on issues, the `dependency_added` / `dependency_removed` activities (upstream writes
    no activity for blocker edits; its `issue:updated` event carries `blockers_changed`).
  - `blocked_by` on issue responses is now upstream's: `[{id, identifier, title, status, via, closed}]`
    (no `number`; `via` is `manual` or `stage`; closed blockers are listed with `closed: true`), plus
    `blocked_count` (open blockers, including ones the caller cannot see). `GET /api/issues/{id}` also
    returns `blocking` (the issues waiting on it). Edges are written through `blocked_by` /
    `remove_blocked_by` (arrays of issue UUIDs) on `POST /api/issues` and `PUT /api/issues/{id}`;
    `GET /api/issues?blocked=true` lists issues still waiting.
  - CLI (upstream's, identifiers or UUIDs):
    `multica issue dependency list X` → `multica issue get X` (JSON `blocked_by`, `blocked_count`, `blocking`);
    `multica issue dependency add X --blocked-by Y` → `multica issue update X --blocked-by Y` (repeatable;
    also on `issue create`);
    `multica issue dependency remove X --blocked-by Y` → `multica issue update X --remove-blocked-by Y`;
    issues still waiting: `multica issue list --blocked`.
  - Behaviour: an issue with an open blocker (manual, or an earlier sub-issue stage) gets no agent run
    until every blocker is done or cancelled; then upstream's `blockers_done` system wakeup starts the
    assignee's run (owner OK'd). Upstream refuses edges between a parent and its descendants and cycles
    through stages (400; the fork answered a cycle with 409).
  - SQL: `issue_dependency` is frozen (kept, nothing reads or writes it). Read `issue_blocker`
    (`issue_id` waits on `blocker_issue_id`, `created_by_type/id`, `created_at`) or the view
    `effective_issue_blocker` (adds stage waits, column `via`); `issue_has_open_blockers(ws, issue)` is
    the run gate.
  - Web UI: upstream's Relations section in the issue sidebar, the blocked marker on cards and rows and
    the "Blocked" filter replace our "Blocked by"/"Blocks" sidebar sections and pills.
- **Commit:** `feat(issues): dependency graph on upstream issue blockers; copy issue_dependency edges
  (contango patch 9)`.
- **Touches:** ours: `server/pkg/db/queries/contango_dependency_graph.sql` (+ generated),
  `server/internal/handler/contango_dependency_graph{,_test}.go`,
  `server/cmd/migrate/contango_issue_dependency_to_blocker_test.go`, `packages/views/dependencies/`,
  `apps/web/app/[workspaceSlug]/(dashboard)/dependencies/`. Upstream files: `server/cmd/server/router.go`
  (one route), `server/cmd/migrate/main.go` (593 in `concurrentIndexCleanups`),
  `server/internal/migrations/migrations_lint_test.go` (593 exemption),
  `server/internal/handler/reserved_slugs.json` + generated `packages/core/paths/reserved-slugs.ts`,
  `packages/core/types/api.ts`, `packages/core/api/{schemas,client,schema.test}.ts`,
  `packages/core/issues/queries.ts`, `packages/core/paths/{paths,route-icons,tab-subject,spaces,consistency.test}.ts`,
  `packages/core/diagnostics/diagnostic-context.ts`, `packages/views/layout/{route-icon-components.tsx,panels/work-panel.tsx}`,
  the workspace-paths mocks in `packages/views/layout/global-shortcuts.*.test.tsx`,
  `packages/views/search/use-root-model.ts`, `packages/views/editor/utils/link-handler.ts`,
  `packages/views/package.json`, `packages/views/locales/*/{issues,layout}.json` (every locale),
  `apps/web/proxy.ts`, `apps/desktop/src/renderer/src/routes.tsx`. The web image workflow lives in patch 0.
- **Migrations:** `593_issue_dependency_edge_unique` (unique index on `issue_dependency(issue_id,
  depends_on_issue_id, type)`; ran in production, kept; upstream also uses 593, so it is in
  `contangoMigrationStems`). The table itself is upstream's `001_init`.
  `779_issue_dependency_to_blocker` copies every edge into `issue_blocker`: `blocked_by` rows as
  (issue_id waits on depends_on_issue_id), `blocks` rows reversed, `related` ignored; both issues must
  exist in the same workspace; `created_by` is the actor of the edge's last `dependency_added` activity,
  else the waiting issue's creator; `created_at` that activity's time. Edges are inserted one by one with
  ON CONFLICT DO NOTHING: an edge upstream's rules refuse (parent/descendant, cycle through stages) is
  skipped and named in a `migration report` log line, so the upgrade never fails on one. Upstream's insert
  trigger arms the `blockers_done` wakeup of every issue that still has an open blocker, the same as an
  API write. Down is a no-op (copied rows are not tagged and may have been edited since; rolling back past
  743 drops `issue_blocker`).
- **Upstream status:** v0.14.1 has issue blockers, API, CLI and UI (MUL-8860) but no workspace graph.
- **Drop when:** upstream ships a dependency graph view.

### 11. Desktop build for macOS (own app id, push, update feed)

- **What:** a signed, notarized arm64 desktop app with its own app id, APNs push (registration after
  login, click routing, one banner per event), our server's web links opening in the app, and a
  generic update feed on our server, and a per-browser web setting that hands workspace links to the
  app (`multica://open?path=`). Server accepts macOS push devices (`/api/push/devices` keeps patch 1's
  human-only guard). Build and release steps: `docs/contango/desktop-release.md`.
- **Commit:** `feat(desktop): fork macOS build with push, update feed and link handoff (contango patch 11)`.
- **Touches:** ours: `apps/desktop/scripts/contango-{build,publish}*`,
  `apps/desktop/build/entitlements.contango.template.plist`,
  `apps/web/platform/desktop-handoff{,.test}.ts`,
  `apps/web/components/{desktop-handoff,open-in-desktop-setting}{,.test}.tsx`,
  `apps/desktop/native/push-click/**` (N-API addon reporting APNs notification clicks),
  `apps/desktop/src/main/{push,push-click,web-link}{,.test}.ts`, `apps/desktop/scripts/push-click-smoke.mjs`,
  `apps/desktop/src/renderer/src/components/desktop-push-bridge{,.test}.tsx`,
  `apps/desktop/src/renderer/src/platform/open-external-target{,.test}.ts`.
  Upstream files: `apps/desktop/src/main/index.ts` (push registration and click wiring, `open?path=`
  and http(s) link handling), `notification-gate{,.test}.ts`, `updater.ts` (contango channel),
  `src/shared/{runtime-config{,.test},main-renderer-messages}.ts`, `src/preload/index{,.d}.ts`,
  `src/renderer/src/{App.tsx,env.d.ts}`, `src/renderer/src/components/desktop-layout{,.test,.workspace-gate.test}.tsx`,
  `electron.vite.config.ts` (build-time server URL and app id), `electron-builder.yml` (`!native/**`),
  `apps/desktop/package.json` (`contango:build`, `node-gyp: catalog:`), `pnpm-workspace.yaml`
  (catalog `node-gyp`), `pnpm-lock.yaml`, web handoff wiring
  (`apps/web/app/[workspaceSlug]/{layout,layout.test,(dashboard)/settings/page}.tsx`,
  `packages/views/settings/components/settings-page.tsx` (doc comment),
  `packages/views/locales/*/settings.json` `desktop.open_in_app`, every locale),
  `packages/core` (`api/client{,.test}.ts` push device API, `auth/store{,.test}.ts` +
  `platform/{core-provider.tsx,types.ts}` `beforeLogout` hook), `server/internal/handler/push_device{,_test}.go`.
- **Migrations:** `594_push_device_platform_macos` (adds `macos` to the platform check; ran in
  production). Upstream also uses 594, so it is in `contangoMigrationStems` (`migrations_lint_test.go`).
- **Upstream status:** none as of v0.14.1 (no APNs; updates from GitHub releases). Upstream added
  `multica://open/issue?url=` and `multica://open/chat?url=` and a web "Open in desktop" action.
- **v0.14.1 port:** our `multica://open?path=` shares the `open` host with upstream's new links; the
  app routes by pathname (`isOpenPathLink`: ours has none), so both work. Push clicks on chat replies
  now go through upstream's `inbox:open` payload with `chatSessionId` (upstream's own banner routing)
  instead of our `route:open` chat path; `route:open` stays for link handoffs and http(s) links.
  `node-gyp` goes through the dependency catalog. `contango-build.mjs` now follows upstream's
  per-target packaging (7d5af76dc): electron-vite build, then the darwin/arm64 CLI into
  `resources/bin/` (the build refuses without it, so the build Mac needs Go) and the voice engine with
  `--required`. Our entitlements template gained upstream's `com.apple.security.device.audio-input`
  (voice input); a test keeps the template a superset of `entitlements.mac.plist`. The build script's
  tests run under vitest (they used `node:test`, which vitest counted as no tests).
- **Drop when:** upstream ships desktop push and a first-party macOS distribution.
- **v0.17.1 port:** `desktop-layout.tsx` imports onto upstream's `UpdatePrompt*` split; `node-gyp` sits next to upstream's new `pinyin-pro` in the catalog; lockfile regenerated (see Last rebase).

### 12. Download page offers the fork's desktop build (opt-in)

- **What:** when the web server has `MULTICA_DESKTOP_FEED_URL` (runtime env, absolute feed base),
  `/download` offers the macOS DMG and version read from `<base>/contango-mac.yml` instead of
  upstream's GitHub release, and the Help menu's and account menu's "Desktop app" links point at
  `/download`. Feed failure or unset env keeps upstream behaviour. Only bare `.dmg` file names under
  the base are accepted; the page then shows only that Mac build (no platform list, CLI section or
  upstream release links). Optional `MULTICA_DESKTOP_FEED_DIR` reads the yml from a mounted copy of
  the feed directory instead of over HTTP (for a web container that cannot reach the feed host); links stay
  under the URL.
- **Commit:** `feat(web): download page offers the fork's desktop build when configured (contango patch 12)`.
- **Touches:** ours: `apps/web/features/landing/utils/desktop-feed{,.test}.ts`,
  `apps/web/features/landing/components/download/hero.test.tsx`. Upstream files:
  `apps/web/features/landing/utils/github-release{,.test}.ts` (`forkOnly`, feed first),
  `apps/web/app/(landing)/download/download-client.tsx`, `apps/web/features/landing/components/download/hero.tsx`,
  `apps/web/app/layout.tsx`, `apps/web/components/web-providers.tsx`, `packages/core/config/index.ts`
  (`desktopDownloadUrl`), `packages/views/layout/help-launcher{,.test}.tsx`,
  `packages/views/layout/account-menu.tsx`.
- **Upstream status:** none as of v0.14.1: the homepage relaunch rewrote `/download` (hero with every
  platform, CLI section, download-started screen) and `DOWNLOAD_URL` is a constant in
  `packages/views/layout/help-links.ts` (absolute multica.ai). The download source is not configurable.
- **v0.14.1 port:** re-implemented on the new page: the feed result carries upstream's new `sizes`
  field (empty), the hero hides its platform list and "What's new" link in fork mode, and the page
  hides the CLI section. The Help/account-menu links keep reading `desktopDownloadUrl` from the config
  store, falling back to upstream's constant. The homepage hero uses the same release, so it offers our
  DMG to Mac visitors in fork mode.
- **Drop when:** upstream offers a configurable download source.
- **v0.17.1 port:** `account-menu.tsx`: upstream now imports `useConfigStore` itself; our `downloadUrl` line sits beside upstream's theme gating.

### 13. Daemon owner allowlist

- **What:** with `MULTICA_DAEMON_ALLOWED_EMAILS` set (comma-separated, backend env), every
  `/api/daemon/*` request whose authenticated owner isn't on the list gets 403, so only those
  accounts can register, heartbeat or claim with a runtime. People can't bring their own desktop
  daemon. Unset or empty keeps upstream behaviour. Decisions are cached per user until restart.
- **Commit:** `feat(server): only allowlisted accounts may run a daemon (contango patch 13)`.
- **Touches:** ours: `server/internal/middleware/daemon_owner_allowlist{,_test}.go`. Upstream file:
  `server/cmd/server/router.go` (one `r.Use` in the `/api/daemon` route, after `DaemonAuth`).
- **Upstream status:** v0.13 added `ACCESS_ALLOWED_EMAILS` (ad746a6aa), which restricts who may use
  the whole instance, not who may run a daemon, so it does not replace this (owner decision
  2026-12-04: keep ours). v0.14.1 dropped `DaemonAuth`'s `cloudPATVerifier` argument; we take
  upstream's signature.
- **Drop when:** upstream can restrict who registers runtimes in a workspace.

### 14. Smart inbox: signals API and the flagged smart view

- **What:** generic "signal" inbox entries raised by an external feeder (an ops job
  outside this repo), and a Smart view of the Inbox tab on web and desktop. Spec and contract:
  [SMART-INBOX.md](SMART-INBOX.md). Inbox type `signal`, `details` = `{key, group, summary,
  actions, rank}`. `POST /api/inbox/signals` (upsert by workspace + recipient + key, push on
  create and on re-raise) and `POST /api/inbox/signals/resolve` (archive, no push; optional
  `archive_related` also archives the recipient's other entries on the signal's issue); workspace
  owner/admin, human credentials only (PAT/JWT; agent task tokens refused). Flag:
  `MULTICA_SMART_INBOX_EMAILS` (backend env, comma-separated); recipients not on it get 204 and
  nothing is stored. `/api/me` gains `smart_inbox` for the current user; for a flagged user Smart is
  the default view (the toggle's choice is remembered on the device, `?smart-inbox=0|1` picks it).
  New realtime event `inbox:updated` for silent changes. Per-group push preferences `signal_<group>`
  (default on, `fyi` off).
- **Commit:** `feat(inbox): smart inbox signals API and Smart view of the Inbox tab (contango patch 14)`.
- **Touches:** ours: `server/internal/handler/inbox_signal{,_test}.go`,
  `server/pkg/db/queries/inbox_signal.sql` (+ generated), `packages/core/inbox/smart{,.test}.ts`,
  `packages/core/inbox/smart-fold{,.test}.ts`, `packages/core/inbox/smart-filter-store{,.test}.ts`,
  `packages/core/inbox/smart-view-store.ts`,
  `packages/views/inbox/components/{smart-inbox,smart-inbox-list,smart-dashboard{,.test},use-smart-inbox}.tsx|ts`.
  Upstream files: `server/internal/inbox/registry.go` (`signal` registered, group "" = always
  delivered), `server/cmd/server/{router,listeners}.go`, `server/cmd/migrate/main.go` (concurrent-index
  cleanup entry), `server/internal/handler/{handler,auth,notification_preference}.go`,
  `server/internal/push/{dispatcher,text}.go` (+ tests), `server/pkg/protocol/events.go`,
  `server/pkg/db/queries/{inbox,inbox_archive}.sql` (archived group representative skips signals;
  + `inbox_archive_test.go`), `packages/core/{types/inbox,types/workspace,types/events,api/schemas}.ts`,
  `packages/core/package.json` (exports), `packages/core/inbox/{group,filters}.ts` (`inboxGroupRow`: a
  group shows its newest non-signal row, + `queries.test.ts`),
  `packages/views/inbox/components/{inbox-actor,inbox-detail-label,inbox-list-item,inbox-page,use-filtered-inbox-rows}.tsx|ts`
  (+ tests), `packages/views/layout/panels/inbox-section{,.test}.tsx` (section headings and header
  controls in the Work panel), `packages/views/locales/*/inbox.json`,
  `apps/mobile/components/inbox/detail-label.tsx` + `apps/mobile/locales/*/inbox.json` (the type's label).
- **Migrations:** `607_inbox_signal_key_index` (unique partial expression index on
  `inbox_item (workspace_id, recipient_id, details->>'key') WHERE type = 'signal' AND
  details->>'resolved_at' IS NULL`). Upstream also has `607_inbox_item_section`; ours is in
  `contangoMigrationStems`.
- **Upstream status:** none as of v0.14.1 (no external-notification API). Upstream rewrote the inbox
  (Work panel list, Inbox/Snoozed/Archived tabs, snooze, auto-archive, a 2,000-row cap, auto-advance,
  `inbox.Deliver` + type registry); Smart is now a view inside upstream's Inbox tab, not a parallel
  inbox.
- **v0.14.1 port (owner 2026-12-04):**
  - A new signal is written through `inbox.Deliver` (type check, private-project eligibility, snooze
    join); the handler announces it itself (`inbox:new` to push, `inbox:updated` silent, or
    `inbox:snoozed` when it joined a snooze on its issue, which never pushes). A recipient outside the
    issue's private project gets nothing (204). Resolve and `archive_related` clear a snooze like every
    upstream archive path. A concurrent insert of the same key fails on the 607 index and retries as
    an update.
  - Upstream behaviours now apply to signals: done issues archive them, the recipient's own actions
    on the issue archive them per their auto-archive settings, the trimmer keeps the newest 2,000 rows,
    snooze hides them. The feeder's next upsert of an archived, unresolved signal stays quiet (as
    before); only a re-raise brings it back.
  - Rows are keyed like every Inbox row (`issue_id ?? id`): Smart is ONE row per card. A card with
    an action signal shows its newest action signal with every other entry folded in (other signals
    on the card are listed as briefs in the detail); a card without one shows Classic's row. So
    selection, the kept open row, the issue's inbox bar, J/K and auto-advance are upstream's. The old
    signal-own-id row key is gone.
  - Desktop: the Work panel's Inbox section lists Smart's sections (each section's first row carries
    the heading: label, count, top reason, Mark read / Archive all), with the group filter and the
    Smart/Classic toggle in its header. The Inbox page shows the open card with its signal briefs
    above the thread; with nothing open it shows the dashboard (Do this first, counters, squad
    health) above upstream's empty state. Phones: the page lists the sections with the compact
    dashboard on top; the separate single-column Smart page and its own detail are gone (upstream's
    list → detail flow). Snoozed and Archived are upstream's tabs, unchanged.
  - Not ported: the e2e specs `e2e/smart-inbox{,-desktop}.spec.ts` (written for the old two-pane
    layout), the wider remembered Smart list pane (the list is the Work panel's).
- **Drop when:** upstream ships an external-notification API with per-entry actions; until then
  permanent (the index may have run in production).
- **v0.17.1 port:** `inbox_archive_test.go` keeps both new tests. `archive_related` still archives every non-signal entry on the issue, an open `agent_question` included (upstream's own archive keeps questions); rare while 30's hold-back keeps agents off question cards.

### 15. GitHub pull request reviews are stored

- **What:** the `pull_request_review` webhook (submitted / edited / dismissed) upserts the review
  into `github_pull_request_review` on every mirrored row of its PR (one per workspace bound to the
  installation): reviewer login and type (User/Bot), state (APPROVED / CHANGES_REQUESTED /
  COMMENTED / DISMISSED), commit, submitted time. Pending reviews are not stored. A dismissal is
  final: a late or replayed delivery never revives it. The PR snapshot refresh (which every
  `pull_request` opened/synchronize/reopened event, CI event and review event already enqueues)
  also lists the PR's reviews (`GET /repos/{o}/{r}/pulls/{n}/reviews`, one extra Pull-requests read
  per refresh) and upserts them in the same head-guarded write, so PRs that had reviews before this
  patch are backfilled on their next refresh; a failed reviews call skips only the reviews. Nothing
  new in the UI or API yet.
- **Commit:** `feat(server): store GitHub pull request reviews (contango patch 15)`.
- **Touches:** ours: `server/internal/integrations/ghsnapshot/reviews{,_db_test}.go`,
  `server/pkg/db/queries/github_review.sql` (+ generated), `server/internal/handler/github_review_test.go`.
  Upstream files: `server/internal/handler/github.go` (event switch + handler),
  `server/internal/integrations/ghsnapshot/{snapshot,refresh}.go` (+ `rest_snapshot_test.go`),
  `server/pkg/db/queries/{workspace,workspace_delete}.sql` (cleanup; the table has no FK),
  `server/internal/handler/workspace_delete_manifest_test.go`, `server/cmd/migrate/main.go`.
- **Migrations:** `608_github_pull_request_review` (table, no PK/FK like
  `github_pull_request_check_run`) and `609_github_pull_request_review_unique_index` (unique
  `(pull_request_id, github_review_id)`, CONCURRENTLY; also serves per-PR lookups). Upstream also has `608_task_usage_credits`; ours is in
  `contangoMigrationStems` (upstream skipped 609). The review id is
  unique per mirrored PR row, not globally, because one installation can feed several workspaces.
- **GitHub App:** needs the **Pull request review** event (already required by patch 6) and
  **Pull requests: Read** (already granted). No new permission.
- **Upstream status:** none as of v0.14.1 (it records review events only as a metrics label).
- **v0.14.1 port:** clean apart from the concurrent-index cleanup map; `608_github_pull_request_review`
  joins `contangoMigrationStems` in this commit.
- **Drop when:** upstream mirrors reviews.
- **v0.17.1 port:** clean merge that did not compile: `applySnapshot` returns an `applyOutcome` since 233e259972. `UpsertReviews` moved above the unchanged early return, so a refresh whose checks and mergeability match the stored snapshot still records a new review; the DB test covers it.

### 16. Issue origin from a comment via the CLI (`--from-comment`, `set-source`)

- **What:** agents can record where a card came from. `multica issue create --from-comment <uuid>`
  (`POST /api/issues` with `source_comment_id`) and `multica issue set-source <issue> --from-comment
  <uuid> [--force]` (`POST /api/issues/{id}/source-context`) capture upstream's source-context
  snapshot from any comment in the workspace without making the card a sub-issue. Agent callers stamp
  `origin_task_id`. See [ISSUE-ORIGIN.md](ISSUE-ORIGIN.md).
- **Commit:** `feat(issues): record an issue's origin from a comment via the CLI (contango patch 16)`.
- **Touches:** ours: `server/internal/handler/issue_source_link{,_test}.go`,
  `server/internal/service/source_context_link.go`, `server/cmd/multica/cmd_issue_source_test.go`,
  `docs/contango/ISSUE-ORIGIN.md`. Upstream files: `server/internal/handler/issue.go`
  (`CreateIssueRequest.source_comment_id`, wiring in `CreateIssue`), `server/internal/service/issue.go`
  (the source lock/verify block moved verbatim into `lockAndVerifySourceContext`; new
  `IssueCreateParams.SourceContextOriginTaskID`), `server/cmd/server/router.go` (one route),
  `server/cmd/multica/cmd_issue.go` (flag + command), `cmd_issue_test.go` (test flag),
  `packages/views/issues/components/issue-detail{,.test}.tsx`: upstream assumed the source issue is
  the parent; now the badge takes the parent role only when `source_issue.id == parent_issue_id`, and
  the ordinary parent line stays otherwise.
- **Migrations:** none.
- **Upstream status:** none as of v0.14.1 (upstream only captures from the UI comment-to-sub-issue flow).
- **v0.14.1 port:** `CreateIssueRequest` carries upstream's `blocked_by` / `pr_auto_complete_disabled`
  next to `source_comment_id`, and the create response is upstream's `CreateIssueResponse`. The source
  detail and status category now take upstream's hidden-project set. Both entry points load the
  comment's issue and the target through upstream's private-project loaders, so a comment or issue in
  a private project the caller is not in is 404 (`TestSourceFromPrivateProjectCommentIsNotFound`; the
  route also passes `TestEveryRouteByProjectObjectIDHidesPrivateProjects`). `issue create` keeps
  upstream's `--blocked-by` and `--stage` help next to `--from-comment`.
- **Drop when:** upstream lets the API/CLI record a source without parenting.
- **Long threads (`contango/issue-origin-2`):** a `set-source` on a long
  thread was refused "source context too large". The CLI paths already used upstream's
  general limits (1 MiB of snapshot text, 100 / 500 MiB of attachments, 256 comments), not the 64 KiB
  agent-prompt limit, so one of those tripped. They now fit instead of refusing
  (`service.BuildSourceContextToFit` / `ReduceSourceContextToFit` in
  `server/internal/service/source_context_fit{,_test}.go`): keep the root-to-anchor path and the
  anchor; drop off-path comments oldest first (with their replies), then empty older path comments,
  then leave out the source issue's description and attachments, then the anchor's attachments; refuse
  only when the anchor's own text is over 1 MiB. What was left out is recorded in the snapshot's new
  `truncated` field (omitted when nothing was, so existing digests are unchanged). The write-time
  check and the detail view's change detection reduce the current thread the same way, so a fitted
  capture does not read as changed. Upstream files touched further: `server/internal/service/source_context.go`
  (`Truncated` field, `FitToLimits` on the capture, rows returned with a too-large build),
  `server/internal/handler/source_context.go` (change detection for a fitted capture). The 256-comment
  limit still refuses.
- **System comments (2026-11-03, `contango/issue-origin-3`):** a source thread containing a
  `system` (or `plugin`) comment failed with 500, because the snapshot's author-name lookup only knew
  members and agents. It now never fails: `system` reads "Multica", other types "System", a missing
  member or agent "Unknown" / "Unknown Agent" (upstream file `server/internal/service/source_context.go`).
  The detail view shows a system author as unchanged rather than unavailable, and the source-link
  endpoints log the error detail on failure.
- **v0.17.1 port:** `--from-comment` sits next to upstream's `--no-start` and reworded `--stage` help; `CreateIssueRequest` carries `suppress_run` and `source_comment_id`; the detail page keeps upstream's inline inbox meta above our parent line.

### 17. Working hours notification preference

- **What:** a per-user `work_hours` preference, `"<IANA zone>|<days>|<HH:MM-HH:MM>"` (days a range or comma
  list of Mon..Sun, hours may cross midnight, `""` clears), validated by the server and set from
  Settings > Notifications > Working hours. The ops inbox feeder (outside this repo)
  sends its periodic "asks waiting on you" reminders only inside it; new asks still notify at once.
  Owner 2026-11-04.
- **Commit:** `feat(settings): working hours notification preference (contango patch 17)`.
- **Touches:** ours: `server/internal/handler/work_hours{,_test}.go`,
  `packages/core/notification-preferences/work-hours{,.test}.ts`,
  `packages/views/settings/components/work-hours-setting.tsx`. Upstream files:
  `server/internal/handler/notification_preference.go` (one key in `validNotifGroups`, its own value
  check), `packages/core/types/notification-preference.ts` (`work_hours?: string`),
  `packages/core/package.json` (one export), `packages/views/settings/components/notifications-tab.tsx`
  (one section), `packages/views/locales/*/settings.json` (`notifications.work_hours`).
- **Migrations:** none (a key in the existing preferences JSON).
- **Upstream status:** none as of v0.14.1 (no quiet hours).
- **v0.14.1 port:** the key is validated ahead of upstream's per-group value check
  (`validNotifValue`) and stored through upstream's PATCH merge; the response keeps upstream's
  `inbox.WithDefaults` shape. Upstream's switch patch logic (`notification-preferences/patch.ts`)
  leaves `work_hours` out: it has its own editor and save. The zone picker is upstream's `Select`
  (a native `<select>` put 400 time zones into the Notifications tab's option queries). Strings in all
  9 locales (es, zh-Hant from the v0.8.1 port; ru and pt-BR new).
- **Drop when:** upstream has per-user quiet hours the feeder can read.

### 18. Smart inbox one-tap answers

- **What:** a signal may carry up to 2 `replies` (`{label, content, parent_comment_id}`, content
  ≤ 500, label ≤ 40) next to its link `actions`. A reply has no issue of its own: it can only post on
  the signal's issue, so upserting replies needs `issue_id`, and each `parent_comment_id` must be a
  live comment on that issue. The recipient taps a reply, confirms ("Post “agree” on CTG-123?"), and
  the client calls `POST /api/inbox/{id}/signal-reply` `{index, content}` (human credentials only).
  The server checks the item is the caller's own unresolved signal and the reply at `index` still has
  that `content` (else 404 / 409), then runs the ordinary `CreateComment` handler on the same request,
  so the comment is the caller's own (auth, permissions, mentions, notifications, agent triggers as if
  typed), and archives the signal issue-wide for the caller (not resolved: the feeder resolves it when
  the ask closes, and its updates keep an archived signal quiet). Web: the reply is the row's primary
  action and the first buttons of the signal brief. A separate field, not a new kind in `actions`:
  older clients' parser drops the whole `actions` list on an entry without a `url`, and they now just
  never see replies. Mobile renders them since patch 21. Owner 2026-11-06. Spec: [SMART-INBOX.md](SMART-INBOX.md).
- **Commit:** `feat(inbox): one-tap answers on smart inbox signals (contango patch 18)`.
- **Touches:** ours: `server/internal/handler/inbox_signal_reply{,_test}.go`,
  `packages/views/inbox/components/signal-reply-button{,.test}.tsx`; patch 14 files:
  `server/internal/handler/inbox_signal.go`, `packages/core/inbox/smart{,.test}.ts`,
  `packages/views/inbox/components/smart-inbox{,.test}.tsx`. Upstream files: `server/cmd/server/router.go`
  (one route), `packages/core/api/client.ts` (`replyToInboxSignal`), `packages/core/inbox/mutations.ts`
  (`useReplyToSignal`), `packages/views/locales/*/inbox.json` (`smart.reply`).
- **Migrations:** none (a key in the signal's `details`).
- **Upstream status:** none as of v0.14.1.
- **v0.14.1 port:** the reply still runs upstream's `CreateComment` on the same request, which now
  also claims the `Idempotency-Key` and auto-archives the caller's rows per their settings; both are
  kept. The web client sends one key per confirm step, so a retried Post posts once
  (`TestInboxSignalReplyIsIdempotent`). The route passes upstream's inbox owner gate and
  private-project walks (`RequireHumanActor`, `loadInboxItemForUser`). The response is schema-parsed
  (`InboxSignalReplyResponseSchema`) and the toasts ride on the request promise (the reply archives
  the signal, which can unmount the button). On web the replies are in the signal brief above the
  card's thread (first one primary); rows no longer carry a primary action button (rows are
  upstream's). Strings in all 9 locales (ru, pt-BR new; zh-Hans uses straight quotes per upstream's
  copy rules).
- **Drop when:** with patch 14.

### 21. Smart inbox signals on iOS

- **What:** the iOS app renders smart-inbox signals, so the smart inbox can be on for every member on
  every client (owner 2026-11-07). First a fix: mobile's inbox schema typed `details` as
  `Record<string, string>`, so one signal (arrays and an object in its details) failed the whole
  `GET /api/inbox` parse and flagged users saw an empty inbox; `details` values are now unchecked,
  like web. Then, for users with `smart_inbox` on `/api/me`: the list is Smart's phone layout (one row
  per card with the card's entries folded into its action signal, sections ranked by core's
  `buildSmartSections`); a signal row shows the system mark, title, summary and wait; tapping it opens
  a brief in the inbox sheet (body as plain text, one-tap replies with a native confirm calling
  `POST /api/inbox/{id}/signal-reply`, link actions with card links opened in-app, Open card,
  Archive); a signal push opens that brief. Classic grouping shows a card's newest non-signal entry,
  as web. Not ported: the dashboard, group filter, toggle and per-minute re-rank. Spec:
  [SMART-INBOX.md](SMART-INBOX.md) "iOS".
- **Commit:** `feat(mobile): smart inbox signals on iOS (contango patch 21)`.
- **Touches:** ours: `apps/mobile/lib/smart-inbox{,.test}.ts`,
  `apps/mobile/components/inbox/signal-detail.tsx`. Upstream files: `apps/mobile/data/schemas.ts`
  (`details`), `apps/mobile/data/api{,.test}.ts` (`replyToInboxSignal`),
  `apps/mobile/data/mutations/inbox{,.test}.ts` (`useReplyToSignal`),
  `apps/mobile/data/inbox-schema.test.ts`, `apps/mobile/lib/inbox-display{,.test}.ts` (dedup shows the
  newest non-signal entry; signal target), `apps/mobile/lib/push-routing{,.test}.ts`,
  `apps/mobile/components/inbox/{inbox-row,swipeable-inbox-row,detail-label}.tsx`,
  `apps/mobile/components/inbox/inbox-screen.test.ts`, `apps/mobile/app/(app)/[workspace]/(tabs)/inbox.tsx`,
  `apps/mobile/app/(app)/[workspace]/inbox/[id].tsx`, `apps/mobile/locales/*/inbox.json` (`smart`).
  Reads patch 14/18's `packages/core/inbox/smart.ts`.
- **Migrations:** none.
- **Upstream status:** upstream fixed the blank inbox its own way (`normalizeInboxDetails`:
  scalars stringified, arrays and objects dropped), which would strip a signal's
  `actions`/`replies`/`rank`.
- **v0.14.1 port (owner 2026-12-04):** `details` is normalized per row: a `signal` row keeps its
  details as sent (read through core's `signalDetails`), every other row gets upstream's
  normalizer. Mobile's grouping is upstream's core `groupInboxItemsByIssue`, which now shows a card's
  newest non-signal row (patch 14's `inboxGroupRow`). The Smart fold is no longer re-implemented:
  `lib/smart-inbox.ts` calls core's pure `buildSmartRows` (`@multica/core/inbox/smart-fold`, which no
  longer imports Query code), so iOS lists one row per card exactly as web (a fyi signal folds into
  the card's classic row; a second action signal folds into the newest one). A signal opens its
  brief; upstream's notice screens (`isInboxNotice`) are unchanged. The inbox list also refetches on
  `inbox:updated` (silent signal changes). Strings in en, zh-Hans (straight quotes) and zh-Hant, the
  mobile locale set. Not done: the reply sends no `Idempotency-Key` (one native confirm, no retry).
- **Drop when:** with patch 14.

### 22. Autopilot ops jobs (no agent)

- **What:** a third autopilot `execution_mode`, `job`, so a schedule can fire without waking an
  agent (owner 2026-11-07: every scheduled thing, agent autopilots and the timer-driven ops scripts,
  on the autopilot page). A job autopilot has a `job_name` (`^[a-z0-9][a-z0-9-]{0,63}$`) and no
  assignee. Firing (schedule or Run now) records a `pending` `autopilot_run` and nothing else: no
  issue, task, wakeup, agent or quota; overlap with a pending/running run is recorded `skipped`
  (`already_active`), a run unclaimed for 10 minutes becomes `expired` (server sweep every minute,
  plus inline on fire/list/claim). The ops runner (outside this repo) uses
  `GET /api/autopilot/job-runs?status=pending`, `POST /api/autopilot/job-runs/{id}/claim` (atomic,
  409 on a second claim) and `POST /api/autopilot/job-runs/{id}/finish` (`succeeded|failed`,
  `exit_code`, `output_tail` ≤ 8 KiB); human credentials only (agent task tokens 403). Creating, changing, scheduling, firing or archiving a job autopilot is human-only too (`autopilotJobHumanOnly`): `job_name` selects a privileged ops command. The server
  never runs commands: the runner maps `job_name` to its own fixed command list. CLI:
  `multica autopilot job-runs list|claim|finish`, `autopilot create/update --mode job --job-name`
  (`--execution-mode` alias). UI: "Ops job (no agent)" mode with a job-name field; list and detail
  show the job name, last run, next run, and per run status, duration, exit code and a collapsible
  monospace output tail. Spec and runner contract: [AUTOPILOT-JOBS.md](AUTOPILOT-JOBS.md).
- **Commit:** `feat(autopilots): ops jobs, an execution mode that fires without an agent (contango patch 22)`.
- **Touches:** ours: `server/internal/service/autopilot_job{,_test}.go`,
  `server/internal/handler/autopilot_job{,_test}.go`, `server/cmd/server/autopilot_job_expirer.go`,
  `server/cmd/server/autopilot_ops_job_test.go`, `server/pkg/db/queries/autopilot_job.sql` (+ generated),
  `server/cmd/multica/cmd_autopilot_job{,_test}.go`,
  `packages/views/autopilots/components/job-run-row{,.test}.tsx`,
  `packages/views/autopilots/components/autopilot-dialog.job.test.tsx`. Upstream files:
  `server/internal/service/autopilot.go` (job branch at the top of `dispatchAutopilot` and in
  `DispatchAutopilotForPlan`; `shouldSkipDispatch` skips jobs on other paths; `job_name` in the rule
  version summary), `server/internal/handler/autopilot.go` (create/update validation, `job_name` and
  run fields in responses, webhook trigger refused on a job, execution_mode validated on update),
  `server/pkg/db/queries/autopilot.sql` (`CreateAutopilot`/`UpdateAutopilot`: `job_name`,
  `clear_assignee`), `server/cmd/server/{router,main}.go`, `server/cmd/migrate/main.go`
  (concurrent-index cleanup entry), `server/cmd/multica/cmd_autopilot{,_test}.go` (mode flag,
  `pending` counts as started), `packages/core/{types/autopilot,api/schemas,api/client}.ts`
  (+ `schemas.test.ts`; the run list is now schema-parsed),
  `packages/views/autopilots/components/{autopilot-dialog,autopilot-detail-page,autopilots-page,run-now-toast}.tsx`
  (+ `autopilots-page.test.tsx`, `run-now-toast.test.ts`), `packages/views/locales/*/autopilots.json`,
  `CLI_AND_DAEMON.md` (ops jobs section).
- **Migrations:** `617_autopilot_job` (`autopilot.job_name`; `execution_mode` check gains `job`;
  `assignee_id` drops NOT NULL, replaced by `autopilot_job_shape_check`: a job has a valid
  `job_name` and no assignee, other modes an assignee and no `job_name`; `autopilot_run` status
  check gains `pending` and `expired`; `autopilot_run.started_at`, `exit_code`, `output_tail`) and
  `618_autopilot_run_job_active_index` (partial `(autopilot_id, triggered_at) WHERE status IN
  ('pending','running')`, CONCURRENTLY). Upstream later took 617 and 618 too, so both stems are in
  `contangoMigrationStems`. The down migration deletes job autopilots (they cannot exist under the old schema).
- **Upstream status:** none as of v0.14.1 (upstream added squad assignees, run-quota metering,
  request idempotency keys, the archived-project refusal and private-project guards; no agentless
  mode).
- **v0.14.1 port:** the job branch is still the first thing `dispatchAutopilot` and
  `DispatchAutopilotForPlan` do, so a job fire never reaches the admission gate or
  `createAutopilotRunWithQuota` (no quota reserved, metered or not); a webhook on a job autopilot is
  admitted as skipped by `shouldSkipDispatch` before any reservation. A job "Run now" stores the
  request's `Idempotency-Key` in upstream's `autopilot_run.idempotency_key`, so a retried request
  returns the first run (`TestAutopilotJobRunNowIsIdempotent`); schedule fires keep the
  (trigger, planned_at) dedupe; the runner's claim/finish update by run id and never touch the key.
  `autopilot.sql.go` regenerated with sqlc. The job-runs list, claim and finish hide runs of an
  autopilot in a private project the caller is not in (route walk entry `job-runs/{runId}`,
  `TestAutopilotJobRunsHidePrivateProjects`). CLI: `create --mode job` refuses `--agent`, `--squad`
  and `--squad-id`; other modes take upstream's squad flags. The dialog's edit sends only changed
  fields (upstream) and always `execution_mode` + `job_name` for a job. No upstream query joins on
  `autopilot.assignee_id`, so job autopilots stay listed. Strings in all 9 locales (ru, pt-BR new).
- **Drop when:** upstream has autopilots that fire without an agent; until then permanent (the
  migrations will have run in production).
- **v0.17.1 port:** `CreateAutopilot` is upstream's `INSERT ... SELECT` with the workspace fence and `target_chat_session_id`, plus `job_name`. Mode checks accept `chat_turn` and `job`; `shouldSkipDispatch` checks job, then upstream's chat_turn target. `InsertAutopilotJobRun` takes upstream's FOR KEY SHARE on the trigger (no FK since 906). **Migration `960_contango_autopilot_job_mode`** (owner decision 2): upstream's 960 rebuilds `autopilot_execution_mode_check` without `'job'` and 961 validates it, which fails on our job autopilots; our file sorts between them and re-adds the check with `'job'` NOT VALID, so 961 validates the fork's set. Its stem shares upstream's 960 on purpose (lint exemption). Its down is a no-op; upstream's 960 down then drops `'job'` again, so a database rolled back below 960 needs 617's check re-added (or the pre-upgrade dump).

### 23. Passive issue properties

- **What:** property names on `MULTICA_PASSIVE_PROPERTIES` (server env, comma-separated,
  case-insensitive, matched by property name in each workspace) never count as issue activity:
  setting or unsetting one of their values (`PUT`/`DELETE /api/issues/{id}/properties/{propertyId}`,
  so `multica issue property set|unset` and the web) leaves `issue.updated_at` and
  `issue.last_activity_at` as they were. The value is still stored, `revision` still bumps and
  `issue.properties_changed` is still published, so boards show it live. Non-passive properties bump
  as before; the single-property API writes one property per call; a bulk edit writes each property with its own
  flag (issue create sets properties on a new row; issue update takes none). Property writes write no
  activity-log entry either way. Empty env = upstream behaviour. Why: an ops job writes a "Waiting on" text
  property on in-flight cards each minute it changes, and stall checks and settle timers read those
  two columns (owner 2026-11-07). Not covered: an agent's `issue.properties_changed` event wakeup
  subscription (migration 520 trigger) still fires on a passive change.
- **Commit:** `feat(server): passive issue properties never bump issue activity (contango patch 23)`.
- **Touches:** ours: `server/internal/handler/passive_property{,_test}.go`. Upstream files:
  `server/pkg/db/queries/issue_property.sql` (`passive` arg on `SetIssuePropertyValue` and
  `DeleteIssuePropertyValue`; + generated), `server/internal/handler/property.go` and
  `server/internal/handler/issue_batch.go` (pass it from the definition name),
  `server/internal/handler/handler.go` (`PassiveProperties` field, read at start).
- **Migrations:** none.
- **Upstream status:** none as of v0.14.1.
- **v0.14.1 port:** upstream's bulk edit (`server/internal/handler/issue_batch.go`, `POST
  /api/issues/batch-update`) also writes property values; its plan now carries each property's
  passive flag into `SetIssuePropertyValue` / `DeleteIssuePropertyValue`, so a batch edit of "Waiting
  on" leaves the activity columns alone too (`TestPassivePropertyBatchEditDoesNotBumpActivity`). A
  batch that also changes issue fields still bumps through those fields. Generated code regenerated.
- **Drop when:** upstream lets a property opt out of issue activity.

### 25. "Waiting on" line in the agent activity indicator

- **What:** `IssueAgentActivityIndicator` shows the issue's "Waiting on" custom property as the last step of its
  ladder: running or queued task, then future wakeups, then paused wakeup, and only when all three are absent (and
  loaded) the line. It sits in the indicator's slot with the wake label's look and `max-w-36` truncation, full text on
  hover. Any wake or paused wakeup hides it, even if it says something different. A line starting with `⚠` uses the
  warning colour and icon. Opt-in through the `waitingOnProperties` prop, passed only by board cards (board and
  swimlane views) and list rows; Inbox, table and every other use are unchanged. The property is found by name in the
  workspace's property list, and values arrive live through the existing `issue_properties:changed` handling. Why: at
  a glance, why a card has nothing happening, without repeating Multica's own indicator (owner 2026-11-08). The ops
  job that writes the value lives outside this repo.
- **Commit:** `feat(views): "Waiting on" line as the activity indicator's last fallback (contango patch 25)`.
- **Touches:** ours: `packages/views/issues/components/issue-waiting-on{,.test}.tsx`. Upstream files:
  `packages/views/issues/components/issue-agent-activity-indicator.tsx` (prop, `isPending` flags, the fallback),
  `packages/views/issues/components/board-card.tsx`, `packages/views/issues/components/list-row.tsx` (pass the prop).
- **Migrations:** none.
- **Upstream status:** none as of v0.14.1.
- **v0.14.1 port:** clean apart from the call sites. Upstream's `blockers_done` system wakeups are
  wakeups, so a card held on open blockers shows the wakeup and hides the line (expected). The test
  mocks follow upstream's list row (`parity`, `issueRouteRef`).
- **Drop when:** upstream shows a chosen custom property on idle cards, or the "Waiting on" job goes away.

### 26. Pull request wake conditions: head, approved, ready

- **What:** `multica issue wakeup create --until-pr` (and the `pull_request` condition's `event`) also takes `head`,
  `approved` and `ready`. `head`: a linked PR's head differs from the head recorded when the rule was created; the
  starting heads live in `condition_state` (`pr:<id>@<sha>,...`), a push advances them, so `--mode continuous` fires per
  push, and a PR linked later starts from its first seen head (linking is not a push). `approved`: a `User` review in
  `github_pull_request_review` is APPROVED at the PR's current head, each reviewer counted by their latest verdict on
  that head (their later change request replaces it, dismissed reviews never count, as on GitHub). `ready`: the PR's
  stored `state` is `open` or `merged`, i.e. it left draft (the webhook mirror already derives `draft` from the payload,
  so no new column). `head` and `ready` also cover self-hosted PRs; `approved` is GitHub only (reviews are stored only
  there; shown as a `last_error` diagnostic). All three read columns the webhooks write, so unlike `checks`/`conflicts`
  they need no snapshot client. Like every PR condition they are checked by the wakeup scheduler (about every 30s)
  against stored rows; nothing calls GitHub. `--expires-in` / `--on-timeout wake` work as for any condition rule. Why:
  fewer timed "wake at" rules (owner 2026-11-08). Web and desktop show the real labels (`cond`/`wait` strings in all
  locales); the create form still offers only the older three.
- **Commit:** `feat(wakeups): head, approved and ready pull request conditions (contango patch 26)`.
- **Touches:** upstream files: `server/internal/service/issue_wakeup_condition{,_test,_pr_test}.go`,
  `server/cmd/multica/cmd_issue_wakeup{,_test}.go`,
  `server/internal/service/builtin_skills/multica-platform/references/issues.md`,
  `packages/core/api/{schemas.ts,issue-wakeup.test.ts}`, `packages/core/types/issue-wakeup.ts`,
  `packages/views/issues/components/wakeup-{presentation.ts,activity.test.tsx}`, `packages/views/locales/*/issues.json`.
- **Migrations:** none (patch 15's `github_pull_request_review` table).
- **Upstream status:** none as of v0.14.1 (still `checks_finished`, `merged`, `conflicts`).
- **v0.14.1 port:** production code merged clean, including upstream's self-hosted VCS loop. The PR test fixture
  keeps both upstream's `workspace/hasVCS/vcsErr/vcsChecks` and our `reviews`; upstream's
  `TestWakeupConditionPRUnlinkedDiagnostic` also runs `head`, `approved` and `ready` (no snapshot diagnostic, no VCS
  lookup). `wakeup events` lists the new events under upstream's rewritten scope text. pt-BR and ru strings added.
- **Drop when:** upstream adds equivalent PR conditions.

### 27. `multica issue wakeup now`: run an agent on a card immediately

- **What:** `multica issue wakeup now <issue> --agent-id <id> --instruction[-file] ... [--parent <comment>]`
  (`POST /api/issues/{id}/wakeups/now`) replaces the `--kind at --after 1m --mode once` rules our scripts made just to
  start a run. It saves a one-shot rule with `hidden=true` under the same checks as create and dispatches it in the same
  request, so the run is what a fired rule's run is: its own pending slot, the `[WAKEUP]` prompt, joining a run already
  waiting (`outcome: pending`), cancel on close, the claim re-check. A dispatch that fails is retried by the scheduler
  like any due rule. Hidden rules are left out of `ListIssueWakeups`, the workspace list, the summaries and the paused
  list, and write no timeline entries. The run's context carries `wakeup_hidden`, so a new daemon omits the "inspect this
  configuration" line (an older daemon still prints it; `wakeup get` then answers not found). Every hour the server
  removes hidden rules finished for 7 days with no run still able to start and no unprocessed input, along with their
  processed receipts. Finished runs keep the rule's id as plain data: the run labels fall back to "triggered by wakeup".
  Why: most such rules existed only to start a run (owner 2026-11-08).
- **Commit:** `feat(wakeups): wakeup now starts a run with no visible rule (contango patch 27)`.
- **Touches:** ours: `server/internal/service/issue_wakeup_now{,_test}.go`, `server/cmd/server/hidden_wakeup_sweep.go`.
  Upstream files: `server/internal/service/issue_wakeup.go`, `server/internal/handler/{issue_wakeup,issue_wakeup_test,agent}.go`,
  `server/internal/daemon/{types,prompt,wakeup_prompt_test}.go`, `server/cmd/multica/cmd_issue_wakeup{,_test}.go`,
  `server/cmd/server/{main,router}.go`, `server/pkg/db/queries/{wakeup,workspace_wakeup}.sql` (+ generated),
  `server/internal/service/builtin_skills/multica-platform/references/issues.md`,
  `server/internal/migrations/migrations_lint_test.go` (stem exemption).
- **Migrations:** `619_issue_wakeup_hidden` (`ADD COLUMN hidden boolean NOT NULL DEFAULT false`; no rewrite). Upstream
  also uses 619 (`619_workspace_composio_connection_status_idx`); the stem is exempted in the migration lint.
- **Upstream status:** none as of v0.14.1 (upstream's `chat_wakeup` is a separate chat feature; no "run now").
- **v0.14.1 port:** the list queries keep both `NOT w.hidden` and upstream's private-project `hidden_project_ids`
  filter (MUL-8472). The fired-rule task carries upstream's `leaderSquadID`/`UsageSquadID` plus our `wakeup_hidden`.
  The sweeper starts next to upstream's inbox trimmer, environment-log and comment-idempotency sweepers. The route
  sits under `/api/issues/{id}` and loads the issue through `loadIssueForUser`, so upstream's private-project walk
  (`TestEveryRouteByProjectObjectIDHidesPrivateProjects`) covers it (outsiders get 404); a task token acts with
  upstream's lowest-role-behind-the-run identity, as for `wakeups` create.
- **Drop when:** upstream has a first-class "run now" action.
- **v0.17.1 port:** upstream's new `ListWorkspaceWaitingSummaryRows` (sidebar waiting badge) gains `AND NOT w.hidden` in its self arm. `IssueHasActiveWork` still counts a hidden rule waiting to dispatch: it is a run about to start.

### 28. Links to the issue a wakeup is waiting on

- **What:** wherever a wakeup waits on another issue, the issue is one click away (owner 2026-11-08). Board cards and
  list rows are links themselves, so the key inside the wake label and the "Waiting on" line is the same span-as-link
  `IssueDuplicateOfMarker` uses: no nested anchor, it stops the row's click and drag, and honours cmd/middle click
  through `useIntentNavigate`. The hover cards list the same keys as real `AppLink`s; a "Waiting on" line with keys
  now has a hover card (same delays) in place of its `title`, because the label truncates and can cut a key off. In
  the Wakeups section the row's chain icon is the link and the rule's popover names the key; a sub-issue system rule's
  chip popover links its waiting keys. Links use the issue key (`issueRouteRef`), the condition's `issue_id` only when
  the key is unknown; free text links by key, only for the workspace's own prefix. Inbox rows (`hoverCard={false}`)
  stay plain.
- **Commit:** `feat(views): link to the issue a wakeup is waiting on (contango patch 28)`.
- **Touches:** ours: `packages/views/issues/components/wait-issue-links{,.test}.tsx`,
  `packages/views/issues/components/issue-waiting-on{,.test}.tsx`. Upstream files:
  `packages/views/issues/components/issue-agent-activity-indicator.tsx`,
  `packages/views/issues/components/wakeups-section.tsx`, `packages/views/issues/components/system-wakeup-chip{,.test}.tsx`
  (test mock gains `useCurrentWorkspace`).
- **Migrations:** none.
- **Upstream status:** none as of v0.14.1 (system rule popovers still print waiting keys as plain text).
- **v0.14.1 port:** upstream deleted the detail header chip (`issue-wakeup-header-chip.tsx`, sidebar slimmed into
  floating cards), so its "label is a direct link" part is gone with it; the Wakeups section, activity indicator and
  "Waiting on" line keep their links. Upstream rewrote `system-wakeup-row.tsx` into the sub-issue heading's
  `system-wakeup-chip.tsx`; its popover's "waiting on" keys are links there. The Wakeups row is no longer a grid with
  a control column, so the icon link is positioned absolutely over the row's icon. `IssueRef` takes an
  `IssueRouteRef` (upstream's branded route segment) instead of a raw id.
- **Drop when:** upstream links waited-on issues itself.

### 29. Per-run seat and effort overrides

- **What:** `multica issue wakeup now <issue> --agent-id <id> --instruction[-file] ... [--runtime-id <id>] [--model <m>] [--thinking-level <l>]`
  starts one run on another seat, model or effort without touching the agent. The planners' `agent update` +
  `placements.json` + restore moved the agent for about 3 hours, so every other run of it (including merge-gating security
  audits) inherited the change. A request with any of the three flags makes a **pinned** run: the task's `runtime_id` holds
  the seat, and `context.run_override` holds the final model and effort, resolved at request time (flags, else the agent's
  value, the model cleared if it is foreign to the seat). The rule stores the same override in `issue_wakeup.run_override`
  because a dispatch can be deferred to the scheduler.
- **Trust:** a task's runtime is deliberately not trusted (`agent.runtime_id = task.runtime_id`). Pinned runs (`context
  ->'run_override' IS NOT NULL`, written only by the server) pass that fence in the five SQL predicates in `agent.sql`
  (`ClaimAgentTask`, the two `ReclaimStale*`, the two `ListQueuedClaimCandidates*`), `claimTask`'s early check (via
  `HasQueuedPinnedTask`), and both delivery checks in `daemon.go`. The private-runtime owner checks are unchanged; ordinary
  runs on a foreign seat stay refused. Agents can't move seats: the flags are human-credential only (the
  `autopilotJobHumanOnly` pattern, plus the `X-Agent-ID`/`X-Task-ID` identity on a human token), the caller must be able to
  manage the agent, and the target runtime passes `UpdateAgent`'s two checks. A pinned rule can't be retriggered, rearmed
  or updated, so an agent can't reuse the seat.
- **Behaviour:** fresh session (`force_fresh_session`, retries keep the seat and may resume the pinned session). The
  `GetLastTaskSession` lookup leaves pinned sessions out, so a pinned run does not cost the agent its own next resume. The
  re-stamp query skips pinned runs, so failover can't move them. Service tier is cleared on delivery; custom args are left
  as they are, and provider-tied args can misfit another provider.
- **Fail, never substitute:** offline seat or a run of the agent not started yet is refused with 409 and writes nothing;
  a pinned run is never joined to a waiting run and takes no other rule's inputs along (`ListWaitingWakeups`,
  `JoinWaitingWakeups`). Queued then offline: `ExpireStaleQueuedTasks` now also covers pinned wakeup runs (it exempts other
  wakeup runs). Invalid effort is refused at request time: literal value, ACP capability, and per-model from the runtime's
  cached catalog when one exists; a model missing from the catalog passes to the daemon's live check, so a stale catalog
  can't block a real model. The server substitutes model and effort in `buildClaimedTaskResponse`, so no daemon or CLI
  release is needed for the daemon side (the `multica` CLI needs this build for the flags).
- **Off switch:** `MULTICA_RUN_OVERRIDES=0` on the server refuses the flags with 403. Queued pinned runs still run.
- **Touches:** ours: `server/internal/service/issue_wakeup_{now,run_override_test}.go`,
  `server/internal/handler/issue_wakeup_run_override_test.go`, `server/migrations/620_*`,
  `server/internal/migrations/migrations_lint_test.go` (stem exemption). Upstream files:
  `server/internal/service/{issue_wakeup,issue_wakeup_join,issue_wakeup_manage,task}.go`,
  `server/internal/handler/{issue_wakeup,daemon}.go`, `server/pkg/agent/thinking.go` (`ThinkingLevelCheck.ModelUnknown`),
  `server/pkg/db/queries/{agent,wakeup}.sql` (+ generated), `server/cmd/multica/cmd_issue_wakeup{,_test}.go`,
  `server/internal/service/builtin_skills/multica-platform/references/issues.md`.
- **Migrations:** `620_issue_wakeup_run_override` (`ADD COLUMN run_override jsonb`, nullable, no default, no rewrite: safe
  online; down drops it). Before rolling back the server, cancel queued pinned runs: an older server will not claim them.
- **Commit:** `feat(wakeups): per-run seat, model and effort overrides for wakeup now (contango patch 29)`.
- **Upstream status:** none as of v0.14.1.
- **v0.14.1 port:** upstream now stamps new and retried runs with the agent's **current** runtime
  (`CreateWakeupTask`'s `enqueue_agent`, `CreateRetryTask`, #10717) and copies `context` into the retry, which would
  have moved a pinned run (or its retry) to the agent's home seat while keeping its `run_override`. Both now keep the
  pinned seat when the context carries `run_override` (the retry also keeps its session, since the runtime did not
  change); the owner-row lock follows the same runtime. Deferred-retry promotion is per runtime with no agent fence,
  so a pinned deferred retry stays on its seat; `ReassignPendingAgentTasksToRuntime` (agent rebind) skips pinned runs
  as before. Upstream's `acpThinkingDecision` now takes the model and effort, and `canUseRuntimeForAgent` is a handler
  method; the override check passes both. `cloud_pat` is no longer a machine credential upstream (only
  `task_token`), so that test case went. Upstream also uses migration number 620; stem exempted in the lint.
- **Drop when:** upstream has per-run runtime and model overrides.
- **v0.17.1 port:** `CreateRetryTask` keeps upstream's comment/chat FOR KEY SHARE fences and context rebuild (`wakeup_checkin`/`wakeup_joined` stripped; `run_override` survives) with our pinned-seat runtime in `lock_task_owner_rows`.

### 30. Asks as real objects (stage 1)

- **What:** an `issue_ask` row per `[NEEDS HUMAN]` / `[NEEDS OPERATOR]` ask, written in the same transaction as the ask's
  comment, so answered-or-not is stored instead of inferred from who commented next. Stage 1 is server + CLI only; no ops
  script or agent uses it yet, and the board UI is unchanged.
- **Creating:** `multica issue ask create CTG-1 --to @ana|operator --kind … --topic … --reply … [--default … --reversible]` →
  `POST /api/issues/{id}/asks`. The server renders today's comment format (`service.RenderAskComment`) and delegates to
  `CreateComment` as patch 18's one-tap does, so auth, the run/parent guard, mentions, notifications and agent triggers are
  a typed comment's. The row joins that transaction through `createCommentWithAsk`. `--to @agent` is refused: there is no
  marker for it, and `[NEEDS HUMAN]` would page a person.
- **Compatibility:** the comment must parse exactly as a hand-written ask: bold tag first, `[TECH]` / `[TECH OWNER]` after
  it, one `**Field:**` per line, `Reply with` as `code` spans, `Default if no answer: `x` (reversible)` below the `---`, the
  member mention last, and `[NEEDS OPERATOR]` with no mention. `TestRenderAskComment*` pin the text; the scripts' own
  parsers (stall watcher, ask defaults, inbox feeder, tech-owner routing) were run against it.
- **Answering:** a person's reply in the ask's thread answers it (`handler.answerAskFromComment`, one line after the comment
  commits, before agent triggers). In the thread means under the ask, or a later sibling: the web reply box posts under the
  root, so a reply to an ask that is itself a reply arrives as its sibling. Anything else leaves it open: top-level
  comments, other threads, `/note`s, `MULTICA_BOT_USER_IDS` members, agents, and a member replying to their own ask.
  One-tap: a signal reply's `ask_id` makes the delegated comment answer that ask as `one_tap`. `POST /api/asks/{id}/resolve`
  records `status_move`, `pr_approved`, `default_applied` or `ops`; `comment`/`one_tap` are refused there.
- **Closing:** `StopClosedIssueWakeups` (every close path, in the status write's transaction) withdraws the card's open asks;
  deleting the ask's comment withdraws it; issue and workspace deletion remove the rows. `expired` is in the schema but nothing
  writes it yet.
- **Permissions:** identity is `resolveActor`, the same as comments. Agents may create asks and resolve or withdraw only asks
  they created (never `ops`); members may resolve and withdraw any ask. `answered_by` is always the caller and
  `answered_by_type` says which; a task token cannot produce a member answer or the reply paths.
- **Off switch:** `MULTICA_ASKS=0` on the server: routes 403, hooks no-ops; markers carry on as before.
- **Touches:** ours: `server/internal/service/issue_ask{,_test}.go`, `server/internal/handler/issue_ask{,_test,_helpers_test}.go`,
  `server/pkg/db/queries/issue_ask.sql` (+ generated), `server/cmd/multica/cmd_issue_ask{,_test}.go`,
  `server/cmd/server/issue_ask_routes_test.go`; `server/cmd/server/private_project_routes_test.go` (ask fixture). Upstream, one-line hooks: `handler/comment.go` (write, answer, delete),
  `service/issue_wakeup.go` (close), `handler/inbox_signal{,_reply}.go`, `cmd/server/router.go`, `queries/issue.sql` and
  `queries/workspace_delete.sql` (row deletion), `cmd/migrate/main.go` and `handler/workspace_delete_manifest_test.go`
  (registries).
- **Migrations:** `621_issue_ask` (new table, no foreign keys), `622_issue_ask_comment_unique_index` and
  `623_issue_ask_issue_created_index` (each `CONCURRENTLY`, one per file as the repo requires). Safe online: nothing touches an
  existing table. Downs drop them.
- **Commit:** `feat(asks): asks as real objects, stage 1 (contango patch 30)`.
- **Upstream status:** none as of v0.14.1.
- **v0.14.1 port:** upstream's `CreateComment` claims an `Idempotency-Key` receipt in the write transaction; the ask
  row is written after the claim (`idem.claim` then `createCommentWithAsk`). The ask route passes the caller's headers
  through, so a resent `POST /api/issues/{id}/asks` with the same key replays the first comment and answers with the
  ask that first request created (new `GetIssueAskByComment`; test `TestIssueAskIdempotentResendReturnsTheSameAsk`).
  The issue-delete CTE keeps upstream's `cleared_blockers` and our `cleared_issue_asks`. Private projects: the
  `/api/asks/{askId}` routes answer 404 "ask not found" (as for an unknown id) when the ask's issue is in a private
  project the caller is not in; `asks/{askId}` is in upstream's private-project route walk with an ask fixture. The
  `/api/issues/{id}/asks` routes load the issue through `loadIssueForUser`. Upstream also uses 621–623; stems
  exempted in the migration lint.
- **Drop when:** upstream has first-class asks; migrate the rows then.
- **v0.17.1 port:** the asks delete moved into upstream's `DeleteIssueDependents` (an index lookup, checked by `TestDeleteIssueDependents_UsesAnIndexForEveryTable`). `deleteComment` withdraws an ask after upstream's guards and before its delivery-obligation delete. Asks are created through `CreateComment`, so secret scanning covers them. **Hold-back (owner decision 1):** while `MULTICA_ASKS` is on, the claim leaves out `agent_questions_enabled`, so the daemon's brief does not teach `multica issue question ask` (`TestClaim_AgentQuestionsEnabled`); `MULTICA_ASKS=0` gives upstream's behaviour. Porting asks onto questions is the next step.

### 31. Drag to resize the inbox signal brief

- **What:** the summary panel above the issue in the inbox (`ResizableSignalBrief`) gets a drag handle on its lower edge. Untouched, it keeps the automatic height (content, up to 40%). A drag pins a height, saved per browser in `multica_inbox_signal_brief_height`, between 56px and 80% of the space. Double-click returns to automatic; arrow keys resize.
- **Commit:** `feat(inbox): drag to resize the signal brief (contango patch 31)`.
- **Touches:** ours: `packages/views/inbox/components/resizable-signal-brief{,.test}.tsx`,
  `packages/views/inbox/components/smart-inbox.tsx` (`SignalBriefs` lost its own frame). Upstream files:
  `packages/views/inbox/components/inbox-page.tsx` (`detailWithBriefs`), `packages/views/locales/*/inbox.json`
  (`smart.resize_brief`).
- **Upstream status:** none as of v0.14.1. Upstream's inbox has no brief (ours, patch 14) and no vertical split
  in its detail pane; its `resizable.tsx` primitive is percentage panels, which can't keep the brief's
  content-sized automatic height, so the patch stays.
- **v0.14.1 port:** wraps patch 14's `SignalBriefs` (every live signal of the open card) instead of the old single
  brief; the frame (padding, scroll, the 40% cap) moved from `SignalBriefs` into `ResizableSignalBrief`. pt-BR and ru
  strings added.
- **Drop when:** upstream's inbox detail gets a resizable header area we can put the briefs in.

### 32. A read mention stops counting as "needs my action"

- **What:** `isWaitingOnYou` is true for a mention or review request only while it's unread. It stays under Mentions; nothing else ended it, so read mentions counted as waiting until archived. `filterSmartSections` takes the open row's key so opening one under "Needs my action only" doesn't drop it from the list.
- **Commit:** `fix(inbox): a read mention no longer counts as needing action (contango patch 32)`.
- **Touches:** ours: `packages/core/inbox/smart{,.test}.ts`, `packages/core/inbox/smart-filter-store{,.test}.ts`,
  `packages/views/inbox/components/use-filtered-inbox-rows.ts` (patch 14's port).
- **Upstream status:** none as of v0.14.1 (the smart sections are ours).
- **v0.14.1 port:** since patch 14's port the smart sections are built in `useFilteredInboxRows`, which every Inbox
  surface uses (page, Work panel section, issue Inbox bar); its `openKey` (`issue_id ?? id`) is passed through, the
  same key upstream pins against its unread and agent filters. Upstream's kept-row would also hold the row, but as a
  "kept" row; this keeps it a normal row.
- **Drop when:** the smart inbox goes.

### 33. Mark-as-read can't flood the server

- **What:** a read that fails while a row is open is not retried until the row is opened again (its rollback made
  the row unread, which re-ran the auto-read effect without end); "mark section read" goes four at a time;
  the server lets four `POST /api/inbox/{id}/read` per person hold a database connection at once, queues the next
  ones for up to 5 s (holding no connection) and answers 429 (`Retry-After: 2`) after that.
- **Commit:** `fix(inbox): mark-as-read can't flood the server (contango patch 33)`.
- **Touches:** ours: `server/internal/handler/inbox_read_limit{,_test}.go`,
  `packages/views/inbox/components/mark-read-batches{,.test}.ts`. Upstream files: `server/internal/handler/inbox.go`
  (`MarkInboxRead` takes a slot), `packages/views/inbox/components/inbox-page{,.test}.tsx` (auto-read effect, section
  read), `packages/views/layout/panels/inbox-section.tsx` (Work panel section read).
- **Upstream status (v0.14.1):** upstream's auto-read effect tracks the opening apart from the optimistic patch
  (since v0.8.1, MUL-8618), which stops a *successful* read from looping, but a failed read still rolls the row back
  to unread and fires again (the new test fails on upstream's code). Upstream has no server limit and sends a
  section's reads all at once.
- **v0.14.1 port:** upstream's effect is kept; the delta is narrower than before: only a *failed* read of the open
  row is not retried (the old "each id once per opening" also stopped upstream's "read new arrivals while the row stays
  open"; a test covers both). Smart rows fold siblings server-side now (`MarkInboxRead` reads the whole issue), so the
  effect sends one read per opening. The server cap now queues instead of refusing at once: moving through the inbox
  with J/K (one read per row) waits for a slot instead of hitting a 429 and upstream's `mark_read_failed` toast. The
  cap stays because patch 34's per-person lock makes a person's concurrent reads wait on each other while holding
  connections. Section batching is shared by the Inbox page and the Work panel's Inbox section.
- **Drop when:** upstream stops retrying failed reads and limits per-person read concurrency.

### 34. One person's inbox writes queue instead of deadlocking

- **What:** each inbox write of one person runs in a transaction that first takes
  `pg_advisory_xact_lock(hashtext('inbox-read:' || recipient))`, and retries once on a deadlock (40P01). Reading a row
  reads every unread row on its issue, so two parallel reads on one issue locked the same rows in different orders:
  Postgres aborted one after `deadlock_timeout` (1s) and the client got a 500. The
  inbox 500 paths now log the error.
- **Commit:** `fix(inbox): one person's inbox writes queue instead of deadlocking (contango patch 34)`.
- **Touches:** ours: `server/internal/handler/inbox_write_lock.go`, `server/internal/handler/inbox_read_parallel_test.go`.
  Upstream files: `server/internal/handler/inbox.go` (`MarkInboxRead`, `MarkInboxUnread`, `DeleteInboxItem`,
  `ArchiveInboxItem`, `UnarchiveInboxItem`, `MarkAllInboxRead`, `MarkIssueInboxRead`),
  `server/internal/handler/inbox_snooze.go` (`SnoozeInboxItem`, `UnsnoozeInboxItem`),
  `server/internal/handler/inbox_archive.go` (log line on the archived-page error).
- **Upstream status:** none as of v0.14.1: `MarkInboxRead` still reads every sibling with no lock, and upstream added
  more issue-level writes (snooze, delete, mark unread).
- **v0.14.1 port:** adapted to `MarkInboxReadRow` (`sqlc.embed(item)` + `siblings_read`). The lock now covers
  upstream's new mark-unread, delete (`DeleteInboxGroup`), snooze/unsnooze (`SnoozeInboxGroup`, unsnooze plus its
  optional mark-read in one transaction) and archive/restore (item plus `ArchiveInboxByIssue` /
  `UnarchiveInboxByIssue`, now one transaction). Writers outside handlers (delivery, auto-archive, the 2,000-row
  trimmer) don't take it; a deadlock with them is retried once. The lock key keeps its `inbox-read:` name so the old
  and the new server serialize on it during a deploy. The archived-page error keeps upstream's `writeInboxReadError`
  (503 when the read replica is busy) and logs first. New test `TestParallelMixedInboxWritesOnOneIssueAllSucceed`.
- **Drop when:** upstream orders or serializes issue-level inbox writes.
- **v0.17.1 port:** upstream rewrote snooze/unsnooze (MUL-11141) with their own transaction and a per-issue lock (`LockInboxIssueSnooze`), plus `SnoozeInboxIssue` / `UnsnoozeInboxIssue`; those take the recipient's write lock first (`lockInboxWriter`).

### 35. The workspace sweeper leaves a folder a live process is using

- **What:** before anything is removed from a task directory, `reserveEnvRootForGC` checks whether a process other than itself has its working directory or an open file inside it (`dirInUse`; Linux scans `/proc/*/cwd` and `/proc/*/fd`, macOS asks `lsof -F pn` once, other platforms skip the check). A busy directory is logged (`gc: skipping task dir in use by a live process`) and counted as skipped; the next pass tries again. CTG-2260: an agent resumed inside another task's completed folder, the completed-task TTL expired, and the sweeper removed it under the running pass.
- **Commit:** `fix(daemon): GC leaves a folder a live process is using (contango patch 35)`.
- **Touches:** ours: `server/internal/daemon/gc_inuse{,_darwin,_linux,_other}.go`, tests `gc_inuse{,_linux}_test.go`.
  Upstream files: `server/internal/daemon/gc.go` (repo cache eviction),
  `server/internal/daemon/daemon.go` (`reserveEnvRootForGC`, `reserveStoreForDeletion`), `server/internal/daemon/execenv/task_temp.go`
  (`TaskTempDirInUse` hook in `PruneTaskTempDirs`).
- **Upstream status:** none as of v0.14.1. Upstream's `reserveEnvRootForGC` / `isActiveEnvRoot` cover directories
  this daemon runs in, not a foreign process.
- **v0.14.1 port:** the task-directory check merged after `reserveEnvRootForGC` and the owner re-check, so it also
  guards upstream's new expired local Codex home cleanup (MUL-9157, a GC action). Upstream's other new reclaim paths
  ask the same probe now: per-conversation Codex and Hermes session stores and Hermes memory stores (through
  `reserveStoreForDeletion`), idle bare repo caches (after `repoBarePathIsLive`), and per-task temp dirs (before
  `RemoveTaskTempDir`, via the `execenv.TaskTempDirInUse` hook the daemon sets). Our path helper is renamed
  `procPathWithin` (upstream added its own `pathWithin`). Daemon code: ships in the fork CLI, not the backend image.
- **v0.15.0 port:** upstream added disk-quota eviction, an artifacts-only pass and a storage API, none of which go
  through `applyGCAction`. The check moved into `reserveEnvRootForGC`, which all of them call.
- **Drop when:** upstream's GC checks for live processes itself.

### 36. Thread replies wake the last agent; Reply to this comment

A person's untagged reply from a thread's reply box wakes only the last agent to speak in that thread (`routeUntaggedThreadReply`, `ListThreadAgentComments`), resolved as of the comment's `created_at` so replays and edits agree. Skips agents that are archived, blocked or not invocable, and automatic notes; a thread where no agent has spoken keeps the older routes, including root owners for a run in flight. Automation (`isBotMember`) and any non-root parent keep the older routes too.

`comment.targets_parent` (migration 624) stores "Reply to this comment", from a new button on each comment once a thread has replies. An agent answering the person whose thread reply started its run does not fall back to the squad leader (`agentAnswersMemberInThread`).

- **Commit:** `feat(comments): thread replies wake the last agent; "Reply to this comment" (contango patch 36)`.
- **Touches:** ours: `server/internal/handler/contango_thread_reply_routing_test.go`, `server/migrations/624_*`.
  Upstream files: `server/internal/handler/{comment,daemon}.go`, `server/pkg/db/queries/comment.sql` (+ generated,
  `comment_row.go`), `packages/core/api/client.ts`, `packages/core/issues/{mutations.ts,stores/comment-draft-store{,.test}.ts}`,
  `packages/views/issues/components/{comment-card,reply-input}.tsx`,
  `packages/views/issues/hooks/{use-comment-trigger-preview,use-issue-timeline}.ts`, `packages/views/locales/*/issues.json`,
  `server/internal/migrations/migrations_lint_test.go` (stem exemption).
- **Migrations:** `624_comment_targets_parent` (`ADD COLUMN ... NOT NULL DEFAULT FALSE`, no rewrite). Upstream also
  uses 624 (`624_app_action_request_pending_idx`); stem exempted.
- **Upstream status:** none as of v0.14.1 (`ReplyToQuote` only shows which comment a run replied to; the new
  `onFocusReply` focuses the thread's reply box without a target).
- **v0.14.1 port:** `commentTriggerComputeOptions` carries both upstream's `handoffPlan` and our `TargetsParent`. The
  draft store's pinned `replyTarget` sits next to upstream's `pendingAnnotation` (both persist; a pinned target alone
  keeps the draft). The reply box submits with the target read from the store at submit time (upstream's
  annotation-popup fix) and sends `targets_parent` when a target is set; the trigger preview keeps upstream's guest
  gate and pending-annotation parent and adds `targets_parent`. Each reply row has both upstream's focus-reply action
  and our "Reply to this comment". pt-BR and ru strings added.

- **v0.15.0 port:** the reply box now carries a `ReplyTarget` (comment and pinned flag) through the draft, the pending
  comment, retry and edit, so a failed send keeps its target. The API still receives `targets_parent: true`.

Rebase check: `computeCommentAgentTriggers` member path, `comment_row.go` copies `TargetsParent`, and every caller passes `TargetsParent`.
- **Drop when:** upstream routes untagged thread replies to the thread's agent and lets a reply target one comment.
- **v0.17.1 port:** comment enqueueing is upstream's single `EnqueueAcceptedComment` (delivery obligations); `thread_last_agent` is one more accepted source. Upstream's open-question rule runs before our reply routing. When the thread's last agent wrote the root, upstream's `thread_parent` route takes the reply (upstream's obligation test pins that source); ours only adds the case where another agent spoke last. `comment_row.go` (hand-written) carries `TargetsParent` again; upstream's `UpdateCommentRow` has no `targets_parent`, so an edited reply routes as untargeted (edits are author-only now).

### 37. Fewer empty squad-leader wakes

Owner 2026-11-10: a reply to the last agent should not also wake the squad leader. Most leader runs posted
nothing. Three server-side sources are cut:

- An agent's untagged comment no longer falls back to the squad leader when the run that wrote it was started by a
  human comment naming that agent (patch extends CTG-839's thread-reply rule to top-level answers), when it is a
  `[NEEDS OPERATOR]` ask (the operator's watcher takes those), or when it only says it is waiting, withdrew an
  ask or already did it (a short, always-empty list of openers).
- Not changed, by the owner's ruling: a person's new top-level comment with no tag still goes to the leader (a new
  top-level comment starts a new thread, and the leader is its natural default). An untagged reply inside a thread goes to the agent that thread is with (patch 36).
- Assigning a Todo card to a squad listed in `MULTICA_SCHEDULED_SQUAD_IDS` no longer wakes its leader: that squad's
  scheduler owns Todo and wakes it on release (such wakes were almost always empty).

Files: `server/internal/handler/comment.go`, `server/internal/service/issue.go`, tests
`contango_lead_wakes_test.go`, `contango_scheduled_squad_test.go`.

- **Commit:** `fix(comments): fewer empty squad-leader wakes (contango patch 37)`.
- **Upstream status:** none as of v0.14.1. Upstream's squad `handoff_mode=direct` (MUL-9986) cuts leader wakes
  differently (member-to-member @mentions, recorded and round-limited handoffs); it is off unless a squad sets it.
- **v0.14.1 port:** the early return sits after patch 4's guard and before upstream's guest-squad fallback and
  direct-handoff branch. In a `handoff_mode=direct` squad the top-level answer to a person who named the agent still
  wakes nobody and records no handoff (same as patch 4, G1), but an operator ask or a status-only note from a member
  now goes back to the leader as a recorded leader handoff: upstream's guard that a member reply naming no next
  owner returns to the leader is kept (test `TestStatusOnlyNoteKeepsDirectHandoffGuard`). Ordinary (`leader` mode)
  squads behave as before. `MULTICA_SCHEDULED_SQUAD_IDS` merged unchanged.
- **v0.15.0 port:** upstream split the fallback into `routeAgentCommentFallback` and sends a comment whose mentions are
  all blocked to the leader (`agentCommentFallbackTriggers`). Our guards apply only to comments with no mention: a
  comment that tried to hand work on and failed still reaches the leader.
- **Drop when:** upstream stops waking the leader for answers to people and for notes that hand nothing on.
- **v0.17.1 port:** `shouldEnqueueSquadLeaderOnAssign` keeps upstream's triage/terminal/parked gate (parked covers our old backlog check), then our scheduled-squad Todo check.

### 38. Availability: working hours, time off and backups

Owner 2026-11-10: a simple availability page inside Multica becomes the source of truth for who works when, so
agents and the ops tools never wait on, or nudge, someone who is away. Working hours stay the `work_hours`
notification preference (patch 24); this adds:

- Tables `member_availability` (backup person, personal iCal secret address) and `member_time_off` (day ranges, end
  inclusive, half-day flag, label, source `manual` | `shared-ical` | `personal-ical`, external uid). Migrations 625
  (tables, no foreign keys; workspace deletion cleans them) and 626/627 (one concurrent index each).
- API: `GET /api/availability?days=N` (any member or agent: every member's working hours, backup, away today and time
  off), `PUT /api/availability/me`, `POST/DELETE /api/availability/me/time-off` (humans only, their own manual
  entries), and for workspace admins `PUT /api/availability/import` (replaces one calendar source's entries for the
  users it covers) and `GET /api/availability/ical-sources`. The iCal address is a secret: only admins read it back.
- CLI `multica availability list|get|set|off|import|ical-sources`.
- Web/desktop page `/{ws}/availability`: one row per person (hours, today, time off for 30 days) and the viewer's own
  time off, backup and calendar link. Linked from the Team panel and part of the Team space (owner 2026-11-11;
  `core/paths/spaces.ts`, `layout/panels/team-panel.tsx`).
- An ops job (outside this repo) imports the shared company calendar and personal feeds every 30 min and publishes
  the result for the stall watcher, the ask defaults and the MVP driver.

- **Commit:** `feat(availability): working hours, time off and backups (contango patch 38)` (the Team-panel move, 057d2811c,
  folded in).
- **Touches:** ours: `server/internal/handler/availability{,_test}.go`, `server/cmd/multica/cmd_availability.go`,
  `server/pkg/db/queries/member_availability.sql` (+ generated), `server/migrations/625_*`, `626_*`, `627_*`,
  `packages/core/availability/queries.ts`, `packages/core/api/availability-schema.test.ts`,
  `packages/views/availability/*`, `apps/web/app/[workspaceSlug]/(dashboard)/availability/page.tsx`. Upstream files:
  `server/cmd/server/router.go`, `server/cmd/migrate/main.go`, `server/internal/handler/reserved_slugs.json`,
  `server/pkg/db/queries/workspace_delete.sql`, `server/cmd/server/private_project_routes_test.go`,
  `server/internal/migrations/migrations_lint_test.go`, `packages/core/{api/client.ts,api/schemas.ts,types/api.ts,paths/*}`,
  `packages/views/layout/{panels/team-panel.tsx,route-icon-components.tsx}`, `apps/desktop/src/renderer/src/routes.tsx`,
  `apps/web/proxy.ts`, `packages/views/locales/*/layout.json`.
- **Migrations:** `625_member_availability` (tables), `626_member_time_off_external_index`, `627_member_time_off_range_index`
  (one concurrent index each, registered in `concurrentIndexCleanups`). Upstream also uses 625–627; stems exempted.
- **Upstream status:** none as of v0.14.1 (upstream has agent presence only).
- **v0.14.1 port:** the desktop route table was compacted upstream (no per-route `handle.title`); `availability` sits
  next to `dependencies`. The Team panel was rewritten: the link is the last row of "Squads & members", after
  Members. Routes keep `RequireHumanActor` on every write and on `ical-sources`; `time-off/{id}` is listed in upstream's
  private-project route walk as the caller's own entry. **New:** a guest (upstream MUL-9420) reading
  `GET /api/availability` sees the members and itself, never other guests (upstream's member-list rule, without the
  shared-project exception); test `TestAvailabilityHidesOtherGuestsFromAGuest`. pt-BR and ru strings added.
- **Drop when:** upstream has people availability.
- **v0.17.1 port:** the Team panel resolves the Availability route icon on render, not at import (upstream's update-notification test mocks `@multica/core/paths` and now imports the layout barrel).

### 39. Notification levels per category

Owner 2026-11-10: each kind of notification has a level (a merge request is low, a production issue is critical), and
each person picks the minimum level that notifies them; the default levels are owner-approved.

- `internal/notiflevel`: every inbox item falls in one category (its type, a smart-inbox signal's group, or a
  production/security label on the card, which makes it Critical). Each category has a level (Low, Normal, High,
  Critical) with a workspace default; a person overrides it with `level_<category>`, and picks the lowest level that
  pushes to the phone (`push_min_mobile`) and the desktop (`push_min_desktop`), or `off`. Unset means Low: nothing
  changes until someone sets it. Outside `work_hours` (and while `notiflevel.Away` says so, for the availability
  calendar) only Critical pushes. The inbox itself is never filtered.
- Push (`internal/push`): each device is a phone (`ios`) or a desktop (`macos`) and gets only allowed items; chat
  replies are unchanged. Desktop/web banners: the realtime relay adds `notify:false` to an `inbox:new` item below the
  recipient's desktop level, and the client skips the banner (`handleInboxNew`); the item still arrives.
- `GET /api/notification-preferences` lists the categories with their defaults; the settings page shows the two
  minimums and a level per category. Lookup failures always push.

Rebase check: `push.Store` has `NotificationPrefs`/`IssueLabels`; `registerListeners`'s `inbox:new` handler keeps the
`inboxDesktopNotify` copy; `decodeNotificationPreferenceRequest` asks `notiflevel.ValidKey` first.

- **Commit:** `feat(notifications): levels per category, with phone and desktop minimums (contango patch 39)`.
- **Upstream status (v0.14.1):** upstream decides what reaches the **inbox**: every inbox write goes through
  `inbox.Deliver`, which drops a type whose mute group (assignments, status changes (muted by default), comments,
  mentions, reactions, updates, agent activity, new issues, `squad_handoffs`) the person muted, and narrows other
  people's issues to key updates (`others_issues`). OS banners and pushes have one master switch
  (`system_notifications`) plus `chat_replies`. Upstream has no levels, no per-surface minimum and no quiet hours.
- **v0.14.1 port (how the two fit):** upstream's mutes are kept as they are and act first: a muted type never becomes
  an inbox row, so it never pushes. Our levels only decide which delivered rows push to the phone and raise a
  desktop/web banner; `system_notifications` muted still silences everything (the push dispatcher checks it, with
  `chat_replies` for chat, before the level gate). Category keys live in their own namespace (`level_<category>`,
  `push_min_mobile`, `push_min_desktop`), validated by `notiflevel.ValidKey` before upstream's `validNotifValue`.
  Upstream's preference API answers with `inbox.WithDefaults` + `auto_archive_prompt`; `categories` is added next to
  them. Writes now go through upstream's atomic PATCH (one key per change, `useUpdateNotificationLevel`, like work
  hours); upstream's switch patch logic ignores these keys. PATCH cannot delete a key, so **"" means the default**
  (`ValidKey` accepts it; the settings page stores "" when the default is picked). New upstream types are mapped:
  `doc_comment` → comments, `doc_mentioned` → mentions, `blockers_done` → status changes, `issue_created` →
  activity on cards you follow, `project_owner_joined` → priority and date changes, `app_action_result` → agent
  finished, `app_tool_calls_quota_exceeded` → automation, `app_action_requested`/`app_action_reminder`/
  `app_connect_requested` → questions and decisions (High: an agent is stopped until the person answers). A test
  keeps every type in upstream's `inbox.Types()` mapped. The web banner check moved to upstream's
  `systemNotificationSuppressedByFocus()` and then honours `notify: false`. Category names are translated in all 9
  locales (`notifications.levels.categories`; a category from a newer server shows the server's English label).
- **Touches:** ours: `server/internal/notiflevel/*`, `server/cmd/server/notify_levels{,_test}.go`,
  `packages/core/notification-preferences/levels.ts`, `packages/views/settings/components/notification-levels-setting{,.test}.tsx`.
  Upstream files: `server/cmd/server/{listeners,main}.go`, `server/internal/handler/notification_preference.go`,
  `server/internal/push/{apns,dispatcher,dispatcher_test,store_db}.go`, `packages/core/{api/schemas.ts,
  realtime/use-realtime-sync{,.test}.ts,types/*,package.json}`, `packages/views/settings/components/notifications-tab.tsx`,
  `packages/views/locales/*/settings.json`.
- **Drop when:** upstream has per-category push levels or quiet hours.
- **v0.17.1 port:** `agent_question` joins "Questions and decisions for you" (High); `issue_snoozed` has its own category "Snoozed cards coming back" (Normal, translated) (owner decision, v0.17.0).

### 40. Squad agents may manage a wakeup on their own card

Owner 2026-11-11 (wakeups had to be disabled by hand): an agent's run acts for the
human who started it, so a wakeup another principal registered (the bot, or a teammate acting for another human)
could not be disabled by the squad working the card ("wakeup permission denied").

- Disable, re-enable, replace (`PUT`) and instruction edits now also allow a trusted agent run when the agent
  registered the wakeup (owns its `source_task_id` run), leads or belongs to the squad the issue is assigned to, or
  acts for the issue's "Responsible human" (actor property matched by name, case-insensitive). On that issue only.
- Unchanged: creator, owners/admins (the bot is an admin), plain members, system rules, delete and wake-now. Re-enable
  and edit still check that the acting human may invoke the target agent; re-enable/replace still re-stamps
  `created_by` to that human, as for an admin. The list's `can_manage` flag is not widened (UI only).

Files: `server/internal/service/contango_wakeup_manage.go` (`mayManageWakeup`), `IssueWakeupService.ActingAgent`
in `issue_wakeup.go`, handler `wakeupActingAgent`; test `handler/contango_wakeup_manage_test.go`.
Rebase check: the three creator/admin checks in `issue_wakeup.go` (EditInstruction, save, Disable) call
`mayManageWakeup`.

- **Commit:** `feat(wakeups): squad agents may manage a wakeup on their own card (contango patch 40)`.
- **Upstream status:** none as of v0.14.1.
- **v0.14.1 port:** `ActingAgent` sits next to upstream's `blockersBackfilled` in `IssueWakeupService`; the three
  `mayManageWakeup` call sites merged unchanged. Re-tested under upstream's task-run authority (MUL-10311: a task-token
  run acts with the lowest role among the people behind it): new router-level test
  `cmd/server/contango_wakeup_manage_routes_test.go` disables, through auth middleware, a rule an admin registered,
  with the squad leader's run that a plain member triggered (200), the same run on another card (403) and an agent
  outside the squad (403). The rule still keys on the run's agent and the issue, never on a role, so the capping does
  not narrow it; the creator/admin branch uses the triggering human's role, as upstream's own check does.

### 41. An agent's @all notifies nobody

Owner 2026-11-11: an agent posted the same text on many cards, each starting with `[@all](mention://all/all)`,
which notified every member once per card. Agents must never broadcast.

- `notifyMentionedMembers` (comments and issue descriptions, created and edited) drops the `@all` fan-out when the
  event's actor is not a member, and logs `dropping @all mention from non-member author`. The comment is kept; its
  direct `@member` / `@squad` mentions still notify, and `@agent` mentions still wake agents (the trigger path in
  `comment.go` is unchanged). Members keep `@all`.

Files: `server/cmd/server/notification_listeners.go`; test `cmd/server/contango_agent_all_mention_test.go`.
Drop when: upstream restricts `@all` to human authors.

- **Commit:** `fix(notifications): an agent's @all notifies nobody (contango patch 41)`.
- **Upstream status:** none as of v0.14.1: agents may still use `@all` (guests may not, MUL-9420).
- **v0.14.1 port:** `notifyMentionedMembers` was restructured upstream (`reach()` with a `via` map, `mention_via`
  details, rows through `inbox.Deliver`); the drop sits after the mention scan and before the `@all` expansion, so
  direct `@member` mentions keep `mention_via: member`. The function gained an argument; the test calls follow it.
  (Upstream later expanded `@all` in doc comments too; see the v0.17.1 note.)
- **v0.17.1 port:** upstream's turn settlement (d5a62bcbe2) let an agent's `@all` cross the human boundary for everyone; an agent's `@all` now settles like any report (`allMention` false for agent comments, `hasHumanMention` without `@all`). Upstream 59f13c148e expands `@all` in doc comments for any author; `NotifyDocComment` drops it for a non-member author (`TestContangoDocCommentAgentAllNotifiesNobody`). Owner decisions 4 and 6.

### 43. Smart inbox tabs (flagged)

- **What:** owner 2026-11-12: the smart inbox as five tabs (Today, Decisions, Merges, Squad, Everything else), owner
  first. Spec: [SMART-INBOX.md](SMART-INBOX.md) "Tabs".
  - Flag `MULTICA_INBOX_TABS_EMAILS` (`Handler.InboxTabsEmails`, needs the smart flag too); `/api/me` `inbox_tabs`.
  - Signals take optional `brief` and `merge` objects (validated, stored in details, never push on their own).
  - `PUT /api/inbox/squad` (owner/admin, human credentials) keeps the feeder's snapshot in memory; `GET
    /api/inbox/squad` (tabs-flagged members, human credentials; guests and everyone else 404) adds the inbox load
    per person (raw SQL over `inbox_item`, no migration).
  - Web/desktop: a view of upstream's Inbox tab. The Work panel's Inbox section shows a tab strip and lists the
    open tab's rows (upstream's rows, each list headed on its first row with Mark all read / Archive all, asking
    first above 3 cards), so J/K, selection and auto-advance walk the open tab. The Inbox page with nothing open
    shows the open tab in full (Today's cards with one-tap answers, Decisions' expandable briefs, Merges' facts and
    "Approve on GitHub", the Squad screen, Everything else); a phone's Inbox page lists it. The open card's signal
    brief shows the plain-words brief and a merge ask's facts and GitHub button. A layout icon next to the
    Smart/Classic toggle switches tabs ↔ sections; `?inbox-tabs=0|1` picks.
  - Archive (fix; owner: tab rows had no archive): every row on every tab archives as Smart's
    rows do (hover icon, the compact menu on touch, right-click menu). A row archives one entry per card it stands
    for (`archiveTargets`: the server archives the card's other entries).
- **Commit:** `feat(inbox): smart inbox tabs behind MULTICA_INBOX_TABS_EMAILS (contango patch 43)`.
- **Touches:** ours: `server/internal/handler/inbox_tabs{,_test}.go`, `packages/core/inbox/{smart-tabs,squad}{,.test}.ts`,
  `packages/views/inbox/components/smart-tabs{,.test}.tsx`. Upstream files, small hooks: `handler/{handler,auth}.go`
  (flag, `inbox_tabs`), `cmd/server/router.go` (two routes), `handler/inbox_signal.go` (brief/merge),
  `packages/core/{types/workspace,api/schemas,api/client}.ts`, `packages/core/inbox/{smart,smart-view-store,queries}.ts`,
  `packages/core/package.json` (exports), `packages/views/inbox/components/{inbox-page,smart-inbox,use-smart-inbox,
  use-filtered-inbox-rows}.ts(x)`, `packages/views/layout/panels/inbox-section{,.test}.tsx`,
  `packages/views/locales/*/inbox.json` (`smart.tabs`).
- **Upstream status:** none as of v0.14.1 (upstream's Inbox / Snoozed / Archived tabs are lists by state, not
  groups by what the reader has to do).
- **v0.14.1 port:** re-built on patch 14's port instead of the old two-pane list pane (gone upstream). The tabs are
  computed in `useFilteredInboxRows` from Smart's one-row-per-card list under the Inbox filters, and the open tab
  is a shared store field (`useSmartInboxViewStore().tab`, was `localStorage["multica:inbox-tab"]`; the tabs/sections
  choice was `multica:inbox-tabs`, now `tabsMode`: neither old value carries over). Snoozed rows are on no tab
  (`buildInboxTabs` drops them, as upstream's unread count does). Smart's group filter is for sections only. Patch 44
  (clear the selection on a tab switch) is dropped: switching tabs keeps the open card; archiving moves on to the
  tab's next row (upstream's auto-advance). The load SQL now leaves out snoozed rows and issues in private projects
  the caller can't see, and skips guests; the Squad query key is outside `inboxKeys.all` so upstream's list
  cancels never touch it. pt-BR and ru strings added (ru plurals).
- **Drop when:** never on its own (ours); fold into patch 14 when the tabs replace the sections for everyone.
- **v0.17.1 port:** an agent question (`agent_question`) sits on Decisions, a snoozed card coming back (`issue_snoozed`) is a Today notice (owner decision, v0.17.0).

### 45. Inbox tabs on iOS

- **What:** owner 2026-11-13: the inbox is hard to work through on a small screen. The tabs of patch 43 in the iOS app, same flag (`inbox_tabs` + `smart_inbox` on
  `/api/me`), same rows: core's `buildInboxTabs` fed by mobile's per-card fold (`buildSmartRows`).
  Spec: [SMART-INBOX.md](SMART-INBOX.md) "Tabs" > "iOS".
  - The inbox opens on **Today**: at most 5 big cards (title, "frees N", why in one line, one-tap answers or
    "Approve on GitHub"); alerts as a red banner. A tab strip with icons under the header (Today · Decisions · Merges ·
    Squad · Else); badges on the first three only.
  - **Decisions**: one row per card; a tap opens the brief sheet. The sheet (`SignalDetail`, all signals) shows the
    feeder's brief (What's going on / We recommend / If you say nothing) and a merge's facts, with the answers in a
    footer at the bottom of the sheet. Merge asks get "Approve on GitHub" (`<pr>/files`) instead of replies, as on web.
  - **Merges**: one card per PR (why it needs you, CI, agent review, size, Approve on GitHub); "Merged without you"
    below with Review on GitHub. **Squad**: read-only (`GET /api/inbox/squad`, core's schema). **Else**: Classic rows.
  - Every row: swipe left reveals Archive (tap needed), swipe right marks read (fires on release, not destructive);
    one request per card (`archiveIds` / `unreadIds`). The header "…" menu marks this tab read or archives it (asks
    above 3 cards), then Mark all read. Pull to refresh everywhere. Nothing archives or opens on its own.
  - Settings > Inbox > "Tabbed inbox" (shown to tabs-flagged users) switches back to the sections view; device-local,
    expo-secure-store `inbox-tabs-mode`.
- **Commit:** `feat(mobile): inbox tabs on iOS (contango patch 45)`.
- **Touches:** ours: `apps/mobile/lib/inbox-tabs{,.test}.ts`, `apps/mobile/components/inbox/{inbox-tabs.tsx,use-signal-reply.ts}`,
  `apps/mobile/data/inbox-tabs-store.ts`. Upstream, small hooks: `apps/mobile/app/(app)/[workspace]/(tabs)/inbox.tsx`
  (tabs branch, header menu), `apps/mobile/app/(app)/[workspace]/more/settings.tsx` (toggle),
  `apps/mobile/components/inbox/{signal-detail,swipeable-inbox-row}.tsx` (brief + footer; `onMarkRead`, `children`),
  `apps/mobile/data/{api,queries/inbox}.ts` (`getInboxSquad`, `inboxSquadOptions`), tests
  `components/inbox/inbox-screen.test.ts`, `data/api.test.ts`, locales `inbox.json` (`smart.tabs`) and `settings.json`
  (`inbox`).
- **Upstream status:** none as of v0.14.1; upstream's mobile inbox screen is unchanged since v0.8.1 and has no
  snooze UI.
- **v0.14.1 port:** applied as is on patch 21's port (the screen's Smart branch, `SignalDetail`, mobile's
  one-row-per-card fold now from core's `buildSmartRows`). Snoozed rows are on no tab (core's `buildInboxTabs` drops
  them; the server's list already leaves them out until their time). Settings strings re-merged next to upstream's
  `chat_replies` key. Mobile locales stay en, zh-Hans, zh-Hant (all upstream ships).
- **Drop when:** never on its own (ours); fold into patch 43.

### 47. Every inbox card archives on hover (long titles; Today's alert banner)

- **What:** owner 2026-11-13: the Everything else tab's rows had no hover archive, and a Today alert banner
  (`fix-main:…`) had none at all. Two causes:
  - **Long titles (web/desktop):** the tab list was a CSS grid with an implicit `auto` column, which grows to its
    widest item's min-content. Everything else's rows are Classic's (`InboxListItem`, one-line `truncate` title), so
    one long title widened the column past the pane and `overflow-x-hidden` clipped every row's right edge: the hover
    archive, the compact "…" menu (touch) and the time. Fix: the list grid is `grid-cols-1` (`minmax(0, 1fr)`) on
    every tab.
  - **Today's alert banner** (alert signals, e.g. main red) was a bare link. Web: `AlertCard` has the row controls
    (hover icon, compact menu on touch, right-click; `group`, `data-inbox-row-key`). iOS: the banner is a
    `SwipeableInboxRow` (swipe left reveals Archive, right marks read) like every other row.
  - (Patch 46 is the parked `contango/inbox-stale-asks` draft, not on `contango/main`.)
- **Commit:** `fix(inbox): every inbox card archives on hover, incl. long titles and Today's alert (contango patch 47)`.
- **Touches:** `packages/views/inbox/components/smart-tabs{,.test}.tsx`, `apps/mobile/components/inbox/inbox-tabs.tsx`,
  `apps/mobile/components/inbox/inbox-tabs-archive.test.ts` (+ `apps/mobile/vitest.config.ts` include). Tests render
  every card type on every tab (alert, Today card, grouped Decisions row, Merges approval and post-merge, Everything
  else) and assert the archive affordance archives that card.
- **Upstream status (v0.14.1):** upstream's own rows archive on hover everywhere: since patch 43's port the Work
  panel lists every tab's rows as upstream's rows (hover archive, snooze, context menu), so this patch only covers
  what upstream doesn't draw: the page view's cards (the alert banner, the list grid) and the iOS banner.
- **v0.14.1 port:** applied on patch 43's page view. iOS: two asks on one card are one row since patch 14's port
  (one row per card), so archiving that row sends one id (the server archives the whole card); the test's
  expectation changed accordingly.
- **Drop when:** fold into patch 43 (web) and 45 (iOS).

### 48. Role mention groups (`@devops`, `@be`, `@fe`, `@ux`, `@dev`)

- **What:** owner 2026-11-16 (approved): asks for a role go to a named group, not a person, so a holiday or a
  handover is one membership change instead of edits to prompts and scripts. Upstream has no groups of people
  (`@all` is everyone; `@squad` wakes an agent leader).
  - **Data:** `member_group` (handle `^[a-z][a-z0-9-]{1,23}$`, name, description, optional fallback person,
    archived_at) and `member_group_member` (ordered people). Migrations `628_member_group` (tables, no foreign keys),
    `629_member_group_handle_index` (one concurrent unique index on live handles), `630_issue_ask_addressee_group`
    (widens `issue_ask`'s addressee checks to `group`). Workspace deletion removes both tables' rows; a person who
    left the workspace is ignored (duty is computed from current members).
  - **On duty** (`internal/membergroup.OnDuty`, the one rule the server and the API share): members without a full
    day of time off today (patch 38); else their backups who aren't away; else the fallback; else every member (they
    see it when back). A half day off still gets the mention.
  - **Mention:** `[@devops](mention://group/<id>)` (`util.MentionRe` gains `group`). `notifyMentionedMembers`
    expands it next to `@all`: each person on duty gets an ordinary `mentioned` item with
    `details.mention_via = "group"` plus `mention_group_id` / `mention_group_handle` (people named directly keep
    `mention_via = "member"`). Author skip, `mentioned` mute and per-issue dedupe unchanged. Agents may mention a group; like patch 41, a flood is dropped: the same non-member author mentioning
    the same group on more than 5 cards in 10 minutes notifies nobody for the extra cards (comment kept, logged
    `dropping @group mention`). `hasMemberMention` counts a group, so a group ask doesn't fall back to the squad
    leader; a group is never added as an issue subscriber; quick actions refuse group mentions like the others.
  - **Asks:** `multica issue ask create --to @devops` addresses the group (`addressee_type = 'group'`, id = the
    group); the comment ends with the group mention. Any member's reply in the thread answers it (patch 30's rule).
  - **API:** `GET /api/groups`, `GET /api/groups/{id|handle}`, `GET /api/groups/{ref}/on-duty` (members and agents);
    admins: `POST /api/groups`, `PATCH /api/groups/{ref}`, `PUT /api/groups/{ref}/members` (ordered `user_ids`),
    `DELETE` (archives). A handle can't be reserved (`all`, `operator`, …), a person's handle or an agent's name.
  - **CLI:** `multica group list | get | on-duty [--first] | create | update | archive | members set <group> <people…>`.
  - **Clients (web/desktop/iOS):** `GET /api/groups` through a zod schema (404 from an older server = no groups);
    the @ picker lists groups after "All members" and before people (`@handle`, name, "N people", Group badge;
    matched on handle, name and description) and inserts `[@handle](mention://group/<id>)`; a group mention renders
    as a mention chip with a people icon; a `mentioned` inbox row reached through a group reads "Mentioned via
    @handle" (Classic and Smart lists; a mention folded into a Smart signal keeps the signal's text). iOS offers
    groups in the composer suggestion bar and the mention picker. Older clients show a group mention as styled text.
- **Commit:** `feat(groups): role mention groups @devops, @fe, ... with on-duty expansion (contango patch 48)`.
- **Touches:** ours `server/internal/membergroup/`, `server/internal/handler/member_group{,_test}.go`,
  `server/cmd/server/contango_group_mention{s,_test}.go`, `server/cmd/multica/cmd_group.go`,
  `server/pkg/db/queries/member_group.sql` (+ generated). Upstream hooks: `util/mention.go` (regex),
  `handler/guest.go` (guests may not mention a group), `cmd/server/private_project_routes_test.go` (route walk),
  `notification_listeners.go` (expansion + details), `subscriber_listeners.go` (skip), `handler/comment.go`
  (`hasMemberMention`), `handler/squad.go` (`commentMentionsAnyone`), `handler/quick_action.go` (regex),
  `cmd/server/router.go`, `cmd/multica/main.go`, patch 30's `service/issue_ask.go`, `handler/issue_ask.go`,
  `cmd_issue_ask.go`; registries `cmd/migrate/main.go`, `migrations_lint_test.go`,
  `workspace_delete{.sql,_manifest_test.go}`.
  Clients: ours `packages/core/member-groups/queries.ts`, `packages/core/inbox/via-group{,.test}.ts`,
  `packages/core/api/member-groups.test.ts`, `packages/views/common/group-mention-chip.tsx`,
  `apps/mobile/data/queries/member-groups.ts`, `apps/mobile/lib/mention-groups{,.test}.ts`. Upstream hooks:
  core `api/client.ts`, `api/schemas.ts`, `types/api.ts`, `package.json`, `issues/comment-trigger-outcomes.ts` (regex);
  ui `markdown/Markdown.tsx` (regex); views `editor/extensions/mention-suggestion.tsx`, `mention-view.tsx`,
  `editor/content-editor.tsx` (warms the groups cache), `rich-content/rich-content.tsx`,
  `inbox/components/inbox-detail-label.tsx`, locales `editor.json` + `inbox.json`; mobile `data/api.ts`,
  `lib/mention-serialize.ts`, `data/stores/mention-draft-store.ts`, `components/issue/{mention-suggestion-bar,
  composer-attachment-row}.tsx`, `components/issue/pickers/mention-picker-body.tsx`, `lib/markdown/markdown.tsx`,
  locales `issues.json`.
- **Upstream status:** none as of v0.14.1. Upstream has no groups of people (`member_search_access` is search-index
  bookkeeping; `MentionRe` is `member|agent|squad|issue|all`). It added `details.mention_via` (`member`/`all`;
  `squad` no longer written) and `inbox.WakesSnooze`, which we now use instead of our own `via_group`.
- **v0.14.1 port:**
  - Expansion re-ported into upstream's `reach()` / `inbox.Deliver` structure in `notifyMentionedMembers`: a person
    named directly stays `mention_via = "member"`; a group outranks `@all`. The details are flat strings
    (`mention_group_id`, `mention_group_handle`), as inbox details are read on every client (mobile drops object
    values). Items written before the rebase keep `details.via_group = {id, handle}`; the web label reads both.
  - **Snooze:** a group mention ends a snooze like a direct one (upstream's `WakesSnooze` treats every
    `mention_via` but `all`/`squad` as personal): the person on duty is the one asked. Tested.
  - **Guests (upstream MUL-9420):** guests get 404 on every `/api/groups` read, can't be a group member or its
    fallback, and may not write a group mention (`guestMentionForbidden`, message now "agents, squads, groups or
    everyone"); the web and iOS @ pickers offer no groups to a guest. Writes stay `RequireHumanActor` + workspace
    admin, so a task-token run (upstream's lowest-role cap) can only read. Private projects: group mention items
    go through `inbox.Deliver`, which skips people outside the issue's private project; `groups/{ref}` is listed
    in the private-project route walk (a group is workspace-wide).
  - CLI: `group` is in `multica --help`'s core commands; `issue ask create --to @handle` asks `/api/groups` first
    (the patch-30 CLI test fakes it).
  - Picker unions with upstream's new `project`/`doc` mention items (web) and the guest-aware candidate lists
    (iOS). pt-BR and ru strings added. Migrations 628–630 keep their names; stems added to the lint exemptions.
- **Drop when:** upstream ships mentionable groups of people.
- **v0.17.1 port:** the @ picker lost its tabs upstream (559e572160): groups are in the flat list after people and before `@all`, and the group tag uses upstream's plain label. The mention regex is upstream's (with `squad`) plus `group`. Turn settlement (d5a62bcbe2) took only `@member` as directed: `notifyMentionedMembersReach` returns who a `@group` reached and settlement treats them as directly addressed, so the comment goes to them live and bystanders stay quiet (owner decision 4, `TestContangoTurnSettlementMentions`).

### 49. Every inbox entry the badge counts is on a tab (card-less reminders, finished merge asks)

- **What:** owner 2026-11-16: the unread count showed an entry no tab listed, findable only in the sections view. The
  example: the feeder's `reminder:pending` signal ("2 asks waiting on you", no card, buttons opening two cards). The badge (`CountUnreadInboxByWorkspace`) counts every unarchived card whose newest entry is unread, a
  card-less entry as its own card; patch 43's tab model dropped two kinds:
  - `digest:` / `reminder:` signals (left out on purpose in patch 43; all card-less). Now Today's **notices**: with any
    other card-less decision/access/blocking/merge ask, a compact banner on top of Today (title, summary, body, link
    buttons; a link to a card on this deployment opens in the app) with the row archive (hover icon, compact menu,
    right-click; iOS swipe). Today's badge adds unread notices.
  - Finished merge asks (PR merged/queued/closed, card done/queued/cancelled), and whatever folded into them (a comment
    on that card): hidden on screen. Now in Everything else, never archived.
  - Every other kind was already listed: mentions incl. patch 48's "via @group" (Everything else, or folded into the
    card's ask), card-less system entries (autopilot, quick create: Everything else), fyi/stalled/alert signals with or
    without a card, Held cards (Decisions). There are no chat inbox entries. Classic's header filters can still hide rows.
  - `tabHomeEntries(model)` lists each tab's own entries (each entry once); `smart-tabs.fixture.ts` (`everyInboxKind`,
    `unreadBadgeKeys(items, now)`, the badge's SQL rule) drives core/web/iOS tests: badge == the tabs' unread cards,
    and every badge card has a row on some tab.
- **Commit:** `fix(inbox): every entry the unread badge counts is on a tab (contango patch 49)`.
- **Touches:** `packages/core/inbox/smart-tabs{,.test}.ts`, `packages/core/inbox/smart-tabs.fixture.ts` (+ `package.json`
  export), `packages/views/inbox/components/smart-tabs{,.test}.tsx`, `apps/mobile/components/inbox/inbox-tabs.tsx`
  (`NoticeCard`, `TabActions.onOpenUrl`), `apps/mobile/app/(app)/[workspace]/(tabs)/inbox.tsx`, tests
  `apps/mobile/components/inbox/{inbox-tabs-archive,inbox-screen}.test.ts`, locales `inbox.json` (`smart.tabs.notice`,
  web 9 + mobile 3; `smart.tabs.lists.notices`), `docs/contango/SMART-INBOX.md`.
- **Upstream status (v0.14.1):** upstream's badge SQL (`CountUnreadInboxByWorkspace`) now also leaves out snoozed
  rows (MUL-9333), issues in private projects the reader can't see (MUL-8472) and, for a guest, anything outside its
  projects (MUL-9420). The list API leaves out the same rows, so the tabs only had to follow on snooze.
- **v0.14.1 port:** the fixture's badge rule follows upstream's: `unreadBadgeKeys(items, now)` skips rows snoozed at
  `now`, and the fixture gained a snoozed mention, a snoozed decision ask (both "not counted": on no tab, not in the
  badge) and a mention whose snooze ran out (back on a tab and in the badge); a core test pins "snoozed is out of the
  badge and every tab alike" (core's `buildInboxTabs` drops snoozed rows since patch 43's port). Upstream's archive
  paths (auto-archive, the 2,000-row cap) archive rows, which leave the badge and the tabs together. The group
  mention case uses patch 48's new `mention_via: "group"` details. Today's notices are also a headed list
  ("Reminders") at the top of the Work panel's Today rows. pt-BR and ru strings added.
- **Drop when:** fold into patch 43 (web) and 45 (iOS).
- **v0.17.1 port:** the every-kind fixture has `agent_question` and `issue_snoozed`.

### 50. Find an issue by id on the Issues screen, the ⌘K palette and iOS search

- **What:** owner 2026-11-16: the Issues screen needs a way to find an issue by id. Before: board/list/swimlane had no search
  box at all; the table's box matched `CTG-2850`/`2850` only inside the view's filters (a done card under a "not done"
  filter stayed hidden) and treated `ctg 2850`/`#2850` as title words; the palette and iOS search found ids only through
  the full-text search (slow once closed cards are included) and missed `ctg 2850`; an unknown id just showed "No results".
  - `parseIssueRef(text, prefix)` (core `issues/issue-ref.ts`): `CTG-2850`, `ctg-2850`, `ctg 2850`, `CTG2850`, `#2850`,
    `2850` and pasted issue links → `CTG-2850`; other prefixes, out-of-int4 numbers and words → null.
  - The lookup is the autolink's exact `GET /api/issues/{identifier}` (`issueIdentifierOptions`, unique
    `(workspace_id, number)` index), never `/api/issues/search`: instant, any status. No server change.
  - Issues screen: a "Go to ID…" box in the view header (board/list/swimlane/gantt; never filters) and the table's own
    search box show a pinned row under the box: the issue (status icon, id, title, "Open ↵"), "Looking up…", or
    "CTG-2850 doesn't exist in this workspace". Enter opens it (Cmd/Ctrl+Enter or Cmd-click: new desktop tab).
  - ⌘K palette: a first "Go to issue" group with the same row (cmdk value `goto:<id>`, selectable while loading so
    Enter opens it at once); the issue is dropped from the full-text groups below. Works in `#` issue scope too.
  - iOS search: same pinned row first (`issueByIdentifierOptions`, key `issues/<ws>/identifier/<id>`), return key opens.

- **Commit:** `feat(issues): find an issue by id on the Issues screen, the palette and iOS search (contango patch 50)`.
- **Touches:** `packages/core/issues/issue-ref{,.test}.ts` (+ `package.json` export),
  `packages/views/issues/hooks/use-issue-ref-lookup.ts`, `packages/views/issues/components/issue-ref-jump{,.test}.tsx`,
  `packages/views/issues/components/table-view.tsx`, `packages/views/issue-views/view-header.tsx`,
  `packages/views/search/root-view.tsx`, `packages/views/search/search-command.test.tsx`, locales `issues.json`
  (`id_jump`, web 7 + mobile 3), `apps/mobile/app/(app)/[workspace]/search.tsx`, `apps/mobile/lib/search-rows{,.test}.ts`,
  `apps/mobile/data/queries/{issues,issue-keys}.ts`.
- **Upstream status (v0.14.1):** upstream #12063 (`49a5cf2d7`, MUL-10620) answers a *full* identifier in
  `GET /api/issues/search` from an indexed point lookup (no comment scan) and ranks it first, which fixes the slow
  palette search for `CTG-2850`. Still ours: the "Go to issue" row and its "doesn't exist" state, the Issues-screen
  box, the loose forms (`ctg 2850`, `#2850`, `CTG2850`, `2850`, pasted links) and iOS. Our row reads the exact
  `GET /api/issues/{identifier}`, as before.
- **v0.14.1 port:** palette merged against upstream's `BestMatchGroups` (best matches are people, agents, squads and
  projects, never issues, so the pinned row does not repeat one) and its guest gate; the found issue is still taken
  out of the full-text groups. Navigation goes through `issueRouteRef` (upstream's branded issue route segment).
  Ellipses are ASCII (`...`), per upstream's copy-hygiene test. pt-BR and ru strings added.
- **Drop when:** upstream ships go-to-by-id in issue search.
- **v0.17.1 port:** upstream's palette test for bare numbers and identifiers (MUL-11684) expected Enter before results to do nothing; our pinned "Go to issue" row opens the id's page, so that test now checks it never opens a setting and opens the id. The pinned group stays first above upstream's new settings group.

### 51. Inbox signal bodies render as Markdown (issue chips); MVP holds on the Squad tab

- **What:** owner 2026-11-17 (approved): the Today roll-ups (the feeders' MVP digest) should list every card as Multica's
  issue chip, showing its current status, instead of a capped plain-text list; and the MVP driver's "who is blocking
  what" card belongs on the Squad tab.
  - Server: `signalBodyMaxLen` 600 → 8000 runes (`inbox_signal.go`; error text and validation test, plus an 8000-rune
    multi-byte body that is stored whole).
  - Web: a signal's body renders through `RichContent` (`SignalBody`, compact density) in Today's notices, the Decisions
    brief's body fallback, the open card's signal brief and the card-less detail (signals only; other card-less
    types keep plain text). `[CTG-N](mention://issue/<uuid>)` is the issue chip (status icon, id, title; hover card);
    plain-text bodies keep their line breaks (remark-breaks).
  - iOS: the notice banner and the signal detail sheet render the body with `@/lib/markdown` (mention links open the
    issue; mobile shows them as links, not status chips: no chip renderer in the native Markdown).
  - Squad tab: the feeder's snapshot may carry `mvp_holds` `[{user_id, name, asks, mvp, oldest_h}]` (the ops
    feeder, from the MVP driver's facts); `squadLoadRows` joins it to the inbox load by user id. Web: two
    columns, Holds MVP and Oldest wait (most MVP first, then open asks); iOS: a second line per person. Optional field:
    an older feeder or a bad value shows "—". No server change (the snapshot is opaque JSON).

- **Commit:** `feat(inbox): signal bodies render as Markdown with issue chips; MVP holds on the Squad tab (contango patch 51)`.
- **Touches:** `server/internal/handler/inbox_signal{,_test}.go`, `packages/views/inbox/components/signal-body{,.test}.tsx`,
  `smart-tabs{,.test}.tsx`, `smart-inbox.tsx`, `inbox-page.tsx`, `packages/core/inbox/squad{,.test}.ts`, locales
  `inbox.json` (`col_holds_mvp`, `col_oldest_wait`, `mvp_note`: web 7; `load_mvp`: mobile 3),
  `apps/mobile/components/inbox/{inbox-tabs,signal-detail}.tsx`, `inbox-tabs-archive.test.ts`, `docs/contango/SMART-INBOX.md`.
- **Upstream status:** none as of v0.14.1 (the signal API and the tabs are ours). Upstream rewrote `rich-content.tsx`
  (issue mentions now render as `IssueMentionCard`), which `SignalBody` uses unchanged.
- **v0.14.1 port:** the 8000-rune body limit and the opaque `PUT /api/inbox/squad` snapshot (`mvp_holds`) are kept
  as is (ops tooling depends on both). A test pins the body cap at or below upstream's comment cap
  (`fieldlimit.CommentContentMaxChars`, 65,536 characters): the body renders like a comment. The signal-body test
  stubs upstream's `IssueMentionCard` (was `IssueChip`). The sections view's own Smart page and its test are gone
  since patch 14's port; the brief there is `SignalBrief`. pt-BR and ru strings added.
- **Drop when:** fold into patch 14 (body limit and renderer) and 43/45 (Squad columns).

### 52. Read-only doc folders for mirrored content

- **What:** a Docs folder can mirror a Git repository that a sync bot writes. Everyone else reads and discusses
  it; changes go through pull requests on the repository, started from a doc discussion that tags an agent.
  Upstream lets every member and agent edit every doc.
  - Config (read once at startup; empty folders = off, upstream behaviour):
    `MULTICA_READONLY_DOC_FOLDERS` (comma-separated folder UUIDs; each folder, every folder below it at any depth,
    and every doc in them is read-only), `MULTICA_READONLY_DOC_WRITERS` (comma-separated member emails that may
    still write there, e.g. the sync bot's account; case-insensitive; agents are never writers, whoever they act
    for), `MULTICA_READONLY_DOC_DEFAULT_AGENT_ID` (optional agent UUID, see routing). Malformed UUIDs are skipped
    with a warning.
  - Server (`doc_readonly.go`): `allowDocTreeWrite` / `allowDocWrite` refuse non-writers with 403, code
    `doc_read_only`, "This doc (folder) mirrors a Git repository and is read-only here. Comment on a passage to
    propose a change." on PATCH (edit and restore), POST `/edits`, move (out of, within, or into a read-only
    folder), delete, create doc in, and folder create/rename/move/delete in or of a read-only folder. Folder
    ancestry is a bounded walk over `ListDocFolders` (one query, only when the feature is on). Reads, search,
    history and every doc comment operation are unchanged.
  - Live co-editing: `CreateDocCollabTicket` issues a read-only ticket (`ro`, already honoured by apps/collab:
    the Hocuspocus connection is `readOnly`, its updates are dropped) to a non-writer on a read-only doc. It fails
    closed (read-only) when the folders cannot be read.
  - API: `read_only` on doc and folder JSON, per caller (false for a writer): set on `GET /api/docs` (tree) and
    `GET /api/docs/{id}`; other responses and `doc:updated` events carry `false`, so the web also inherits it from
    the folders (`isDocReadOnly` / `isDocFolderReadOnly` in core `docs/tree.ts`).
  - Routing (`docCommentAgentIDs`): on a read-only doc with the default agent set, a member's new discussion
    (no parent) that mentions nobody (no member, group, agent, squad or @all) starts a run for that agent, through
    the same `canInvokeAgent`/archived/runtime checks. Replies and mentions keep upstream routing. A default agent
    not in the doc's workspace is ignored (logged once).
  - Web: read-only docs show a banner ("Read-only mirror. Comment on the doc or a passage to propose a change; changes land
    through the source repository."), a static title, and the editor with `readOnly` (new mount-time
    `ContentEditor` prop: Tiptap `editable: false`; the bubble menu offers only the selection action, so
    select-and-Comment still works; no slash menu, block handles or uploads); no draft saving; Move/Delete hidden.
    The tree hides row actions and dragging for read-only items and refuses drops into read-only folders; the move
    dialog disables read-only destinations; an empty read-only folder page has no New buttons; history hides
    Restore. No "last sync" line: the doc payload has no version message.

- **Commit:** `feat(docs): read-only doc folders for mirrored content (contango patch 52)`.
- **Touches:** `server/internal/handler/doc_readonly{,_test}.go` (new), hooks in `doc.go`, `doc_collab.go`
  (`EditDoc`, ticket), `doc_task.go` (one call), `handler.go` (field + env); `packages/core/types/doc.ts`,
  `packages/core/docs/{schemas,tree}.ts` (+ tests), `packages/views/docs/components/{doc-page,doc-tree,move-dialog,
  docs-home-page,doc-history-page}.tsx`, `doc-read-only.tsx` (new), `doc-page.read-only.test.tsx` (new),
  `doc-tree.panel.test.tsx`, `packages/views/editor/{content-editor,bubble-menu}.tsx` (+ bubble test), locales
  `docs.json` (`read_only.banner`, web 9). No migration. iOS has no Docs screen.
- **Upstream status:** none as of v0.14.1 (no per-doc or per-folder permissions).
- **Drop when:** upstream adds doc/folder permissions (read-only or per-role write): map the configured folders
  onto them, keep only the default-agent routing if upstream lacks it, and drop `ContentEditor.readOnly` if
  upstream ships its own read-only editor mode.
- **v0.17.1 port:** onto upstream's doc-level comments, long-draft notice (hidden on read-only docs), comment shortcut and guest-hiding mentions. The banner now says "Comment on the doc or a passage" in all nine locales.

### 53. Remote MCP apps without Composio, and Paper

- **What:** upstream's remote MCP apps (MUL-9792) talk straight to an app's own MCP server, but only start inside the
  Composio setup (API key plus the `composio_mcp_apps` flag). They now start whenever `MULTICA_APPS_SECRET_KEY` is set.
  - Server: `connectedapps.New` accepts a missing Composio service when remote apps are available (`RemoteOnly()`).
    Then the catalog allows only remote apps, accounts and agent apps left from an earlier Composio setup are kept but
    not listed, mounted or counted, and the `composio_mcp_apps` flag does not apply. With Composio on, nothing changes.
    Composio configured but switched off by its flag also counts as "without Composio".
  - Web/Desktop: `/api/config` reports `connected_apps_remote_only`; the Apps surfaces then appear without the
    Composio flag, the Composio toolkits request is skipped, and logos show the app's initial instead of loading from
    Composio's logo host.
  - Paper (`https://mcp.paper.design`) is built in next to Mobbin.
  - `MULTICA_REMOTE_APPS` (optional, comma-separated) picks built-in apps by slug or adds others as `slug=https://…`.
    Invalid entries are logged and left out; if none is valid, remote apps stay off.
  - An account belongs to the address it was connected at: `remote_app_oauth_client.app_slug` holds `slug=address` for
    an app that is not at its built-in address, so moving an app asks for a new sign-in instead of reusing its tokens.
  - OAuth: an app whose server lists no scopes is asked for `offline_access` when its authorization server has that
    scope, so the access token can be refreshed. Mobbin lists its own scopes and is unaffected.
- **Commit:** `feat(apps): remote MCP apps without Composio, and Paper (contango patch 53)`.
- **Touches:** `server/internal/connectedapps/{service,remote,catalog,gateway,requests}.go`, `cmd/server/router.go`,
  handlers `connected_apps{,_remote}.go`, `integrations_composio.go`, `daemon.go`, `config.go`, `service/task.go`,
  `pkg/remotemcp/oauth.go`; core `feature-flags`, `config`; views that read the Composio flag; self-host compose,
  `.env.example`, environment-variables docs in every locale. No migration.
- **Upstream status:** none as of v0.15.0. Generic, worth proposing upstream.
- **Drop when:** upstream starts remote MCP apps without Composio and ships Paper (or a configurable list).
- **v0.17.1 port:** the claim keeps upstream's quick-create skip; upstream's new run_only autopilot mounting goes through the same overlay gate. Without Composio, the native Feishu / Lark CLI app (MUL-11014) is not built either, so it stays off in our remote-only setup (owner: keep Lark off; also block `/api/apps/lark/proxy` at the edge).

## Dropped at v0.14.1

Patches whose "Drop when" held at the v0.14.1 rebase. Kept here for the record; none of their code is
on the branch.

### 8. A Codex preamble before tool calls is not the run's output

- **What:** on the v2 item protocol, a turn that narrates ("I'll check …"), runs tools and ends
  without a `final_answer` reported the preamble as `Result.Output`. Commentary-phase messages no
  longer feed the fallback, and a tool item started after the last message clears it
  (`onToolActivity`). Legacy `agent_message` protocol unchanged.
- **Commit:** `fix(agent): a Codex preamble before tool calls is not the run's output (contango)`.
- **Touches:** `server/pkg/agent/codex.go` (`codexClient` fields, item/started and agent message
  handlers). Daemon code, so it ships in the fork CLI, not the backend image.
- **Upstream status:** half fixed in v0.7.2 by MUL-8240 (#9521, `codexOutputSelection`): a message
  labelled with any phase other than `final_answer` (e.g. `commentary`) no longer becomes the output.
  Since the v0.8.1 rebase our patch is only the other half: `onToolActivity` →
  `codexOutputSelection.observeToolActivity()` forgets an unlabelled preamble once a tool item starts
  after it.
- **Drop when:** upstream's fallback also ignores an unlabelled message followed by tool activity.
- **Dropped at v0.14.1:** upstream MUL-10116 (`3f81d3933`, `fix(agent): stop reporting Codex narration as
  a run's result`, #11472) ships `codexOutputSelection.observeToolActivity(callID, started)` with
  start/end pairing, which covers everything ours did. Not ported; the old commit stays on the pre-rebase
  `contango/main` history only.

### 20. An archived inbox selection stays on the inbox

- **What:** the inbox page treats a `?issue=` selection that is not in the inbox list as a shared link and opens the
  issue page. The desktop app restores its Inbox tab with the last selection, so once that row was archived (by the
  smart inbox feeder or the user) every visit to the Inbox bounced to that issue (owner 2026-11-07).
  The inbox view now also runs the archive lookup for an unresolved selection: a row in
  the user's own archive clears the selection and stays on the inbox; a key that was never in this inbox still opens
  the issue (upstream's shared-link behaviour, kept). Numbered 20: 19 is the MVP page on `contango/mvp-page`.
- **Touches:** upstream files: `packages/views/inbox/components/inbox-page{,.test}.tsx`.
- **Migrations:** none.
- **Upstream status:** none (worth offering upstream: it affects their desktop app too).
- **Drop when:** upstream stops redirecting a restored archived selection.
- **Dropped at v0.14.1 (owner 2026-12-04):** replaced by upstream's inbox selection: the selection
  store remembers resolved keys (`rememberResolvedKey` / `lastResolvedKeyByWorkspace`) and the row an
  Inbox action left (`leftRowKeyByWorkspace`), a row taken out by something else stays in place as a
  kept row (`keepOpenInboxRow`), and archiving auto-advances to the next row. Smart rows are keyed
  like every Inbox row since patch 14's port, so a signal id is never a selection key. Not ported.

### 24. A stale inbox selection opens the inbox with nothing selected

- **What:** patch 20 only recognised an archived selection when the archive lookup returned a row under the same key.
  Smart rows are keyed by the signal's id, and the lookup matches by issue, so a selected signal that left the list
  came back empty and the page opened its inbox-row id as an issue (not found); an issue-keyed selection whose card
  has an action signal now, or whose lookup failed, opened the card page (owner 2026-11-08). On the main list an
  unresolved selection now: follows its issue's row if that row is listed under another key; clears when the row is
  in the archive, the lookup failed, or the key is not an issue (one `getIssue`); and opens the issue only for a real
  issue this inbox never held (upstream's shared link, kept). The archived sub-view is unchanged.
- **Touches:** upstream files: `packages/views/inbox/components/inbox-page{,.test,-query.test}.tsx`.
- **Migrations:** none.
- **Upstream status:** none. The signal key is ours (patch 14); the failed-lookup path is patch 20's.
- **Drop when:** with patches 14 and 20.
- **Dropped at v0.14.1 (owner 2026-12-04):** replaced by upstream's inbox selection: the selection
  store remembers resolved keys (`rememberResolvedKey` / `lastResolvedKeyByWorkspace`) and the row an
  Inbox action left (`leftRowKeyByWorkspace`), a row taken out by something else stays in place as a
  kept row (`keepOpenInboxRow`), and archiving auto-advances to the next row. Smart rows are keyed
  like every Inbox row since patch 14's port, so a signal id is never a selection key. Not ported.

### 42. Issue search skips comments on closed issues

`GET /api/issues/search` hit its statement timeout (503) on a large workspace. Upstream's candidate-first query
lowercases and aggregates **every** comment in the workspace before joining to the eligible issues, even when closed
issues are excluded and only a fraction of those comments can match; the plan showed a large on-disk sort.

- `buildSearchQuery`: when closed issues are excluded (the default), the comment scan is limited to
  `c.issue_id IN (open issues of the workspace)`, the same predicate as `issue_matches`. Results are unchanged
  (comments on other issues could never reach `ranked_candidates`); `include_closed=true` still scans every comment.
  The sort then fits in memory.

Files: `server/internal/handler/issue.go`; tests `search_test.go`, `search_candidate_parity_test.go` (closed issue
matched only by a comment).
Drop when: upstream filters the comment scan by the eligible issues, or indexes it.

- **Dropped at v0.14.1:** upstream #10098 (`10d4496df`, `perf(search): prune terminal-issue comments in open-only
  issue search`, in v0.8.2) is the same fix: with `include_closed` false, `comment_matches` gets an `EXISTS` on
  `issueWhere`, so closed issues' comments are skipped before `LOWER(c.content)` and the aggregation;
  `include_closed=true` is unchanged. A cherry-pick would have stacked our `IN` clause on top of it. Not ported; the
  old commit stays on the pre-rebase `contango/main` history only. Upstream's `search_open_comments_test.go` covers
  the closed-issue-comment case.

### 44. The inbox opens nothing on its own

Owner 2026-11-12: with nothing selected, the inbox's content pane shows nothing. The content pane holds a card only while the user picked one (click, arrow key, deep link / `?issue=`);
otherwise it shows the existing empty state ("Select a notification to view details"). Tabs, Smart and Classic.

- Archive / restore of the open row clears the selection (`clearSelectionIfOn`) instead of upstream's
  `advanceSelectionPast`, which opened the next (or previous) row.
- Tabs: switching tabs clears the selection (`InboxTabsView` `onClearSelection`); so does the open row leaving the
  tab in view (re-ranked out of Today, a finished merge ask). A selection the tab never listed (a deep link to a card
  on another tab) stays open.
- Unchanged: mark read never moves the selection; a row that leaves the list already cleared it; the first arrow
  press with nothing selected opens the first row; compact widths show the list until a tap; a click still scrolls
  to the tagging comment.

Files: `packages/views/inbox/components/{inbox-page,smart-tabs}.tsx`; tests `inbox-page.test.tsx` ("empty content
pane"), `smart-tabs.test.tsx` ("selection"), `smart-inbox-list.test.tsx`, `inbox-page-query.test.tsx` (restore).
Rebase check: upstream's archive handler in `InboxPage` (`advanceSelectionPast` must not come back).
Drop when: never on its own (ours).

- **Dropped at v0.14.1 (owner 2026-12-04):** upstream's inbox selection replaces it. Upstream moves an archive,
  delete or auto-archive of the open row on to the next row (`advanceSelectionPast`, the settled notice's "Next"),
  keeps a row taken out by something else in place as a kept row (`use-kept-open-inbox-row`), and J/K walk the
  listed rows. Since patch 43's port the Work panel lists the open tab's rows, so moving on stays on that tab, and
  switching tabs keeps the open card. Not ported; the old commits stay on the pre-rebase `contango/main` history
  only.


## Last rebase

**2026-12-23, v0.15.0 → v0.17.1** (branch `contango/rebase-v0.17.1`). Owner approved the upgrade on 2026-12-23. Four
upstream releases (v0.15.1, v0.16.0, v0.16.1, v0.17.0) and v0.17.1, 445 commits; v0.17.1 was published 2026-12-21, so
the earliest cutover under the 4-day rule is 2026-12-25. Method as before: a fresh branch from the tag, `git
cherry-pick -n` of each patch's commit in order, conflicts resolved, the same subject; fixes found by the build and
tests were folded into the patch they belong to. No patch dropped. Entries with a "v0.17.1 port" note changed in
substance; the others merged cleanly or with import/locale unions.

Owner decisions (v0.17.0 and v0.17.1 owner summaries), each its own commit so it can be reverted alone:

1. Agents kept off question cards while `MULTICA_ASKS` is on: `feat(asks): keep agents off question cards while our
   asks are on (contango patch 30)`. Porting asks onto questions is a later step.
2. Migration `960_contango_autopilot_job_mode`: `fix(autopilots): keep 'job' in the execution mode check across
   upstream 960/961 (contango patch 22)`.
3. Secret scanning stays in its default notify mode: no change.
4. Turn settlement: `fix(notifications): an agent's @all stays silent in turn settlement (contango patch 41)` and
   `fix(notifications): a @group reaches the people on duty as a directed mention in turn settlement (contango patch 48)`.
5. Author-only comment edits accepted (upstream a3c51c6937): no fork code edits others' comments. Tooling: `pr-watch.py`
   tells a merger to `comment update` its merge ask, which can be another merger's (see the port report).
6. `feat(inbox): agent questions are decisions, snooze reminders a Today notice (contango patch 39)` (39, 43, 49, 1),
   `fix(docs): an agent's @all in a doc discussion notifies nobody (contango patch 41)`, `fix(server): review and
   PR-comment webhooks bump the PR row (contango patch 6)`; Lark stays off (53's port).

Behaviour that changed under a clean or near-clean merge (details in each entry): 5 (delivery obligations), 15
(`applyOutcome`), 22 (chat_turn next to job), 27 (new waiting-summary query), 30 (issue delete in code), 34 (snooze
transactions), 36 (single accepted-comment enqueue; `thread_parent` kept when the root's agent spoke last), 37
(parked gate), 50 (upstream's palette test vs our pinned id row), 52 (doc-level comments), 53 (Lark). Found only by
the build or the tests: 5, 15, 22 (scheduler test arguments), 30, 36, 38, 48, 50.

Branches outside `contango/main`: `contango/fallback-mentions` and `origin/contango/pr-review-events` predate the
v0.14.1 rebase; every commit on them is already in patches 1-6 on `contango/main` (fallback mentions 5, push text 1,
squad-leader wake 4, review webhooks 6). Not ported separately.

Migrations: upstream now owns up to 963 (gaps 863-867, 874-884 left alone). New fork migration
`960_contango_autopilot_job_mode` (stem shared with upstream's 960 on purpose; in `contangoMigrationStems`). **Next fork
number: 964.**

Lockfile: upstream's plus our mobile push packages and `node-gyp`, regenerated with `pnpm install --lockfile-only` under
`minimumReleaseAge: 5760` with no exclusions (the newest package new to us, `read-excel-file@9.3.28`, is from
2026-12-14); `pnpm install --frozen-lockfile` passes.

Checks (2026-12-23, on this machine): full Go suite against a scratch pgvector Postgres 17 (`scripts/test-go.sh`
groups, without `-race`): 31,680 passed, 166 skipped, 1 failed (`TestLocalStorageUploadsAreWorldReadable`, only under
this machine's umask 0077; passes with 022; the fork does not touch storage). `go vet ./...`, sqlc regenerates with no
diff. Typecheck of every workspace but docs (mobile included); lint: warnings only. Vitest: core 4,399, ui 559, web 536,
desktop 1,347, collab 52, ee 31, eslint-config 159, mobile 597, all passing; views 11,610 passed and 8 failed in the
full run, all 5 s timeouts on a loaded 6-core machine (or a follower of one in the same file), and each passes when
its file or test runs alone. Migration path: a database at the old `contango/main` schema (`dd95e29814`, through
`813`) with job autopilots, asks, groups and push devices, migrated with this branch: 129 migrations, no error, the
check validated with `'job'`, job rows writable, and the schema equal to a fresh database's. Without our 960 file the
same database stops at 961 (`check constraint ... is violated by some row`). Undoing 961 and our 960 and applying
them again keeps `'job'`; a full down (to upstream's forward-only 494) and up again gives the same schema.

**2026-12-12, v0.14.1 → v0.15.0** (branch `contango/rebase-v0.15.0`). One minor release. Method: a fresh branch
from the `v0.15.0` tag, then `git cherry-pick` of each patch's one commit in order; fixes found later were folded into
the patch they belong to. No patch dropped and no fork migration added.

Behaviour that changed under a clean merge, so worth checking again next time (entries 6, 35, 36 and 37 have their own
notes):

- **22:** job status colours use upstream's renamed tokens (`bg-info`, `bg-warning`).
- **23:** upstream writes a `property_changed` timeline line for every property edit. A passive property writes none,
  on the single, delete and batch paths.
- **25, 28:** upstream's list rows have a link stretched over the whole row, so the "Waiting on" line takes a
  `className` and sits above it.
- **26:** the wakeup condition query returns upstream's check counts next to our head baseline.
- **27:** upstream writes timeline lines for wakeups. `recordWakeupActivity` skips a hidden (`wakeup now`) rule in one
  place.
- **29:** upstream dropped heartbeat freshness from run claims, so a seat counts as available when its runtime is
  `online`. Upstream's new `RecoverUndeliveredDispatchedTasks` honours a run pinned to a seat.
- **40:** those timeline lines name the agent, not the member it acts for, when an agent's run disables or deletes a
  rule.
- **41, 48:** upstream holds a run's comment until the work settles unless it names people (`hasHumanMention`). A
  `@group` names people; an agent's `@all` does not.
- **52:** upstream rebuilt the Docs tree (drag to sort, inline rename, private docs). The read-only rules cover its new
  `POST /api/docs/reorder`, the visibility menu, inline rename and "create issue from selection". A mirrored top folder
  can still be sorted among its siblings.
- Desktop pages are lazy routes now (9, 38).
- **0:** the `ee` code (project folders) is back in our builds, since its licence now allows our use.

Migrations: upstream also claimed 779, so `779_issue_dependency_to_blocker` joins `contangoMigrationStems`. New fork
migrations start at 814.

Lockfile: upstream's plus our mobile push packages, locked under `minimumReleaseAge: 5760` with no exclusions.

Checks: full Go suite against a scratch Postgres in the normal build, `go vet`, typecheck, lint, UI-token and
reduced-motion checks, script tests: all pass. Full vitest: 13 of 10,684 views
tests failed on a loaded machine, nearly all 5 s timeouts; each passes when its file runs alone. A database migrated
with the v0.14.1 fork and then with this branch has the same schema as a fresh one. sqlc regenerates with no diff.

**2026-12-04, v0.8.1 → v0.14.1** (branch `contango/rebase-v0.14.1`). Motivation: six minor releases behind,
and upstream had since shipped several of our features (issue blockers, inbox snooze/archive/auto-advance,
search and Codex fixes).

Method: not a `git rebase`. A fresh branch from the `v0.14.1` tag, then each patch ported as ONE squashed
commit (`git cherry-pick -n` of its old commits, conflicts resolved, its entry here updated in the same
commit), in five groups, with build, vet and the touched packages' Go and TypeScript tests green before the
next group. The per-commit history stays on the pre-rebase `contango/main`. Rule throughout: prefer
upstream (see Rules); where upstream now has the feature we kept only the delta it lacks. Each patch's
conflicts and behaviour changes are in its entry's "v0.14.1 port" note.

Dropped (entries under "Dropped at v0.14.1"):

- **8** (Codex preamble): upstream MUL-10116 (#11472) handles a narrating turn the same way.
- **10** (dependency UI), merged into **9**: upstream's issue blockers (`issue_blocker`, `--blocked-by`,
  the Relations section, the Blocked filter) replace our dependency API, CLI (`issue dependency …`),
  `blocked_by`/`blocks` fields, activities and sidebar sections. Only the dependency graph page and endpoint
  stay, now reading upstream's blockers. Fork migration `779_issue_dependency_to_blocker` copies the
  `issue_dependency` edges (idempotent; an edge upstream's rules refuse, such as a parent/descendant pair or a
  cycle through stages, is skipped with a migration report). `issue_dependency` is kept but no longer written.
  Behaviour change: an agent's runs are held while its card has open blockers and resume on `blockers_done`.
- **20, 24** (inbox selection fixes) and **44** (the inbox opens nothing on its own): upstream's selection,
  auto-advance and kept row replace them.
- **42** (search skips comments on closed issues): upstream #10098 is the same fix.

Rebuilt rather than replayed:

- Smart inbox (14, 18, 21, 31–34, 43, 45, 47, 49, 51): a view inside upstream's Inbox tab, one row per card
  keyed like upstream's. Upstream owns snooze, archive, auto-archive, the 2,000-row cap and selection;
  snoozed rows are on no tab and the badge still equals the tabs. `signal` is registered as an inbox type.
  33 keeps a narrower client delta and the server cap (a read over the cap now waits up to 5 s before 429).
- 39 (notification levels) sits on top of upstream's inbox mutes; 48 (role groups) on upstream's mention
  delivery (`mention_via: group`); 12 (download page) on upstream's rewritten `/download`; 11 (desktop build)
  on upstream's per-target packaging.
- Every ported route follows upstream's guards: private projects (route walk), human-only writes
  (`RequireHumanActor`) and guests.

Migrations: fork files keep their names. Upstream claimed numbers 564–566, 593, 594, 607, 608 and 617–630,
so those fork stems are in `contangoMigrationStems` in `migrations_lint_test.go`. New fork migration: 779.

Lockfile: upstream's plus our mobile push packages (`expo-application`, `expo-notifications`) and `node-gyp`
(desktop, through upstream's dependency catalog), locked under `minimumReleaseAge: 5760` with no exclusions.
A final `pnpm install --lockfile-only` under the same age changed nothing, and `--frozen-lockfile` passes.

Checks: full Go suite against a scratch Postgres, `go build -tags oss` with no `ee` package in the server
binaries' dependencies, `pnpm typecheck`, mobile typecheck, every package's vitest and the locale parity
test. Migration path: a database migrated with the old `contango/main` (through
`630_issue_ask_addressee_group`) plus a fixture of issues, dependency edges (duplicates, cycles, a
parent/child pair, a self edge, a cross-workspace edge, `related`) and over-full inboxes, then migrated with
this branch: 163 migrations applied cleanly, 779 copied the valid edges and skipped the refused ones with a
report, a rerun copied nothing, and the resulting schema equals a fresh database's. No migration archives
inbox rows: an inbox over 2,000 active rows is trimmed by the server at run time, when it next gets a row or
its list is read.

**2026-11-06, v0.7.0 → v0.8.1** (branch `contango/rebase-v0.8.1`). Motivation: upstream's
MUL-8346 (#9652, v0.7.2) classifies Claude Code "hit your session/weekly limit" runs. No patch dropped;
patch 8 shrank (see its entry). Conflicts:

- `preferences.ts` / `packages/core/package.json` (patch 2): upstream added preference scopes and
  exports; kept them, view-bar helpers stay in our `view-bar-prefs.ts`.
- `server/cmd/migrate/main.go` (patches 1, 9, 14, 15): both sides' `concurrentIndexCleanups`.
- `codex.go` / `codex_test.go` (patch 8): ported onto upstream's `codexOutputSelection`.
- `app-sidebar.tsx` deleted upstream (v0.8.0 rail, MUL-8317), `search-command.tsx` rewritten (patch 10):
  Dependencies row moved to the Work panel, palette keywords to `use-root-model.ts`.
- `apps/desktop/src/main/index.ts` (patch 11): upstream's multi-window main process (MUL-8432); the
  cold-launch push route opens after the window session is restored; `focusMainWindow` → `focusWindow`.
- `help-launcher.tsx`, `apps/web/app/layout.tsx` (patch 12): took upstream's rail menu, kept our URL.
- `listeners.go`, `auth.go`, `inbox-page.tsx`, `inbox-list-item.tsx` (patch 14): kept upstream's
  `EventIssueUnreadChanged`, `whats_new_seen_version`, inbox-zero state and `ListColumn` layout; ours
  added back on top. Upstream removed the resizable inbox panes, so the smart list's 400px default pane
  (and its test) went; `openArchived` re-added for the smart list.
- `rest_snapshot_test.go` (patch 15): upstream's new superseded-suites test serves `/pulls/5/reviews`.
- Icons: upstream dropped `lucide-react` for `@multica/ui/icons`; our patch files import from
  `@multica/ui/icons` (`LayoutList` → `List` in the smart inbox filter button).
- Fallout fixed after the rebase: `CollectionPageHeader` lost `count`, so the dependency graph shows
  its node count in the title; upstream added `es` and `zh-Hant` locales, so our keys (patches 2, 10,
  11, 14, 17) were translated into both (views) and `zh-Hant` (mobile).
- Migration lint: `593_issue_dependency_edge_unique`, `594_push_device_platform_macos`,
  `607_inbox_signal_key_index`, `608_github_pull_request_review` exempted (upstream claimed the numbers).

Lockfile: upstream's plus our mobile push packages, regenerated under `minimumReleaseAge: 5760`. One
exclusion: the next 16.4.5 family (`next`, `@next/env`, `@next/swc-*`), published 2026-11-03
17:49–18:02Z and required by v0.8.1 for GHSA-673q-mjm6-r5xr (#9914). We ship `apps/web`, so this is
not the usual "upstream-only" exclusion: the owner waived the age for it on 2026-11-06. Everything else was at least 4 days old. Migration path tested: a scratch DB at the old
`contango/main` schema migrated up through 616, and the 23 new upstream migrations went down and up
again.

**2026-10-23, v0.6.5 → v0.7.0** (branch `contango/rebase-v0.7.0`). Only `pnpm-lock.yaml`
conflicted. Upstream pins `electron 44.9.3` (desktop, which we don't ship), under 4 days old at the
time, so it was the one exclusion from the release-age gate. The rebase was clean but broke patch 5's
test: upstream's runtime-ownership check on daemon routes (MUL-8154) 404s a daemon token without an
owner, so the test now uses `newOwnerDaemonRequest` like upstream's own tests.

**2026-10-22, v0.6.1 → v0.6.5** (branch `contango/rebase-v0.6.5`). Conflicts:

- `my-issues.tsx` (patch 2): Expo SDK 57 moved `useIsFocused` to `expo-router`; kept ours with
  their import.
- `apps/mobile/package.json` + `pnpm-lock.yaml` (patch 1): bumped `expo-application` to `~57.0.3`
  and `expo-notifications` to `~57.0.23` (57.0.24 was under the 4-day release age).
- `handler.go`, `task.go` (patch 5): both sides added a line/field; kept both.
- `codex.go` (patch 8): both sides added `codexClient` fields; kept both.
