package push

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	db "github.com/multica-ai/multica/server/pkg/db/generated"
)

func testQueries(t *testing.T) (*db.Queries, *pgxpool.Pool) {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set")
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Skip("database not available")
	}
	t.Cleanup(pool.Close)
	return db.New(pool), pool
}

func TestDBStoreDevicesAndPrefs(t *testing.T) {
	q, pool := testQueries(t)
	ctx := context.Background()
	var userID, wsID string
	if err := pool.QueryRow(ctx, `INSERT INTO "user" (name, email) VALUES ('push-store-test', 'push-store-test@example.test')
		ON CONFLICT (email) DO UPDATE SET name = EXCLUDED.name RETURNING id::text`).Scan(&userID); err != nil {
		t.Fatalf("user fixture: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO workspace (name, slug, issue_prefix) VALUES ('Push Store Test', 'push-store-test', 'PST')
		ON CONFLICT (slug) DO UPDATE SET name = EXCLUDED.name RETURNING id::text`).Scan(&wsID); err != nil {
		t.Fatalf("workspace fixture: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM workspace WHERE id = $1`, wsID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM "user" WHERE id = $1`, userID)
	})
	_, _ = pool.Exec(ctx, `DELETE FROM push_device WHERE token = 'store-test'`)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM push_device WHERE token = 'store-test'`)
		_, _ = pool.Exec(context.Background(), `DELETE FROM notification_preference WHERE workspace_id = $1 AND user_id = $2`, wsID, userID)
	})
	if _, err := pool.Exec(ctx, `INSERT INTO push_device (user_id, platform, token, bundle_id, environment) VALUES ($1,'ios','store-test','b','sandbox')`, userID); err != nil {
		t.Fatal(err)
	}
	s := NewDBStore(q)
	devs, err := s.ListEnabledDevices(ctx, userID)
	if err != nil || len(devs) == 0 {
		t.Fatalf("devices=%v err=%v", devs, err)
	}
	if err := s.DisableToken(ctx, "store-test"); err != nil {
		t.Fatal(err)
	}
	devs, _ = s.ListEnabledDevices(ctx, userID)
	for _, dv := range devs {
		if dv.Token == "store-test" {
			t.Fatal("disabled token still listed")
		}
	}
	if _, err := pool.Exec(ctx, `DELETE FROM notification_preference WHERE workspace_id = $1 AND user_id = $2`, wsID, userID); err != nil {
		t.Fatal(err)
	}
	muted, err := s.SystemNotificationsMuted(ctx, wsID, userID)
	if err != nil || muted {
		t.Fatalf("no prefs row: muted=%v err=%v", muted, err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO notification_preference (workspace_id, user_id, preferences) VALUES ($1,$2,'{"chat_replies":"muted"}')`, wsID, userID); err != nil {
		t.Fatal(err)
	}
	if muted, _ := s.SystemNotificationsMuted(ctx, wsID, userID); muted {
		t.Fatal("chat_replies alone must not mute inbox pushes")
	}
	if muted, _ := s.SystemNotificationsMuted(ctx, wsID, userID, "chat_replies"); !muted {
		t.Fatal("want chat replies muted")
	}
	if _, err := pool.Exec(ctx, `DELETE FROM notification_preference WHERE workspace_id = $1 AND user_id = $2`, wsID, userID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO notification_preference (workspace_id, user_id, preferences) VALUES ($1,$2,'{"system_notifications":"muted"}')`, wsID, userID); err != nil {
		t.Fatal(err)
	}
	if muted, _ := s.SystemNotificationsMuted(ctx, wsID, userID); !muted {
		t.Fatal("want muted")
	}
	if _, err := s.UnreadInboxCount(ctx, userID); err != nil {
		t.Fatalf("unread count: %v", err)
	}
	if slug, err := s.WorkspaceSlug(ctx, wsID); err != nil || slug == "" {
		t.Fatalf("slug=%q err=%v", slug, err)
	}
}

