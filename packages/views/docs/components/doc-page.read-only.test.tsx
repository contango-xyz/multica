import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { I18nProvider } from "@multica/core/i18n/react";
import { useDocDraftStore } from "@multica/core/docs";
import type { Doc } from "@multica/core/types";
import { DocPage } from "./doc-page";
import enDocs from "../../locales/en/docs.json";
import enEditor from "../../locales/en/editor.json";
import enIssues from "../../locales/en/issues.json";

// A doc in a mirrored folder (contango patch 52) is read and discussed, not
// changed: no title field, a read-only body that still offers "Comment" on a
// selection, no move or delete, and a banner saying where changes go.
const { apiMock, live } = vi.hoisted(() => ({
  apiMock: {
    getDoc: vi.fn(), listDocTree: vi.fn(),
    listDocComments: vi.fn(), listMembers: vi.fn(), listAgents: vi.fn(),
  },
  live: { answer: undefined as unknown },
}));
vi.mock("@multica/core/api", () => ({ api: apiMock, ApiError: class extends Error {} }));
vi.mock("@multica/core/hooks", async (original) => ({
  ...await original<object>(), useWorkspaceId: () => "review-ws",
}));
vi.mock("@multica/core/platform", async (original) => ({
  ...await original<object>(), getCurrentWsId: () => "review-ws",
}));
vi.mock("@multica/core/auth", () => ({
  useAuthStore: Object.assign(vi.fn(), { getState: () => ({ user: { id: "reviewer" } }) }),
}));
vi.mock("@multica/core/paths", async (original) => ({
  ...await original<object>(), useWorkspacePaths: () => ({
    docs: () => "/review/docs", docDetail: (id: string) => `/review/docs/${id}`,
    docFolder: (id: string) => `/review/docs/folders/${id}`,
    docHistory: (id: string) => `/review/docs/${id}/history`,
  }),
}));
vi.mock("@multica/core/workspace/hooks", () => ({
  useActorName: () => ({ getActorName: () => "Reviewer" }),
}));
vi.mock("../../navigation", () => ({
  useNavigation: () => ({ pathname: "/review/docs/runbook", push: vi.fn(), getShareableUrl: (path: string) => path, searchParams: new URLSearchParams() }),
  AppLink: ({ children, href, className }: { children: React.ReactNode; href: string; className?: string }) => (
    <a href={href} className={className}>{children}</a>
  ),
}));
// The editor stands in as a textarea that shows what the page asked of it.
vi.mock("../../editor", () => ({
  ContentEditor: ({ value, onUpdate, readOnly, selectionAction, showBlockHandles }: {
    value: string; onUpdate?: (value: string) => void; readOnly?: boolean;
    selectionAction?: { label: string }; showBlockHandles?: boolean;
  }) => (
    <div>
      <textarea aria-label="Body" value={value} readOnly={readOnly} data-block-handles={showBlockHandles ? "" : undefined}
        onChange={(event) => onUpdate?.(event.target.value)} />
      {selectionAction && <button type="button">{selectionAction.label}</button>}
    </div>
  ),
  ReadonlyContent: ({ content }: { content: string }) => <div data-testid="readonly">{content}</div>,
  useEditorUpload: () => ({ uploadWithToast: vi.fn() }),
}));
// Live editing is off: the doc opens in its own editor.
vi.mock("./use-doc-collab", () => ({ useDocCollab: () => ({ mode: "solo" }) }));
vi.mock("@multica/core/realtime", () => ({ useWS: () => ({ collabUrl: "ws://collab.test/collab" }) }));
vi.mock("./doc-live-session", () => ({
  liveEditingOff: new Set(),
  peekDocLive: () => live.answer,
  findDocSession: () => undefined,
  prefetchDocLive: () => new Promise(() => {}),
}));
vi.mock("../../common/actor-avatar", () => ({ ActorAvatar: () => null }));
vi.mock("../../layout/breadcrumb-header", () => ({
  BreadcrumbHeader: ({ actions }: { actions?: React.ReactNode }) => <header>{actions}</header>,
}));

