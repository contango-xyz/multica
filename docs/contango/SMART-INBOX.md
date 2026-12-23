# Smart inbox (contango, owner request 2026-11-02)

## What the owner asked for (summary)
- One inbox that is the central control board, replacing most task-related chat notifications (chat stays only as an escalation fallback).
- Prioritised by ticket importance, grouped by type (merge asks, approvals/decisions, access/funding, stalled work, alerts, FYI), with entries for things that need you even when nobody tagged you (stalled, waiting on you, blocking others).
- For **every human** in the workspace, not just the owner.
- **Mobile friendly**: today an entry points at a tagged comment in a long issue thread, which is unusable on a phone. Each entry must carry what you need to act: what is asked, why it ranks there, one action.
- Refactor the existing inbox, not a new screen: a **Smart / Classic** toggle over the same entries.
- **Feature flagged**: most people use the desktop app; nobody must get notifications for entry kinds their client can't show. Server-side: new kinds of entries (and their pushes) are created only for allowlisted members. Web: the smart view shows only with `?smart-inbox=1` (remembered; `?smart-inbox=0` turns it off). When the owner is happy, desktop + iOS + flag go out together.

## Decisions taken (owner away; simple calls made by the operator)
1. **Split:** the fork gets a generic "signal" mechanism (types, an upsert/resolve API, push, the smart view, the flag). Contango's policy (who is waiting on whom, what is stalled, how important) lives in an ops job outside this repo that feeds signals through that API, reusing our existing escalation and stall-detection logic. This keeps the fork patch generic and small.
2. **Ranking is computed in the client** from fields on the entry (priority, blocks, waiting since), so entries age and climb without the server rewriting them.
3. **Signals resolve themselves:** the feeder resolves (archives) a signal as soon as its condition is gone; a re-raise after a long wait updates the same entry (same key) and pushes again.
4. **Flag:** server env `MULTICA_SMART_INBOX_EMAILS` (comma-separated, initially the owner only). Signal API calls for anyone else are accepted and ignored (204) so the feeder needs no flag logic of its own. Web: URL param as above, plus the server's public config saying the flag exists for this user.

## Contract between the fork and the feeder
`POST /api/inbox/signals` (workspace owner/admin, or the bot member): upsert.
```json
{ "recipient_member_id": "uuid", "key": "needs-human:CTG-1718:<comment-id>", "group": "merge|decision|access|stalled|blocking|alert|fyi",
  "severity": "action_required|attention|info", "issue_id": "uuid|null",
  "title": "Approve merge #3204",                       // line 1: what you need to do (<= 60 chars)
  "summary": "CTG-1718 · blocks 3 cards · waiting 6 h",  // line 2: why it's here
  "body": "self-contained context (<= 8000 chars, Markdown; issue chips as [CTG-N](mention://issue/<uuid>))",
  "actions": [{"label": "Open PR", "url": "https://github.com/..."}],
  "rank": {"priority": "urgent|high|medium|low|none", "blocks": 3, "since": "RFC3339"},
  "push": true }
```
- Same (workspace, recipient, key) while not archived: update in place; push again only when the request says `"push": true` and the title or summary changed (re-raise).
- `POST /api/inbox/signals/resolve` `{ "recipient_member_id", "key" }`: archive it (no push). Unknown key: 204.
  Optional `"archive_related": true` (2026-11-03) also archives the recipient's other non-archived,
  non-signal entries on the signal's issue created up to now (the mentions that carried the ask), so
  a resolved ask leaves nothing behind; entries arriving later stay. Clients get one
  `inbox:batch-archived`; the response adds `archived_related` (count). Default false: unchanged.
- New inbox item type `signal` with `details` = {group, summary, actions, rank, key}. Pushes for it respect the recipient's inbox notification settings (a new per-group toggle; default on for action_required groups, off for fyi).

### As built (fork patch 14; differences from and additions to the contract above)
- **Recipient:** `recipient_member_id` is the recipient's **user id** (what `inbox_item.recipient_id`
  stores, and what the "Responsible human" property holds). A `member` row id is also accepted as a
  fallback. Either way the user must be a member of the workspace (else 400). The flag is checked
  against that user's email.
