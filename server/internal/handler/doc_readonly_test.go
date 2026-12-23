package handler

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/multica-ai/multica/server/internal/collab"
	"github.com/multica-ai/multica/server/internal/testutil"
)

func useReadOnlyDocs(t *testing.T, folders, writers, defaultAgent string) {
	t.Helper()
	previous := testHandler.ReadOnlyDocs
	testHandler.ReadOnlyDocs = ParseReadOnlyDocConfig(folders, writers, defaultAgent)
	t.Cleanup(func() { testHandler.ReadOnlyDocs = previous })
}

// readOnlyDocFixture is a mirrored folder with a nested folder holding a doc,
// an empty nested folder, and a folder and doc outside it.
type readOnlyDocFixture struct {
	mirror, nested, empty, outside DocFolderResponse
	doc, outsideDoc                DocResponse
	writer, writerEmail            string
	agent                          string
}

func newReadOnlyDocFixture(t *testing.T) readOnlyDocFixture {
	t.Helper()
	var f readOnlyDocFixture
	folder := func(title string, parent *string) DocFolderResponse {
		t.Helper()
		var out DocFolderResponse
		testutil.Call(t, testHandler.CreateDocFolder, newRequest("POST", "/api/doc-folders", map[string]any{"title": title, "parent_id": parent})).Want(http.StatusCreated).JSON(&out)
		t.Cleanup(func() { testPool.Exec(context.Background(), "DELETE FROM doc_folder WHERE id = $1", out.ID) })
		return out
	}
	doc := func(folderID *string) DocResponse {
		t.Helper()
		var out DocResponse
		testutil.Call(t, testHandler.CreateDoc, newRequest("POST", "/api/docs", map[string]any{"title": "Guide", "content": "# Guide\n\nOriginal", "folder_id": folderID})).Want(http.StatusCreated).JSON(&out)
		cleanupDocForTest(t, out.ID)
		return out
	}
	f.mirror = folder("Mirror", nil)
	f.nested = folder("Nested", &f.mirror.ID)
	f.empty = folder("Empty", &f.nested.ID)
	f.outside = folder("Outside", nil)
	f.doc = doc(&f.nested.ID)
	f.outsideDoc = doc(nil)
	f.writer, _ = createEphemeralMember(t, testWorkspaceID, "ro-docs-writer", "member")
	dbfx.QueryRow(t, `SELECT email FROM "user" WHERE id = $1`, f.writer).Scan(&f.writerEmail)
	f.agent = createHandlerTestAgent(t, fmt.Sprintf("Mirror Agent %d", time.Now().UnixNano()), nil)
	return f
}

func cleanupDocForTest(t *testing.T, docID string) {
	t.Cleanup(func() {
		ctx := context.Background()
		testPool.Exec(ctx, "DELETE FROM agent_task_queue WHERE doc_id = $1", docID)
		testPool.Exec(ctx, "DELETE FROM doc_comment WHERE doc_id = $1", docID)
		testPool.Exec(ctx, "DELETE FROM doc_version WHERE doc_id = $1", docID)
		testPool.Exec(ctx, "DELETE FROM doc_revision WHERE doc_id = $1", docID)
		testPool.Exec(ctx, "DELETE FROM doc_collab_state WHERE doc_id = $1", docID)
		testPool.Exec(ctx, "DELETE FROM doc WHERE id = $1", docID)
	})
}

type readOnlyCaller struct {
	name string
	set  func(*http.Request)
}

func (f readOnlyDocFixture) callers() (member, agent, writer readOnlyCaller) {
	member = readOnlyCaller{"member", func(*http.Request) {}}
	agent = readOnlyCaller{"agent", func(r *http.Request) {
		r.Header.Set("X-Actor-Source", "task_token")
		r.Header.Set("X-Agent-ID", f.agent)
	}}
	writer = readOnlyCaller{"writer", func(r *http.Request) { r.Header.Set("X-User-ID", f.writer) }}
	return
}

