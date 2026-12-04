"use client";

import { useEffect, useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { agentTaskSnapshotOptions } from "@multica/core/agents";
import { inboxListOptions } from "@multica/core/inbox/queries";
import {
  effectiveInboxFilters,
  filterInboxItems,
  inboxFilterCount,
  inboxIssueFieldsSupport,
  inboxPriorityFilterSupport,
  useInboxFilters,
} from "@multica/core/inbox/filter-store";
import { inboxRowKey } from "@multica/core/inbox/open-row";
import { isInboxItemSnoozed } from "@multica/core/inbox/snooze";
import { buildSmartSections, type SmartSection } from "@multica/core/inbox/smart";
import { buildSmartRows, type SmartRows } from "@multica/core/inbox/smart-fold";
import { filterSmartSections, useSmartInboxFilters } from "@multica/core/inbox/smart-filter-store";
import { buildInboxTabs, tabLists, type InboxTab, type InboxTabsModel } from "@multica/core/inbox/smart-tabs";
import { useSmartInboxViewStore } from "@multica/core/inbox/smart-view-store";
import type { AgentTask, InboxItem } from "@multica/core/types";
import { deriveIssueSurfaceActivity } from "../../issues/surface/activity";
import { useKeptOpenInboxRow } from "./use-kept-open-inbox-row";
import { useInboxTabsOn, useSmartInboxOn } from "./use-smart-inbox";

/** The Work panel's Inbox section, and the issue header that works through it. */
export const INBOX_SECTION_LIST = "section";

const EMPTY_INBOX: InboxItem[] = [];

/** Where the live Inbox list stands: only a `loaded` list may read as empty. */
export type InboxListLoad = "loading" | "loaded" | "failed";

/**
 * A list that has loaded stays `loaded` when a later refresh fails: its rows
 * stay on screen rather than the Inbox emptying. One that failed stays
 * `failed` while it is tried again: a new attempt resets the query to pending,
 * and its retries can take seconds.
 */
export function inboxListLoad(query: {
  data: unknown;
  isError: boolean;
  isFetching: boolean;
  errorUpdateCount: number;
}): InboxListLoad {
  if (query.data !== undefined) return "loaded";
  return query.isError || (query.errorUpdateCount > 0 && query.isFetching) ? "failed" : "loading";
}
const EMPTY_TASKS: AgentTask[] = [];

/** The contango smart view of the live Inbox (docs/contango/SMART-INBOX.md). */
export interface SmartInboxView {
  /** One row per card, with the entries each row stands for. */
  rows: SmartRows;
  /** The listed rows in ranked sections, under every filter. */
  sections: SmartSection[];
  /** Every active card in sections, whatever the filters hide: the dashboard's. */
  allSections: SmartSection[];
  /**
   * Inbox tabs (contango patch 43), when on: the listed rows as tabs, and the
   * open tab, whose rows are the ones listed.
   */
  tabs: { model: InboxTabsModel; tab: InboxTab } | null;
}

/** Re-rank once a minute so waiting entries climb while the list is open. */
function useRankNow(on: boolean): number {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    if (!on) return;
    const id = setInterval(() => setNow(Date.now()), 60_000);
    return () => clearInterval(id);
  }, [on]);
  return now;
}

/**
 * The live Inbox as the Work panel lists it: one row per issue, newest first,
 * under the workspace's Inbox filters (the same ones the phone's Inbox page
 * sets).
 *
 * `openKey` is the notification open beside the list (`issue_id ?? id`). As
 * on the Inbox page, it survives the unread and agent filters: opening it
 * reads it, and replying can start or stop an agent, and neither should take
 * the row the user is working in out of the list. Anything else that takes
 * it out leaves it in place as `kept` (`keepOpenInboxRow`).
 *
 * `enabled: false` reads nothing, for a caller that may not need the list.
 */
