package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/multica-ai/multica/server/internal/events"
	"github.com/multica-ai/multica/server/pkg/protocol"
)

func TestParsePassivePropertiesUnit(t *testing.T) {
	got := ParsePassiveProperties(" Waiting on , ,OWNER NOTE,")
	if len(got) != 2 || !got["waiting on"] || !got["owner note"] {
		t.Fatalf("unexpected set: %v", got)
	}
	if got := ParsePassiveProperties(""); len(got) != 0 {
		t.Fatalf("empty env: expected empty set, got %v", got)
	}
}

// withPassiveProperties swaps the handler's passive set for one test.
func withPassiveProperties(t *testing.T, raw string) {
	t.Helper()
	prev := testHandler.PassiveProperties
	testHandler.PassiveProperties = ParsePassiveProperties(raw)
	t.Cleanup(func() { testHandler.PassiveProperties = prev })
}

type issueTimestamps struct {
	updatedAt, lastActivityAt time.Time
	revision                  int64
}

// seedIssueTimestamps pins both activity columns in the past so any bump is
// visible without sleeping.
func seedIssueTimestamps(t *testing.T, issueID string) issueTimestamps {
	t.Helper()
	base := time.Date(2020, time.January, 1, 0, 0, 0, 0, time.UTC)
	if _, err := testPool.Exec(context.Background(),
		`UPDATE issue SET updated_at = $2, last_activity_at = $2 WHERE id = $1`, issueID, base); err != nil {
		t.Fatalf("seed timestamps: %v", err)
	}
	return readIssueTimestamps(t, issueID)
}

func readIssueTimestamps(t *testing.T, issueID string) issueTimestamps {
	t.Helper()
	var ts issueTimestamps
	if err := testPool.QueryRow(context.Background(),
		`SELECT updated_at, last_activity_at, revision FROM issue WHERE id = $1`, issueID,
	).Scan(&ts.updatedAt, &ts.lastActivityAt, &ts.revision); err != nil {
		t.Fatalf("read timestamps: %v", err)
	}
	return ts
}

func unsetIssuePropertyRaw(t *testing.T, issueID, propertyID string) *httptest.ResponseRecorder {
	t.Helper()
	w := httptest.NewRecorder()
	req := newRequest("DELETE", "/api/issues/"+issueID+"/properties/"+propertyID, nil)
	req = withIssuePropertyParams(req, issueID, propertyID)
	testHandler.DeleteIssueProperty(w, req)
	return w
}

func assertTimestampsUnchanged(t *testing.T, what string, before, after issueTimestamps) {
	t.Helper()
	if !after.updatedAt.Equal(before.updatedAt) || !after.lastActivityAt.Equal(before.lastActivityAt) {
		t.Fatalf("%s bumped activity: updated_at %s -> %s, last_activity_at %s -> %s",
			what, before.updatedAt, after.updatedAt, before.lastActivityAt, after.lastActivityAt)
	}
}

func assertTimestampsBumped(t *testing.T, what string, before, after issueTimestamps) {
	t.Helper()
	if !after.updatedAt.After(before.updatedAt) || !after.lastActivityAt.After(before.lastActivityAt) {
		t.Fatalf("%s did not bump activity: updated_at %s -> %s, last_activity_at %s -> %s",
			what, before.updatedAt, after.updatedAt, before.lastActivityAt, after.lastActivityAt)
	}
}