func TestReadOnlyDocFoldersRefuseWritesFromMembersAndAgents(t *testing.T) {
	f := newReadOnlyDocFixture(t)
	useReadOnlyDocs(t, " "+f.mirror.ID+" ,not-a-uuid", strings.ToUpper(f.writerEmail), "")
	member, agent, _ := f.callers()

	type write struct {
		name    string
		handler http.HandlerFunc
		req     func() *http.Request
	}
	writes := []write{
		{"update", testHandler.UpdateDoc, func() *http.Request {
			return withURLParam(newRequest("PATCH", "/api/docs/"+f.doc.ID, map[string]any{"base_revision": f.doc.Revision, "content": "Changed"}), "id", f.doc.ID)
		}},
		{"restore", testHandler.UpdateDoc, func() *http.Request {
			return withURLParam(newRequest("PATCH", "/api/docs/"+f.doc.ID, map[string]any{"base_revision": f.doc.Revision, "action": "restore", "action_ref": 1}), "id", f.doc.ID)
		}},
		{"edits", testHandler.EditDoc, func() *http.Request {
			return withURLParam(newRequest("POST", "/edits", map[string]any{"edits": []collab.TextEdit{{OldText: "Original", NewText: "Edited"}}}), "id", f.doc.ID)
		}},
		{"move out", testHandler.MoveDoc, func() *http.Request {
			return withURLParam(newRequest("POST", "/move", map[string]any{"folder_id": nil}), "id", f.doc.ID)
		}},
		{"move within", testHandler.MoveDoc, func() *http.Request {
			return withURLParam(newRequest("POST", "/move", map[string]any{"folder_id": f.mirror.ID}), "id", f.doc.ID)
		}},
		{"move in", testHandler.MoveDoc, func() *http.Request {
			return withURLParam(newRequest("POST", "/move", map[string]any{"folder_id": f.nested.ID}), "id", f.outsideDoc.ID)
		}},
		{"reorder doc within", testHandler.ReorderDocTree, func() *http.Request {
			return newRequest("POST", "/api/docs/reorder", map[string]any{"kind": "doc", "parent_id": f.nested.ID, "ordered_ids": []string{f.doc.ID}})
		}},
		{"reorder doc out", testHandler.ReorderDocTree, func() *http.Request {
			return newRequest("POST", "/api/docs/reorder", map[string]any{"kind": "doc", "parent_id": nil, "ordered_ids": []string{f.outsideDoc.ID, f.doc.ID}})
		}},
		{"reorder doc in", testHandler.ReorderDocTree, func() *http.Request {
			return newRequest("POST", "/api/docs/reorder", map[string]any{"kind": "doc", "parent_id": f.nested.ID, "ordered_ids": []string{f.outsideDoc.ID}})
		}},
		{"reorder folder out", testHandler.ReorderDocTree, func() *http.Request {
			return newRequest("POST", "/api/docs/reorder", map[string]any{"kind": "folder", "parent_id": nil, "ordered_ids": []string{f.empty.ID, f.outside.ID}})
		}},
		{"reorder folder in", testHandler.ReorderDocTree, func() *http.Request {
			return newRequest("POST", "/api/docs/reorder", map[string]any{"kind": "folder", "parent_id": f.mirror.ID, "ordered_ids": []string{f.outside.ID}})
		}},
		{"delete doc", testHandler.DeleteDoc, func() *http.Request {
			return withURLParam(newRequest("DELETE", "/api/docs", nil), "id", f.doc.ID)
		}},
		{"create doc inside", testHandler.CreateDoc, func() *http.Request {
			return newRequest("POST", "/api/docs", map[string]any{"title": "New", "folder_id": f.empty.ID})
		}},
		{"create folder inside", testHandler.CreateDocFolder, func() *http.Request {
			return newRequest("POST", "/api/doc-folders", map[string]any{"title": "New", "parent_id": f.nested.ID})
		}},
		{"rename nested folder", testHandler.UpdateDocFolder, func() *http.Request {
			return withURLParam(newRequest("PATCH", "/", map[string]any{"title": "Renamed"}), "id", f.nested.ID)
		}},
		{"rename mirror folder", testHandler.UpdateDocFolder, func() *http.Request {
			return withURLParam(newRequest("PATCH", "/", map[string]any{"title": "Renamed"}), "id", f.mirror.ID)
		}},
		{"move folder out", testHandler.MoveDocFolder, func() *http.Request {
			return withURLParam(newRequest("POST", "/move", map[string]any{"parent_id": nil}), "id", f.empty.ID)
		}},
		{"move folder in", testHandler.MoveDocFolder, func() *http.Request {
			return withURLParam(newRequest("POST", "/move", map[string]any{"parent_id": f.nested.ID}), "id", f.outside.ID)
		}},
		{"delete empty folder", testHandler.DeleteDocFolder, func() *http.Request {
			return withURLParam(newRequest("DELETE", "/folder", nil), "id", f.empty.ID)
		}},
	}
	for _, caller := range []readOnlyCaller{member, agent} {
		for _, wr := range writes {
			t.Run(caller.name+"/"+wr.name, func(t *testing.T) {
				req := wr.req()
				caller.set(req)
				var refused map[string]string
				testutil.Call(t, wr.handler, req).Want(http.StatusForbidden).JSON(&refused)
				// Deletes by an agent stop at the upstream human-only check.
				if caller.name == "agent" && strings.HasPrefix(wr.name, "delete") {
					return
				}
				if refused["code"] != readOnlyDocCode || !strings.Contains(refused["error"], "mirrors a Git repository and is read-only here. Comment on a passage to propose a change.") {
					t.Fatalf("unexpected refusal: %v", refused)
				}
			})
		}
	}

	// Nothing changed.
	var got DocResponse
	testutil.Call(t, testHandler.GetDoc, withURLParam(newRequest("GET", "/", nil), "id", f.doc.ID)).Want(http.StatusOK).JSON(&got)
	if got.Content != f.doc.Content || got.Revision != f.doc.Revision || got.FolderID == nil || *got.FolderID != f.nested.ID {
		t.Fatalf("a refused write changed the doc: %+v", got)
	}
	var outside DocSummaryResponse
	testutil.Call(t, testHandler.MoveDoc, withURLParam(newRequest("POST", "/move", map[string]any{"folder_id": f.outside.ID}), "id", f.outsideDoc.ID)).Want(http.StatusOK).JSON(&outside)
	if outside.ReadOnly {
		t.Fatalf("a doc outside the mirror is writable: %+v", outside)
	}
}

