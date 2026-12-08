package futures

import (
	"context"
	"testing"
	"time"

	"github.com/howiedata/aowugong-go/internal/testdatabase"
)

func TestRepositoryReadsActivePositionAndAlertState(t *testing.T) {
	// 1. 测试直接模拟运维初始化持仓，仓储只负责读取。
	ctx := context.Background()
	db := testdatabase.Open(t)
	_, err := db.ExecContext(ctx, `INSERT INTO finance_futures_position(
		contract_code, lots, entry_price, entry_at, account_equity, initial_equity, equity_price, equity_at,
		margin_rate, fees, risk_threshold, rollover_trading_days, is_active
	) VALUES ('IC2703', 1, 6349.8, '2026-12-01 10:38:22', 507263, 500935.76, 6382.2,
		'2026-12-01 14:40:00', 0.15, 31.84, 0.60, 10, 1)`)
	if err != nil {
		t.Fatal(err)
	}
	repository := NewRepository(db)
	active, err := repository.Active(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if active.ID == 0 || active.ContractCode != "IC2703" || active.Lots != 1 {
		t.Fatalf("active = %+v", active)
	}
	if active.EntryPrice != 6349.8 || active.InitialEquity != 500935.76 || active.RiskThreshold != 0.60 {
		t.Fatalf("active = %+v", active)
	}

	// 2. 同一天第一次标记成功，重复标记不再发送。
	now := time.Date(2026, 12, 3, 15, 10, 0, 0, time.FixedZone("CST", 8*3600))
	first, err := repository.MarkAlert(ctx, active.ID, riskAlertType, "2026-12-03", now)
	if err != nil || !first {
		t.Fatalf("first mark = %v, %v", first, err)
	}
	second, err := repository.MarkAlert(ctx, active.ID, riskAlertType, "2026-12-03", now)
	if err != nil || second {
		t.Fatalf("second mark = %v, %v", second, err)
	}

	// 3. 快照按交易日分页，历史移仓按执行日返回。
	if err := repository.UpsertSnapshot(ctx, active.ID, active.ContractCode, "2026-12-03", 6382.2, 6382.2, 6349.8, 6595.18, Metrics{
		Basis: -212.98, MarginPrice: 6349.8, Margin: 190494, Equity: 507263, Available: 316769,
		RiskDegree: 0.3755, PnL: 6480, NetPnL: 6448.16, ReturnOnMargin: 0.0338,
		HoldingDays: 2, TradingDaysToExpiry: 70,
	}, now); err != nil {
		t.Fatal(err)
	}
	page, err := repository.Snapshots(ctx, active.ID, 1, 5)
	if err != nil {
		t.Fatal(err)
	}
	if page.Total != 1 || len(page.Items) != 1 || page.Items[0].Price != 6382.2 {
		t.Fatalf("snapshots = %+v", page)
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO finance_futures_roll(
		position_id, from_contract, to_contract, planned_date, executed_date,
		from_price, to_price, spread, fees, status, note
	) VALUES (?, 'IC2612', 'IC2703', '2026-11-28', '2026-11-28', 6500, 6350, -150, 63.68, 'done', 'test')`, active.ID); err != nil {
		t.Fatal(err)
	}
	rolls, err := repository.Rolls(ctx, active.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(rolls) != 1 || rolls[0].FromContract != "IC2612" {
		t.Fatalf("rolls = %+v", rolls)
	}
}