func TestDBStoreSkipsStaleDevices(t *testing.T) {
	q, pool := testQueries(t)
	ctx := context.Background()
	var userID string
	if err := pool.QueryRow(ctx, `INSERT INTO "user" (name, email) VALUES ('push-stale-test', 'push-stale-test@example.test')
		ON CONFLICT (email) DO UPDATE SET name = EXCLUDED.name RETURNING id::text`).Scan(&userID); err != nil {
		t.Fatalf("user fixture: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM push_device WHERE user_id = $1`, userID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM "user" WHERE id = $1`, userID)
	})
	if _, err := pool.Exec(ctx, `INSERT INTO push_device (user_id, platform, token, bundle_id, environment, last_seen_at)
		VALUES ($1,'ios','stale-tok','b','sandbox', now() - interval '31 days'),
		       ($1,'ios','fresh-tok','b','sandbox', now() - interval '1 day')`, userID); err != nil {
		t.Fatal(err)
	}
	devs, err := NewDBStore(q).ListEnabledDevices(ctx, userID)
	if err != nil {
		t.Fatal(err)
	}
	if len(devs) != 1 || devs[0].Token != "fresh-tok" {
		t.Fatalf("devices = %+v, want only fresh-tok", devs)
	}
}

func TestDBStoreChannelBoundChatHasNoPushTarget(t *testing.T) {
	q, pool := testQueries(t)
	ctx := context.Background()
	var sessionID string
	if err := pool.QueryRow(ctx, `SELECT gen_random_uuid()::text`).Scan(&sessionID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO channel_chat_session_binding (chat_session_id, installation_id, channel_type, channel_chat_id, chat_type)
		VALUES ($1, gen_random_uuid(), 'slack', 'push-test-chat', 'p2p')`, sessionID); err != nil {
		t.Skipf("binding fixture unavailable: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM channel_chat_session_binding WHERE chat_session_id = $1`, sessionID)
	})
	owner, _, err := NewDBStore(q).ChatSessionTarget(ctx, sessionID)
	if err != nil || owner != "" {
		t.Fatalf("owner=%q err=%v, want no target for a channel-bound chat", owner, err)
	}
}

func TestDBStoreIssueIdentifierAndActorName(t *testing.T) {
	q, pool := testQueries(t)
	ctx := context.Background()
	var userID, wsID, issueID, agentID string
	if err := pool.QueryRow(ctx, `INSERT INTO "user" (name, email) VALUES ('Push Text Ana', 'push-text-test@example.test')
		ON CONFLICT (email) DO UPDATE SET name = EXCLUDED.name RETURNING id::text`).Scan(&userID); err != nil {
		t.Fatalf("user fixture: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO workspace (name, slug, issue_prefix) VALUES ('Push Text Test', 'push-text-test', 'PTT')
		ON CONFLICT (slug) DO UPDATE SET name = EXCLUDED.name RETURNING id::text`).Scan(&wsID); err != nil {
		t.Fatalf("workspace fixture: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM issue WHERE workspace_id = $1`, wsID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM agent WHERE workspace_id = $1`, wsID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM workspace WHERE id = $1`, wsID)
		_, _ = pool.Exec(context.Background(), `DELETE FROM "user" WHERE id = $1`, userID)
	})
	if err := pool.QueryRow(ctx, `INSERT INTO issue (workspace_id, title, number, creator_type, creator_id)
		VALUES ($1, 'Fix login', 823, 'member', $2) RETURNING id::text`, wsID, userID).Scan(&issueID); err != nil {
		t.Fatalf("issue fixture: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO agent (workspace_id, name, owner_id, runtime_mode)
		VALUES ($1, 'Lenny', $2, 'local') RETURNING id::text`, wsID, userID).Scan(&agentID); err != nil {
		t.Fatalf("agent fixture: %v", err)
	}
	s := NewDBStore(q)
	if got, err := s.IssueIdentifier(ctx, issueID); err != nil || got != "PTT-823" {
		t.Fatalf("identifier = %q, %v", got, err)
	}
	if got, err := s.ActorName(ctx, "member", userID); err != nil || got != "Push Text Ana" {
		t.Fatalf("member = %q, %v", got, err)
	}
	if got, err := s.ActorName(ctx, "agent", agentID); err != nil || got != "Lenny" {
		t.Fatalf("agent = %q, %v", got, err)
	}
	if got, err := s.ActorName(ctx, "system", userID); err != nil || got != "" {
		t.Fatalf("system = %q, %v", got, err)
	}
}
