package handler

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/multica-ai/multica/server/internal/service"
	"github.com/multica-ai/multica/server/internal/testutil"
	"github.com/multica-ai/multica/server/internal/util"
	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

// shouldEnqueueSquadLeaderOnReplyForTest is the reply form of upstream's
// shouldEnqueueSquadLeaderOnCommentForTest (upstream removed its own copy as
// unused in MUL-9128).
func shouldEnqueueSquadLeaderOnReplyForTest(ctx context.Context, issue db.Issue, content string, parent *db.Comment, authorType, authorID string) bool {
	triggers, _ := testHandler.computeCommentAgentTriggers(ctx, issue, content, parent, authorType, authorID, commentTriggerComputeOptions{})
	return triggersContainIssueAssigneeSquadLeader(triggers)
}

// Contango (CTG-839): an agent's untagged reply to a human answers that human; it must not
// fall back to the assigned squad's leader. Replies under an agent comment, top-level agent
// comments and anything that names a target keep today's routing.
func TestAgentUntaggedReplyToMemberDoesNotWakeSquadLeader(t *testing.T) {
	if testHandler == nil || testPool == nil {
		t.Skip("database not available")
	}
	fx := newSquadCommentTriggerFixture(t)
	ctx := context.Background()
	issueID := uuidToString(fx.Issue.ID)
	t.Cleanup(func() {
		testPool.Exec(context.Background(), `DELETE FROM agent_task_queue WHERE issue_id = $1`, issueID)
	})

	asked := "[@Other](mention://agent/" + fx.OtherID + ") how does this card play with CTG-731?"
	member := &db.Comment{AuthorType: "member", AuthorID: util.MustParseUUID(testUserID), Content: asked}
	delegated := &db.Comment{AuthorType: "member", AuthorID: util.MustParseUUID(testUserID), Content: "Coordinate this work"}
	agent := &db.Comment{AuthorType: "agent", AuthorID: util.MustParseUUID(fx.OtherID)}
	deletedMember := &db.Comment{AuthorType: "member", AuthorID: util.MustParseUUID(testUserID), Content: asked,
		DeletedAt: pgtype.Timestamptz{Valid: true}}

	t.Run("untagged answer to a human who asked this agent does not wake the leader", func(t *testing.T) {
		if shouldEnqueueSquadLeaderOnReplyForTest(ctx, fx.Issue, "It is a child of CTG-731; closed.", member, "agent", fx.OtherID) {
			t.Fatal("expected no leader wake for an agent's answer to a human who named it")
		}
	})
	t.Run("a worker's reply under a human comment that did not name it still wakes the leader", func(t *testing.T) {
		if !shouldEnqueueSquadLeaderOnReplyForTest(ctx, fx.Issue, "The worker has results", delegated, "agent", fx.OtherID) {
			t.Fatal("expected the leader to wake: the leader delegated this, it is the worker→leader loop")
		}
	})
	t.Run("untagged agent reply to an agent still wakes the leader", func(t *testing.T) {
		if !shouldEnqueueSquadLeaderOnReplyForTest(ctx, fx.Issue, "pushed the fix", agent, "agent", fx.OtherID) {
			t.Fatal("expected the leader to wake for a worker result under an agent comment")
		}
	})
	t.Run("top-level untagged agent comment still wakes the leader", func(t *testing.T) {
		if !shouldEnqueueSquadLeaderOnCommentForTest(ctx, fx.Issue, "PR is up", "agent", fx.OtherID) {
			t.Fatal("expected the leader to wake for a top-level worker comment")
		}
	})
	t.Run("a reply to a deleted human comment keeps today's routing", func(t *testing.T) {
		if !shouldEnqueueSquadLeaderOnReplyForTest(ctx, fx.Issue, "PR is up", deletedMember, "agent", fx.OtherID) {
			t.Fatal("expected the leader to wake: a deleted parent does not make it a reply to a human")
		}
	})
	t.Run("an agent reply to a human that names the leader still reaches it", func(t *testing.T) {
		content := "[@Lead](mention://agent/" + fx.LeaderID + ") please route this"
		triggers, _ := testHandler.computeCommentAgentTriggers(ctx, fx.Issue, content, member, "agent", fx.OtherID, commentTriggerComputeOptions{})
		found := false
		for _, tr := range triggers {
			if uuidToString(tr.Agent.ID) == fx.LeaderID {
				found = true
			}
		}
		if !found {
			t.Fatal("expected an explicit mention to keep routing to the named agent")
		}
	})
	t.Run("an agent's untagged reply to multica-bot's post that named it still wakes the leader", func(t *testing.T) {
		const bot = "c870104c-345e-4f87-b6c6-707218f9f298"
		t.Setenv(botMemberIDsEnv, bot)
		watch := &db.Comment{AuthorType: "member", AuthorID: util.MustParseUUID(bot),
			Content: "[@Other](mention://agent/" + fx.OtherID + ") PR_WATCH:fix new feedback"}
		if !shouldEnqueueSquadLeaderOnReplyForTest(ctx, fx.Issue, "Fixed and pushed.", watch, "agent", fx.OtherID) {
			t.Fatal("expected the leader to wake: a bot's post is automation, the reply is a worker result")
		}
		if shouldEnqueueSquadLeaderOnReplyForTest(ctx, fx.Issue, "It is a child of CTG-731; closed.", member, "agent", fx.OtherID) {
			t.Fatal("expected a human who named the agent to keep the CTG-839 exception with the bot list set")
		}
	})
	t.Run("classification", func(t *testing.T) {
		f := agentAnswersMemberWhoNamedIt
		if f(nil, fx.OtherID) || !f(member, fx.OtherID) || f(member, fx.LeaderID) || f(delegated, fx.OtherID) ||
			f(agent, fx.OtherID) || f(deletedMember, fx.OtherID) {
			t.Fatal("agentAnswersMemberWhoNamedIt: wrong classification")
		}
	})
}

