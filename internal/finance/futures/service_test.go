package futures

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/howiedata/aowugong-go/internal/client"
)

type fakeStore struct {
	position   Position
	has        bool
	alerts     map[string]bool
	days       int
	nonTrading bool
	snapshots  []Snapshot
	rolls      []Roll
}

func (f *fakeStore) Active(context.Context) (Position, error) {
	if !f.has {
		return Position{}, sql.ErrNoRows
	}
	return f.position, nil
}
func (f *fakeStore) MarkAlert(_ context.Context, _ int64, alertType, day string, _ time.Time) (bool, error) {
	key := alertType + ":" + day
	if f.alerts[key] {
		return false, nil
	}
	f.alerts[key] = true
	return true, nil
}
func (f *fakeStore) TradingDaysBetween(context.Context, string, string) (int, error) {
	return f.days, nil
}
func (f *fakeStore) IsTradingDay(context.Context, string) (bool, error) {
	return !f.nonTrading, nil
}
func (f *fakeStore) UpsertSnapshot(_ context.Context, _ int64, contract, tradeDate string, price, spot float64, metrics Metrics, _ time.Time) error {
	f.snapshots = append(f.snapshots, Snapshot{
		TradeDate: tradeDate, ContractCode: contract, Price: price, Spot: spot,
		Basis: metrics.Basis, AnnualizedDiscount: metrics.AnnualizedDiscount,
		Margin: metrics.Margin, Equity: metrics.Equity, Available: metrics.Available,
		RiskDegree: metrics.RiskDegree, PnL: metrics.PnL, NetPnL: metrics.NetPnL,
		ReturnOnMargin: metrics.ReturnOnMargin, HoldingDays: metrics.HoldingDays,
		TradingDaysToExpiry: metrics.TradingDaysToExpiry,
	})
	return nil
}
func (f *fakeStore) Snapshots(_ context.Context, _ int64, page, pageSize int) (SnapshotPage, error) {
	return SnapshotPage{Items: f.snapshots, Total: len(f.snapshots), Page: page, PageSize: pageSize}, nil
}
func (f *fakeStore) Rolls(context.Context, int64) ([]Roll, error) {
	return f.rolls, nil
}

type fakeQuotes struct {
	futures client.EastmoneyQuote
	spot    client.EastmoneyQuote
	spotErr error
}

func (f fakeQuotes) FuturesQuote(context.Context, string) (client.EastmoneyQuote, error) {
	return f.futures, nil
}
func (f fakeQuotes) IndexQuote(context.Context, string) (client.EastmoneyQuote, error) {
	return f.spot, f.spotErr
}

func testPosition() Position {
	return Position{
		ID: 1, ContractCode: "IC2703", Lots: 1, EntryPrice: 6349.8,
		EntryAt: "2026-12-01 10:38:22", AccountEquity: 507263, InitialEquity: 500935.76,
		EquityPrice: 6382.2, EquityAt: "2026-12-01 14:40:00",
		MarginRate: 0.15, Fees: 31.84, RiskThreshold: 0.60, RolloverTradingDays: 10,
	}
}

func TestCheckRiskAlertsOncePerDay(t *testing.T) {
	store := &fakeStore{position: testPosition(), has: true, alerts: map[string]bool{}, days: 70}
	now := time.Date(2026, 12, 3, 15, 10, 0, 0, time.FixedZone("CST", 8*3600))
	service := NewService(store, fakeQuotes{
		futures: client.EastmoneyQuote{Price: 5000},
		spot:    client.EastmoneyQuote{Price: 5100},
	}, func() time.Time { return now })

	first, err := service.CheckRisk(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if first.Alert == nil || first.Alert.Body == "" {
		t.Fatalf("first alert = %+v", first)
	}
	second, err := service.CheckRisk(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if second.Alert != nil {
		t.Fatalf("second alert = %+v, want nil", second.Alert)
	}
}

func TestCheckRiskBelowThresholdDoesNotAlert(t *testing.T) {
	store := &fakeStore{position: testPosition(), has: true, alerts: map[string]bool{}, days: 70}
	service := NewService(store, fakeQuotes{
		futures: client.EastmoneyQuote{Price: 6382.2},
		spot:    client.EastmoneyQuote{Price: 6595.18},
	}, func() time.Time { return time.Date(2026, 12, 3, 15, 10, 0, 0, time.FixedZone("CST", 8*3600)) })
	result, err := service.CheckRisk(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if result.Alert != nil {
		t.Fatalf("alert = %+v, want nil", result.Alert)
	}
}

func TestCheckRolloverAlertsInsideWindow(t *testing.T) {
	store := &fakeStore{position: testPosition(), has: true, alerts: map[string]bool{}, days: 9}
	service := NewService(store, fakeQuotes{}, func() time.Time {
		return time.Date(2026, 12, 3, 9, 0, 0, 0, time.FixedZone("CST", 8*3600))
	})
	result, err := service.CheckRollover(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if result.Alert == nil || result.Alert.Body == "" {
		t.Fatalf("result = %+v", result)
	}
}

func TestCheckRolloverOutsideWindowDoesNotAlert(t *testing.T) {
	store := &fakeStore{position: testPosition(), has: true, alerts: map[string]bool{}, days: 11}
	service := NewService(store, fakeQuotes{}, func() time.Time { return time.Now() })
	result, err := service.CheckRollover(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if result.Alert != nil {
		t.Fatalf("alert = %+v, want nil", result.Alert)
	}
}

func TestRollsIncludesFuturePlanAndInitialOpen(t *testing.T) {
	store := &fakeStore{position: testPosition(), has: true, alerts: map[string]bool{}, days: 70}
	service := NewService(store, fakeQuotes{}, func() time.Time {
		return time.Date(2026, 12, 3, 9, 0, 0, 0, time.FixedZone("CST", 8*3600))
	})
	rows, err := service.Rolls(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 || rows[0].Status != "planned" || rows[0].ToContract != "IC2706" {
		t.Fatalf("rows = %+v", rows)
	}
	if rows[1].Status != "open" || rows[1].ToContract != "IC2703" || rows[1].ToPrice != 6349.8 || rows[1].Equity != 500935.76 {
		t.Fatalf("open row = %+v", rows[1])
	}
}

func TestOverviewKeepsRiskWhenSpotFails(t *testing.T) {
	store := &fakeStore{position: testPosition(), has: true, alerts: map[string]bool{}, days: 70}
	service := NewService(store, fakeQuotes{
		futures: client.EastmoneyQuote{Price: 6382.2},
		spotErr: errors.New("spot unavailable"),
	}, func() time.Time { return time.Date(2026, 12, 3, 15, 10, 0, 0, time.FixedZone("CST", 8*3600)) })
	overview, err := service.Overview(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if overview.Metrics == nil || overview.Spot != nil || overview.SpotError == "" {
		t.Fatalf("overview = %+v", overview)
	}
}
