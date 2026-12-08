// Package futures 提供股指期货持仓、行情和保证金风险计算。
package futures

import (
	"fmt"
	"strings"
	"time"

	"github.com/howiedata/aowugong-go/internal/client"
	"github.com/howiedata/aowugong-go/internal/timezone"
)

// Position 描述单账户当前持有的股指期货头寸及风险参数。
type Position struct {
	ID                  int64   `json:"id"`
	ContractCode        string  `json:"contract_code"`
	Lots                int     `json:"lots"`
	EntryPrice          float64 `json:"entry_price"`
	EntryAt             string  `json:"entry_at"`
	AccountEquity       float64 `json:"account_equity"`
	InitialEquity       float64 `json:"initial_equity"`
	EquityPrice         float64 `json:"equity_price"`
	EquityAt            string  `json:"equity_at"`
	MarginRate          float64 `json:"margin_rate"`
	Fees                float64 `json:"fees"`
	RiskThreshold       float64 `json:"risk_threshold"`
	RolloverTradingDays int     `json:"rollover_trading_days"`
	CreatedAt           string  `json:"created_at,omitempty"`
	UpdatedAt           string  `json:"updated_at,omitempty"`
}

// Metrics 描述页面和每日任务共用的风险与收益结果。
type Metrics struct {
	Multiplier                float64 `json:"multiplier"`
	Notional                  float64 `json:"notional"`
	MarginPrice               float64 `json:"margin_price"`
	Margin                    float64 `json:"margin"`
	Equity                    float64 `json:"equity"`
	Available                 float64 `json:"available"`
	RiskDegree                float64 `json:"risk_degree"`
	RiskThreshold             float64 `json:"risk_threshold"`
	RiskThresholdPrice        float64 `json:"risk_threshold_price"`
	LiquidationPrice          float64 `json:"liquidation_price"`
	PnL                       float64 `json:"pnl"`
	NetPnL                    float64 `json:"net_pnl"`
	ReturnOnMargin            float64 `json:"return_on_margin"`
	FeeRate                   float64 `json:"fee_rate"`
	FeeMultiple               float64 `json:"fee_multiple"`
	FeeFixed                  float64 `json:"fee_fixed"`
	AnnualizedReturn          float64 `json:"annualized_return"`
	CumulativeReturnOnInitial float64 `json:"cumulative_return_on_initial"`
	AnnualizedReturnOnInitial float64 `json:"annualized_return_on_initial"`
	FeeToInitial              float64 `json:"fee_to_initial"`
	FeeToMargin               float64 `json:"fee_to_margin"`
	HoldingDays               int     `json:"holding_days"`
	ExpiryDate                string  `json:"expiry_date"`
	DaysToExpiry              int     `json:"days_to_expiry"`
	TradingDaysToExpiry       int     `json:"trading_days_to_expiry"`
	Basis                     float64 `json:"basis"`
	BasisRate                 float64 `json:"basis_rate"`
	AnnualizedDiscount        float64 `json:"annualized_discount"`
}

// Overview 描述页面一次性读取的持仓、行情和计算结果。
type Overview struct {
	Position         *Position     `json:"position,omitempty"`
	BrokerName       string        `json:"broker_name,omitempty"`
	FeeRate          float64       `json:"fee_rate"`
	FeeMultiple      float64       `json:"fee_multiple"`
	FeeFixed         float64       `json:"fee_fixed"`
	Quote            *client.Quote `json:"quote,omitempty"`
	Spot             *client.Quote `json:"spot,omitempty"`
	SpotError        string        `json:"spot_error,omitempty"`
	QuoteError       string        `json:"quote_error,omitempty"`
	ClosePrice       float64       `json:"close_price"`
	CloseMarginPrice float64       `json:"close_margin_price"`
	SettlementReady  bool          `json:"settlement_ready"`
	Metrics          *Metrics      `json:"metrics,omitempty"`
}

// Snapshot 描述某个交易日保存的风险和收益结果。
type Snapshot struct {
	ID                  int64   `json:"id"`
	TradeDate           string  `json:"trade_date"`
	ContractCode        string  `json:"contract_code"`
	Price               float64 `json:"price"`
	ClosePrice          float64 `json:"close_price"`
	Spot                float64 `json:"spot"`
	Basis               float64 `json:"basis"`
	AnnualizedDiscount  float64 `json:"annualized_discount"`
	MarginPrice         float64 `json:"margin_price"`
	CloseMarginPrice    float64 `json:"close_margin_price"`
	Margin              float64 `json:"margin"`
	CloseMargin         float64 `json:"close_margin"`
	Equity              float64 `json:"equity"`
	CloseEquity         float64 `json:"close_equity"`
	Available           float64 `json:"available"`
	RiskDegree          float64 `json:"risk_degree"`
	CloseRiskDegree     float64 `json:"close_risk_degree"`
	PnL                 float64 `json:"pnl"`
	NetPnL              float64 `json:"net_pnl"`
	ReturnOnMargin      float64 `json:"return_on_margin"`
	HoldingDays         int     `json:"holding_days"`
	TradingDaysToExpiry int     `json:"trading_days_to_expiry"`
}

// SnapshotPage 描述每日快照的分页结果。
type SnapshotPage struct {
	Items    []Snapshot `json:"items"`
	Total    int        `json:"total"`
	Page     int        `json:"page"`
	PageSize int        `json:"page_size"`
}

// Roll 描述一次历史移仓或当前持仓的未来移仓计划。
type Roll struct {
	ID             int64   `json:"id"`
	Lots           int     `json:"lots"`
	FromContract   string  `json:"from_contract"`
	ToContract     string  `json:"to_contract"`
	PlannedDate    string  `json:"planned_date,omitempty"`
	ExecutedDate   string  `json:"executed_date,omitempty"`
	FromPrice      float64 `json:"from_price"`
	ToPrice        float64 `json:"to_price"`
	Spread         float64 `json:"spread"`
	Fees           float64 `json:"fees"`
	ExchangeFee    float64 `json:"exchange_fee"`
	FixedFee       float64 `json:"fixed_fee"`
	OpeningEquity  float64 `json:"opening_equity"`
	ClosingEquity  float64 `json:"closing_equity"`
	PriceChange    float64 `json:"price_change"`
	Equity         float64 `json:"equity"`
	PnL            float64 `json:"pnl"`
	NetPnL         float64 `json:"net_pnl"`
	ReturnOnMargin float64 `json:"return_on_margin"`
	Status         string  `json:"status"`
	Note           string  `json:"note,omitempty"`
}

// Alert 描述一次需要发送的微信提醒。
type Alert struct {
	Title []string
	Body  string
}

// CheckResult 描述每日风险或移仓检查的结果。
type CheckResult struct {
	Message string
	Alert   *Alert
}

// ParseEntryTime 解析页面提交的开仓和权益时间。
func ParseEntryTime(value string) (time.Time, error) {
	value = strings.TrimSpace(value)
	layouts := []string{
		time.RFC3339,
		"2006-01-02T15:04",
		"2006-01-02 15:04:05",
		"2006-01-02 15:04",
		"2006-01-02",
	}
	for _, layout := range layouts {
		if parsed, err := time.ParseInLocation(layout, value, timezone.Shanghai); err == nil {
			return parsed, nil
		}
	}
	return time.Time{}, fmt.Errorf("时间格式无效: %s", value)
}
