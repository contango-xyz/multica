package main

import (
	"context"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/google/uuid"
)

// Contango patch 9/10: 779 copies the fork's issue_dependency edges into
// upstream's issue_blocker. The database under test is fully migrated, which
// is the production schema plus 779 (779 changes no schema), so the edges are
// seeded after the tables exist and 779 is run again through runMigrations
// with its own schema_migrations table, the way the upgrade runs it.
func TestIssueDependencyToBlockerMigration(t *testing.T) {
	pool := openTestPool(t)
	ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
	defer cancel()

	var ready bool
	if err := pool.QueryRow(ctx, `SELECT to_regclass('public.issue_dependency') IS NOT NULL
		AND to_regclass('public.issue_blocker') IS NOT NULL`).Scan(&ready); err != nil || !ready {
		t.Skipf("database is not migrated (issue_dependency and issue_blocker missing): %v", err)
	}

	ws := uuid.NewString()
	creator, agent := uuid.NewString(), uuid.NewString()
	issue := map[string]string{}
	for _, name := range []string{"waits", "open", "waits_on_done", "done", "parent", "child", "already", "blocks_src", "blocks_dst"} {
		issue[name] = uuid.NewString()
	}
	t.Cleanup(func() {
		cleanupCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM issue_blocker WHERE workspace_id=$1`, ws)
		_, _ = pool.Exec(cleanupCtx, `DELETE FROM workspace WHERE id=$1`, ws)
	})

	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`INSERT INTO workspace(id,name,slug,issue_prefix) VALUES ($1,'Dependency migration',$2,'DEP')`, ws, "dep-779-"+ws[:8])
	number := 0
	addIssue := func(name, status string, parent any) {
		t.Helper()
		number++
		exec(`INSERT INTO issue(id,workspace_id,title,status,creator_type,creator_id,number,parent_issue_id)
			VALUES ($1,$2,$3,$4,'member',$5,$6,$7)`, issue[name], ws, name, status, creator, number, parent)
	}
	addIssue("waits", "todo", nil)
	addIssue("open", "in_progress", nil)
	addIssue("waits_on_done", "todo", nil)
	addIssue("done", "done", nil)
	addIssue("parent", "todo", nil)
	addIssue("child", "todo", issue["parent"])
	addIssue("already", "todo", nil)
	addIssue("blocks_src", "todo", nil)
	addIssue("blocks_dst", "todo", nil)

	dep := func(from, to, typ string) {
		t.Helper()
		exec(`INSERT INTO issue_dependency(issue_id,depends_on_issue_id,type) VALUES ($1,$2,$3)`, issue[from], issue[to], typ)
	}
	dep("waits", "open", "blocked_by")         // copied, wakeup armed, created by the agent below
	dep("waits_on_done", "done", "blocked_by") // copied, nothing to wait for
	dep("parent", "child", "blocked_by")       // upstream refuses parent/child edges: skipped
	dep("already", "open", "blocked_by")       // already added with --blocked-by: kept as is
	dep("blocks_src", "blocks_dst", "blocks")  // the reverse type: blocks_dst waits on blocks_src
	dep("waits", "waits_on_done", "related")   // no wait
	exec(`INSERT INTO activity_log(workspace_id,issue_id,actor_type,actor_id,action,details)
		VALUES ($1,$2,'agent',$3,'dependency_added',jsonb_build_object('blocked_by_id',$4::text))`,
		ws, issue["waits"], agent, issue["open"])
	exec(`INSERT INTO issue_blocker(workspace_id,issue_id,blocker_issue_id,created_by_type,created_by_id)
		VALUES ($1,$2,$3,'agent',$4)`, ws, issue["already"], issue["open"], agent)

	admin := openTestPool(t)
	schema := createScratchSchema(t, ctx, admin, "dep_to_blocker_")
	if _, err := pool.Exec(ctx, `CREATE TABLE `+schema+`.schema_migrations (
		version TEXT PRIMARY KEY, applied_at TIMESTAMPTZ NOT NULL DEFAULT now())`); err != nil {
		t.Fatal(err)
	}
	options := runOptions{
		Direction: "up", Files: realMigrationFiles(t, []string{"779_issue_dependency_to_blocker"}, "up"),
		SchemaMigrationsTable: schema + ".schema_migrations",
		AdvisoryLockKey:       int64(rand.Uint64()&0x7fffffffffffffff) | 1,
	}

	type edge struct{ issue, blocker, byType, byID string }
	readEdges := func() map[string]edge {
		t.Helper()
		rows, err := pool.Query(ctx, `SELECT issue_id::text,blocker_issue_id::text,created_by_type,created_by_id::text
			FROM issue_blocker WHERE workspace_id=$1`, ws)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		got := map[string]edge{}
		for rows.Next() {
			var e edge
			if err := rows.Scan(&e.issue, &e.blocker, &e.byType, &e.byID); err != nil {
				t.Fatal(err)
			}
			got[e.issue+">"+e.blocker] = e
		}
		return got
	}
	check := func(pass string) {
		t.Helper()
		got := readEdges()
		want := map[string]edge{
			issue["waits"] + ">" + issue["open"]:            {issue["waits"], issue["open"], "agent", agent},
			issue["waits_on_done"] + ">" + issue["done"]:    {issue["waits_on_done"], issue["done"], "member", creator},
			issue["already"] + ">" + issue["open"]:          {issue["already"], issue["open"], "agent", agent},
			issue["blocks_dst"] + ">" + issue["blocks_src"]: {issue["blocks_dst"], issue["blocks_src"], "member", creator},
		}
		if len(got) != len(want) {
			t.Fatalf("%s: issue_blocker has %d edges, want %d: %+v", pass, len(got), len(want), got)
		}
		for key, w := range want {
			if got[key] != w {
				t.Fatalf("%s: edge %s = %+v, want %+v", pass, key, got[key], w)
			}
		}
		// The insert trigger armed a wait only where a blocker is still open.
		var armed []string
		rows, err := pool.Query(ctx, `SELECT issue_id::text FROM issue_wakeup
			WHERE workspace_id=$1 AND system_rule='blockers_done' ORDER BY issue_id`, ws)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				t.Fatal(err)
			}
			armed = append(armed, id)
		}
		wantArmed := map[string]bool{issue["waits"]: true, issue["already"]: true, issue["blocks_dst"]: true}
		if len(armed) != len(wantArmed) {
			t.Fatalf("%s: blockers_done wakeups on %v, want waits, already and blocks_dst", pass, armed)
		}
		for _, id := range armed {
			if !wantArmed[id] {
				t.Fatalf("%s: unexpected blockers_done wakeup on %s", pass, id)
			}
		}
	}

	if err := runMigrations(ctx, pool, options); err != nil {
		t.Fatal(err)
	}
	check("first run")

	// Idempotent: run the SQL again as if the version had not been recorded.
	if _, err := pool.Exec(ctx, `DELETE FROM `+schema+`.schema_migrations`); err != nil {
		t.Fatal(err)
	}
	if err := runMigrations(ctx, pool, options); err != nil {
		t.Fatal(err)
	}
	check("second run")

	// Down is a no-op: it keeps every edge, including those added after the upgrade.
	options.Direction = "down"
	options.Files = realMigrationFiles(t, []string{"779_issue_dependency_to_blocker"}, "down")
	if err := runMigrations(ctx, pool, options); err != nil {
		t.Fatal(err)
	}
	check("after down")

	var kept int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM issue_dependency d JOIN issue i ON i.id=d.issue_id WHERE i.workspace_id=$1`, ws).Scan(&kept); err != nil || kept != 6 {
		t.Fatalf("issue_dependency rows after migration = %d (err %v), want 6 untouched", kept, err)
	}
}