export function useFilteredInboxRows(wsId: string, openKey: string | null, enabled = true) {
  const query = useQuery({ ...inboxListOptions(wsId), enabled: enabled && !!wsId });
  const raw = query.data ?? EMPTY_INBOX;
  const stored = useInboxFilters(wsId);
  // Every notification, not one per issue: the notification filters match any
  // notification of an issue.
  const notifications = useMemo(() => raw.filter((item) => !item.archived), [raw]);
  const priorityFilterSupport = inboxPriorityFilterSupport(raw);
  const issueFieldsSupport = inboxIssueFieldsSupport(raw);
  const filters = useMemo(
    () => effectiveInboxFilters(stored, { priority: priorityFilterSupport, issueFields: issueFieldsSupport }),
    [stored, priorityFilterSupport, issueFieldsSupport],
  );
  // "Active" is the running-or-queued rule the Inbox page and the row badges use.
  const { data: tasks = EMPTY_TASKS } = useQuery({ ...agentTaskSnapshotOptions(wsId), enabled: enabled && !!wsId });
  const activeIssueIds = useMemo(
    () => new Set(deriveIssueSurfaceActivity(tasks).activityByIssueId.keys()),
    [tasks],
  );
  // Only an agent filter reads the snapshot, so task churn leaves the list alone while it is off.
  const agentIssueIds = filters.agent ? activeIssueIds : undefined;
  const filtered = useMemo(
    () =>
      filterInboxItems(notifications, filters, {
        activeIssueIds: agentIssueIds,
        pinnedUnreadKey: openKey,
        pinnedAgentKey: openKey,
      }),
    [notifications, filters, agentIssueIds, openKey],
  );
  // contango smart inbox: the same cards under the same filters, one row per
  // card in ranked sections, the order every Inbox surface then walks.
  const smartOn = useSmartInboxOn();
  const smartFilters = useSmartInboxFilters(wsId);
  const tabsOn = useInboxTabsOn();
  const tab = useSmartInboxViewStore((s) => s.tab);
  const now = useRankNow(smartOn && enabled);
  const smart = useMemo((): SmartInboxView | null => {
    if (!smartOn) return null;
    const rows = buildSmartRows(notifications.filter((item) => !isInboxItemSnoozed(item, now)));
    const passing = new Set(filtered.map(inboxRowKey));
    const listedRows = rows.items.filter((row) => passing.has(inboxRowKey(row)));
    // The tabs are their own grouping, so Smart's group filter is for sections only.
    const sections = tabsOn ? [] : filterSmartSections(buildSmartSections(listedRows, now), smartFilters, openKey);
    const tabs = tabsOn ? { model: buildInboxTabs(listedRows, now), tab } : null;
    return { rows, sections, allSections: buildSmartSections(rows.items, now), tabs };
  }, [smartOn, tabsOn, tab, notifications, filtered, smartFilters, now, openKey]);
  const listed = useMemo(() => {
    if (!smart) return filtered;
    if (smart.tabs) return tabLists(smart.tabs.model, smart.tabs.tab).flatMap((list) => list.rows.map((e) => e.item));
    return smart.sections.flatMap((section) => section.entries.map((entry) => entry.item));
  }, [smart, filtered]);
  const { rows, kept } = useKeptOpenInboxRow(
    wsId,
    INBOX_SECTION_LIST,
    listed,
    notifications,
    openKey,
    filters,
    enabled,
  );

  return {
    rows,
    kept,
    smart,
    /**
     * Whether the list has loaded. Only a list that loaded may read as empty:
     * one still loading or that failed shows no rows without meaning there
     * are none. A failed refresh of a loaded list keeps it as it was.
     */
    load: inboxListLoad(query),
    retry: () => void query.refetch(),
    retrying: query.isFetching,
    notifications,
    filtered: inboxFilterCount(filters) > 0,
    priorityFilterSupport,
    issueFieldsSupport,
    activeIssueIds,
  };
}
