"use client";

import type { ReactNode } from "react";
import type { InboxItem } from "@multica/core/types";
import { signalDetails } from "@multica/core/inbox/smart";
import { useActorName } from "@multica/core/workspace/hooks";
import { ActorAvatar } from "../../common/actor-avatar";
import { useT } from "../../i18n";
import { InboxDetailLabel } from "./inbox-detail-label";

/**
 * A contango smart-inbox signal's sender, when the row should show the system
 * mark named after the signal's group: the ops feeder raised it, not a person.
 * Older signal rows carry no actor, which would fall back to the recipient's
 * own avatar. A Smart row that folded in the mention that tagged the reader
 * carries that sender instead, and gets null here.
 */
export function useSignalSender(item: InboxItem): string | null {
  const { t } = useT("inbox");
  const signal = signalDetails(item);
  if (!signal) return null;
  const tagger =
    (item.actor_type === "agent" || item.actor_type === "member") &&
    !!item.actor_id &&
    item.actor_id !== item.recipient_id;
  return tagger ? null : t(($) => $.smart.sections[signal.group]);
}

/** Whoever caused the notification; the recipient when nobody did. */
export function InboxActorAvatar({ item, size }: { item: InboxItem; size: "xs" | "sm" }) {
  const signalSender = useSignalSender(item);
  if (signalSender !== null) {
    return <ActorAvatar actorType="system" actorId="" name={signalSender} size={size} profileLink={false} />;
  }
  return (
    <ActorAvatar
      actorType={item.actor_type ?? item.recipient_type}
      actorId={item.actor_id ?? item.recipient_id}
      size={size}
    />
  );
}

/** Who did what: the actor's name, then what the notification says happened. */
export function InboxActorLine({ item, detail }: { item: InboxItem; detail?: ReactNode }) {
  const { getActorName } = useActorName();
  const name =
    item.actor_type && item.actor_type !== "system" && item.actor_id
      ? getActorName(item.actor_type, item.actor_id)
      : null;
  return (
    <>
      {name && <span className="font-medium">{name} </span>}
      {detail ?? <InboxDetailLabel item={item} />}
    </>
  );
}
