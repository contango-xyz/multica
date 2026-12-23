import { create } from "zustand";
import { createJSONStorage, persist } from "zustand/middleware";
import { defaultStorage } from "../platform/storage";
import type { SmartInboxMode } from "./smart";

/**
 * The Smart / Classic choice of the contango smart inbox
 * (docs/contango/SMART-INBOX.md). A personal habit of this device, like the
 * Inbox bar, so it persists globally via `defaultStorage`. `null` means no
 * explicit choice: Smart, the default for a flagged user, so the default can
 * still change later.
 */
interface SmartInboxViewStore {
  mode: SmartInboxMode | null;
  setMode: (mode: SmartInboxMode | null) => void;
}

export const useSmartInboxViewStore = create<SmartInboxViewStore>()(
  persist(
    (set) => ({
      mode: null,
      setMode: (mode) => set({ mode }),
    }),
    {
      name: "multica_smart_inbox_view",
      storage: createJSONStorage(() => defaultStorage),
    },
  ),
);
