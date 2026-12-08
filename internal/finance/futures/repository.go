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

const positionColumns = `id,contract_code,lots,entry_price,entry_at,account_equity,initial_equity,equity_price,equity_at,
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
		&item.AccountEquity, &item.InitialEquity, &item.EquityPrice, &item.EquityAt, &item.MarginRate,
		&item.Fees, &item.RiskThreshold, &item.RolloverTradingDays, &item.CreatedAt, &item.UpdatedAt,
	)
	if err != nil {
		return Position{}, err
	}
	return item, nil
}

// UpsertSnapshot 保存或更新某个交易日的风险与收益快照。
// 输入：ctx 控制写入，positionID 和合约标识持仓，tradeDate 是交易日，price/closePrice 是估值价和收盘价，
// closeMarginPrice 是收盘口径的保证金基准价，spot 是行情，metrics 是结算口径计算结果。
// 输出：成功返回 nil，写入失败时返回错误。
// 副作用：写入 finance_futures_daily_snapshot。
func (r *Repository) UpsertSnapshot(ctx context.Context, positionID int64, contractCode, tradeDate string, price, closePrice, closeMarginPrice, spot float64, metrics Metrics, now time.Time) error {
	// 1. 同日同持仓只保留一条快照，页面刷新和定时任务可重复执行。
	_, err := r.db.ExecContext(ctx, `INSERT INTO finance_futures_daily_snapshot(
		position_id, trade_date, contract_code, price, close_price, spot, basis, annualized_discount,
		margin_price, close_margin_price, margin, equity, available, risk_degree, pnl, net_pnl, return_on_margin,
		holding_days, trading_days_to_expiry, created_at, updated_at
	) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	ON CONFLICT(position_id, trade_date) DO UPDATE SET
		contract_code = excluded.contract_code,
		price = excluded.price,
		close_price = excluded.close_price,
		spot = excluded.spot,
		basis = excluded.basis,
		annualized_discount = excluded.annualized_discount,
		margin_price = excluded.margin_price,
		close_margin_price = excluded.close_margin_price,
		margin = excluded.margin,
		equity = excluded.equity,
		available = excluded.available,
		risk_degree = excluded.risk_degree,
		pnl = excluded.pnl,
		net_pnl = excluded.net_pnl,
		return_on_margin = excluded.return_on_margin,
		holding_days = excluded.holding_days,
		trading_days_to_expiry = excluded.trading_days_to_expiry,
		updated_at = excluded.updated_at`,
		positionID, tradeDate, contractCode, price, closePrice, spot, metrics.Basis, metrics.AnnualizedDiscount,
		metrics.MarginPrice, closeMarginPrice, metrics.Margin, metrics.Equity, metrics.Available, metrics.RiskDegree, metrics.PnL,
		metrics.NetPnL, metrics.ReturnOnMargin, metrics.HoldingDays, metrics.TradingDaysToExpiry,
		appdatabase.TimestampText(now), appdatabase.TimestampText(now))
	if err != nil {
		return fmt.Errorf("保存期货每日快照: %w", err)
	}
	return nil
}

// Snapshots 分页读取每日风险与收益快照。
// 输入：ctx 控制查询，positionID 是持仓，page 从 1 开始，pageSize 是每页条数。
// 输出：返回按交易日倒序的快照页；查询失败时返回错误。
// 副作用：只读数据库。
func (r *Repository) Snapshots(ctx context.Context, positionID int64, page, pageSize int) (SnapshotPage, error) {
	// 1. 先读取总数，再按固定页大小读取当前页。
	var total int
	if err := r.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM finance_futures_daily_snapshot WHERE position_id = ?`, positionID).Scan(&total); err != nil {
		return SnapshotPage{}, fmt.Errorf("读取期货快照总数: %w", err)
	}
	rows, err := r.db.QueryContext(ctx, `SELECT id, trade_date, contract_code, price, close_price, spot, basis,
		annualized_discount, margin_price, close_margin_price, margin, equity, available, risk_degree, pnl, net_pnl,
		return_on_margin, holding_days, trading_days_to_expiry
		FROM finance_futures_daily_snapshot
		WHERE position_id = ? ORDER BY trade_date DESC LIMIT ? OFFSET ?`,
		positionID, pageSize, (page-1)*pageSize)
	if err != nil {
		return SnapshotPage{}, fmt.Errorf("读取期货快照: %w", err)
	}
	defer rows.Close()
	items := make([]Snapshot, 0, pageSize)
	for rows.Next() {
		var item Snapshot
		if err := rows.Scan(&item.ID, &item.TradeDate, &item.ContractCode, &item.Price, &item.ClosePrice, &item.Spot,
			&item.Basis, &item.AnnualizedDiscount, &item.MarginPrice, &item.CloseMarginPrice, &item.Margin,
			&item.Equity, &item.Available, &item.RiskDegree, &item.PnL, &item.NetPnL, &item.ReturnOnMargin,
			&item.HoldingDays, &item.TradingDaysToExpiry); err != nil {
			return SnapshotPage{}, fmt.Errorf("扫描期货快照: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return SnapshotPage{}, fmt.Errorf("遍历期货快照: %w", err)
	}
	return SnapshotPage{Items: items, Total: total, Page: page, PageSize: pageSize}, nil
}

// Rolls 读取已执行的移仓记录。
// 输入：ctx 控制查询，positionID 是持仓。
// 输出：返回按执行日倒序的历史移仓；查询失败时返回错误。
// 副作用：只读数据库。
func (r *Repository) Rolls(ctx context.Context, positionID int64) ([]Roll, error) {
	// 1. 只读取已执行记录，未来计划由服务层根据当前合约生成。
	rows, err := r.db.QueryContext(ctx, `SELECT id, from_contract, to_contract,
		COALESCE(planned_date, ''), COALESCE(executed_date, ''), from_price, to_price,
		spread, fees, status, COALESCE(note, '')
		FROM finance_futures_roll
		WHERE position_id = ? AND status = 'done'
		ORDER BY COALESCE(executed_date, planned_date, '') DESC`, positionID)
	if err != nil {
		return nil, fmt.Errorf("读取期货移仓记录: %w", err)
	}
	defer rows.Close()
	items := make([]Roll, 0)
	for rows.Next() {
		var item Roll
		if err := rows.Scan(&item.ID, &item.FromContract, &item.ToContract, &item.PlannedDate,
			&item.ExecutedDate, &item.FromPrice, &item.ToPrice, &item.Spread, &item.Fees,
			&item.Status, &item.Note); err != nil {
			return nil, fmt.Errorf("扫描期货移仓记录: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("遍历期货移仓记录: %w", err)
	}
	return items, nil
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

// PreviousTradingDay 返回指定日期之前最近的一个交易日。
// 输入：ctx 控制查询，date 是 YYYY-MM-DD。
// 输出：返回上一交易日；日历缺失时回退到上一个工作日。
// 副作用：只读数据库。
func (r *Repository) PreviousTradingDay(ctx context.Context, date string) (string, error) {
	// 1. 优先从交易日历读取严格早于 date 的最大开市日。
	var previous string
	err := r.db.QueryRowContext(ctx, `SELECT COALESCE(MAX(cal_date), '')
		FROM tushare_trade_cal WHERE is_open = 1 AND cal_date < ?`, date).Scan(&previous)
	if err != nil {
		return "", fmt.Errorf("读取上一交易日: %w", err)
	}
	if previous != "" {
		return previous, nil
	}

	// 2. 未来日期不在日历时按工作日回退。
	parsed, err := time.ParseInLocation(time.DateOnly, date, time.Local)
	if err != nil {
		return "", fmt.Errorf("解析交易日: %w", err)
	}
	for current := parsed.AddDate(0, 0, -1); ; current = current.AddDate(0, 0, -1) {
		if current.Weekday() != time.Saturday && current.Weekday() != time.Sunday {
			return current.Format(time.DateOnly), nil
		}
	}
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
