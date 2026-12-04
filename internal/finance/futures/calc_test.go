package futures

import (
	"math"
	"testing"
	"time"

	"github.com/howiedata/aowugong-go/internal/client"
)

func TestCalculateMatchesBrokerRiskDegree(t *testing.T) {
	position := Position{
		ContractCode: "IC2703", Lots: 1, EntryPrice: 6349.8,
		EntryAt: "2026-12-01 10:38:22", AccountEquity: 507263,
		EquityPrice: 6382.2, EquityAt: "2026-12-01 14:40:00",
		MarginRate: 0.15, Fees: 31.84, RiskThreshold: 0.60,
	}
	quote := client.Quote{Price: 6382.2}
	spot := client.Quote{Price: 6595.18}
	now, _ := time.ParseInLocation("2006-01-02 15:04:05", "2026-12-03 14:40:00", time.FixedZone("CST", 8*3600))
	metrics, err := Calculate(position, quote, spot, now, 70)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(metrics.Margin-190494) > 0.01 {
		t.Errorf("margin = %.2f, want 190494", metrics.Margin)
	}
	if math.Abs(metrics.RiskDegree-190494.0/507263.0) > 1e-9 {
		t.Errorf("risk = %.8f", metrics.RiskDegree)
	}
	if math.Abs(metrics.PnL-6480) > 0.01 || math.Abs(metrics.NetPnL-6448.16) > 0.01 {
		t.Errorf("pnl = %.2f net = %.2f", metrics.PnL, metrics.NetPnL)
	}
	if math.Abs(metrics.FeeRate-31.84/(6349.8*200)) > 1e-12 {
		t.Errorf("fee rate = %.12f", metrics.FeeRate)
	}
	if math.Abs(metrics.FeeMultiple-1.09) > 0.01 {
		t.Errorf("fee multiple = %.4f, want ~1.09", metrics.FeeMultiple)
	}
	if metrics.ExpiryDate != "2027-03-19" || metrics.TradingDaysToExpiry != 70 {
		t.Errorf("expiry = %s trading days = %d", metrics.ExpiryDate, metrics.TradingDaysToExpiry)
	}
	if metrics.LiquidationPrice <= 0 || metrics.RiskThresholdPrice <= 0 {
		t.Errorf("liquidation = %.2f threshold = %.2f", metrics.LiquidationPrice, metrics.RiskThresholdPrice)
	}
}

func TestCalculateWorksWithoutSpot(t *testing.T) {
	position := Position{
		ContractCode: "IC2703", Lots: 1, EntryPrice: 6349.8,
		EntryAt: "2026-12-01 10:38:22", AccountEquity: 507263,
		EquityPrice: 6382.2, EquityAt: "2026-12-01 14:40:00",
		MarginRate: 0.15, Fees: 31.84, RiskThreshold: 0.60,
	}
	now, _ := time.ParseInLocation("2006-01-02 15:04:05", "2026-12-03 14:40:00", time.FixedZone("CST", 8*3600))
	metrics, err := Calculate(position, client.Quote{Price: 6382.2}, client.Quote{}, now, 0)
	if err != nil {
		t.Fatal(err)
	}
	if metrics.Basis != 0 || metrics.AnnualizedDiscount != 0 {
		t.Errorf("basis = %f annualized = %f", metrics.Basis, metrics.AnnualizedDiscount)
	}
}

func TestCalculateUsesInitialEquityChain(t *testing.T) {
	position := Position{
		ContractCode: "IC2703", Lots: 1, EntryPrice: 6349.8, InitialEquity: 500935.76,
		EntryAt: "2026-12-01 10:38:22", AccountEquity: 507263, EquityPrice: 6382.2,
		EquityAt: "2026-12-01 14:40:00", MarginRate: 0.15, Fees: 31.84, RiskThreshold: 0.60,
	}
	now, _ := time.ParseInLocation("2006-01-02 15:04:05", "2026-12-04 15:10:00", time.FixedZone("CST", 8*3600))
	metrics, err := Calculate(position, client.Quote{Price: 6399.8}, client.Quote{Price: 6594.307}, now, 70)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(metrics.Equity-510903.92) > 0.01 {
		t.Errorf("equity = %.2f, want 510903.92", metrics.Equity)
	}
	if math.Abs(metrics.PnL-10000) > 0.01 || math.Abs(metrics.NetPnL-9968.16) > 0.01 {
		t.Errorf("pnl = %.2f net = %.2f", metrics.PnL, metrics.NetPnL)
	}
	if math.Abs(metrics.CumulativeReturnOnInitial-9968.16/500935.76) > 1e-9 {
		t.Errorf("cumulative return = %.8f", metrics.CumulativeReturnOnInitial)
	}
	if math.Abs(metrics.FeeToInitial-31.84/500935.76) > 1e-9 || math.Abs(metrics.FeeToMargin-31.84/190494) > 1e-9 {
		t.Errorf("fee ratios = %.8f / %.8f", metrics.FeeToInitial, metrics.FeeToMargin)
	}
}

func TestCalculateUsesPreviousSettlementMargin(t *testing.T) {
	position := Position{
		ContractCode: "IC2703", Lots: 1, EntryPrice: 6349.8, InitialEquity: 500935.76,
		EntryAt: "2026-12-01 10:38:22", AccountEquity: 507263, EquityPrice: 6382.2,
		EquityAt: "2026-12-01 14:40:00", MarginRate: 0.15, Fees: 31.84, RiskThreshold: 0.60,
	}
	now, _ := time.ParseInLocation("2006-01-02 15:04:05", "2026-12-04 17:19:00", time.FixedZone("CST", 8*3600))
	metrics, err := Calculate(position, client.Quote{Price: 6177}, client.Quote{}, now, 70, 6385.4)
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(metrics.Margin-191562) > 0.01 {
		t.Errorf("margin = %.2f, want 191562", metrics.Margin)
	}
	if math.Abs(metrics.Equity-466343.92) > 0.01 {
		t.Errorf("equity = %.2f, want 466343.92", metrics.Equity)
	}
	if math.Abs(metrics.RiskDegree-0.4108) > 0.0001 {
		t.Errorf("risk = %.6f, want 0.4108", metrics.RiskDegree)
	}
}
