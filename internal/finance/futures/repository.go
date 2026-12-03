package futures

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	appdatabase "github.com/howiedata/aowugong-go/internal/database"
)

// Repository 负责期货持仓和提醒状态的 PostgreSQL 读写。
type Repository struct {
	db *sql.DB
}

// NewRepository 创建期货 PostgreSQL 仓储。
// 输入：db 是已经执行版本化迁移的数据库连接。
// 输出：返回期货仓储。
// 副作用：无，不访问数据库。
func NewRepository(db *sql.DB) *Repository {
	return &Repository{db: db}
}

const positionColumns = `id,contract_code,lots,entry_price,entry_at,account_equity,equity_price,equity_at,
	margin_rate,fees,risk_threshold,rollover_trading_days,created_at,updated_at`

// Active 读取当前唯一启用中的持仓。
// 输入：ctx 控制查询。
// 输出：有持仓时返回记录，没有时返回 sql.ErrNoRows。
// 副作用：只读数据库。
func (r *Repository) Active(ctx context.Context) (Position, error) {
	// 1. 单账户只读取 is_active=1 的最新一条记录。
	var item Position
	err := r.db.QueryRowContext(ctx, `SELECT `+positionColumns+`
		FROM finance_futures_position WHERE is_active = 1 ORDER BY id DESC LIMIT 1`).Scan(
		&item.ID, &item.ContractCode, &item.Lots, &item.EntryPrice, &item.EntryAt,
		&item.AccountEquity, &item.EquityPrice, &item.EquityAt, &item.MarginRate,
		&item.Fees, &item.RiskThreshold, &item.RolloverTradingDays, &item.CreatedAt, &item.UpdatedAt,
	)
	if err != nil {
		return Position{}, err
	}
	return item, nil
}

// UpsertActive 新增或更新当前唯一启用中的持仓。
// 输入：ctx 控制写入，input 是已校验的页面参数，now 是更新时间。
// 输出：返回保存后的持仓；写入或读取失败时返回错误。
// 副作用：写入 finance_futures_position。
func (r *Repository) UpsertActive(ctx context.Context, input Input, now time.Time) (Position, error) {
	// 1. 优先更新现有启用记录，保持持仓 ID 和提醒状态不变。
	updatedAt := appdatabase.TimestampText(now)
	var id int64
	err := r.db.QueryRowContext(ctx, `UPDATE finance_futures_position SET
		contract_code = ?, lots = ?, entry_price = ?, entry_at = ?,
		account_equity = ?, equity_price = ?, equity_at = ?,
		margin_rate = ?, fees = ?, risk_threshold = ?, rollover_trading_days = ?,
		updated_at = ?
		WHERE is_active = 1
		RETURNING id`,
		input.ContractCode, input.Lots, input.EntryPrice, input.EntryAt,
		input.AccountEquity, input.EquityPrice, input.EquityAt,
		input.MarginRate, input.Fees, input.RiskThreshold, input.RolloverTradingDays,
		updatedAt,
	).Scan(&id)
	if err != nil && err != sql.ErrNoRows {
		return Position{}, fmt.Errorf("更新期货持仓: %w", err)
	}
	if err == sql.ErrNoRows {
		// 2. 没有启用记录时创建新持仓；部分唯一索引保证单账户只有一条启用记录。
		err = r.db.QueryRowContext(ctx, `INSERT INTO finance_futures_position(
			contract_code, lots, entry_price, entry_at, account_equity, equity_price, equity_at,
			margin_rate, fees, risk_threshold, rollover_trading_days, is_active, created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?)
		RETURNING id`,
			input.ContractCode, input.Lots, input.EntryPrice, input.EntryAt,
			input.AccountEquity, input.EquityPrice, input.EquityAt,
			input.MarginRate, input.Fees, input.RiskThreshold, input.RolloverTradingDays,
			updatedAt, updatedAt,
		).Scan(&id)
		if err != nil {
			return Position{}, fmt.Errorf("创建期货持仓: %w", err)
		}
	}

	// 3. 重新读取数据库，返回与查询接口一致的完整记录。
	item, err := r.Active(ctx)
	if err != nil {
		return Position{}, fmt.Errorf("读取已保存期货持仓: %w", err)
	}
	return item, nil
}

