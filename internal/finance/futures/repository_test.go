package futures

import (
	"context"
	"testing"
	"time"

	"github.com/howiedata/aowugong-go/internal/testdatabase"
)

func TestRepositoryUpsertActiveAndAlertState(t *testing.T) {
	// 1. 在隔离 SQLite 中创建当前持仓并重新读取。
	ctx := context.Background()
	repository := NewRepository(testdatabase.Open(t))
	now := time.Date(2026, 12, 3, 15, 10, 0, 0, time.FixedZone("CST", 8*3600))
	input := Input{
		ContractCode: "IC2703", Lots: 1, EntryPrice: 6349.8,
		EntryAt: "2026-12-01 10:38:22", AccountEquity: 507263,
		EquityPrice: 6382.2, EquityAt: "2026-12-03 14:40:00",
		MarginRate: 0.15, Fees: 31.84, RiskThreshold: 0.60, RolloverTradingDays: 10,
	}
	stored, err := repository.UpsertActive(ctx, input, now)
	if err != nil {
		t.Fatal(err)
	}
	if stored.ID == 0 || stored.ContractCode != "IC2703" || stored.Lots != 1 {
		t.Fatalf("stored = %+v", stored)
	}
	active, err := repository.Active(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if active.EntryPrice != 6349.8 || active.RiskThreshold != 0.60 {
		t.Fatalf("active = %+v", active)
	}

	// 2. 同一天第一次标记成功，重复标记不再发送。
	first, err := repository.MarkAlert(ctx, stored.ID, riskAlertType, "2026-12-03", now)
	if err != nil || !first {
		t.Fatalf("first mark = %v, %v", first, err)
	}
	second, err := repository.MarkAlert(ctx, stored.ID, riskAlertType, "2026-12-03", now)
	if err != nil || second {
		t.Fatalf("second mark = %v, %v", second, err)
	}
}
