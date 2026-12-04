import { useMutation, useQueryClient } from "@tanstack/react-query";
import { api } from "../api";
import { useWorkspaceId } from "../hooks";
import { notificationPreferenceKeys } from "./queries";
import type { NotificationPreferenceResponse, NotificationPreferences } from "../types";

/**
 * Notification levels (contango patch 39): `level_<category>` and the
 * per-surface minimums `push_min_mobile` / `push_min_desktop`. Not switches,
 * so they are written one key at a time through the atomic PATCH endpoint,
 * like work hours. "" goes back to the default.
 */
export type NotificationLevelKey = `level_${string}` | "push_min_mobile" | "push_min_desktop";

/** A stored level preference, or undefined when the person never set it. */
export function notificationLevelValue(
  preferences: NotificationPreferences | undefined,
  key: NotificationLevelKey,
): string | undefined {
  const value = (preferences as Record<string, string> | undefined)?.[key];
  return value ? value : undefined;
}

export function useUpdateNotificationLevel() {
  const qc = useQueryClient();
  const wsId = useWorkspaceId();
  return useMutation({
    mutationFn: ({ key, value }: { key: NotificationLevelKey; value: string }) =>
      api.updateNotificationPreferences({ [key]: value } as NotificationPreferences),
    onSuccess: (response) => {
      qc.setQueryData<NotificationPreferenceResponse>(notificationPreferenceKeys.all(wsId), response);
    },
  });
}
