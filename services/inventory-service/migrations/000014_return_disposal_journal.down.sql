DO $$ BEGIN
    IF EXISTS(SELECT 1 FROM inventory_return_disposal_commands)
       OR EXISTS(SELECT 1 FROM inventory_return_disposal_proposals)
       OR EXISTS(SELECT 1 FROM inventory_return_disposal_decisions)
       OR EXISTS(SELECT 1 FROM inventory_return_disposal_completions)
       OR EXISTS(SELECT 1 FROM inventory_return_disposal_audit) THEN
        RAISE EXCEPTION 'Retained return disposal evidence prevents rollback';
    END IF;
END $$;
DROP TABLE inventory_return_disposal_audit;
DROP TABLE inventory_return_disposal_completions;
DROP TABLE inventory_return_disposal_decisions;
DROP TABLE inventory_return_disposal_proposals;
DROP TABLE inventory_return_disposal_commands;
DROP FUNCTION inventory_return_disposal_command_complete();
DROP FUNCTION inventory_return_disposal_completion_guard();
DROP FUNCTION inventory_return_disposal_decision_guard();
DROP FUNCTION inventory_return_disposal_proposal_guard();
DROP FUNCTION inventory_return_disposal_immutable();