// MarkAlert 标记某个提醒今天已发送，并返回本次是否应发送。
// 输入：ctx 控制写入，positionID 是持仓主键，alertType 是 risk/rollover，day 是 YYYY-MM-DD。
// 输出：首次标记返回 true；同一天重复标记返回 false。
// 副作用：写入 finance_futures_alert_state。
func (r *Repository) MarkAlert(ctx context.Context, positionID int64, alertType, day string, now time.Time) (bool, error) {
	// 1. 已存在且不是今天时更新最后发送日期。
	result, err := r.db.ExecContext(ctx, `UPDATE finance_futures_alert_state
		SET last_sent_date = ?, updated_at = ?
		WHERE position_id = ? AND alert_type = ? AND COALESCE(last_sent_date, '') <> ?`,
		day, appdatabase.TimestampText(now), positionID, alertType, day)
	if err != nil {
		return false, fmt.Errorf("更新期货提醒状态: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("读取期货提醒更新结果: %w", err)
	}
	if affected > 0 {
		return true, nil
	}

	// 2. 没有状态记录时插入；同一天并发重复插入由唯一键收敛为不发送。
	result, err = r.db.ExecContext(ctx, `INSERT INTO finance_futures_alert_state(
		position_id, alert_type, last_sent_date, updated_at
	) VALUES (?, ?, ?, ?)
	ON CONFLICT(position_id, alert_type) DO NOTHING`,
		positionID, alertType, day, appdatabase.TimestampText(now))
	if err != nil {
		return false, fmt.Errorf("插入期货提醒状态: %w", err)
	}
	affected, err = result.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("读取期货提醒插入结果: %w", err)
	}
	return affected > 0, nil
}

// IsTradingDay 判断指定日期是否为交易日。
// 输入：ctx 控制查询，date 是 YYYY-MM-DD。
// 输出：交易日返回 true；日历缺失时按工作日估算。
// 副作用：只读数据库。
func (r *Repository) IsTradingDay(ctx context.Context, date string) (bool, error) {
	// 1. 优先使用已有交易日历。
	var isOpen int
	err := r.db.QueryRowContext(ctx, `SELECT is_open FROM tushare_trade_cal WHERE cal_date = ? LIMIT 1`, date).Scan(&isOpen)
	if err == nil {
		return isOpen == 1, nil
	}
	if err != sql.ErrNoRows {
		return false, fmt.Errorf("读取交易日历: %w", err)
	}

	// 2. 日历缺失时按工作日估算，避免节假日误触发每日提醒。
	parsed, err := time.ParseInLocation(time.DateOnly, date, time.Local)
	if err != nil {
		return false, fmt.Errorf("解析交易日: %w", err)
	}
	return parsed.Weekday() != time.Saturday && parsed.Weekday() != time.Sunday, nil
}

// TradingDaysBetween 返回两个日期之间的交易日数，开始日不计。
// 输入：ctx 控制查询，from 和 to 是 YYYY-MM-DD。
// 输出：优先使用 tushare_trade_cal，日历缺失时回退到工作日估算。
// 副作用：只读数据库。
func (r *Repository) TradingDaysBetween(ctx context.Context, from, to string) (int, error) {
	// 1. 先确认结束日期在交易日历中，避免部分未来数据被误当成完整日历。
	var covered int
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM tushare_trade_cal WHERE cal_date = ?`, to).Scan(&covered); err != nil {
		return 0, fmt.Errorf("检查交易日历覆盖: %w", err)
	}
	if covered > 0 {
		var count int
		if err := r.db.QueryRowContext(ctx, `SELECT COUNT(DISTINCT cal_date)
			FROM tushare_trade_cal
			WHERE is_open = 1 AND cal_date > ? AND cal_date <= ?`, from, to).Scan(&count); err != nil {
			return 0, fmt.Errorf("读取交易日历: %w", err)
		}
		return count, nil
	}

	// 2. 未来日期不在日历时按工作日估算，页面会标注为估算值。
	start, err := time.ParseInLocation(time.DateOnly, from, time.Local)
	if err != nil {
		return 0, fmt.Errorf("解析交易日起点: %w", err)
	}
	end, err := time.ParseInLocation(time.DateOnly, to, time.Local)
	if err != nil {
		return 0, fmt.Errorf("解析交易日终点: %w", err)
	}
	return weekdaysBetween(start, end), nil
}
