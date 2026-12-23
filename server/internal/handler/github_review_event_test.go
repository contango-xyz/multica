package handler

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/multica-ai/multica/server/internal/testutil"
)

func TestPRAddressFromReviewEvent(t *testing.T) {
	const repo = `"installation":{"id":42},"repository":{"name":"relay","owner":{"login":"contango-xyz"}}`
	cases := []struct {
		name   string
		body   string
		number int32
		ok     bool
	}{
		{"review", `{` + repo + `,"action":"submitted","review":{"state":"approved"},"pull_request":{"number":74}}`, 74, true},
		{"review comment", `{` + repo + `,"comment":{"id":1},"pull_request":{"number":77}}`, 77, true},
		{"review thread", `{` + repo + `,"thread":{"node_id":"x"},"pull_request":{"number":9}}`, 9, true},
		{"PR conversation comment", `{` + repo + `,"issue":{"number":12,"pull_request":{"url":"u"}},"comment":{"id":2}}`, 12, true},
		{"plain issue comment", `{` + repo + `,"issue":{"number":13},"comment":{"id":3}}`, 0, false},
		{"issue comment, null pull_request", `{` + repo + `,"issue":{"number":14,"pull_request":null}}`, 0, false},
		{"no installation", `{"repository":{"name":"relay","owner":{"login":"o"}},"pull_request":{"number":1}}`, 0, false},
		{"bad json", `{`, 0, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			inst, owner, name, number, ok := prAddressFromReviewEvent([]byte(c.body))
			if ok != c.ok || number != c.number {
				t.Fatalf("got number=%d ok=%v, want %d %v", number, ok, c.number, c.ok)
			}
			if ok && (inst != 42 || owner != "contango-xyz" || name != "relay") {
				t.Fatalf("got %d %s/%s", inst, owner, name)
			}
		})
	}
}

// Contango patch 6: a review or PR-comment event moves the PR row's updated_at
// even when the snapshot refresh has nothing to write (upstream 233e259972).
func TestReviewEventBumpsPRRow(t *testing.T) {
	if testHandler == nil || testPool == nil {
		t.Skip("database not available")
	}
	old := time.Now().UTC().Add(-2 * time.Hour).Truncate(time.Second)
	repo := "bump-" + uuid.NewString()[:8]
	prID := dbfx.Insert(t, "github_pull_request", testutil.Cols{
		"workspace_id": testWorkspaceID, "installation_id": 4242,
		"repo_owner": "contango-xyz", "repo_name": repo, "pr_number": 7,
		"title": "pr", "state": "open", "html_url": "https://github.test/pr",
		"pr_created_at": old, "pr_updated_at": old, "updated_at": old,
	})
	other := dbfx.Insert(t, "github_pull_request", testutil.Cols{
		"workspace_id": testWorkspaceID, "installation_id": 4242,
		"repo_owner": "contango-xyz", "repo_name": repo, "pr_number": 8,
		"title": "other", "state": "open", "html_url": "https://github.test/pr2",
		"pr_created_at": old, "pr_updated_at": old, "updated_at": old,
	})
	body := `{"installation":{"id":4242},"repository":{"name":"` + repo + `","owner":{"login":"contango-xyz"}},` +
		`"issue":{"number":7,"pull_request":{"url":"u"}},"comment":{"id":2}}`
	testHandler.triggerPRRefreshFromReviewEvent(context.Background(), []byte(body))
	moved := func(id string) bool {
		var at time.Time
		if err := testPool.QueryRow(context.Background(), `SELECT updated_at FROM github_pull_request WHERE id = $1`, id).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at.After(old.Add(time.Minute))
	}
	if !moved(prID) {
		t.Fatal("the commented PR's row kept its updated_at")
	}
	if moved(other) {
		t.Fatal("another PR's row moved")
	}
}
