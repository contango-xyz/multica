import { create } from "zustand";
import { createJSONStorage, persist } from "zustand/middleware";
import { defaultStorage } from "../platform/storage";
import type { SmartInboxMode } from "./smart";
import type { InboxTab, InboxTabsMode } from "./smart-tabs";

/**
 * The Smart / Classic choice of the contango smart inbox
 * (docs/contango/SMART-INBOX.md). A personal habit of this device, like the
 * Inbox bar, so it persists globally via `defaultStorage`. `null` means no
 * explicit choice: Smart, the default for a flagged user, so the default can
 * still change later.
 *
 * Inbox tabs (contango patch 43): `tabsMode` is the tabs / sections choice of
 * a user on the tabs flag (`null`: tabs, the default) and `tab` the tab the
 * Work panel and the Inbox page both show.
 */
interface SmartInboxViewStore {
  mode: SmartInboxMode | null;
  setMode: (mode: SmartInboxMode | null) => void;
  tabsMode: InboxTabsMode | null;
  setTabsMode: (mode: InboxTabsMode | null) => void;
  tab: InboxTab;
  setTab: (tab: InboxTab) => void;
}

export const useSmartInboxViewStore = create<SmartInboxViewStore>()(
  persist(
    (set) => ({
      mode: null,
      setMode: (mode) => set({ mode }),
      tabsMode: null,
      setTabsMode: (tabsMode) => set({ tabsMode }),
      tab: "today",
      setTab: (tab) => set({ tab }),
    }),
    {
      name: "multica_smart_inbox_view",
      storage: createJSONStorage(() => defaultStorage),
    },
  ),
);
