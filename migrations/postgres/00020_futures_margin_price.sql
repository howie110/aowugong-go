-- +goose Up
ALTER TABLE finance_futures_daily_snapshot
    ADD COLUMN margin_price NUMERIC NOT NULL DEFAULT 0;
-- +goose Down
ALTER TABLE finance_futures_daily_snapshot
    DROP COLUMN margin_price;