// The order of the top level is the workspace's own, mirrored folder included.
func TestReadOnlyDocFolderCanBeSortedAmongItsSiblings(t *testing.T) {
	f := newReadOnlyDocFixture(t)
	useReadOnlyDocs(t, f.mirror.ID, "", "")
	testutil.Call(t, testHandler.ReorderDocTree, newRequest("POST", "/api/docs/reorder", map[string]any{
		"kind": "folder", "parent_id": nil, "ordered_ids": []string{f.outside.ID, f.mirror.ID},
	})).Want(http.StatusNoContent)
}

func TestReadOnlyDocWritersMayWrite(t *testing.T) {
	f := newReadOnlyDocFixture(t)
	useReadOnlyDocs(t, f.mirror.ID, "other@example.com, "+f.writerEmail, "")
	_, _, writer := f.callers()
	as := func(req *http.Request) *http.Request { writer.set(req); return req }

	var updated DocResponse
	testutil.Call(t, testHandler.UpdateDoc, as(withURLParam(newRequest("PATCH", "/", map[string]any{"base_revision": f.doc.Revision, "content": "# Guide\n\nSynced"}), "id", f.doc.ID))).Want(http.StatusOK).JSON(&updated)
	testutil.Call(t, testHandler.EditDoc, as(withURLParam(newRequest("POST", "/edits", map[string]any{"edits": []collab.TextEdit{{OldText: "Synced", NewText: "Synced again"}}, "message": "sync abc123"}), "id", f.doc.ID))).Want(http.StatusOK)
	var created DocResponse
	testutil.Call(t, testHandler.CreateDoc, as(newRequest("POST", "/api/docs", map[string]any{"title": "Added", "folder_id": f.empty.ID}))).Want(http.StatusCreated).JSON(&created)
	cleanupDocForTest(t, created.ID)
	var folder DocFolderResponse
	testutil.Call(t, testHandler.CreateDocFolder, as(newRequest("POST", "/api/doc-folders", map[string]any{"title": "Added", "parent_id": f.nested.ID}))).Want(http.StatusCreated).JSON(&folder)
	t.Cleanup(func() { testPool.Exec(context.Background(), "DELETE FROM doc_folder WHERE id = $1", folder.ID) })
	testutil.Call(t, testHandler.UpdateDocFolder, as(withURLParam(newRequest("PATCH", "/", map[string]any{"title": "Renamed"}), "id", folder.ID))).Want(http.StatusOK)
	testutil.Call(t, testHandler.MoveDoc, as(withURLParam(newRequest("POST", "/move", map[string]any{"folder_id": f.nested.ID}), "id", f.outsideDoc.ID))).Want(http.StatusOK)
	testutil.Call(t, testHandler.MoveDocFolder, as(withURLParam(newRequest("POST", "/move", map[string]any{"parent_id": f.mirror.ID}), "id", folder.ID))).Want(http.StatusOK)
	testutil.Call(t, testHandler.DeleteDocFolder, as(withURLParam(newRequest("DELETE", "/folder", nil), "id", folder.ID))).Want(http.StatusNoContent)

	// The writer sees the mirror as writable; everyone else as read-only.
	var forWriter, forMember DocResponse
	testutil.Call(t, testHandler.GetDoc, as(withURLParam(newRequest("GET", "/", nil), "id", f.doc.ID))).Want(http.StatusOK).JSON(&forWriter)
	testutil.Call(t, testHandler.GetDoc, withURLParam(newRequest("GET", "/", nil), "id", f.doc.ID)).Want(http.StatusOK).JSON(&forMember)
	if forWriter.ReadOnly || !forMember.ReadOnly || forMember.Content != "# Guide\n\nSynced again" {
		t.Fatalf("read_only must follow the caller: writer %+v, member %+v", forWriter.DocSummaryResponse, forMember.DocSummaryResponse)
	}
}

