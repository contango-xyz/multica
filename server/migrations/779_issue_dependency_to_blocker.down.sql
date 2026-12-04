-- No-op on purpose. Up only copied edges; issue_dependency is unchanged, so
-- there is nothing to restore. Copied rows are not tagged and, once upgraded,
-- people and agents add and remove the same edges with --blocked-by, so
-- deleting "migrated" rows here could drop waits someone set after the
-- upgrade. Rolling back past 743_issue_blocker drops issue_blocker anyway.
SELECT 1;
