package main

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

// TestPushDeviceRoutesRejectTaskToken (contango patch 1): a push device is the
// person's phone, so an agent's mat_ task token (which authenticates as its
// runtime owner) can neither register nor remove one. Human credentials pass.
func TestPushDeviceRoutesRejectTaskToken(t *testing.T) {
	if testPool == nil {
		t.Skip("no database connection")
	}
	ctx := context.Background()

	var agentID string
	if err := testPool.QueryRow(ctx, `
		SELECT id::text FROM agent WHERE workspace_id = $1 ORDER BY created_at LIMIT 1
	`, testWorkspaceID).Scan(&agentID); err != nil {
		t.Fatalf("load integration-test agent: %v", err)
	}
	taskID := ensureAgentTask(t, agentID)
	matToken := mintAgentTaskToken(t, agentID, taskID, testUserID)

	const token = "contango-push-route-test-token"
	t.Cleanup(func() {
		testPool.Exec(context.Background(), `DELETE FROM push_device WHERE token = $1`, token)
	})
	if _, err := testPool.Exec(ctx, `
		INSERT INTO push_device (user_id, platform, token, bundle_id, environment)
		VALUES ($1, 'ios', $2, 'xyz.contango.test', 'sandbox')
	`, testUserID, token); err != nil {
		t.Fatalf("insert push device: %v", err)
	}

	do := func(t *testing.T, method, path, bearer string, body any) *http.Response {
		t.Helper()
		var buf bytes.Buffer
		if body != nil {
			if err := json.NewEncoder(&buf).Encode(body); err != nil {
				t.Fatalf("encode body: %v", err)
			}
		}
		req, err := http.NewRequest(method, testServer.URL+path, &buf)
		if err != nil {
			t.Fatalf("create request: %v", err)
		}
		req.Header.Set("Authorization", "Bearer "+bearer)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Actor-Source", "member")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("perform request: %v", err)
		}
		return resp
	}
	count := func() int {
		var n int
		if err := testPool.QueryRow(ctx, `SELECT count(*) FROM push_device WHERE token = $1`, token).Scan(&n); err != nil {
			t.Fatalf("count push devices: %v", err)
		}
		return n
	}

	register := map[string]any{"platform": "ios", "token": "contango-push-route-agent", "bundle_id": "xyz.contango.test", "environment": "sandbox"}
	for _, tc := range []struct {
		name, method, path string
		body               any
	}{
		{"register", http.MethodPost, "/api/push/devices", register},
		{"unregister", http.MethodDelete, "/api/push/devices/" + token, nil},
	} {
		t.Run("mat_ "+tc.name, func(t *testing.T) {
			resp := do(t, tc.method, tc.path, matToken, tc.body)
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusForbidden {
				t.Fatalf("status = %d, want 403", resp.StatusCode)
			}
		})
	}
	if n := count(); n != 1 {
		t.Fatalf("a refused task-token request changed the device (count %d)", n)
	}

	t.Run("jwt unregister", func(t *testing.T) {
		resp := do(t, http.MethodDelete, "/api/push/devices/"+token, testToken, nil)
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusNoContent {
			t.Fatalf("status = %d, want 204", resp.StatusCode)
		}
	})
	if n := count(); n != 0 {
		t.Fatalf("the owner's own unregister left the device (count %d)", n)
	}
}