func TestReadOnlyDocTreeMarksTheMirrorAndEverythingBelowIt(t *testing.T) {
	f := newReadOnlyDocFixture(t)
	useReadOnlyDocs(t, f.mirror.ID, f.writerEmail, "")
	tree := func(req *http.Request) (map[string]bool, map[string]bool) {
		t.Helper()
		var out struct {
			Folders []DocFolderResponse  `json:"folders"`
			Docs    []DocSummaryResponse `json:"docs"`
		}
		testutil.Call(t, testHandler.ListDocTree, req).Want(http.StatusOK).JSON(&out)
		folders, docs := map[string]bool{}, map[string]bool{}
		for _, folder := range out.Folders {
			folders[folder.ID] = folder.ReadOnly
		}
		for _, doc := range out.Docs {
			docs[doc.ID] = doc.ReadOnly
		}
		return folders, docs
	}
	folders, docs := tree(newRequest("GET", "/api/docs", nil))
	if !folders[f.mirror.ID] || !folders[f.nested.ID] || !folders[f.empty.ID] || folders[f.outside.ID] {
		t.Fatalf("folder read_only: %v", folders)
	}
	if !docs[f.doc.ID] || docs[f.outsideDoc.ID] {
		t.Fatalf("doc read_only: %v", docs)
	}
	_, _, writer := f.callers()
	req := newRequest("GET", "/api/docs", nil)
	writer.set(req)
	folders, docs = tree(req)
	if folders[f.mirror.ID] || docs[f.doc.ID] {
		t.Fatalf("a writer sees nothing read-only: %v %v", folders, docs)
	}
}

