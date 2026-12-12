# Upgrading the fork to a new upstream release

How we move `contango/main` onto a new upstream `multica-ai/multica` tag, from first notice to the apps on people's
phones. Written after the v0.8.1 → v0.14.1 upgrade (2026-12-04). Patch list and rules: [PATCHES.md](PATCHES.md).

This repository is public, so this runbook is the generic procedure. Environment-specific steps (which machine runs
what, paths, hosts, credentials, the production dump, staging, the production deploy, the CLI rollout to our
machines and the app releases) live in the operator's private runbook, which follows the same section numbers.

Short version: **the watch tells you, the report says what conflicts, the owner decides, one squashed commit per
patch, test, staging, prod, agent machines, apps, tooling.**

| Step | Output |
|---|---|
| 1. Notice | an upgrade report folder for the tag, the owner notified |
| 2. Discovery (a–e) | changelog, conflicts → patches, verdicts, migrations, tooling breaks |
| 3. Owner summary | decisions the owner answers |
| 4. Port | branch `contango/rebase-<tag>` in its own worktree, one commit per patch |
| 5. Test | Go suite, TS, mobile, migration path from a production dump |
| 6. Staging | the new images on a copy of production data |
| 7. Prod | `contango/main` → images by digest → live deploy |
| 8. Agent machines | the fork CLI on every machine that runs agents |
| 9. Apps | desktop feed + TestFlight |
| 10. Tooling | fixes for what the release changed in our tooling outside this repo |

## When to upgrade

- The watch runs every morning. It always writes a report for a new release, and notifies the owner only for a new
  **minor** (`x.Y.0`) or when we are **2 or more releases behind**, once per tag.
