-- +goose Up
CREATE TABLE finance_futures_daily_snapshot (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    position_id INTEGER NOT NULL REFERENCES finance_futures_position(id) ON DELETE CASCADE,
    trade_date TEXT NOT NULL,
    contract_code TEXT NOT NULL,
    price REAL NOT NULL,
    spot REAL NOT NULL DEFAULT 0,
    basis REAL NOT NULL DEFAULT 0,
    annualized_discount REAL NOT NULL DEFAULT 0,
    margin REAL NOT NULL,
    equity REAL NOT NULL,
    available REAL NOT NULL,
    risk_degree REAL NOT NULL,
    pnl REAL NOT NULL,
    net_pnl REAL NOT NULL,
    return_on_margin REAL NOT NULL,
    holding_days INTEGER NOT NULL,
    trading_days_to_expiry INTEGER NOT NULL,
    created_at TEXT NOT NULL DEFAULT (datetime('now', '+8 hours')),
    updated_at TEXT NOT NULL DEFAULT (datetime('now', '+8 hours')),
    CONSTRAINT uq_finance_futures_daily_snapshot UNIQUE(position_id, trade_date)
);
CREATE INDEX idx_finance_futures_daily_snapshot_date
    ON finance_futures_daily_snapshot(trade_date DESC);

CREATE TABLE finance_futures_roll (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    position_id INTEGER NOT NULL REFERENCES finance_futures_position(id) ON DELETE CASCADE,
    from_contract TEXT NOT NULL,
    to_contract TEXT NOT NULL,
    planned_date TEXT,
    executed_date TEXT,
    from_price REAL NOT NULL DEFAULT 0,
    to_price REAL NOT NULL DEFAULT 0,
    spread REAL NOT NULL DEFAULT 0,
    fees REAL NOT NULL DEFAULT 0,
    status TEXT NOT NULL,
    note TEXT,
    created_at TEXT NOT NULL DEFAULT (datetime('now', '+8 hours')),
    updated_at TEXT NOT NULL DEFAULT (datetime('now', '+8 hours'))
);
CREATE INDEX idx_finance_futures_roll_position_date
    ON finance_futures_roll(position_id, executed_date DESC);
-- +goose Down
DROP TABLE finance_futures_roll;
DROP TABLE finance_futures_daily_snapshot;