- **Auth:** workspace `owner`/`admin` (`RequireWorkspaceRole`), human credentials only: a personal
  access token (`mul_…`, what the feeder/bot uses) or a session. Agent task tokens and cloud-node
  tokens get 403 even when their owner is an admin. Workspace via `X-Workspace-ID` / `X-Workspace-Slug`.
- **Responses:** upsert → 201 (created) / 200 (updated) with `{item, created, pushed}`; resolve → 200
  `{item}`, or 204 for an unknown/already resolved key. Flag off for the recipient → 204 on both,
  nothing stored. Validation errors → 400 (checked before the flag, so feeder bugs show up).
- **Validation / defaults:** `key` 1–200 chars; `title` 1–60; `summary` ≤ 140; `body` ≤ 8000 (stored
  as text, rendered as Markdown like a comment since patch 51: issue chips, links, lists, line breaks); ≤ 3 `actions`, label 1–40, absolute
  `http(s)` URL ≤ 2000; `group` enum; `severity` defaults to `attention`; `rank.priority` defaults to
  `none`; `rank.blocks` 0–10000; `rank.since` RFC3339, defaults to the previous value on update, else
  now. `issue_id` must be an issue in the workspace. `push` omitted = true on create.
- **Pushes:** create pushes unless `push:false`; update pushes only with `push:true` and a changed
  title or summary (a **re-raise**, which also marks the entry unread, un-archives it and moves it to
  the top: `created_at` = now). Push text: title + summary. Then the recipient's per-group setting
  `signal_<group>` (`all`/`muted`, same preferences endpoint as the other groups) decides; default on,
  `fyi` default off. The system-notifications mute still applies. A signal that doesn't push is still
  stored and shown; clients get `inbox:updated` (refetch, no banner) instead of `inbox:new`.
- **Dismissed signals stay quiet:** the live key is found whether or not the user archived the entry
  (a user can archive a signal, or archive its issue group in Classic). Updates to an archived signal
  are silent and keep it archived; only a re-raise brings it back. Resolve stamps
  `details.resolved_at` and archives, which frees the key: the next upsert creates a new entry. This
  differs from "while not archived" above, which would re-create and re-push a dismissed signal on
  every feeder pass.
- **Migration:** `607_inbox_signal_key_index` (unique partial index on
  `(workspace_id, recipient_id, details->>'key')` for unresolved signals; no new column).
- **Client flag:** `GET /api/me` returns `smart_inbox: true` for users on the list (omitted otherwise).

## Smart view (web, flagged)
- **Waiting on you** first: action_required signals plus mention/review entries addressed to you, ranked by priority weight × blocks × age; each row shows the rank reason.
- Then sections per group (merge approvals, decisions, access & funding, stalled, blocking others, alerts, everything else as FYI), collapsed when empty.
- Each row: line 1 title, line 2 summary, one primary action button; tap opens a focused detail (body + actions + a link to the issue), not the thread.
- Existing entries (mentions etc.) show the comment preview as line 2 and "Open issue" as the action.
- Works at phone width (one column, 44 px tap targets, no horizontal scroll).
- Smart/Classic toggle in the inbox header.

As built: the view is used when `user.smart_inbox` is true and the browser has opted in
(`?smart-inbox=1` → localStorage `multica:smart-inbox` = `smart`; the toggle stores `smart` /
`classic`; `?smart-inbox=0` removes it). The Archived sub-view always uses Classic. Ranking score =
priority weight (urgent 8, high 4, medium 2, low/none 1) × (1 + blocks) × age in hours (floor 0.1),
recomputed every minute; non-signal entries use the issue priority and their own age. Signals are one
row each; other entries are grouped per issue like Classic.