func TestReadOnlyDocsStillTakeComments(t *testing.T) {
	f := newReadOnlyDocFixture(t)
	useReadOnlyDocs(t, f.mirror.ID, "", "")
	post := func(body map[string]any) DocCommentResponse {
		t.Helper()
		var c DocCommentResponse
		testutil.Call(t, testHandler.CreateDocComment, withURLParam(newRequest("POST", "/comments", body), "id", f.doc.ID)).Want(http.StatusCreated).JSON(&c)
		return c
	}
	root := post(map[string]any{"content": "This step is outdated.", "anchor_quote": "Original"})
	reply := post(map[string]any{"content": "Still is.", "parent_id": root.ID})
	resolve := func(action string) {
		t.Helper()
		handler := testHandler.ResolveDocComment
		if action == "reopen" {
			handler = testHandler.ReopenDocComment
		}
		testutil.Call(t, handler, withURLParams(newRequest("POST", "/"+action, nil), "id", f.doc.ID, "docCommentId", root.ID)).Want(http.StatusOK)
	}
	resolve("resolve")
	resolve("reopen")
	testutil.Call(t, testHandler.DeleteDocComment, withURLParams(newRequest("DELETE", "/", nil), "id", f.doc.ID, "docCommentId", reply.ID)).Want(http.StatusNoContent)
}

func ticketReadOnly(t *testing.T, token string) bool {
	t.Helper()
	payload, _, _ := strings.Cut(token, ".")
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		t.Fatalf("decode ticket: %v", err)
	}
	var ticket struct {
		RO bool `json:"ro"`
	}
	if err := json.Unmarshal(raw, &ticket); err != nil {
		t.Fatalf("decode ticket: %v", err)
	}
	return ticket.RO
}

func TestReadOnlyDocCollabTicketsAreReadOnlyForNonWriters(t *testing.T) {
	f := newReadOnlyDocFixture(t)
	service := httptest.NewServer(http.NotFoundHandler())
	url := service.URL
	service.Close()
	useCollab(t, url)
	member, agent, writer := f.callers()
	ticket := func(docID string, caller readOnlyCaller) bool {
		t.Helper()
		req := withURLParam(newRequest("POST", "/collab-ticket", nil), "id", docID)
		caller.set(req)
		var resp DocCollabTicketResponse
		testutil.Call(t, testHandler.CreateDocCollabTicket, req).Want(http.StatusOK).JSON(&resp)
		if !resp.Enabled || resp.Token == "" {
			t.Fatalf("ticket must be issued: %+v", resp)
		}
		return ticketReadOnly(t, resp.Token)
	}

	// Feature off: upstream's editable tickets.
	if ticket(f.doc.ID, member) {
		t.Fatal("without configuration a ticket is editable")
	}
	useReadOnlyDocs(t, f.mirror.ID, f.writerEmail, "")
	if !ticket(f.doc.ID, member) || !ticket(f.doc.ID, agent) {
		t.Fatal("a non-writer's ticket into the mirror must be read-only")
	}
	if ticket(f.doc.ID, writer) || ticket(f.outsideDoc.ID, member) {
		t.Fatal("a writer, or a doc outside the mirror, gets an editable ticket")
	}
}

func TestReadOnlyDocFeatureOffIsUpstream(t *testing.T) {
	f := newReadOnlyDocFixture(t)
	useReadOnlyDocs(t, "", "", f.agent)
	var got DocResponse
	testutil.Call(t, testHandler.GetDoc, withURLParam(newRequest("GET", "/", nil), "id", f.doc.ID)).Want(http.StatusOK).JSON(&got)
	if got.ReadOnly {
		t.Fatalf("nothing is read-only without configured folders: %+v", got.DocSummaryResponse)
	}
	testutil.Call(t, testHandler.UpdateDoc, withURLParam(newRequest("PATCH", "/", map[string]any{"base_revision": f.doc.Revision, "content": "Changed"}), "id", f.doc.ID)).Want(http.StatusOK)
	testutil.Call(t, testHandler.MoveDoc, withURLParam(newRequest("POST", "/move", map[string]any{"folder_id": nil}), "id", f.doc.ID)).Want(http.StatusOK)
	testutil.Call(t, testHandler.UpdateDocFolder, withURLParam(newRequest("PATCH", "/", map[string]any{"title": "Renamed"}), "id", f.mirror.ID)).Want(http.StatusOK)
	// The default agent is ignored without read-only folders.
	testutil.Call(t, testHandler.CreateDocComment, withURLParam(newRequest("POST", "/comments", map[string]any{"content": "Typo here.", "anchor_quote": "Original"}), "id", f.doc.ID)).Want(http.StatusCreated)
	if tasks := docTasksFor(t, f.doc.ID); len(tasks) != 0 {
		t.Fatalf("no run without read-only folders: %+v", tasks)
	}
}

