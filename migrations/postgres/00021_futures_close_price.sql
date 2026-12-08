-- +goose Up
ALTER TABLE finance_futures_daily_snapshot
    ADD COLUMN close_price NUMERIC NOT NULL DEFAULT 0;
ALTER TABLE finance_futures_daily_snapshot
    ADD COLUMN close_margin_price NUMERIC NOT NULL DEFAULT 0;
-- +goose Down
ALTER TABLE finance_futures_daily_snapshot
    DROP COLUMN close_margin_price;
ALTER TABLE finance_futures_daily_snapshot
    DROP COLUMN close_price;