const doc: Doc = {
  id: "runbook",
  workspaceId: "review-ws",
  folderId: "mirror",
  visibility: "workspace",
  ownerId: null,
  title: "Release runbook",
  content: "Steps",
  revision: 1,
  versionCount: 1,
  createdByType: "member",
  createdById: "reviewer",
  updatedByType: "member",
  updatedById: "reviewer",
  createdAt: "2026-11-18T00:00:00Z",
  updatedAt: "2026-11-18T00:00:00Z",
};
const folder = {
  id: "mirror",
  workspaceId: "review-ws",
  parentId: null,
  title: "Handbook",
  createdByType: "member" as const,
  createdById: "reviewer",
  createdAt: "2026-11-18T00:00:00Z",
  updatedAt: "2026-11-18T00:00:00Z",
};
let qc: QueryClient;
beforeEach(() => {
  vi.clearAllMocks();
  useDocDraftStore.getState().clearDraft();
  qc = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  live.answer = { enabled: false };
  apiMock.listDocComments.mockResolvedValue([]);
  apiMock.listMembers.mockResolvedValue([]);
  apiMock.listAgents.mockResolvedValue([]);
});
afterEach(() => { cleanup(); qc.clear(); });

function mount({ docReadOnly, folderReadOnly }: { docReadOnly: boolean; folderReadOnly: boolean }) {
  apiMock.getDoc.mockResolvedValue({ ...doc, readOnly: docReadOnly });
  apiMock.listDocTree.mockResolvedValue({
    folders: [{ ...folder, readOnly: folderReadOnly }],
    docs: [{ ...doc, readOnly: docReadOnly }],
  });
  return render(
    <QueryClientProvider client={qc}>
      <I18nProvider locale="en" resources={{ en: { docs: enDocs, editor: enEditor, issues: enIssues } }}>
        <DocPage docId={doc.id} />
      </I18nProvider>
    </QueryClientProvider>,
  );
}

const banner = "Read-only mirror. Comment on the doc or a passage to propose a change; changes land through the source repository.";

async function openMore() {
  fireEvent.click(screen.getByRole("button", { name: "More" }));
  await screen.findByRole("menuitem", { name: "Copy link" });
}

it("shows a read-only doc with the banner, no edit controls, and Comment on a selection", async () => {
  mount({ docReadOnly: true, folderReadOnly: true });
  const body = await screen.findByRole("textbox", { name: "Body" });
  expect(body).toHaveAttribute("readonly");
  expect(body).not.toHaveAttribute("data-block-handles");
  expect(screen.getByRole("button", { name: "Comment" })).toBeTruthy();
  expect(screen.getByRole("note")).toHaveTextContent(banner);
  expect(screen.getByRole("heading", { name: "Release runbook" })).toBeTruthy();
  expect(screen.queryByRole("textbox", { name: "Title" })).toBeNull();
  // Nothing typed reaches the doc.
  fireEvent.change(body, { target: { value: "Edited" } });
  expect(useDocDraftStore.getState().draft.entries["review-ws:runbook"]).toBeUndefined();

  await openMore();
  expect(screen.queryByRole("menuitem", { name: "Move to..." })).toBeNull();
  expect(screen.queryByRole("menuitem", { name: "Delete" })).toBeNull();
});

it("treats a doc as read-only by its folder when its own flag was lost", async () => {
  // A doc:updated event patches the cached doc without the viewer's flag.
  mount({ docReadOnly: false, folderReadOnly: true });
  expect(await screen.findByRole("note")).toHaveTextContent(banner);
  expect(screen.queryByRole("textbox", { name: "Title" })).toBeNull();
});

it("leaves a writable doc as it was", async () => {
  mount({ docReadOnly: false, folderReadOnly: false });
  const body = await screen.findByRole("textbox", { name: "Body" });
  expect(body).not.toHaveAttribute("readonly");
  expect(await screen.findByRole("textbox", { name: "Title" })).toBeTruthy();
  expect(screen.queryByRole("note")).toBeNull();
  await openMore();
  expect(screen.getByRole("menuitem", { name: "Move to..." })).toBeTruthy();
});
