-- +goose Up
ALTER TABLE finance_futures_position
    ADD COLUMN initial_equity NUMERIC NOT NULL DEFAULT 0;
-- +goose Down
ALTER TABLE finance_futures_position
    DROP COLUMN initial_equity;
