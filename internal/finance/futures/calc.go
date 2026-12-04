package futures

import (
	"fmt"
	"time"

	"github.com/howiedata/aowugong-go/internal/client"
)

// exchangeFeeRate 是中金所股指期货开仓/平昨参考费率（0.23‱）。
const exchangeFeeRate = 0.000023

// Calculate 按持仓、最新行情和现货计算保证金风险及收益指标。
// 输入：position 是持仓参数，quote 是期货行情，spot 是中证500现货，now 是计算时点。
// 输出：返回页面和提醒共用的指标；持仓或行情无效时返回错误。
// 副作用：无，只做纯计算。
func Calculate(position Position, quote client.Quote, spot client.Quote, now time.Time, tradingDaysToExpiry int, marginPrices ...float64) (Metrics, error) {
	// 1. 校验合约和价格，避免把无效行情算成零风险。
	multiplier, err := ContractMultiplier(position.ContractCode)
	if err != nil {
		return Metrics{}, err
	}
	if position.Lots <= 0 || position.EntryPrice <= 0 || position.AccountEquity <= 0 ||
		position.EquityPrice <= 0 || quote.Price <= 0 {
		return Metrics{}, fmt.Errorf("持仓或行情参数无效")
	}
	if position.MarginRate <= 0 || position.MarginRate >= 1 {
		return Metrics{}, fmt.Errorf("保证金率必须在 0 到 1 之间")
	}
	if position.RiskThreshold <= 0 || position.RiskThreshold >= 1 {
		return Metrics{}, fmt.Errorf("风险阈值必须在 0 到 1 之间")
	}

	// 2. 计算名义价值、保证金、动态权益和风险度。
	units := float64(position.Lots)
	notional := quote.Price * multiplier * units
	marginPrice := position.EntryPrice
	if len(marginPrices) > 0 && marginPrices[0] > 0 {
		marginPrice = marginPrices[0]
	}
	margin := marginPrice * multiplier * units * position.MarginRate
	baseEquity := position.InitialEquity
	basePrice := position.EntryPrice
	if baseEquity > 0 {
		// 初始资金是开仓前权益，先扣开仓手续费再叠加浮动盈亏。
		baseEquity -= position.Fees
	} else {
		// 兼容没有初始资金的旧记录，退回开仓日权益快照。
		baseEquity = position.AccountEquity
		basePrice = position.EquityPrice
	}
	equity := baseEquity + (quote.Price-basePrice)*multiplier*units
	if equity <= 0 {
		return Metrics{}, fmt.Errorf("动态权益小于等于零")
	}
	riskDegree := margin / equity
	available := equity - margin

	// 3. 计算净盈亏、持有时间和基差收益。
	pnl := (quote.Price - position.EntryPrice) * multiplier * units
	netPnL := pnl - position.Fees
	returnOnMargin := 0.0
	if margin > 0 {
		returnOnMargin = netPnL / margin
	}
	feeRate, feeMultiple, feeFixed := feeStats(position)
	entryAt, err := ParseEntryTime(position.EntryAt)
	if err != nil {
		return Metrics{}, err
	}
	holdingDays := CalendarDaysBetween(entryAt, now)
	if holdingDays < 0 {
		holdingDays = 0
	}
	annualizedReturn := 0.0
	if holdingDays > 0 && margin > 0 {
		annualizedReturn = returnOnMargin * 365 / float64(holdingDays)
	}
	initialForReturn := position.InitialEquity
	if initialForReturn <= 0 {
		initialForReturn = position.AccountEquity
	}
	cumulativeReturnOnInitial := 0.0
	annualizedReturnOnInitial := 0.0
	feeToInitial := 0.0
	if initialForReturn > 0 {
		cumulativeReturnOnInitial = netPnL / initialForReturn
		feeToInitial = position.Fees / initialForReturn
		if holdingDays > 0 {
			annualizedReturnOnInitial = cumulativeReturnOnInitial * 365 / float64(holdingDays)
		}
	}
	feeToMargin := 0.0
	if margin > 0 {
		feeToMargin = position.Fees / margin
	}
	expiry, err := ContractExpiry(position.ContractCode)
	if err != nil {
		return Metrics{}, err
	}
	daysToExpiry := CalendarDaysBetween(now, expiry)
	if daysToExpiry < 0 {
		daysToExpiry = 0
	}
	if tradingDaysToExpiry < 0 {
		tradingDaysToExpiry = 0
	}
	basis := 0.0
	basisRate := 0.0
	annualizedDiscount := 0.0
	if spot.Price > 0 {
		basis = quote.Price - spot.Price
		basisRate = basis / spot.Price
		if daysToExpiry > 0 {
			annualizedDiscount = (spot.Price - quote.Price) / spot.Price * 365 / float64(daysToExpiry)
		}
	}

	// 4. 估算强平价和风险阈值对应价格。
	liquidationPrice := 0.0
	if denominator := multiplier * units * (1 - position.MarginRate); denominator > 0 {
		liquidationPrice = basePrice + (marginPrice*multiplier*units*position.MarginRate-baseEquity)/(multiplier*units)
	}
	riskThresholdPrice := 0.0
	if denominator := multiplier * units * (position.MarginRate - position.RiskThreshold); denominator != 0 {
		riskThresholdPrice = basePrice + (marginPrice*multiplier*units*position.MarginRate/position.RiskThreshold-baseEquity)/(multiplier*units)
	}

	return Metrics{
		Multiplier:                multiplier,
		Notional:                  notional,
		MarginPrice:               marginPrice,
		Margin:                    margin,
		Equity:                    equity,
		Available:                 available,
		RiskDegree:                riskDegree,
		RiskThreshold:             position.RiskThreshold,
		RiskThresholdPrice:        riskThresholdPrice,
		LiquidationPrice:          liquidationPrice,
		PnL:                       pnl,
		NetPnL:                    netPnL,
		ReturnOnMargin:            returnOnMargin,
		FeeRate:                   feeRate,
		FeeMultiple:               feeMultiple,
		FeeFixed:                  feeFixed,
		AnnualizedReturn:          annualizedReturn,
		CumulativeReturnOnInitial: cumulativeReturnOnInitial,
		AnnualizedReturnOnInitial: annualizedReturnOnInitial,
		FeeToInitial:              feeToInitial,
		FeeToMargin:               feeToMargin,
		HoldingDays:               holdingDays,
		ExpiryDate:                expiry.Format("2006-01-02"),
		DaysToExpiry:              daysToExpiry,
		TradingDaysToExpiry:       tradingDaysToExpiry,
		Basis:                     basis,
		BasisRate:                 basisRate,
		AnnualizedDiscount:        annualizedDiscount,
	}, nil
}

func feeStats(position Position) (float64, float64, float64) {
	// 1. 以开仓名义价值反推实际费率，再换算为交易所费率的倍数。
	multiplier, err := ContractMultiplier(position.ContractCode)
	if err != nil || position.EntryPrice <= 0 || position.Lots <= 0 {
		return 0, 0, 0
	}
	base := position.EntryPrice * multiplier * float64(position.Lots)
	if base <= 0 {
		return 0, 0, 0
	}
	rate := position.Fees / base
	multiple := 0.0
	if exchangeFeeRate > 0 {
		multiple = rate / exchangeFeeRate
	}
	fixed := position.Fees - base*exchangeFeeRate
	if fixed < 0 {
		fixed = 0
	}
	return rate, multiple, fixed
}
