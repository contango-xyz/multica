package main

import (
	"net/http"
	"testing"

	"github.com/google/uuid"
	dbfx "github.com/multica-ai/multica/server/internal/testutil"
)

// Contango patch 40 through the real router, under upstream's task-run
// authority (MUL-10311): a run acts with the lowest role behind it, so a run
// a plain member triggered is a member. The squad rule still lets the squad's
// leader manage a wakeup someone else registered on the squad's card; nothing
// else does.
func TestSquadAgentManagesWakeupUnderTaskRunAuthority(t *testing.T) {
	f := newRunAuthorityFixture(t)
	squad := f.db.Squad(t, "Wakeup squad", f.agentA)
	card := f.db.Issue(t, "Squad card", dbfx.Cols{"assignee_type": "squad", "assignee_id": squad})
	other := f.db.Issue(t, "Not the squad's card")
	rule := func(issue string) string {
		return f.db.Insert(t, "issue_wakeup", dbfx.Cols{
			"id": uuid.NewString(), "workspace_id": f.db.WorkspaceID, "issue_id": issue,
			"agent_id": f.agentB, "created_by": f.adminC, "instruction": "check",
			"kind": "event", "mode": "once", "event_types": dbfx.Raw("ARRAY['comment_created']"),
		})
	}
	f.db.Cleanup(t, `DELETE FROM issue_wakeup WHERE issue_id = ANY($1::uuid[])`, []string{card, other})

	disable := func(token, issue string) int {
		return f.call(t, token, http.MethodPost, "/api/issues/"+issue+"/wakeups/"+rule(issue)+"/disable", nil).Code
	}
	if got := disable(f.byMember, card); got != http.StatusOK {
		t.Errorf("the squad leader's run, triggered by a member: %d, want 200", got)
	}
	if got := disable(f.byMember, other); got != http.StatusForbidden {
		t.Errorf("the same run on a card that is not its squad's: %d, want 403", got)
	}
	if got := disable(f.unattendedMemberAgent, card); got != http.StatusForbidden {
		t.Errorf("an agent outside the squad: %d, want 403", got)
	}
}
