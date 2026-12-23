// @vitest-environment node
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { api, ApiError } from "./api";

// api.ts refuses to load without a base URL; set it before the import runs.
vi.hoisted(() => {
  process.env.EXPO_PUBLIC_API_URL = "https://api.example.test";
});

// The real store pulls in expo-secure-store; the client only reads the slug
// and id.
const workspace = vi.hoisted(() => ({ slug: null as string | null, id: null as string | null }));
vi.mock("@/data/workspace-store", () => ({
  getCurrentSlug: () => workspace.slug,
  getCurrentWorkspaceId: () => workspace.id,
}));

// The server counts a request against the workspace's rate limit by its id
// (MUL-11336); a per-call slug for another workspace does not carry it along.
describe("workspace headers", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    workspace.slug = null;
    workspace.id = null;
  });

  it("sends the current workspace's id with its slug", async () => {
    workspace.slug = "acme";
    workspace.id = "ws-1";
    const fetchMock = vi.fn(async (_url: string, _init?: RequestInit) => Response.json([]));
    vi.stubGlobal("fetch", fetchMock);
    await api.listAgents();
    await api.updateNotificationPreferences({}, "other");
    const [current, other] = fetchMock.mock.calls.map((call) => call[1]?.headers as Record<string, string>);
    expect(current).toMatchObject({ "X-Workspace-Slug": "acme", "X-Workspace-ID": "ws-1" });
    expect(other?.["X-Workspace-Slug"]).toBe("other");
    expect(other).not.toHaveProperty("X-Workspace-ID");
  });
});

describe("api.listAgents", () => {
  afterEach(() => vi.unstubAllGlobals());

  it.each([
    [undefined, "/api/agents"],
    [{ includeArchived: false }, "/api/agents"],
    [{ includeArchived: true }, "/api/agents?include_archived=true"],
  ])("with %j requests %s", async (opts, path) => {
    const fetchMock = vi.fn(async () => Response.json([]));
    vi.stubGlobal("fetch", fetchMock);
    await expect(api.listAgents(opts)).resolves.toEqual([]);
    expect(fetchMock).toHaveBeenCalledExactlyOnceWith(`https://api.example.test${path}`, expect.any(Object));
  });
});

// The server leaves guests out of the member list unless the caller declares
// it can render them; useIsGuest reads the caller's own row from that list.
describe("api.listMembers", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("advertises the guest capability", async () => {
    const fetchMock = vi.fn(async (_url: string, _init?: RequestInit) => Response.json([]));
    vi.stubGlobal("fetch", fetchMock);
    await api.listMembers("ws-1");
    const headers = fetchMock.mock.calls[0]?.[1]?.headers as Record<string, string>;
    expect(headers["X-Client-Capabilities"]).toBe("workspace-guests-v1");
  });
});