**Classic++ (third revision, 2026-11-02; owner: Classic, improved):** from 1024 px up
(Classic's own two-pane breakpoint) Smart IS the Classic page: list on the left, the selected item's
detail on the right, selection only rewrites `?issue=` on the same route. The list is Smart's sections
(below) over Classic's own rows (`InboxListItem`): avatar of whoever poked you (system mark for a
signal-only row), status icon, agent-working badge, unread dot, time, title; a signal row's line 2 is
its summary (the section header already names the group) and a needs-you row gets the amber bar. The
right pane is Classic's detail; for a signal, a compact brief (ask, summary, reason, body, action
buttons) sits above the issue thread, so nothing is lost; a mention's pane is exactly Classic's. The
header is Classic's (filters, bulk menu, archive entry) plus the group filter and the Smart/Classic
toggle as one icon button. The list pane starts at 400 px (min 360, max 640, resizable, remembered
separately from Classic's 260 px) and Smart row titles wrap to two lines; badges stay on the right. A signal and a mention on the same issue are separate rows: signals key
on their own id (`inboxRowKey`), other rows on their issue as before. The archived view stays Classic.
Below 1024 px the single-column flow described next is unchanged (list → focused detail → back).

**One row per card, and landing on the comment (fifth revision, 2026-11-02):**
- In Smart, a card with an unresolved action signal (any group but fyi) is ONE row: the card's other
  entries (the mention that tagged you, replies, status changes) fold into its newest action signal.
  The row keeps the signal's group, title, summary and rank, shows the sender of the latest mention as
  its avatar, and is unread while any folded entry is; opening or marking it read reads them all, and
  archiving archives the card (the server's archive is issue-wide). "Mentions & reviews" keeps only
  mentions on cards without an action signal. Do this first and the counters count cards.
  (`packages/core/inbox/smart-fold.ts`.)
- Selecting an entry created by a comment (mention, review request, reply: its `details.comment_id`)
  scrolls the right pane's thread to that comment and flashes it, in Smart and Classic: the issue
  detail's existing `highlightCommentId` landing (the `#comment-<id>` anchor). A folded row lands on
  its latest mention's comment; signal-only cards (stalled, blocking, alert) open without scrolling.
- The amber "needs you" bar and bold title are gone from Smart rows (nearly every row had them);
  priority badges and the age tint carry urgency and staleness.

**Dashboard (fourth revision, 2026-11-02; owner: an inbox mixed with a dashboard /
control panel):** above the two panes (phones: above the sections) the Smart view shows:
- **Do this first:** the top 3 entries waiting on you (action_required signals, mentions, review
  requests) by rank score, one per card, numbered 1-3, each with its one action (the signal's first action, else
  Open) and the reason in plain words ("urgent · blocks 4 cards · waiting 9h"). Computed from the live
  list, so clearing one promotes the next; "Nothing waiting on you" when empty.
- **Counters:** waiting on you, per group, the oldest wait (amber over 4 h, red over 24 h; click
  opens it) and the urgent count. Each filters the list (waiting → "Needs my action only", a group →
  that group alone, again to clear; urgent → "Urgent only", also in the group filter menu).
- **Squad health:** only from the reader's own signals: each `alert` signal as a red chip by its title
  (e.g. "main red"), and the stalled / blocking counts. Nothing is shown without such signals; no other
  source is read.
- Phones get Do this first plus one counters line ("3 waiting on you · oldest 9h · 1 urgent").
- **Rows** in Smart get a priority badge (urgent red, high orange) and an age tint on the time (amber
  after 4 h, red after 24 h; urgent after 1 h and 4 h); for signals the time is the wait (rank.since).

**Layout (revised 2026-11-02 after the owner's first look):** one section per kind — Merge approvals,
Decisions, Access & funding, Stalled, Blocking others, Alerts (the signal groups), Mentions & reviews
(`mentioned` / `review_requested` entries) and FYI (fyi signals and every other entry). There is no
single "Waiting on you" bucket any more. Each section ranks its entries by score (FYI: newest first);
sections are ordered by their top entry's score, FYI always last; empty sections are hidden. A section
header shows its label, count and its top entry's reason ("Urgent · blocks 3 · 6h"), plus a menu with
**Mark read** and **Archive all** for that section. Entries that need you (`action_required` signals,
mentions, review requests) carry an amber bar and a bold title. On phone widths a section header folds
the section, and a section shows its top 3 rows with "Show N more".

Rows: line 1 title + age (from `sm` up, the full reason in ranked sections), line 2 summary or comment
preview, one action (the signal's first action as an external link, else "Open"/"Open issue"), and an
archive button (on hover/focus with a mouse; always shown, muted, on touch). Tapping opens a focused
detail (summary, reason, body, all actions, Open issue, Archive) and marks it read.

**Header:** the same tools as Classic — the classic filter menu (status, priority, from, unread only,
no agents working) applied to the same entries, and the bulk menu (mark all read, archive all, archive
all read, archive completed) — plus a **group filter** (multi-select sections, and "Needs my action
only"). Smart filters live per workspace in memory, like the classic ones. Filtering by project was
left out: inbox entries don't carry the project, so it would need an issue lookup per entry.

**Sender in Classic:** signals show the Multica system mark named after their group, never a person.
Signals used to be stored without an actor, and the classic row fell back to the recipient's own
avatar, so every signal looked like it came from the reader. The server now writes
`actor_type = 'system'` on insert and on every update (old rows heal on the feeder's next pass), and
the classic row ignores the actor for type `signal`, so old rows render correctly either way.

**Issue groups in Classic (fix 2026-11-02, second round):** Classic shows one row per issue. That row
used to be the issue's newest entry, and the feeder refreshes a signal on exactly the issues where an
agent tagged you, so those rows showed the system sender instead of the agent. Now a group SHOWS its
newest non-signal entry (sender, title, preview, time) whenever it has one; a signal-only group shows
the signal, with the system mark and its group label as line 2 ("Stalled · no update for 6 h"). In the
active list the group keeps the newest row's id and read/archived state, so opening, read/unread and
archive act on the group exactly as before (client grouping in `packages/core/inbox/queries.ts`). The
Archived list, grouped server-side, uses the newest non-signal row as the group's representative
(`ListArchivedInboxPage`, `ArchivedInboxFacets`, `ListArchivedInboxItems`), so the From filter matches
the shown sender. Smart is unaffected: it takes signals one by one from the raw list and groups only
the other entries.

**Rollout (owner 2026-11-07):** every member is on `MULTICA_SMART_INBOX_EMAILS`, and for a flagged user
Smart is the default view on web and desktop (no URL opt-in; the header toggle switches to Classic and is
remembered; `?smart-inbox=0` picks Classic). iOS renders signals too (fork patch 21, see "iOS" below), so
every client can show them. Classic rows show a signal's summary as their second line.

## On upstream's inbox (v0.14.1 rebase, owner 2026-12-04)
Upstream v0.14 rewrote the inbox: the list lives in the Work panel's Inbox section with Inbox /
Snoozed / Archived tabs, rows snooze, auto-archive on done and on your own actions, the inbox keeps
the newest 2,000 rows, archiving moves on to the next row, and every row is written through
`inbox.Deliver` with a type registry. We adopted all of it; Smart is now a view of the Inbox tab.
- **Server:** `signal` is in upstream's type registry with no mute group (always delivered to the
  flagged recipient; pushes still follow `signal_<group>`). A new signal goes through
  `inbox.Deliver`: a recipient outside the issue's private project gets nothing (204), and a signal on
  an issue the recipient snoozed joins the snooze (`inbox:snoozed`, no push). Resolve clears a snooze.
- **One row per card:** rows are keyed by issue like every Inbox row. A card with an action signal is
  its newest action signal with everything else folded in; a second ask on the same card shows as a
  second brief above the thread. Cards without one show Classic's row (a fyi signal folds into it).
- **Where things are:** desktop: the Work panel lists the sections (heading on each section's first
  row with Mark read / Archive all; group filter and Smart/Classic toggle in the section header, shown
  on hover); the Inbox page shows the open card with its briefs above the thread, and with nothing
  open the dashboard. Phones: the Inbox page lists the sections under the compact dashboard; a row
  opens upstream's detail (no separate Smart page). Selection, J/K, auto-advance, undo, snooze and the
  Snoozed/Archived tabs are upstream's. Snoozed rows are never in Smart.

## One-tap answers (fork patch 18, owner 2026-11-06)
Answering an ask used to mean opening the card and typing. A signal can now carry the answers
themselves: "Approve: agree" posts `agree` on the card, as a reply to the ask, from the reader.

- **Shape:** `details.replies` = up to 2 `{ "label": "Approve: agree", "content": "agree",
  "parent_comment_id": "<ask comment id>" }` (label 1–40, content 1–500, parent optional), sent on
  the upsert next to `actions` (which stay link buttons, max 3). No issue field: a reply always lands
  on the signal's own `issue_id`, which is required when replies are present; a parent must be a live
  comment on that issue (else 400). A separate field rather than a new kind of action, because
  clients that predate it parse `actions` strictly and would drop the whole list (Open card included)
  on an entry without a `url`; they ignore `replies` instead.
- **Who posts:** the reader, on their click. `POST /api/inbox/{id}/signal-reply` `{ "index": 0,
  "content": "agree" }` with the reader's own session (agent task tokens 403). The item must be the
  caller's (else 404), a signal not yet resolved, with that reply still at that index (else 409: the
  feeder changed it between render and tap). The server then runs the normal comment-create handler
  on the same request, so authorship, permissions, mentions, notifications, agent triggers and the
  feeder's answered-ask detection behave exactly as for a typed reply. A refusal from it comes back
  unchanged and leaves the signal as it was. Nothing is posted without that click.
- **How it clears:** on success the signal and the reader's other entries on the card (the mention
  that carried the ask) are archived, like the inbox's own Archive; the response is
  `{comment, item}` (201). It is not resolved: the feeder keeps an ask while Needs human is set
  (until the PM clears it, CTG-1971), and an archived signal stays archived through its updates, so
  the entry does not come back; the feeder resolves it when the ask closes. A new ask is a new key
  and a new entry.
- **Web:** a signal's replies come first in the signal brief above the card's thread (the first one
  filled), then the links. (Before v0.14.1 the first reply was also the Smart row's primary action;
  rows are upstream's now and carry no action button.) Tapping one opens a
  confirmation ("Post “agree” on CTG-123?" · Post / Cancel); the dialog stays open on an error and
  shows it. Desktop renders the same views; iOS confirms with a native alert (see "iOS").
- **Feeder:** sends replies only with `MULTICA_INBOX_ONE_TAP=1` (default off: turn it on after this
  backend and web are live). Only decision asks get them (merge asks keep Open PR: merges are approved
  on GitHub), and only when the ask's `Reply with` options parse cleanly (the feeder's own rule).

## iOS (fork patch 21, 2026-11-07)
- **Parsing (was a bug):** mobile's inbox schema typed `details` as string-only, so the first signal
  (arrays in `actions`/`replies`, an object in `rank`) failed the whole list and a flagged user's iOS
  inbox was empty. `details` values are no longer checked, like web; signals are read through core's
  `signalDetails`.
- **List:** with `smart_inbox: true` on `GET /api/me` (the user mobile loads at launch) the inbox is
  Smart's phone layout: one row per card (the card's other entries fold into its action signal, as
  `smart-fold.ts`), in sections (Merge approvals … Mentions & reviews, FYI last) ranked as on web,
  with a header showing the label and count. A signal row is the classic row with the system mark
  (or the tagger, when a mention folded in), its title, its summary as line 2, the wait as its time
  and the unread dot. Swipe-to-archive and read-on-open work as for other rows. Not on iOS: the
  Do this first / counters dashboard, the group filter, "Show N more", per-section menus, the
  Smart/Classic toggle (flagged users always get Smart) and the per-minute re-rank (ranked as of the
  list's last refresh). Unflagged users keep Classic, where a signal-only card shows
  "Group · summary" and a card with a mention shows the mention (as web).
- **Detail:** tapping a signal opens the inbox sheet with its brief: group, summary, the reason
  (priority · blocks · wait), the body as Markdown (patch 51), then the one-tap replies (first one primary),
  the link actions, "Open CTG-N" and Archive. A reply asks "Post “agree” on CTG-123?" in a native
  alert, then calls `signal-reply`; on success the sheet closes (the server archived the card); a 404
  says the ask is no longer in your inbox, a 409 shows the server's reason. Actions that link to a
  card in this workspace (`https://<host>/<ws>/issues/CTG-N`) open the issue in-app; other links open
  in the browser. Opening the brief marks the entry read.
- **Pushes:** a signal push (`type: "signal"`) opens that signal's brief, not the issue thread.
- Code: `apps/mobile/lib/smart-inbox.ts`, `components/inbox/signal-detail.tsx`, the inbox tab and
  `inbox/[id]` screen, `lib/push-routing.ts`, `lib/inbox-display.ts`, `data/schemas.ts`.

## What the feeder produces (ops job, every 2 min)
- **merge / decision / access**: each open `[NEEDS HUMAN]` ask (needs-human set) → its Responsible human; group from the ask's text (merge ask, plan/design approval, login/access/funding, other decision). Also a merge-ready PR whose approval is owned by that human (the PR watcher's merge asks).
- **stalled**: the stall watcher's stalled cards → the card's Responsible human.
- **blocking**: a card the human is responsible for that blocks N ≥ 2 open cards and is itself waiting on them.
- **alert** (owner only at first): main red, CD red, spend alert.
- Re-raise: a waiting entry older than 4 h (urgent: 1 h) gets its summary refreshed with push.
- Resolve: when the ask is answered, Needs human cleared, card done, PR merged, stall gone.

## Tabs (fork patch 43, owner 2026-11-12)
The owner approved a tabbed Smart inbox (mockup: five tabs). Behind its own flag, owner first.

- **Flag:** `MULTICA_INBOX_TABS_EMAILS` (backend env, comma-separated; needs `MULTICA_SMART_INBOX_EMAILS` too).
  `GET /api/me` returns `inbox_tabs: true` for users on it. Everyone else keeps the Smart sections.
- **Web/desktop (since the v0.14.1 rebase, on upstream's inbox):** for a flagged user in Smart mode the Work panel's
  Inbox section shows a tab strip and lists the open tab's rows (upstream's rows; each list is headed on its first row
  with its "…" menu), so J/K, selection and archive's move to the next row walk the open tab. The Inbox page with
  nothing open shows the open tab in full (the cards, briefs and buttons below) instead of the dashboard; a phone's
  Inbox page lists it. The open card shows its signal brief above the thread, now with the plain-words brief, a merge
  ask's facts and its GitHub button. The Squad tab has no panel rows; its screen is on the Inbox page. Snoozed rows are
  on no tab (upstream's Snoozed list has them). A layout icon next to the Smart/Classic toggle switches tabs ↔
  sections; `?inbox-tabs=0` picks sections, `?inbox-tabs=1` tabs; the choice and the open tab are remembered on the
  device (`multica_smart_inbox_view`). The group filter is for sections only. Logic: `packages/core/inbox/smart-tabs.ts`;
  view: `packages/views/inbox/components/smart-tabs.tsx`.
  - **Today:** the top 5 rows of Decisions and Merges' approvals by the smart score (priority × (1 + blocks) × wait),
    one per card, never a Held card; each with frees N (rank.blocks), card-hours lost (blocks × hours waited), the
    why (brief.situation, else the merge risk, else the body's first line after "Why now"), its one-tap reply or
    "Approve on GitHub", and Open card. Alert signals are a banner on top, then **notices** (patch 49): signals with no
    card that ask something (the feeder's `reminder:pending` "N asks waiting on you", `digest:<day>`, any card-less
    decision/access/blocking/merge ask) as a compact banner with title, summary, body and their link buttons (a link
    to a card on this deployment opens in the app; iOS: in-app issue screen), archived like any row (hover icon,
    compact menu, right-click; iOS swipe); the title opens it on the right (which reads it). Badge: the rows shown
    (max 5) plus unread notices.
  - **Decisions:** signals in decision, access, blocking; one row per card (an agent's re-ask folds in: "N asks
    folded"); tapping expands the brief: What's going on / We recommend / If you say nothing (the default, or "Nothing
    happens.") and the one-tap replies.
  - **Merges:** merge signals, one card per PR (details.merge.pr, else the card): "needs your approval" with why it needs
    a human (merge.risk), CI, agent review, size, and **Approve on GitHub** (opens `<pr>/files`; no in-inbox approve,
    owner: people look at the code); then "Merged without you" (post-merge reviews, Review on GitHub). A merge ask whose
    `merge.state` is not `open`, or whose card is done / merged_but_not_approved / cancelled / in_merge_queue, moves
    to Everything else (patch 49; it was hidden): never archived.
  - **Squad:** no badge, no notifications. Where card time goes, card-hours held per person, the 5 biggest single holds
    (from the feeder's snapshot of the capacity report) and inbox load per person (counted by the server).
  - **Everything else:** every other row (mentions incl. "via @group", fyi, stalled, alerts, done, card-less system
    entries such as autopilot or quick-create notices, finished merge asks), newest first, Classic's rows; quiet
    unread count.
  - **Coverage rule (patch 49):** every unarchived entry is on exactly one tab (Today's ranked rows and alert banner
    repeat Decisions/Merges/Everything else), so whatever the unread badge counts (newest entry per card unread; a
    card-less entry is its own card) can be found. Pinned by `smart-tabs.fixture.ts` (one entry of every kind) in
    core, web and iOS tests. Classic's filters in the header can still hide rows, as in every view.
- **Archive (every tab, as in Smart):** each row has the hover archive icon (compact menu on touch, right-click
  menu; `e` archives the open card), on Today, Decisions (summary row and inside the brief), both Merges sections and
  Everything else. Archiving a row archives every inbox entry on its card. Each list's "…" menu marks all read or
  archives all of it, asking first above 3 cards. Classic's filters and bulk menu stay in the header. Since the
  v0.14.1 rebase upstream's automatic archiving applies (done issues, your own actions, the 2,000-row cap); the tabs
  themselves archive nothing. Patch 47: Today's alert banner archives too (iOS: it swipes), and the tab list is one
  `minmax(0, 1fr)` column: a long one-line title must truncate, never widen the list past the pane, or the row's right
  edge (archive, menu, time) is clipped.
- **Signal fields (optional, additive; old clients and iOS ignore them):**
  `brief` = `{situation ≤600, recommend ≤300, default ≤300, default_applies, reply_with ≤300}`;
  `merge` = `{pr ≤40, url, review_url, risk ≤300, ci: green|red|running|unknown, review ≤300, lines, files,
  state: open|merged|queued|approved|closed, post_merge, merged_at}`. Stored in details as sent (an update without
  them drops them). Changing only these never pushes (pushes still need a changed title or summary).
- **Squad endpoints:** `PUT /api/inbox/squad` (owner/admin, human credentials: the feeder's bot PAT) stores any JSON
  object ≤256 KiB in memory per workspace; `GET /api/inbox/squad` (tabs-flagged users, else 404) returns
  `{snapshot, received_at, inbox_load: [{user_id, name, decisions, merges, everything_else, new_asks_7d}]}`. After a
  backend restart the snapshot is empty until the feeder's next PUT (it sends every 10 min, or when the report changes).
- **iOS (fork patch 45, 2026-11-13):** the same tabs for the same flag, built for one hand. The inbox opens on Today
  (max 5 big cards: what to do, frees N, why in one line, the one-tap answers or Approve on GitHub; alerts as a red
  banner; notices with body and link buttons). A tab strip with icons under the header, badges on Today, Decisions and Merges only. Decisions: one row
  per card, a tap opens the brief sheet with the answers at the bottom (thumb reach). Merges: one card per PR (why
  it needs you, CI, agent review, size, Approve on GitHub; post-merge below). Squad: read-only. Else: Classic rows,
  no badge. Swipe left reveals Archive (tap to archive the card), swipe right marks read; the header "…" menu marks
  or archives the open tab (asks above 3 cards). Pull to refresh. Never: auto-archive, a Held card on Today, a row
  opening by itself. Settings > Inbox > "Tabbed inbox" off shows the sections view (device-local).
