export const COMPOSIO_MCP_APPS_FLAG = "composio_mcp_apps";
// Not a flag of its own: the server reports that its connected apps are only
// remote MCP apps, so they exist without COMPOSIO_MCP_APPS_FLAG and nothing is
// loaded from Composio.
export const CONNECTED_APPS_REMOTE_ONLY_FLAG = "connected_apps_remote_only";
export const PLUGINS_V1_FLAG = "plugins_v1";
export const BILLING_WORKSPACE_SUBSCRIPTIONS_FLAG =
  "billing_workspace_subscriptions";
// Guests (MUL-9420): free, seatless members limited to shared projects. Not a
// flag of its own: the server reports whether this deployment offers adding
// guests (always on self-host; on Cloud once billing launches), and the plan
// then decides through the "guests" paid feature.
export const WORKSPACE_GUESTS_FLAG = "workspace_guests";
// The 365-day range on the workspace dashboard (MUL-9490). Servers that
// support it publish it on by default; a missing key reads as off, so the
// range is never offered to a server that predates it.
export const DASHBOARD_HISTORY_365D_FLAG = "dashboard_history_365d";