- Default cadence (owner to confirm): **every minor release, within about two weeks**, starting no earlier than 4 days
  after it was published (the release-age rule for its npm/Go dependencies, and time for upstream's own `x.Y.1`).
  Skip patch releases unless they fix something we hit or are security fixes.
- Do not drift: v0.8.1 → v0.14.1 was 11 releases, 1,067 commits and 140 conflicting files, and took a full day of
  discovery. One minor at a time should be a few hours.

## Setup

Go and Node as pinned by upstream (`GOTOOLCHAIN=auto` fetches the Go version `server/go.mod` asks for).

```sh
cd <your multica checkout>           # shared checkout: fetch / log / show only, never check out here
git fetch upstream --tags && git fetch origin contango/main
BASE=$(git show origin/contango/main:docs/contango/PATCHES.md | sed -n 's/.*\*\*Base:\*\* upstream `\(v[0-9.]*\)`.*/\1/p')
NEW=vX.Y.Z                            # the tag you are upgrading to
R=<report dir>/multica-upgrade-$NEW; mkdir -p $R/release-notes
```

## 1. Notice: the upstream watch

The upstream watch (a daily job outside this repo) does the mechanical half of discovery and writes it to
`$R/watch-report.md` and `watch-data.json`: release notes, merge-tree conflicts mapped to patch numbers, migration
collisions and the next fork number, route and env diffs, CLI `--help` tree diff, and every dependency of our tooling
(its inventory) that is gone or changed at the tag. Then an LLM pass writes `changelog-summary.md`,
`patch-verdicts.md`, `verdicts.json` and `owner-summary.md` (the judgment half). It can be re-run for any tag.

Treat the LLM's verdicts as a first draft: check every DROP and ADOPT in git before telling the owner.

## 2. Discovery, by hand (what the watch automates, and what it cannot)

### a. Changelog

```sh
for t in $(git tag -l 'v*' --sort=v:refname | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' | sed -n "/^$BASE\$/,/^$NEW\$/p" | tail -n +2); do
  gh release view $t -R multica-ai/multica --json body -q .body > $R/release-notes/$t.md || echo "$t: no release"
done
git log --oneline $BASE..$NEW | wc -l; git diff --stat $BASE $NEW | tail -1
```

Distil into `$R/changelog-summary.md`: headlines per release, then by area, then **Breaking / risky for us**: removed
or renamed routes, CLI commands/flags, env vars, DB columns/tables; changed defaults; new services (e.g. the collab
service); new gating of runs; licence changes (e.g. `server/ee`, see patch 0). Verify each risky line in git.

### b. Conflicts → patches

```sh
git merge-tree --write-tree --name-only --no-messages $NEW origin/contango/main | tail -n +2 > $R/conflicts.txt
T=$(git merge-tree --write-tree $NEW origin/contango/main | head -1)   # merged tree with conflict markers
git show $T:<path>                                                        # read one file's hunks
git log --oneline $BASE..origin/contango/main -- <path>                   # which fork commits touch it
```

Since v0.14.1 every fork commit is `… (contango patch N)`, so the commit subject names the patch. Older commits:
match PATCHES.md "Commits", "Touches" and "Files" lines.

### c. Did upstream ship it? (per patch)

For each live patch in PATCHES.md:

```sh
git log --oneline $BASE..$NEW -- <files the patch touches>
git log --oneline -i --grep '<feature words>' $BASE..$NEW
git grep -n '<symbol or route>' $NEW -- server packages apps
```

Verdict: **DROP** (upstream has all of it) · **ADOPT-UPSTREAM+DELTA** (move onto upstream's feature, keep a small
delta) · **KEEP-EASY** · **KEEP-HARD**. Note the upstream commit, the conflict files, and clashes git will not flag:
the same JSON key on two struct fields (Go silently drops both), new locales and the parity test, route-guard
tests, generated code, new npm dependencies.

### d. Migrations

```sh
git ls-tree --name-only $NEW:server/migrations | grep '\.up\.sql$' | sort -n | tail -3          # upstream max
git diff --name-only --diff-filter=A $BASE origin/contango/main -- server/migrations | grep up.sql  # fork stems
git diff $BASE $NEW -- server/migrations | grep -iE '^\+.*(drop (table|column)|rename|alter column .* type|set not null|^\+\s*(update|delete))'
```

- Versions are whole file stems, so a fork stem may share a number with upstream. Prod ran ours: **never rename or
  drop a fork migration**. Add every shared-number fork stem to `contangoMigrationStems` in
  `server/internal/migrations/migrations_lint_test.go`.
- New fork migrations take a number **above upstream's max** (the watch prints "next fork number").
- The runner sorts file names as strings (`server/internal/migrations/migrations.go`); fine while every number has
  three digits. The watch warns when one reaches 1000.

### e. Our tooling outside the fork

What our tools use from multica (CLI commands + flags, REST paths, SQL tables + columns, env names, daemon file
names) is in the watch's inventory, generated from our tooling repositories; regenerate it after big tooling
changes. The watch checks each entry at `$NEW`. By hand:

- **CLI:** build `multica` at both tags with `go build ./cmd/multica` (in `server/`) and diff the full
  `--help` trees.
- **Routes:** `git diff $BASE $NEW -- server/cmd/server/router.go`.
- **Env:** `git grep -ho 'MULTICA_[A-Z0-9_]*' <tag> -- server apps packages | sort -u` at both tags, diff.
- **SQL:** the migrations diff above, against the tables our SQL reads.
- **Behaviour:** read the changelog's risky list against our ops jobs (scheduler, stall and PR watchers, routing,
  "Waiting on", the inbox feeder, quota watching). v0.14.1 examples: stage/blocker gating of runs, new
  `blockers_done` system wakeups, CLI no longer decoding `\n`, 64 KiB description cap.
- **Upstream now offers X we hand-rolled:** list it (v0.14.1: issue blockers vs our dependencies, runtime rate-limit
  snapshots vs our quota tooling, comment idempotency keys vs our markers). Prefer upstream (below).

## 3. Owner summary

`$R/owner-summary.md`, under 40 lines, what the owner reads first:

1. **Why now:** headline features we want; fixes for things that hurt us.
2. **Cost:** N conflicting files; hard patches by name.
3. **Breaking / risky:** one line each.
4. **Drop / adopt upstream:** patches upstream made redundant.
5. **Tooling that breaks:** from the watch's BREAK list.
6. **Decisions needed:** each a short question with a recommendation ("adopt upstream's X instead of patch N?
   yes, because …"). Ask few, short; apply nothing until answered.

Then write `$R/port-plan.md`: groups of patches, old commits per patch, owner rulings, conventions (see v0.14.1's).

## Rule: prefer upstream

Our code exists only because upstream lacked the feature. When upstream ships it, move onto upstream's version and
keep only the delta it lacks, never a parallel system. Same for our tooling outside the fork. Ask the owner only
when adopting upstream changes live behaviour. (Owner, 2026-12-04; also in PATCHES.md.)

## 4. Port

```sh
git -C <your multica checkout> worktree add -b contango/rebase-$NEW <worktree dir> $NEW
cd <worktree dir>
```

- **Order:** patch 0 (fork docs, image workflows) first, then the patches in PATCHES.md order, grouped as
  in the port plan. Since v0.14.1 each patch is one commit, so usually: `git cherry-pick <patch commit>`, resolve,
  `git commit`. From older multi-commit history: `git cherry-pick -n <commits…>`, resolve, then one commit.
- **Commit subject:** `<type>(<area>): <what> (contango patch N)`, trailer
  `Co-Authored-By: …`. Update the patch's PATCHES.md entry in the same commit: Commits line, "Upstream status" as of
  `$NEW`, what changed in the port. Dropped patches move to a "Dropped at $NEW" section.
- **`ee` code:** built in as upstream does. Read `server/ee/LICENSE` and `packages/ee/LICENSE` again at `$NEW`; if they no
  longer allow our use, build with `-tags oss` and drop the `registerEE()` calls.
- **Locales:** every fork key in every locale upstream ships (`packages/views/locales/*`, `apps/mobile/locales/*`;
  v0.14.1: en, zh-Hans, zh-Hant, ja, ko, fr, es, ru, pt-BR), translated properly. The parity test must pass.
- **Routes:** new or ported routes get upstream's guards; its route tests list every route (private projects,
  inbox owner gate, task-run authority, actor guards). Register new inbox types in upstream's type registry.
- **Generated code:** never hand-merge `server/pkg/db/generated/*`. After query changes:
  `cd server && go run github.com/sqlc-dev/sqlc/cmd/sqlc@<version in upstream's Makefile/CI> generate`.
- **Migrations:** new fork numbers above upstream's max; extend the lint exemption list for shared numbers.
- **Lockfile:** resolve `pnpm-lock.yaml` with upstream's, then regenerate under the 4-day release age: put
  `minimumReleaseAge: 5760` (and, only for packages upstream itself pinned and we don't ship,
  `minimumReleaseAgeExclude`) in `pnpm-workspace.yaml` **temporarily** (list settings fail as `--config` flags),
  `pnpm install --lockfile-only`, revert the yaml, `pnpm install --frozen-lockfile`. Stop and ask the owner if pnpm
  refuses on release age; a waiver is the owner's call (v0.8.1: next 16.4.5 security fix).
- Commit locally; push the branch only when asked. Never touch other worktrees or `origin` branches.

## 5. Test

On a machine with enough memory for one suite at a time (don't run the Go suite and the monorepo tests at once on a
small box):

```sh
# scratch pgvector, disposable (use the same Postgres image as production)
sudo docker run -d --rm --name mrebase-pg --tmpfs /var/lib/postgresql/data -p 127.0.0.1:55432:5432 \
  -e POSTGRES_USER=multica -e POSTGRES_PASSWORD=multica <POSTGRES_IMAGE>
sudo docker exec mrebase-pg createdb -U multica t1
cd server && export DATABASE_URL='postgres://multica:multica@localhost:55432/t1?sslmode=disable'
go build ./... && go vet ./... && go run ./cmd/migrate up && go test ./...
cd .. && pnpm install --frozen-lockfile && pnpm typecheck && pnpm test
pnpm --filter @multica/mobile typecheck
```

A clean rebase can still break our tests: run the whole Go suite, not just touched packages.

**Migration path from production** (the real risk): restore a fresh dump of the production database into a scratch
DB, migrate up with the new code, time it, and check the fork's data migrations (e.g. v0.14.1's copy of
`issue_dependency` into `issue_blocker`). Then run upstream's new migrations down and up once. The dump holds
integration tokens: treat it as a secret (mode 600, never in a repo) and delete it when done. How to take it is in
the operator's private runbook.

