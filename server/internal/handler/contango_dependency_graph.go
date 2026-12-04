package handler

import (
	"fmt"
	"log/slog"
	"net/http"
	"strconv"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/multica-ai/multica/server/internal/logger"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

// Workspace dependency graph (contango patch 9/10): every issue on a blocker
// edge and every blocker → waiting edge, in one call, for the Dependencies
// page. Edges come from upstream's issue blockers, manual and stage.

// DependencyGraphNode is an issue on either end of an edge. CriticalPath is the
// workspace's "Critical path" number property (how many open cards wait on
// this one), nil when unset.
type DependencyGraphNode struct {
	ID           string   `json:"id"`
	Identifier   string   `json:"identifier"`
	Number       int32    `json:"number"`
	Title        string   `json:"title"`
	Status       string   `json:"status"`
	CriticalPath *float64 `json:"critical_path"`
}

// DependencyGraphEdge points from the blocker to the issue that waits on it.
// Via is "manual" (added with blocked_by) or "stage" (an earlier sub-issue stage).
type DependencyGraphEdge struct {
	From string `json:"from"`
	To   string `json:"to"`
	Via  string `json:"via"`
}

type DependencyGraphResponse struct {
	Nodes []DependencyGraphNode `json:"nodes"`
	Edges []DependencyGraphEdge `json:"edges"`
}

// ListDependencyGraph serves GET /api/issues/dependency-graph. Issues in
// projects the caller cannot see are left out with every edge that touches
// them, the same rule as an issue's blocked_by list; a node is listed only
// with at least one edge the caller can see.
func (h *Handler) ListDependencyGraph(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	wsID := h.resolveWorkspaceID(r)
	wsUUID, ok := parseUUIDOrBadRequest(w, wsID, "workspace_id")
	if !ok {
		return
	}
	hidden, ok := h.requestHiddenProjects(w, r, wsID)
	if !ok {
		return
	}
	edges, err := h.Queries.ListDependencyGraphEdges(ctx, wsUUID)
	if writeQueryCancellation(w, r, err) {
		return
	}
	if err != nil {
		slog.Warn("ListDependencyGraphEdges failed", append(logger.RequestAttrs(r), "error", err)...)
		writeError(w, http.StatusInternalServerError, "failed to list dependencies")
		return
	}
	seen := map[pgtype.UUID]bool{}
	ids := make([]pgtype.UUID, 0, len(edges))
	for _, e := range edges {
		for _, id := range []pgtype.UUID{e.IssueID, e.BlockerIssueID} {
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	resp := DependencyGraphResponse{Nodes: []DependencyGraphNode{}, Edges: []DependencyGraphEdge{}}
	if len(ids) == 0 {
		writeJSON(w, http.StatusOK, resp)
		return
	}
	nodes, err := h.Queries.ListDependencyGraphNodes(ctx, db.ListDependencyGraphNodesParams{WorkspaceID: wsUUID, IssueIds: ids})
	if writeQueryCancellation(w, r, err) {
		return
	}
	if err != nil {
		slog.Warn("ListDependencyGraphNodes failed", append(logger.RequestAttrs(r), "error", err)...)
		writeError(w, http.StatusInternalServerError, "failed to list dependencies")
		return
	}
	visible := make(map[pgtype.UUID]bool, len(nodes))
	for _, n := range nodes {
		visible[n.ID] = hidden.CanSeeProject(n.ProjectID)
	}
	linked := map[pgtype.UUID]bool{}
	for _, e := range edges {
		if visible[e.IssueID] && visible[e.BlockerIssueID] {
			linked[e.IssueID], linked[e.BlockerIssueID] = true, true
			resp.Edges = append(resp.Edges, DependencyGraphEdge{From: uuidToString(e.BlockerIssueID), To: uuidToString(e.IssueID), Via: e.Via})
		}
	}
	prefix := h.getIssuePrefix(ctx, wsUUID)
	for _, n := range nodes {
		if !linked[n.ID] {
			continue
		}
		node := DependencyGraphNode{
			ID: uuidToString(n.ID), Identifier: fmt.Sprintf("%s-%d", prefix, n.Number),
			Number: n.Number, Title: n.Title, Status: n.Status,
		}
		if v, err := strconv.ParseFloat(n.CriticalPath, 64); err == nil {
			node.CriticalPath = &v
		}
		resp.Nodes = append(resp.Nodes, node)
	}
	writeJSON(w, http.StatusOK, resp)
}
