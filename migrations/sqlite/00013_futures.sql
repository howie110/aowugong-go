-- +goose Up
CREATE TABLE finance_futures_position (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    contract_code TEXT NOT NULL,
    lots INTEGER NOT NULL,
    entry_price REAL NOT NULL,
    entry_at TEXT NOT NULL,
    account_equity REAL NOT NULL,
    equity_price REAL NOT NULL,
    equity_at TEXT NOT NULL,
    margin_rate REAL NOT NULL,
    fees REAL NOT NULL DEFAULT 0,
    risk_threshold REAL NOT NULL,
    rollover_trading_days INTEGER NOT NULL,
    is_active INTEGER NOT NULL DEFAULT 1,
    created_at TEXT NOT NULL DEFAULT (datetime('now', '+8 hours')),
    updated_at TEXT NOT NULL DEFAULT (datetime('now', '+8 hours'))
);
CREATE UNIQUE INDEX uq_finance_futures_position_active
    ON finance_futures_position(is_active) WHERE is_active = 1;

CREATE TABLE finance_futures_alert_state (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    position_id INTEGER NOT NULL REFERENCES finance_futures_position(id) ON DELETE CASCADE,
    alert_type TEXT NOT NULL,
    last_sent_date TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    CONSTRAINT uq_finance_futures_alert_state UNIQUE(position_id, alert_type)
);
CREATE INDEX idx_finance_futures_alert_state_position
    ON finance_futures_alert_state(position_id);
-- +goose Down
DROP TABLE finance_futures_alert_state;
DROP TABLE finance_futures_position;
