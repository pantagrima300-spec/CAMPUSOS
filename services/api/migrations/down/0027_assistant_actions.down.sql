-- Loses every proposed action and its outcome. Messages stay; those that were action-only are relabelled as general.
DROP TABLE IF EXISTS assistant_actions;
UPDATE assistant_messages SET basis = 'general' WHERE basis = 'action';
ALTER TABLE assistant_messages DROP CONSTRAINT assistant_messages_basis_check;
ALTER TABLE assistant_messages ADD CONSTRAINT assistant_messages_basis_check CHECK (basis IN ('grounded', 'general', 'insufficient'));
