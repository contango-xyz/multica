"use client";

import { useQuery } from "@tanstack/react-query";
import { useWorkspaceId } from "@multica/core/hooks";
import { notificationPreferenceOptions } from "@multica/core/notification-preferences/queries";
import {
  notificationLevelValue,
  useUpdateNotificationLevel,
  type NotificationLevelKey,
} from "@multica/core/notification-preferences/levels";
import type { NotificationLevel } from "@multica/core/types";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@multica/ui/components/ui/select";
import { toast } from "sonner";
import { useT } from "../../i18n";
import { SettingsCard, SettingsRow } from "./settings-layout";

const LEVELS: NotificationLevel[] = ["low", "normal", "high", "critical"];
const MINIMUMS: (NotificationLevel | "off")[] = ["low", "normal", "high", "critical", "off"];

// server/internal/notiflevel Categories; a newer server's category shows its own (English) label.
const KNOWN_CATEGORIES = [
  "merge_requests", "status_changes", "subscribed", "comments", "updates", "agent_activity", "fyi", "mentions",
  "assignments", "agent_problems", "stalled", "automation", "snoozed", "review_requested", "asks", "blocking", "alerts",
  "production_security",
] as const;
type KnownCategory = (typeof KNOWN_CATEGORIES)[number];
const isKnownCategory = (key: string): key is KnownCategory => (KNOWN_CATEGORIES as readonly string[]).includes(key);

// Notification levels (contango patch 39): each category has a level; each person picks the lowest level that
// pushes to their phone and pops up on their desktop. The inbox itself always shows everything.
export function NotificationLevelsSetting() {
  const { t } = useT("settings");
  const wsId = useWorkspaceId();
  const { data } = useQuery(notificationPreferenceOptions(wsId));
  const mutation = useUpdateNotificationLevel();
  const preferences = data?.preferences;
  const categories = data?.categories ?? [];

  const levelLabel = (l: NotificationLevel | "off") => t(($) => $.notifications.levels.names[l]);
  // The server names its categories in English; a category this build knows gets the translated name.
  const categoryLabel = (key: string, fallback: string) =>
    isKnownCategory(key) ? t(($) => $.notifications.levels.categories[key]) : fallback;

  // The default is stored as "" (unset), so a later change of the default reaches this person too.
  const save = (key: NotificationLevelKey, value: string, defaultValue: string) => {
    mutation.mutate(
      { key, value: value === defaultValue ? "" : value },
      {
        onError: (err) =>
          toast.error(
            err instanceof Error && err.message ? err.message : t(($) => $.notifications.toast_failed),
          ),
      },
    );
  };

  const minimum = (key: "push_min_mobile" | "push_min_desktop", label: string) => {
    const value = notificationLevelValue(preferences, key) ?? "low";
    return (
      <SettingsRow anchor={key} label={label}>
        <Select
          items={MINIMUMS.map((l) => ({ value: l, label: levelLabel(l) }))}
          value={value}
          onValueChange={(v) => save(key, String(v), "low")}
        >
          <SelectTrigger className="w-40" aria-label={label}>
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            {MINIMUMS.map((l) => (
              <SelectItem key={l} value={l}>
                {levelLabel(l)}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </SettingsRow>
    );
  };

  return (
    <>
      <SettingsCard>
        {minimum("push_min_mobile", t(($) => $.notifications.levels.phone))}
        {minimum("push_min_desktop", t(($) => $.notifications.levels.desktop))}
      </SettingsCard>
      {categories.length > 0 && (
        <SettingsCard>
          {categories.map((c) => {
            const key: NotificationLevelKey = `level_${c.key}`;
            const value = notificationLevelValue(preferences, key) ?? c.default;
            return (
              <SettingsRow key={c.key} anchor={key} label={categoryLabel(c.key, c.label)}>
                <Select
                  items={LEVELS.map((l) => ({ value: l, label: levelLabel(l) }))}
                  value={value}
                  onValueChange={(v) => save(key, String(v), c.default)}
                >
                  <SelectTrigger className="w-40" aria-label={categoryLabel(c.key, c.label)}>
                    <SelectValue />
                  </SelectTrigger>
                  <SelectContent>
                    {LEVELS.map((l) => (
                      <SelectItem key={l} value={l}>
                        {levelLabel(l)}
                      </SelectItem>
                    ))}
                  </SelectContent>
                </Select>
              </SettingsRow>
            );
          })}
        </SettingsCard>
      )}
    </>
  );
}
