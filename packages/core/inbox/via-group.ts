import type { InboxItem } from "../types";

// Contango patch 48: a `mentioned` item that reached the reader through a role
// group (@devops) says `details.mention_via = "group"` (upstream's
// mention_via: member, all, squad) with `details.mention_group_handle`. Items
// written before the v0.14.1 rebase carry `details.via_group = {id, handle}`
// instead; both are read, defensively (details are typed as strings).
export function viaGroupHandle(item: Pick<InboxItem, "type" | "details">): string | null {
  if (item.type !== "mentioned") return null;
  const details = item.details as Record<string, unknown> | null;
  if (!details) return null;
  if (details.mention_via === "group") {
    const handle = details.mention_group_handle;
    return typeof handle === "string" && handle !== "" ? handle : null;
  }
  const legacy = details.via_group;
  if (!legacy || typeof legacy !== "object") return null;
  const handle = (legacy as { handle?: unknown }).handle;
  return typeof handle === "string" && handle !== "" ? handle : null;
}