describe("api.deleteComment", () => {
  const fetchMock = vi.fn(async () => new Response(null, { status: 204 }));

  beforeEach(() => {
    fetchMock.mockClear();
    vi.stubGlobal("fetch", fetchMock);
    vi.spyOn(console, "log").mockImplementation(() => {});
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  // #8296: servers that keep a deleted comment's replies also route
  // /keep-replies; older servers do not, so a keep-replies delete that reaches
  // one fails instead of deleting the replies too.
  it.each([
    [{ keepReplies: true }, "https://api.example.test/api/comments/comment-1/keep-replies"],
    [{ keepReplies: false }, "https://api.example.test/api/comments/comment-1"],
    [undefined, "https://api.example.test/api/comments/comment-1"],
  ])("with %j sends DELETE %s", async (opts, url) => {
    await api.deleteComment("comment-1", opts);

    expect(fetchMock).toHaveBeenCalledTimes(1);
    expect(fetchMock).toHaveBeenCalledWith(url, expect.objectContaining({ method: "DELETE" }));
  });
});


describe("api.listIssues requester compatibility", () => {
  afterEach(() => vi.unstubAllGlobals());
  it.each([false, true])("checks server support before returning Created rows (supported=%s)", async (supported) => {
    const fetchMock = vi.fn(async (_url: string) => Response.json({ issues: [], total: 0, ...(supported ? { created_by_user_id: "me" } : {}) }));
    vi.stubGlobal("fetch", fetchMock);
    await api.listIssues({ created_by_user_id: "me" });
    expect(fetchMock).toHaveBeenCalledTimes(supported ? 1 : 2);
    if (!supported) expect(String(fetchMock.mock.calls[1]?.[0])).toContain("creator_id=me");
  });
});

describe("api.sendChatMessage steering", () => {
  const accepted = {
    message_id: "message-1",
    task_id: "task-1",
    created_at: "2026-11-16T00:00:00Z",
  };

  afterEach(() => vi.unstubAllGlobals());

  // The server decides whether a send can join the running reply; the client
  // only states intent. Default sends ask to steer, the explicit queue does not.
  it.each([
    [undefined, true],
    [{ attachmentIds: ["attachment-1"] }, true],
    [{ queue: false }, true],
    [{ queue: true }, false],
  ])("with %j sends steer=%s", async (opts, steer) => {
    const fetchMock = vi.fn(async (_url: string, _init?: RequestInit) =>
      Response.json(accepted, { status: 201 }),
    );
    vi.stubGlobal("fetch", fetchMock);

    await api.sendChatMessage("session-1", "use the new path", opts);

    const body = JSON.parse(String(fetchMock.mock.calls[0]?.[1]?.body));
    expect(body.steer).toBe(steer);
    expect(body.content).toBe("use the new path");
  });
});

describe("api issue views + table rows", () => {
  const json = (body: unknown) =>
    new Response(JSON.stringify(body), { status: 200, headers: { "Content-Type": "application/json" } });
  const fetchMock = vi.fn();

  beforeEach(() => {
    fetchMock.mockReset();
    vi.stubGlobal("fetch", fetchMock);
    vi.spyOn(console, "log").mockImplementation(() => {});
  });
  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it("listIssues serialises object params as JSON", async () => {
    fetchMock.mockResolvedValue(json({ issues: [], total: 0 }));
    await api.listIssues({ properties: { "def-1": ["u-1"] } } as never);
    const url = new URL(fetchMock.mock.calls[0]![0] as string);
    expect(JSON.parse(url.searchParams.get("properties")!)).toEqual({ "def-1": ["u-1"] });
  });

  it("listIssueViews GETs workspace views and tolerates a non-array body", async () => {
    fetchMock.mockResolvedValueOnce(json([{ id: "v1", name: "Needs me", query: {}, display: {} }]));
    const views = await api.listIssueViews({ scope_type: "workspace" });
    expect(fetchMock.mock.calls[0]![0]).toBe("https://api.example.test/api/issue-views?scope_type=workspace");
    expect(views.map((v) => v.name)).toEqual(["Needs me"]);

    fetchMock.mockResolvedValueOnce(json({ unexpected: true }));
    expect(await api.listIssueViews({ scope_type: "workspace" })).toEqual([]);
  });

  it("getIssueViewPreference falls back to empty prefs on garbage", async () => {
    fetchMock.mockResolvedValueOnce(json("nope"));
    const pref = await api.getIssueViewPreference({ scope_type: "workspace" });
    expect(fetchMock.mock.calls[0]![0]).toBe(
      "https://api.example.test/api/issue-view-preferences?scope_type=workspace",
    );
    expect(pref.prefs).toEqual({ hidden: [], order: [] });
  });

  it("listIssueTableRows POSTs the request body", async () => {
    fetchMock.mockResolvedValueOnce(
      json({ query_fingerprint: "f", group_key: null, parent_id: null, total: 0, rows: [], branch_total: 0, next_cursor: null }),
    );
    const req = {
      query: { scope: { kind: "workspace" as const }, filters: {}, sort: { field: "created_at" as const, direction: "desc" as const } },
      group: { kind: "none" as const },
      group_key: null,
      hierarchy: { enabled: false },
      parent_id: null,
      page: { limit: 100, cursor: null },
    };
    const res = await api.listIssueTableRows(req);
    const [url, init] = fetchMock.mock.calls[0]!;
    expect(url).toBe("https://api.example.test/api/issues/table/rows");
    expect((init as RequestInit).method).toBe("POST");
    expect(JSON.parse((init as RequestInit).body as string)).toEqual(req);
    expect(res.total).toBe(0);
  });
});

describe("api push devices", () => {
  const fetchMock = vi.fn(async () => new Response(null, { status: 204 }));
  beforeEach(() => {
    fetchMock.mockClear();
    vi.stubGlobal("fetch", fetchMock);
    vi.spyOn(console, "log").mockImplementation(() => {});
  });
  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it("registers a device", async () => {
    const body = { platform: "ios" as const, token: "abc", bundle_id: "com.example.app", environment: "production" as const };
    await api.registerPushDevice(body);
    const [url, init] = fetchMock.mock.calls[0]! as unknown as [string, RequestInit];
    expect(url).toBe("https://api.example.test/api/push/devices");
    expect(init.method).toBe("POST");
    expect(JSON.parse(init.body as string)).toEqual(body);
  });

  it("unregisters a device by token", async () => {
    await api.unregisterPushDevice("a/b");
    const [url, init] = fetchMock.mock.calls[0]! as unknown as [string, RequestInit];
    expect(url).toBe("https://api.example.test/api/push/devices/a%2Fb");
    expect(init.method).toBe("DELETE");
  });
});

describe("api.replyToInboxSignal", () => {
  beforeEach(() => {
    vi.spyOn(console, "log").mockImplementation(() => {});
    vi.spyOn(console, "error").mockImplementation(() => {});
    vi.spyOn(console, "warn").mockImplementation(() => {});
  });
  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it("posts the index and content to the signal-reply endpoint", async () => {
    const fetchMock = vi.fn(async () => Response.json({ comment: {}, item: {} }, { status: 201 }));
    vi.stubGlobal("fetch", fetchMock);

    await expect(api.replyToInboxSignal("sig-1", 0, "agree")).resolves.toBeUndefined();

    expect(fetchMock).toHaveBeenCalledExactlyOnceWith(
      "https://api.example.test/api/inbox/sig-1/signal-reply",
      expect.objectContaining({ method: "POST", body: JSON.stringify({ index: 0, content: "agree" }) }),
    );
  });

  it.each([
    [404, "inbox item not found"],
    [409, "this reply is no longer offered"],
  ])("surfaces a %i as an ApiError carrying the server's reason", async (status, reason) => {
    vi.stubGlobal("fetch", vi.fn(async () => Response.json({ error: reason }, { status })));

    const err = await api.replyToInboxSignal("sig-1", 0, "agree").catch((e: unknown) => e);

    expect(err).toBeInstanceOf(ApiError);
    expect(err).toMatchObject({ status, body: { error: reason } });
  });
});

describe("api.getInboxSquad", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it("parses the squad snapshot and inbox load", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => Response.json({
      snapshot: { generated_at: "2026-11-13T09:00:00Z", window_hours: 24, buckets: { people: { hours: 10, share: 0.4 } }, people: [{ name: "Alex", hours: 6 }] },
      received_at: "2026-11-13T09:01:00Z",
      inbox_load: [{ user_id: "u1", name: "Alex", decisions: 3, merges: 2, everything_else: 9, new_asks_7d: 14 }],
    })));
    const squad = await api.getInboxSquad();
    expect(squad.snapshot?.buckets.people?.share).toBe(0.4);
    expect(squad.snapshot?.people).toEqual([{ name: "Alex", hours: 6 }]);
    expect(squad.inbox_load[0]).toMatchObject({ name: "Alex", decisions: 3, merges: 2 });
  });

  it("degrades a malformed body to an empty screen instead of throwing", async () => {
    vi.spyOn(console, "warn").mockImplementation(() => {});
    vi.spyOn(console, "error").mockImplementation(() => {});
    vi.stubGlobal("fetch", vi.fn(async () => Response.json({ snapshot: "nope", inbox_load: "nope" })));
    await expect(api.getInboxSquad()).resolves.toMatchObject({ snapshot: null, inbox_load: [] });
  });
});