## 6. Staging

A separate staging server runs the new images on a copy of production data before production does. It must never be
able to write to production's backups or take production traffic: Postgres with WAL archiving off and no backup
credentials, no public tunnel, no notification/webhook/push secrets, no ops jobs, no agent daemon pointed at it,
container egress blocked before the backend starts (the copied data holds integration tokens), and no container
restarting on its own. Data comes from a fresh `pg_dump`, never from the WAL backups. Smoke-test: health and
readiness, login, issue list and board, inbox, a comment, the branch's CLI against it, and our tooling's read paths
in dry-run mode. Tear it down and delete the dump afterwards.

## 7. Production

Merge first, then deploy from what is merged; never deploy from a branch.

1. `contango/main` always moves to the rebase branch as part of the upgrade; the owner's approval of the
   upgrade covers it, so it needs no separate ask. It is a rewrite: first tag the old head
   `contango/main-before-$NEW` and push the tag, then `git push --force-with-lease origin HEAD:contango/main`. The fork's image workflows (`contango-backend-image.yml`,
   `contango-web-image.yml`) build the images; pin them **by digest** only.
2. Update the image pins in the deployment's own repository, owner approval, merge, deploy from its main.
3. Diff the live deploy files against that repository first (live can carry env the repository lacks) and change
   only what this release needs; check that live tooling matches the repository before installing any of it.
4. Back up the env and compose files and take a database backup and dump; the old images cannot undo a migration,
   so a rollback past a schema change means restoring the dump.
5. Quiet window, writer jobs paused; the backend runs migrations at start (`entrypoint.sh`); expect a few daemon
   claim errors while it restarts.
6. Verify: running digests equal pinned digests, readiness, web login, no failed ops jobs, one real comment and
   wakeup end to end, one tick of each changed tooling job.

## 8. Agent machines: CLI rollout

Build the fork CLI from `contango/main` with goreleaser's flags and file names (linux-amd64,
linux-arm64, darwin-arm64), publish it as fork release `contango-cli-<sha7>` with `checksums.txt`, and roll it to
every machine that runs agents together with the backend: fork-only commands are client-side too. In the tool pin
file change only the Multica lines (it can carry other people's undeployed pins).

## 9. Desktop and iOS

Every upgrade ships the apps too: the upgrade is not done until the desktop app is on our update feed and the iOS
app is on TestFlight, built from the deployed commit.

Tag the deployed commit `v<upstream>-contango.<n>` (e.g. `v0.14.1-contango.1`) and push the tag; the release job
picks up the newest unreleased tag and builds the desktop app for our update feed and the iOS app for TestFlight.
Don't run the build scripts by hand while the job may pick the tag up: two builds share one checkout and break
each other. Before tagging, make sure the build machine has the Go version from `server/go.mod`: since v0.14 the
desktop app bundles the CLI and builds it. Details: [desktop-release.md](desktop-release.md).

## 10. Outside tooling

Fix everything the report's tooling section and the changelog's risky list found, in our tooling repositories (one
change per branch; owner approval; merge; deploy from main). v0.14.1 examples: an avatar fetch that used
`GET /uploads/*` (gone), `system_rule` filters in the scheduler and the "Waiting on" job, role and skill text for
removed or adopted CLI commands, and moving our tooling onto upstream features we adopted (prefer upstream). Then
regenerate the watch's inventory.

## 11. Close out

- PATCHES.md: **Base** line → `$NEW` (the watch reads it), "Last rebase" entry (motivation, dropped patches,
  conflicts and how they were resolved, lockfile exclusions, migration path tested).
- Report folder: `port-log.md` with what happened per patch and follow-ups.
- Remove the rebase worktree once `contango/main` is live and the tag is released.
