"use client";

// Whether the contango smart inbox view is on (docs/contango/SMART-INBOX.md).
// The server flag for the current user (`user.smart_inbox`) makes it
// available; Smart is then the default, web and desktop alike (owner
// 2026-11-07), and the toggle's choice is remembered on this device.
// `?smart-inbox=0` on the Inbox page picks Classic, `?smart-inbox=1` Smart.
// Smart is a view of upstream's Inbox tab: Snoozed and Archived stay as they
// are.

import { useEffect, useSyncExternalStore } from "react";
import { useAuthStore } from "@multica/core/auth";
import { SMART_INBOX_URL_PARAM, smartInboxModeFromParam } from "@multica/core/inbox/smart";
import { useSmartInboxViewStore } from "@multica/core/inbox/smart-view-store";
import { useNavigation } from "../../navigation";

// The Inbox list hooks also run where no auth store is registered (shared
// views tested on their own): read nothing there rather than throw.
const subscribeAuth = (onChange: () => void) =>
  typeof useAuthStore.subscribe === "function" ? useAuthStore.subscribe(onChange) : () => {};
const smartInboxFlag = () =>
  typeof useAuthStore.getState === "function" && useAuthStore.getState().user?.smart_inbox === true;

/** The server has the smart inbox on for this user. */
export function useSmartInboxAvailable(): boolean {
  return useSyncExternalStore(subscribeAuth, smartInboxFlag, smartInboxFlag);
}

/** Smart sections instead of Classic's list in the Inbox tab. */
export function useSmartInboxOn(): boolean {
  const available = useSmartInboxAvailable();
  const mode = useSmartInboxViewStore((s) => s.mode);
  return available && smartInboxModeFromParam(null, mode) === "smart";
}

/** Applies `?smart-inbox=0|1` once per change of the param (the Inbox page). */
export function useSmartInboxUrlChoice() {
  const { searchParams } = useNavigation();
  const param = searchParams.get(SMART_INBOX_URL_PARAM);
  const setMode = useSmartInboxViewStore((s) => s.setMode);
  useEffect(() => {
    if (param === "0") setMode("classic");
    else if (param === "1") setMode("smart");
  }, [param, setMode]);
}