func TestPassivePropertyDoesNotBumpActivity(t *testing.T) {
	suffix := uuid.NewString()[:8]
	waitingName := "Waiting on " + suffix
	waiting := createTestProperty(t, map[string]any{"name": waitingName, "type": "text"})
	other := createTestProperty(t, map[string]any{"name": "Notes " + suffix, "type": "text"})
	// Configured in another case than the definition: matching ignores case.
	withPassiveProperties(t, "Something Else, WAITING ON "+suffix)
	issueID := createPropertyTestIssue(t, "passive property")

	published := make(chan map[string]any, 8)
	testHandler.Bus.Subscribe(protocol.EventIssuePropertiesChanged, func(e events.Event) {
		if p, ok := e.Payload.(map[string]any); ok && p["issue_id"] == issueID {
			select {
			case published <- p:
			default:
			}
		}
	})
	expectEvent := func(what string) map[string]any {
		t.Helper()
		select {
		case p := <-published:
			return p
		case <-time.After(2 * time.Second):
			t.Fatalf("%s: no %s event published", what, protocol.EventIssuePropertiesChanged)
			return nil
		}
	}

	// Passive set: stored, revision bumped, event published, timestamps put.
	before := seedIssueTimestamps(t, issueID)
	if w := setIssuePropertyRaw(t, issueID, waiting.ID, "Alex: review"); w.Code != http.StatusOK {
		t.Fatalf("passive set: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	after := readIssueTimestamps(t, issueID)
	assertTimestampsUnchanged(t, "passive set", before, after)
	if after.revision != before.revision+1 {
		t.Fatalf("passive set: revision %d -> %d, want +1", before.revision, after.revision)
	}
	if p := expectEvent("passive set"); p["properties"].(map[string]any)[waiting.ID] != "Alex: review" {
		t.Fatalf("passive set event lacks the new value: %v", p)
	}

	// Passive change of an existing value.
	before = after
	if w := setIssuePropertyRaw(t, issueID, waiting.ID, "CI"); w.Code != http.StatusOK {
		t.Fatalf("passive change: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	assertTimestampsUnchanged(t, "passive change", before, readIssueTimestamps(t, issueID))
	expectEvent("passive change")

	// Passive unset.
	before = readIssueTimestamps(t, issueID)
	if w := unsetIssuePropertyRaw(t, issueID, waiting.ID); w.Code != http.StatusOK {
		t.Fatalf("passive unset: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	after = readIssueTimestamps(t, issueID)
	assertTimestampsUnchanged(t, "passive unset", before, after)
	if after.revision != before.revision+1 {
		t.Fatalf("passive unset: revision %d -> %d, want +1", before.revision, after.revision)
	}
	if p := expectEvent("passive unset"); p["properties"].(map[string]any)[waiting.ID] != nil {
		t.Fatalf("passive unset event still carries the value: %v", p)
	}

	// Non-passive set and unset still bump.
	before = seedIssueTimestamps(t, issueID)
	if w := setIssuePropertyRaw(t, issueID, other.ID, "note"); w.Code != http.StatusOK {
		t.Fatalf("non-passive set: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	assertTimestampsBumped(t, "non-passive set", before, readIssueTimestamps(t, issueID))
	before = seedIssueTimestamps(t, issueID)
	if w := unsetIssuePropertyRaw(t, issueID, other.ID); w.Code != http.StatusOK {
		t.Fatalf("non-passive unset: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	assertTimestampsBumped(t, "non-passive unset", before, readIssueTimestamps(t, issueID))

	// Mixed: every API path writes one property per call, so a mix is a
	// passive and a non-passive write in a row; the non-passive one bumps.
	before = seedIssueTimestamps(t, issueID)
	if w := setIssuePropertyRaw(t, issueID, waiting.ID, "Lee"); w.Code != http.StatusOK {
		t.Fatalf("mixed passive set: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	if w := setIssuePropertyRaw(t, issueID, other.ID, "mixed"); w.Code != http.StatusOK {
		t.Fatalf("mixed non-passive set: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	assertTimestampsBumped(t, "mixed writes", before, readIssueTimestamps(t, issueID))

	// The timeline records the other property's changes, never the passive one's.
	assertPropertyTimeline(t, issueID, waiting.ID, other.ID)
}

// assertPropertyTimeline checks that the issue timeline has lines for the
// active property and none for the passive one.
func assertPropertyTimeline(t *testing.T, issueID, passiveID, activeID string) {
	t.Helper()
	count := func(propertyID string) (n int) {
		t.Helper()
		if err := testPool.QueryRow(context.Background(),
			`SELECT COUNT(*) FROM activity_log WHERE issue_id = $1 AND action = 'property_changed' AND details->>'property_id' = $2`,
			issueID, propertyID).Scan(&n); err != nil {
			t.Fatalf("count activity_log: %v", err)
		}
		return n
	}
	if n := count(passiveID); n != 0 {
		t.Fatalf("passive property wrote %d timeline lines", n)
	}
	if count(activeID) == 0 {
		t.Fatal("non-passive property wrote no timeline line")
	}
}

func TestPassivePropertiesUnsetKeepsActivityBump(t *testing.T) {
	withPassiveProperties(t, "")
	waiting := createTestProperty(t, map[string]any{"name": "Waiting on " + uuid.NewString()[:8], "type": "text"})
	issueID := createPropertyTestIssue(t, "passive env unset")

	before := seedIssueTimestamps(t, issueID)
	if w := setIssuePropertyRaw(t, issueID, waiting.ID, "Alex"); w.Code != http.StatusOK {
		t.Fatalf("set: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	assertTimestampsBumped(t, "set with env unset", before, readIssueTimestamps(t, issueID))

	before = seedIssueTimestamps(t, issueID)
	if w := unsetIssuePropertyRaw(t, issueID, waiting.ID); w.Code != http.StatusOK {
		t.Fatalf("unset: expected 200, got %d: %s", w.Code, w.Body.String())
	}
	assertTimestampsBumped(t, "unset with env unset", before, readIssueTimestamps(t, issueID))
}

// Upstream's bulk edit (issue_batch.go) writes properties through the same
// queries; a passive property set or unset there leaves activity alone too,
// while a non-passive one still bumps it.
func TestPassivePropertyBatchEditDoesNotBumpActivity(t *testing.T) {
	suffix := uuid.NewString()[:8]
	waiting := createTestProperty(t, map[string]any{"name": "Waiting on " + suffix, "type": "text"})
	other := createTestProperty(t, map[string]any{"name": "Notes " + suffix, "type": "text"})
	withPassiveProperties(t, "waiting on "+suffix)
	issueID := createPropertyTestIssue(t, "passive batch")

	for _, step := range []struct {
		what    string
		ops     map[string]any
		passive bool
	}{
		{"batch passive set", map[string]any{"set": map[string]any{waiting.ID: "CI"}}, true},
		{"batch passive unset", map[string]any{"unset": []string{waiting.ID}}, true},
		{"batch non-passive set", map[string]any{"set": map[string]any{other.ID: "note"}}, false},
	} {
		before := seedIssueTimestamps(t, issueID)
		if code, _, raw := batchUpdate(t, map[string]any{"issue_ids": []string{issueID}, "properties": step.ops}); code != http.StatusOK {
			t.Fatalf("%s: %d %s", step.what, code, raw)
		}
		after := readIssueTimestamps(t, issueID)
		if step.passive {
			assertTimestampsUnchanged(t, step.what, before, after)
			if after.revision != before.revision+1 {
				t.Fatalf("%s: revision %d -> %d, want +1", step.what, before.revision, after.revision)
			}
		} else {
			assertTimestampsBumped(t, step.what, before, after)
		}
	}
	assertPropertyTimeline(t, issueID, waiting.ID, other.ID)
}
