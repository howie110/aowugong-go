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
	quote := client.EastmoneyQuote{Price: 6382.2}
	spot := client.EastmoneyQuote{Price: 6595.18}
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
	metrics, err := Calculate(position, client.EastmoneyQuote{Price: 6382.2}, client.EastmoneyQuote{}, now, 0)
	if err != nil {
		t.Fatal(err)
	}
	if metrics.Basis != 0 || metrics.AnnualizedDiscount != 0 {
		t.Errorf("basis = %f annualized = %f", metrics.Basis, metrics.AnnualizedDiscount)
	}
}