func TestReadOnlyDocDefaultAgentAnswersUntaggedDiscussions(t *testing.T) {
	f := newReadOnlyDocFixture(t)
	other := createHandlerTestAgent(t, fmt.Sprintf("Other Agent %d", time.Now().UnixNano()), nil)
	colleague, _ := createEphemeralMember(t, testWorkspaceID, "ro-docs-colleague", "member")
	mention := func(kind, id string) string { return fmt.Sprintf(" [@X](mention://%s/%s)", kind, id) }
	post := func(docID string, body map[string]any) DocCommentResponse {
		t.Helper()
		var c DocCommentResponse
		testutil.Call(t, testHandler.CreateDocComment, withURLParam(newRequest("POST", "/comments", body), "id", docID)).Want(http.StatusCreated).JSON(&c)
		return c
	}
	runs := func(docID string) []docTaskRow {
		t.Helper()
		return docTasksFor(t, docID)
	}
	top := func(content string) map[string]any {
		return map[string]any{"content": content, "anchor_quote": "Original"}
	}

	// The setting is empty: upstream routing, no run.
	useReadOnlyDocs(t, f.mirror.ID, "", "")
	post(f.doc.ID, top("Step two is wrong."))
	if got := runs(f.doc.ID); len(got) != 0 {
		t.Fatalf("no default agent configured, no run: %+v", got)
	}

	useReadOnlyDocs(t, f.mirror.ID, "", f.agent)
	// Anyone named takes the discussion instead.
	named := post(f.doc.ID, top("Can you check?"+mention("member", colleague)))
	post(f.doc.ID, top("Heads up"+mention("all", "all")))
	if got := runs(f.doc.ID); len(got) != 0 {
		t.Fatalf("a discussion that names someone is theirs: %+v", got)
	}
	// A reply is not a new discussion.
	post(f.doc.ID, map[string]any{"content": "Agreed.", "parent_id": named.ID})
	if got := runs(f.doc.ID); len(got) != 0 {
		t.Fatalf("a reply does not start the default agent: %+v", got)
	}
	// Naming another agent goes to that agent only.
	post(f.doc.ID, top("Please fix."+mention("agent", other)))
	if got := runs(f.doc.ID); len(got) != 1 || got[0].AgentID != other {
		t.Fatalf("a mentioned agent takes the discussion: %+v", got)
	}
	// An untagged new discussion goes to the default agent.
	root := post(f.doc.ID, top("This command no longer exists."))
	got := runs(f.doc.ID)
	if len(got) != 2 || got[1].AgentID != f.agent || got[1].ThreadID != root.ID || got[1].Originator != testUserID {
		t.Fatalf("an untagged discussion starts the default agent: %+v", got)
	}
	// A doc outside the mirror keeps upstream routing.
	post(f.outsideDoc.ID, top("Unrelated."))
	if got := runs(f.outsideDoc.ID); len(got) != 0 {
		t.Fatalf("a writable doc does not start the default agent: %+v", got)
	}

	// An agent not in the workspace is ignored.
	useReadOnlyDocs(t, f.mirror.ID, "", uuid.NewString())
	post(f.doc.ID, top("Another one."))
	if got := runs(f.doc.ID); len(got) != 2 {
		t.Fatalf("an unknown default agent starts nothing: %+v", got)
	}
}
