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
		contract_code, lots, entry_price, entry_at, account_equity, equity_price, equity_at,
		margin_rate, fees, risk_threshold, rollover_trading_days, is_active
	) VALUES ('IC2703', 1, 6349.8, '2026-12-01 10:38:22', 507263, 6382.2,
		'2026-12-03 14:40:00', 0.15, 31.84, 0.60, 10, 1)`)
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
	if active.EntryPrice != 6349.8 || active.RiskThreshold != 0.60 {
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
}
