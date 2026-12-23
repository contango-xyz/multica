package handler

import (
	"context"
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/multica-ai/multica/server/internal/service"
	"github.com/multica-ai/multica/server/internal/testutil"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
	"github.com/multica-ai/multica/server/pkg/dbid"
)

// Contango patch 41: a member's @all in a doc discussion reaches every member;
// an agent's reaches nobody (upstream 59f13c148e expands it for any author).
func TestContangoDocCommentAgentAllNotifiesNobody(t *testing.T) {
	if testHandler == nil || testPool == nil {
		t.Skip("database not available")
	}
	ctx := context.Background()
	doc := createDocForTest(t)
	t.Cleanup(func() { testPool.Exec(context.Background(), "DELETE FROM doc_comment WHERE doc_id = $1", doc.ID) })
	reader := dbfx.User(t, "Doc reader", fmt.Sprintf("doc-reader-%d@example.test", time.Now().UnixNano()))
	dbfx.Member(t, testWorkspaceID, reader, "member")
	t.Cleanup(func() {
		testPool.Exec(context.Background(), "DELETE FROM inbox_item WHERE details->>'doc_id' = $1", doc.ID)
	})
	mentionedReader := func() int {
		return dbfx.Count(t, "SELECT count(*) FROM inbox_item WHERE recipient_id = $1 AND type = 'doc_mentioned' AND details->>'doc_id' = $2", reader, doc.ID)
	}

	var root DocCommentResponse
	testutil.Call(t, testHandler.CreateDocComment, withURLParam(newRequest("POST", "/comments", map[string]any{
		"content": "[@all](mention://all/all) please read", "anchor_quote": "Original",
	}), "id", doc.ID)).Want(http.StatusCreated).JSON(&root)
	if got := mentionedReader(); got != 1 {
		t.Fatalf("a member's @all: reader has %d doc_mentioned rows, want 1", got)
	}

	ws := parseUUID(testWorkspaceID)
	docRow, err := testHandler.Queries.GetDoc(ctx, db.GetDocParams{ID: parseUUID(doc.ID), WorkspaceID: ws})
	if err != nil {
		t.Fatal(err)
	}
	rootRow, err := testHandler.Queries.GetDocComment(ctx, db.GetDocCommentParams{ID: parseUUID(root.ID), DocID: docRow.ID, WorkspaceID: ws})
	if err != nil {
		t.Fatal(err)
	}
	agentComment := rootRow
	agentComment.ID = dbid.NewV7()
	agentComment.ParentID = rootRow.ID
	agentComment.AuthorType = "agent"
	agentComment.Content = "[@all](mention://all/all) done"
	service.NotifyDocComment(ctx, testHandler.Queries, testHandler.Bus, docRow, rootRow, agentComment, "agent", testUserID)
	if got := mentionedReader(); got != 1 {
		t.Fatalf("an agent's @all: reader has %d doc_mentioned rows, want still 1", got)
	}
}
