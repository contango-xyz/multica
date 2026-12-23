package main

import (
	"testing"

	"github.com/multica-ai/multica/server/internal/testutil"
)

// A run's comment that names people is delivered at once and not again when the
// work settles; any other is held until then. A @group names people (contango
// patch 48); an agent's @all names nobody (contango patch 41).
func TestContangoTurnSettlementMentions(t *testing.T) {
	for _, tc := range []struct {
		name        string
		group       bool
		wantLive    map[string]int // the follower's inbox while the run is still going
		wantSettled map[string]int // and after it completes
	}{
		{
			name:     "an agent's @all waits for the work to settle",
			wantLive: map[string]int{"mentioned": 0, "new_comment": 0}, wantSettled: map[string]int{"mentioned": 0, "new_comment": 1},
		},
		{
			name: "a @group mention is delivered once", group: true,
			wantLive: map[string]int{"mentioned": 1, "new_comment": 0}, wantSettled: map[string]int{"mentioned": 1, "new_comment": 0},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bus := newTurnTestBus(t)
			fx := newTurnSettlementFixture(t)
			follower := fx.f.User(t, "Settle follower", "contango-settle-follower@multica.ai")
			fx.f.Member(t, testWorkspaceID, follower, "member")
			issueID := fx.f.Issue(t, tc.name)
			fx.f.Cleanup(t, `DELETE FROM inbox_item WHERE issue_id = $1`, issueID)
			fx.f.Cleanup(t, `DELETE FROM issue_unread WHERE issue_id = $1`, issueID)
			fx.f.Cleanup(t, `DELETE FROM issue_notify_cursor WHERE issue_id = $1`, issueID)
			addTestSubscriber(t, issueID, "member", follower, "manual")

			content := "[@all](mention://all/all) done"
			if tc.group {
				var groupID string
				fx.f.QueryRow(t, `INSERT INTO member_group (workspace_id, handle, name) VALUES ($1, 'settlegrp', 'S') RETURNING id::text`,
					testWorkspaceID).Scan(&groupID)
				fx.f.Cleanup(t, `DELETE FROM member_group WHERE id = $1`, groupID)
				fx.f.Cleanup(t, `DELETE FROM member_group_member WHERE group_id = $1`, groupID)
				fx.f.Exec(t, `INSERT INTO member_group_member (group_id, workspace_id, user_id, position) VALUES ($1, $2, $3, 0)`,
					groupID, testWorkspaceID, follower)
				content = "[@settlegrp](mention://group/" + groupID + ") please look"
			}
			task := fx.f.Task(t, fx.workerA, testutil.Cols{"runtime_id": fx.onlineRuntime, "issue_id": issueID, "status": "running"})
			comment := fx.f.Comment(t, issueID, content, testutil.Cols{"author_type": "agent", "author_id": fx.workerA, "source_task_id": task})

			check := func(when string, want map[string]int) {
				t.Helper()
				for kind, n := range want {
					if got := countInboxRowsByType(t, follower, issueID, kind); got != n {
						t.Fatalf("%s: %d %s rows, want %d", when, got, kind, n)
					}
				}
			}
			publishAgentCommentEvent(bus, issueID, comment, fx.workerA, content, "comment", &task)
			check("while the run is going", tc.wantLive)
			fx.f.Exec(t, `UPDATE agent_task_queue SET status = 'completed' WHERE id = $1`, task)
			publishTaskCompletedEvent(bus, issueID, fx.workerA, task)
			check("after it settles", tc.wantSettled)
		})
	}
}
