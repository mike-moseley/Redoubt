-- +goose Up
ALTER TABLE characters DROP CONSTRAINT characters_account_id_key;
CREATE INDEX characters_account_id_idx ON characters (account_id);

-- +goose Down
--Fails if any account already has 2+ characters. Intended
DROP INDEX characters_account_id_idx;
ALTER TABLE characters ADD CONSTRAINT characters_account_id_key UNIQUE (account_id);
