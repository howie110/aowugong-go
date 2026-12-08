package futures

import (
	"context"
	"database/sql"
	"errors"
	"math"
	"testing"
	"time"

	"github.com/howiedata/aowugong-go/internal/client"
)

type fakeStore struct {
	position     Position
	has          bool
	alerts       map[string]bool
	days         int
	nonTrading   bool
	previousDate string
	snapshots    []Snapshot
	rolls        []Roll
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
func (f *fakeStore) PreviousTradingDay(context.Context, string) (string, error) {
	if f.previousDate != "" {
		return f.previousDate, nil
	}
	return "2026-12-03", nil
}
func (f *fakeStore) IsTradingDay(context.Context, string) (bool, error) {
	return !f.nonTrading, nil
}
func (f *fakeStore) UpsertSnapshot(_ context.Context, _ int64, contract, tradeDate string, price, closePrice, closeMarginPrice, spot float64, metrics Metrics, _ time.Time) error {
	f.snapshots = append(f.snapshots, Snapshot{
		TradeDate: tradeDate, ContractCode: contract, Price: price, ClosePrice: closePrice, Spot: spot,
		Basis: metrics.Basis, AnnualizedDiscount: metrics.AnnualizedDiscount,
		MarginPrice: metrics.MarginPrice, CloseMarginPrice: closeMarginPrice,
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

type fakeSettlement struct {
	price  float64
	prices map[string]float64
}

func (f fakeSettlement) Settlement(_ context.Context, _ string, date string) (float64, error) {
	if f.prices != nil {
		if price, ok := f.prices[date]; ok {
			return price, nil
		}
		return 0, errors.New("settlement unavailable")
	}
	return f.price, nil
}

type fakeQuotes struct {
	futures client.Quote
	spot    client.Quote
	spotErr error
}

func (f fakeQuotes) FuturesQuote(context.Context, string) (client.Quote, error) {
	return f.futures, nil
}
func (f fakeQuotes) IndexQuote(context.Context, string) (client.Quote, error) {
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
		futures: client.Quote{Price: 5000},
		spot:    client.Quote{Price: 5100},
	}, nil, func() time.Time { return now })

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
		futures: client.Quote{Price: 6382.2},
		spot:    client.Quote{Price: 6595.18},
	}, nil, func() time.Time { return time.Date(2026, 12, 3, 15, 10, 0, 0, time.FixedZone("CST", 8*3600)) })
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
	service := NewService(store, fakeQuotes{}, nil, func() time.Time {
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
	service := NewService(store, fakeQuotes{}, nil, func() time.Time { return time.Now() })
	result, err := service.CheckRollover(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if result.Alert != nil {
		t.Fatalf("alert = %+v, want nil", result.Alert)
	}
}

func TestRollsIncludesOpenHoldingAndFuture(t *testing.T) {
	store := &fakeStore{position: testPosition(), has: true, alerts: map[string]bool{}, days: 70}
	service := NewService(store, fakeQuotes{
		futures: client.Quote{Price: 6399.8},
		spot:    client.Quote{Price: 6594.307},
	}, nil, func() time.Time {
		return time.Date(2026, 12, 4, 15, 10, 0, 0, time.FixedZone("CST", 8*3600))
	})
	rows, err := service.Rolls(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 3 {
		t.Fatalf("rows = %+v", rows)
	}
	if rows[0].Status != "open" || rows[0].ToContract != "IC2703" || rows[0].OpeningEquity != 500935.76 || rows[0].ClosingEquity != 500903.92 {
		t.Fatalf("open row = %+v", rows[0])
	}
	if rows[1].Status != "holding" || rows[1].ClosingEquity != 510903.92 || rows[1].PnL != 10000 {
		t.Fatalf("holding row = %+v", rows[1])
	}
	if rows[2].Status != "planned" || rows[2].ToContract != "IC2706" || rows[2].OpeningEquity != 510903.92 || rows[2].Fees != 63.68 {
		t.Fatalf("planned row = %+v", rows[2])
	}
}

func TestMarginPriceUsesQuoteDateNotToday(t *testing.T) {
	store := &fakeStore{position: testPosition(), has: true, alerts: map[string]bool{}, days: 70, previousDate: "2026-12-03"}
	service := NewService(store, fakeQuotes{}, fakeSettlement{prices: map[string]float64{
		"2026-12-03": 6385.4,
	}}, func() time.Time {
		return time.Date(2026, 12, 5, 10, 0, 0, 0, time.FixedZone("CST", 8*3600))
	})
	quoteDate := time.Date(2026, 12, 4, 15, 0, 0, 0, time.FixedZone("CST", 8*3600))
	got, sameDay := service.marginPrice(context.Background(), store.position, quoteDate)
	if got != 6385.4 || sameDay {
		t.Fatalf("margin price = %v, same-day = %v; want 6385.4, false", got, sameDay)
	}
}

func TestMarginPricePrefersSameDaySettlement(t *testing.T) {
	store := &fakeStore{position: testPosition(), has: true, alerts: map[string]bool{}, days: 70, previousDate: "2026-12-04"}
	service := NewService(store, fakeQuotes{}, fakeSettlement{prices: map[string]float64{
		"2026-12-04": 6210.2,
		"2026-12-07": 6141.2,
	}}, func() time.Time {
		return time.Date(2026, 12, 7, 20, 9, 0, 0, time.FixedZone("CST", 8*3600))
	})
	quoteDate := time.Date(2026, 12, 7, 15, 0, 0, 0, time.FixedZone("CST", 8*3600))
	got, sameDay := service.marginPrice(context.Background(), store.position, quoteDate)
	if got != 6141.2 || !sameDay {
		t.Fatalf("margin price = %v, same-day = %v; want 6141.2, true", got, sameDay)
	}
}

func TestOverviewDoesNotRequireSpot(t *testing.T) {
	store := &fakeStore{position: testPosition(), has: true, alerts: map[string]bool{}, days: 70}
	service := NewService(store, fakeQuotes{
		futures: client.Quote{Price: 6382.2},
	}, nil, func() time.Time { return time.Date(2026, 12, 3, 15, 10, 0, 0, time.FixedZone("CST", 8*3600)) })
	overview, err := service.Overview(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if overview.Metrics == nil || overview.Spot != nil || overview.SpotError != "" {
		t.Fatalf("overview = %+v", overview)
	}
}

func TestSnapshotKeepsCloseRiskBeforeSettlement(t *testing.T) {
	cst := time.FixedZone("CST", 8*3600)
	now := time.Date(2026, 12, 4, 17, 19, 0, 0, cst)
	store := &fakeStore{position: testPosition(), has: true, alerts: map[string]bool{}, days: 70, previousDate: "2026-12-03"}
	service := NewService(store, fakeQuotes{
		futures: client.Quote{Price: 6177, QuoteAt: now},
	}, fakeSettlement{prices: map[string]float64{
		"2026-12-04": 6210.2,
		"2026-12-03": 6385.4,
	}}, func() time.Time { return now })

	if _, err := service.Refresh(context.Background()); err != nil {
		t.Fatal(err)
	}
	page, err := service.Snapshots(context.Background(), 1, 5)
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Items) != 1 {
		t.Fatalf("items = %+v", page.Items)
	}
	item := page.Items[0]
	if item.ClosePrice != 6177 || item.CloseMarginPrice != 6385.4 {
		t.Fatalf("close inputs = %v, %v", item.ClosePrice, item.CloseMarginPrice)
	}
	if math.Abs(item.CloseRiskDegree-0.410775) > 0.000001 {
		t.Fatalf("close risk = %v, want 41.0775%%", item.CloseRiskDegree)
	}
	if math.Abs(item.RiskDegree-0.393895) > 0.000001 {
		t.Fatalf("settlement risk = %v, want 39.3895%%", item.RiskDegree)
	}
}