describe("api.listMemberGroups (contango patch 48)", () => {
  beforeEach(() => {
    vi.spyOn(console, "log").mockImplementation(() => {});
    vi.spyOn(console, "warn").mockImplementation(() => {});
  });

  afterEach(() => {
    vi.unstubAllGlobals();
    vi.restoreAllMocks();
  });

  it("parses the groups from /api/groups", async () => {
    const fetchMock = vi.fn(async () =>
      Response.json({ groups: [{ id: "g1", handle: "devops", name: "DevOps", members: [{ user_id: "u1" }] }, { id: "bad" }] }),
    );
    vi.stubGlobal("fetch", fetchMock);
    const groups = await api.listMemberGroups();
    expect(fetchMock).toHaveBeenCalledExactlyOnceWith("https://api.example.test/api/groups", expect.any(Object));
    expect(groups).toHaveLength(1);
    expect(groups[0]).toMatchObject({ handle: "devops", description: "", members: [{ user_id: "u1", away: false }] });
  });

  it("treats a malformed body or a 404 from an older server as no groups", async () => {
    vi.stubGlobal("fetch", vi.fn(async () => Response.json("nope")));
    await expect(api.listMemberGroups()).resolves.toEqual([]);
    vi.stubGlobal("fetch", vi.fn(async () => Response.json({ error: "not found" }, { status: 404 })));
    await expect(api.listMemberGroups()).resolves.toEqual([]);
  });
});
