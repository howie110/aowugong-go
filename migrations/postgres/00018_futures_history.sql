-- +goose Up
CREATE TABLE finance_futures_daily_snapshot (
    id BIGSERIAL PRIMARY KEY,
    position_id BIGINT NOT NULL REFERENCES finance_futures_position(id) ON DELETE CASCADE,
    trade_date TEXT NOT NULL,
    contract_code TEXT NOT NULL,
    price NUMERIC NOT NULL,
    spot NUMERIC NOT NULL DEFAULT 0,
    basis NUMERIC NOT NULL DEFAULT 0,
    annualized_discount NUMERIC NOT NULL DEFAULT 0,
    margin NUMERIC NOT NULL,
    equity NUMERIC NOT NULL,
    available NUMERIC NOT NULL,
    risk_degree NUMERIC NOT NULL,
    pnl NUMERIC NOT NULL,
    net_pnl NUMERIC NOT NULL,
    return_on_margin NUMERIC NOT NULL,
    holding_days INTEGER NOT NULL,
    trading_days_to_expiry INTEGER NOT NULL,
    created_at TEXT NOT NULL DEFAULT (TO_CHAR(CURRENT_TIMESTAMP AT TIME ZONE 'Asia/Shanghai', 'YYYY-MM-DD HH24:MI:SS')),
    updated_at TEXT NOT NULL DEFAULT (TO_CHAR(CURRENT_TIMESTAMP AT TIME ZONE 'Asia/Shanghai', 'YYYY-MM-DD HH24:MI:SS')),
    CONSTRAINT uq_finance_futures_daily_snapshot UNIQUE(position_id, trade_date)
);
CREATE INDEX idx_finance_futures_daily_snapshot_date
    ON finance_futures_daily_snapshot(trade_date DESC);

CREATE TABLE finance_futures_roll (
    id BIGSERIAL PRIMARY KEY,
    position_id BIGINT NOT NULL REFERENCES finance_futures_position(id) ON DELETE CASCADE,
    from_contract TEXT NOT NULL,
    to_contract TEXT NOT NULL,
    planned_date TEXT,
    executed_date TEXT,
    from_price NUMERIC NOT NULL DEFAULT 0,
    to_price NUMERIC NOT NULL DEFAULT 0,
    spread NUMERIC NOT NULL DEFAULT 0,
    fees NUMERIC NOT NULL DEFAULT 0,
    status TEXT NOT NULL,
    note TEXT,
    created_at TEXT NOT NULL DEFAULT (TO_CHAR(CURRENT_TIMESTAMP AT TIME ZONE 'Asia/Shanghai', 'YYYY-MM-DD HH24:MI:SS')),
    updated_at TEXT NOT NULL DEFAULT (TO_CHAR(CURRENT_TIMESTAMP AT TIME ZONE 'Asia/Shanghai', 'YYYY-MM-DD HH24:MI:SS'))
);
CREATE INDEX idx_finance_futures_roll_position_date
    ON finance_futures_roll(position_id, executed_date DESC);
-- +goose Down
DROP TABLE finance_futures_roll;
DROP TABLE finance_futures_daily_snapshot;
