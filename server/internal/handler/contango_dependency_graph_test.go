package handler

import (
	"context"
	"net/http"
	"testing"

	"github.com/multica-ai/multica/server/internal/service"
	"github.com/multica-ai/multica/server/internal/testutil"
)

func dependencyGraphForTest(t *testing.T, user string) (map[string]DependencyGraphNode, map[string]string) {
	t.Helper()
	var out DependencyGraphResponse
	req := asUser(newRequest("GET", "/api/issues/dependency-graph?workspace_id="+testWorkspaceID, nil), user)
	testutil.Call(t, testHandler.ListDependencyGraph, req).Want(http.StatusOK).JSON(&out)
	nodes := map[string]DependencyGraphNode{}
	for _, n := range out.Nodes {
		nodes[n.ID] = n
	}
	edges := map[string]string{}
	for _, e := range out.Edges {
		edges[e.From+">"+e.To] = e.Via
	}
	return nodes, edges
}

// The graph reads upstream's blockers: manual edges plus stage waits, the
// latter only between neighbouring stages.
func TestDependencyGraphReadsIssueBlockers(t *testing.T) {
	parent := blockerTestIssue(t, map[string]any{"status": "todo"})
	s1 := blockerTestIssue(t, map[string]any{"status": "todo", "parent_issue_id": parent.ID, "stage": 1})
	s2 := blockerTestIssue(t, map[string]any{"status": "todo", "parent_issue_id": parent.ID, "stage": 2})
	s3 := blockerTestIssue(t, map[string]any{"status": "todo", "parent_issue_id": parent.ID, "stage": 3})
	waits := blockerTestIssue(t, map[string]any{"status": "todo", "blocked_by": []string{s3.ID}})
	t.Cleanup(func() { dbfx.Exec(t, "DELETE FROM issue_blocker WHERE issue_id=$1", waits.ID) })

	nodes, edges := dependencyGraphForTest(t, testUserID)
	want := map[string]string{
		s1.ID + ">" + s2.ID:    "stage",
		s2.ID + ">" + s3.ID:    "stage",
		s3.ID + ">" + waits.ID: "manual",
	}
	for key, via := range want {
		if edges[key] != via {
			t.Fatalf("edge %s via %q, want %q (edges %v)", key, edges[key], via, edges)
		}
	}
	if _, ok := edges[s1.ID+">"+s3.ID]; ok {
		t.Fatalf("stage 3 drawn as waiting on stage 1 too: %v", edges)
	}
	for _, id := range []string{s1.ID, s2.ID, s3.ID, waits.ID} {
		if n, ok := nodes[id]; !ok || n.Identifier == "" || n.Title == "" {
			t.Fatalf("node %s = %+v (present %t)", id, n, ok)
		}
	}
	if _, ok := nodes[parent.ID]; ok {
		t.Fatal("the parent of a staged set is not on any edge")
	}
}

func TestDependencyGraphHidesPrivateProjects(t *testing.T) {
	f := newPrivateProjectFixture(t)
	if err := service.AddIssueBlocker(context.Background(), testHandler.Queries, parseUUID(testWorkspaceID), parseUUID(f.publicIssue), parseUUID(f.secretIssue), "member", parseUUID(testUserID)); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { dbfx.Exec(t, "DELETE FROM issue_blocker WHERE issue_id=$1", f.publicIssue) })

	nodes, edges := dependencyGraphForTest(t, testUserID)
	if edges[f.secretIssue+">"+f.publicIssue] != "manual" || nodes[f.secretIssue].ID == "" {
		t.Fatalf("project member lost the private edge: nodes %v edges %v", nodes, edges)
	}
	nodes, edges = dependencyGraphForTest(t, f.outsider)
	if _, ok := nodes[f.secretIssue]; ok {
		t.Fatal("outsider saw a private issue on the graph")
	}
	if _, ok := edges[f.secretIssue+">"+f.publicIssue]; ok {
		t.Fatal("outsider saw an edge to a private issue")
	}
	if _, ok := nodes[f.publicIssue]; ok {
		t.Fatal("outsider got a node whose only edge is hidden")
	}
}
