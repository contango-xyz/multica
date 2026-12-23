-- Nothing to undo here: 'job' predates 960 (fork migration 617), so the check
-- this file leaves is the one the fork had before 960 plus upstream's
-- 'chat_turn'. Note that upstream's 960_autopilot_chat_turn.down.sql, which
-- runs next on the way down, rebuilds the check as ('create_issue',
-- 'run_only') and so drops 'job' as well: a fork database rolled back below
-- 960 needs 617's check re-added by hand (or a restore from the dump taken
-- before the upgrade, as the upgrade runbook prescribes).
SELECT 1;
