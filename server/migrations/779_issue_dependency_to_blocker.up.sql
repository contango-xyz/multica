-- Contango patch 9/10: the fork's issue dependencies move onto upstream's issue
-- blockers (owner decision 2026-12-04). issue_dependency(issue_id,
-- depends_on_issue_id, 'blocked_by') reads "issue_id waits on
-- depends_on_issue_id", the direction of issue_blocker(issue_id,
-- blocker_issue_id). A 'blocks' row (001_init allows it, the fork never wrote
-- one) is the same wait seen from the blocker; 'related' carries no wait.
--
-- issue_dependency stays (its migrations ran in production) but nothing reads
-- or writes it after this. Its foreign keys cascade, so it only holds edges
-- between existing issues; the joins below also require both issues to be in
-- the same workspace.
--
-- created_by is whoever added the edge (the fork's dependency_added activity),
-- else the blocked issue's creator, the fallback upstream's issue update uses.
--
-- Each edge is inserted on its own: an edge that breaks a blocker rule the fork
-- did not have (a parent and its descendant, or a cycle through sub-issue
-- stages) is skipped with a migration report instead of failing the upgrade.
-- issue_blocker's insert trigger checks the graph and arms the blockers_done
-- wakeup of an issue that still has an open blocker, exactly as for an edge
-- added through the API, so no wakeup is created here. ON CONFLICT DO NOTHING
-- keeps a rerun (or an edge someone already added with --blocked-by) from
-- duplicating rows.
DO $$
DECLARE
 e record;
 copied int := 0;
 skipped int := 0;
BEGIN
 FOR e IN
  WITH edge AS (
   SELECT d.issue_id AS waiting, d.depends_on_issue_id AS blocker FROM issue_dependency d WHERE d.type = 'blocked_by'
   UNION
   SELECT d.depends_on_issue_id, d.issue_id FROM issue_dependency d WHERE d.type = 'blocks'
  )
  SELECT i.workspace_id, i.id AS issue_id, b.id AS blocker_issue_id,
   COALESCE(a.actor_type, i.creator_type) AS created_by_type,
   COALESCE(a.actor_id, i.creator_id) AS created_by_id,
   COALESCE(a.created_at, clock_timestamp()) AS created_at,
   w.issue_prefix || '-' || i.number AS issue_ref,
   w.issue_prefix || '-' || b.number AS blocker_ref
  FROM edge
  JOIN issue i ON i.id = edge.waiting
  JOIN issue b ON b.id = edge.blocker AND b.workspace_id = i.workspace_id
  JOIN workspace w ON w.id = i.workspace_id
  LEFT JOIN LATERAL (
   SELECT l.actor_type, l.actor_id, l.created_at FROM activity_log l
   WHERE l.issue_id = i.id AND l.action = 'dependency_added'
    AND l.details ->> 'blocked_by_id' = b.id::text
    AND l.actor_type IN ('member', 'agent') AND l.actor_id IS NOT NULL
   ORDER BY l.created_at DESC LIMIT 1
  ) a ON true
  WHERE i.id <> b.id
  ORDER BY i.workspace_id, i.number, b.number
 LOOP
  BEGIN
   INSERT INTO issue_blocker (workspace_id, issue_id, blocker_issue_id, created_by_type, created_by_id, created_at)
   VALUES (e.workspace_id, e.issue_id, e.blocker_issue_id, e.created_by_type, e.created_by_id, e.created_at)
   ON CONFLICT DO NOTHING;
   IF FOUND THEN copied := copied + 1; END IF;
  EXCEPTION WHEN check_violation THEN
   skipped := skipped + 1;
   RAISE NOTICE 'migration report: 779 skipped % blocked by %: %', e.issue_ref, e.blocker_ref, SQLERRM;
  END;
 END LOOP;
 RAISE NOTICE 'migration report: 779 copied % issue dependencies to issue_blocker, skipped %', copied, skipped;
END $$;