func TestIsBotMember(t *testing.T) {
	const bot = "c870104c-345e-4f87-b6c6-707218f9f298"
	human := util.MustParseUUID("11111111-2222-4333-8444-555555555555")
	t.Setenv(botMemberIDsEnv, "")
	if isBotMember(util.MustParseUUID(bot)) {
		t.Fatal("unset list: no member is a bot")
	}
	t.Setenv(botMemberIDsEnv, " other-id , "+strings.ToUpper(bot)+" ")
	if !isBotMember(util.MustParseUUID(bot)) || isBotMember(human) || isBotMember(pgtype.UUID{}) {
		t.Fatal("isBotMember: wrong classification")
	}
	parent := &db.Comment{AuthorType: "member", AuthorID: util.MustParseUUID(bot),
		Content: "[@A](mention://agent/" + bot + ") PR_WATCH:fix"}
	if agentAnswersMemberWhoNamedIt(parent, bot) {
		t.Fatal("a bot member's post is not a human asking the agent")
	}
}

// Contango (CTG-839) in upstream's direct handoff mode (MUL-9986): a member's
// untagged answer to a person who named it is an answer to that person, so it
// neither goes back to the leader nor records a handoff. A reply naming no next
// owner anywhere else still returns to the leader (upstream's guard).
func TestDirectHandoffMemberAnswerToHumanWhoNamedIt(t *testing.T) {
	if testHandler == nil || testPool == nil {
		t.Skip("database not available")
	}
	postReply := func(t *testing.T, f squadHandoffFixture, parentID, content string) {
		t.Helper()
		req := withURLParam(newRequest(http.MethodPost, "/api/issues/"+f.issueID+"/comments", map[string]any{
			"content": content, "parent_id": parentID,
		}), "id", f.issueID)
		req.Header.Set("X-Agent-ID", f.memberA)
		req.Header.Set("X-Task-ID", f.memberATask)
		testutil.Call(t, testHandler.CreateComment, req).Want(http.StatusCreated)
	}

	t.Run("answer to a person who named the member stays with that person", func(t *testing.T) {
		f := newSquadHandoffFixture(t, service.SquadHandoffModeDirect)
		asked := dbfx.Comment(t, f.issueID, handoffMention("agent", "Builder", f.memberA)+" why did the build fail?")
		postReply(t, f, asked, "The cache key changed; fixed in the PR.")
		if f.queuedTasks(t, f.leaderID) != 0 {
			t.Fatal("an answer to a person who named the member must not wake the leader")
		}
		if got := f.handoffs(t); len(got) != 0 {
			t.Fatalf("handoff records = %+v, want none", got)
		}
	})

	t.Run("reply under a person's comment that did not name the member still goes back to the leader", func(t *testing.T) {
		f := newSquadHandoffFixture(t, service.SquadHandoffModeDirect)
		note := dbfx.Comment(t, f.issueID, "Please get this merged today.")
		postReply(t, f, note, "Done: the change is merge-ready.")
		if f.queuedTasks(t, f.leaderID) != 1 {
			t.Fatal("a reply naming no next owner must reach the leader")
		}
		got := f.handoffs(t)
		if len(got) != 1 || got[0]["kind"] != "leader" || got[0]["to_id"] != f.leaderID {
			t.Fatalf("handoff records = %+v", got)
		}
	})
}
