-- Contango patch 22 (autopilot ops jobs): keep 'job' in the execution mode check.
--
-- Fork migration 617_autopilot_job added 'job' to autopilot_execution_mode_check.
-- Upstream 960_autopilot_chat_turn rebuilds that check as
-- ('create_issue', 'run_only', 'chat_turn') NOT VALID, which drops 'job', and
-- 961_autopilot_chat_turn_validate validates it, which would fail on every job
-- autopilot. This file sorts after 960_autopilot_chat_turn and before 961
-- (the runner applies files in file-name order), so 961 validates the check
-- with 'job' in it. Same lock shape as 960: one ALTER, NOT VALID, no scan.
SET LOCAL lock_timeout = '2s';
SET LOCAL statement_timeout = '10s';

ALTER TABLE autopilot
    DROP CONSTRAINT IF EXISTS autopilot_execution_mode_check,
    ADD CONSTRAINT autopilot_execution_mode_check
        CHECK (execution_mode IN ('create_issue', 'run_only', 'chat_turn', 'job')) NOT VALID;
