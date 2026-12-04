-- Contango patch 9/10: the workspace dependency graph, read from upstream's
-- issue blockers (effective_issue_blocker: manual edges and sub-issue stages).

-- name: ListDependencyGraphEdges :many
-- Every wait in the workspace: issue_id waits on blocker_issue_id. A stage wait
-- is kept only between neighbouring stages (stage 3 waits on stage 2, not also
-- on stage 1), so a staged parent draws as a chain instead of every pair.
SELECT b.issue_id, b.blocker_issue_id, b.via
FROM effective_issue_blocker b
WHERE b.workspace_id = sqlc.arg('workspace_id')::uuid
  AND (b.via <> 'stage' OR NOT EXISTS (
    SELECT 1
    FROM issue i
    JOIN issue s ON s.id = b.blocker_issue_id AND s.workspace_id = i.workspace_id
    JOIN issue m ON m.workspace_id = i.workspace_id AND m.parent_issue_id = i.parent_issue_id
      AND m.stage > s.stage AND m.stage < i.stage
    WHERE i.id = b.issue_id AND i.workspace_id = b.workspace_id
  ))
ORDER BY b.issue_id, b.blocker_issue_id;

-- name: ListDependencyGraphNodes :many
-- The given issues with the workspace's "Critical path" number property (set by
-- the operator's critical-path job) as text, and their project for the
-- caller's private-project filter.
SELECT i.id, i.number, i.title, i.status, i.project_id,
       COALESCE((
         SELECT i.properties ->> p.id::text
         FROM issue_property p
         WHERE p.workspace_id = i.workspace_id AND p.name = 'Critical path' AND p.archived_at IS NULL
         ORDER BY p.created_at
         LIMIT 1
       ), '')::text AS critical_path
FROM issue i
WHERE i.workspace_id = sqlc.arg('workspace_id')::uuid
  AND i.id = ANY(sqlc.arg('issue_ids')::uuid[])
ORDER BY i.number;
