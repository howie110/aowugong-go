package futures

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/howiedata/aowugong-go/internal/client"
	"github.com/howiedata/aowugong-go/internal/timezone"
)

const (
	csi500Code        = "000905"
	defaultBrokerName = "华联期货"
	defaultRiskTitle  = "持仓风险"
	riskAlertType     = "risk"
	rolloverAlert     = "rollover"
)

// Store 定义期货服务需要的持仓、快照、移仓和交易日历能力。
type Store interface {
	Active(ctx context.Context) (Position, error)
	MarkAlert(ctx context.Context, positionID int64, alertType, day string, now time.Time) (bool, error)
	IsTradingDay(ctx context.Context, date string) (bool, error)
	PreviousTradingDay(ctx context.Context, date string) (string, error)
	TradingDaysBetween(ctx context.Context, from, to string) (int, error)
	UpsertSnapshot(ctx context.Context, positionID int64, contractCode, tradeDate string, price, closePrice, closeMarginPrice, spot float64, metrics Metrics, now time.Time) error
	Snapshots(ctx context.Context, positionID int64, page, pageSize int) (SnapshotPage, error)
	Rolls(ctx context.Context, positionID int64) ([]Roll, error)
}

// QuoteSource 定义期货和指数行情读取能力。
type QuoteSource interface {
	FuturesQuote(ctx context.Context, contract string) (client.Quote, error)
	IndexQuote(ctx context.Context, code string) (client.Quote, error)
}

// SettlementSource 定义中金所结算价读取能力。
type SettlementSource interface {
	Settlement(ctx context.Context, contract, date string) (float64, error)
}

// Service 统一处理持仓保存、页面概览和每日提醒检查。
type Service struct {
	store       Store
	quotes      QuoteSource
	settlements SettlementSource
	now         func() time.Time
}

// NewService 创建期货业务服务。
// 输入：store 提供持久化，quotes 提供行情，now 是可测试时钟。
// 输出：返回可并发复用的服务。
// 副作用：无。
func NewService(store Store, quotes QuoteSource, settlements SettlementSource, now func() time.Time) *Service {
	// 1. 应用稳定时钟默认值。
	if now == nil {
		now = time.Now
	}
	return &Service{store: store, quotes: quotes, settlements: settlements, now: now}
}

// Overview 读取当前持仓并计算最新风险和收益。
// 输入：ctx 控制数据库和行情请求。
// 输出：没有持仓时返回空概览；行情失败时返回错误。
// 副作用：读取数据库并调用东方财富。
func (s *Service) Overview(ctx context.Context) (Overview, error) {
	// 1. 单账户只读取唯一启用持仓。
	position, err := s.store.Active(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return Overview{}, nil
	}
	if err != nil {
		return Overview{}, fmt.Errorf("读取期货持仓: %w", err)
	}
	return s.overviewForPosition(ctx, position)
}

// Refresh 读取最新行情并保存当日快照，返回与 Overview 相同的概览。
// 输入：ctx 控制数据库和行情请求。
// 输出：没有持仓时返回空概览；行情或快照写入失败时返回错误。
// 副作用：读取数据库、调用东方财富并写入 finance_futures_daily_snapshot。
func (s *Service) Refresh(ctx context.Context) (Overview, error) {
	// 1. 单账户只读取唯一启用持仓。
	position, err := s.store.Active(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return Overview{}, nil
	}
	if err != nil {
		return Overview{}, fmt.Errorf("读取期货持仓: %w", err)
	}
	overview, err := s.overviewForPosition(ctx, position)
	if err != nil {
		return Overview{}, err
	}
	if overview.Metrics == nil || overview.Quote == nil || !overview.SettlementReady {
		// 结算价未发布时只返回盘中估值，不落每日快照。
		return overview, nil
	}

	// 2. 每个交易日只保留一条快照，页面刷新和定时任务可重复执行。
	now := s.now().In(timezone.Shanghai)
	tradeDate := now.Format(time.DateOnly)
	if !overview.Quote.QuoteAt.IsZero() {
		tradeDate = overview.Quote.QuoteAt.In(timezone.Shanghai).Format(time.DateOnly)
	}
	spot := 0.0
	if overview.Spot != nil {
		spot = overview.Spot.Price
	}
	if err := s.store.UpsertSnapshot(ctx, position.ID, position.ContractCode, tradeDate,
		overview.Quote.Price, overview.ClosePrice, overview.CloseMarginPrice, spot, *overview.Metrics, now); err != nil {
		return Overview{}, fmt.Errorf("保存期货每日快照: %w", err)
	}
	return overview, nil
}

// Snapshots 分页读取每日风险与收益快照。
// 输入：ctx 控制查询，page 从 1 开始，pageSize 是每页条数。
// 输出：返回快照页；没有持仓时返回空页。
// 副作用：只读数据库。
func (s *Service) Snapshots(ctx context.Context, page, pageSize int) (SnapshotPage, error) {
	// 1. 没有持仓时返回空页，保持接口稳定。
	position, err := s.store.Active(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return SnapshotPage{Items: []Snapshot{}, Page: page, PageSize: pageSize}, nil
	}
	if err != nil {
		return SnapshotPage{}, fmt.Errorf("读取期货持仓: %w", err)
	}
	result, err := s.store.Snapshots(ctx, position.ID, page, pageSize)
	if err != nil {
		return SnapshotPage{}, err
	}
	s.enrichSnapshots(position, result.Items)
	return result, nil
}

// enrichSnapshots 用快照保存的收盘价和上一结算价补算收盘口径风险。
// 输入：position 是当前持仓，items 是数据库快照。
// 输出：无；缺少收盘数据的旧记录保持零值。
// 副作用：无，只修改内存结果。
func (s *Service) enrichSnapshots(position Position, items []Snapshot) {
	// 1. 收盘口径固定使用收盘价和上一交易日结算价。
	for index := range items {
		item := &items[index]
		if item.ClosePrice <= 0 || item.CloseMarginPrice <= 0 {
			continue
		}
		quote := client.Quote{Price: item.ClosePrice}
		metrics, err := Calculate(position, quote, client.Quote{}, s.now(), item.TradingDaysToExpiry, item.CloseMarginPrice)
		if err != nil {
			continue
		}
		item.CloseMargin = metrics.Margin
		item.CloseEquity = metrics.Equity
		item.CloseRiskDegree = metrics.RiskDegree
	}
}

// Rolls 返回历史移仓记录和当前持仓的未来移仓计划。
// 输入：ctx 控制查询。
// 输出：返回按计划/执行时间排列的移仓行；没有持仓时返回空列表。
// 副作用：只读数据库。
func (s *Service) Rolls(ctx context.Context) ([]Roll, error) {
	// 1. 没有持仓时不生成未来计划。
	position, err := s.store.Active(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return []Roll{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("读取期货持仓: %w", err)
	}
	history, err := s.store.Rolls(ctx, position.ID)
	if err != nil {
		return nil, err
	}

	// 2. 按“开仓 → 持有 → 未来移仓”的顺序构建可推导的权益链。
	next, err := NextContract(position.ContractCode)
	if err != nil {
		return nil, err
	}
	expiry, err := ContractExpiry(position.ContractCode)
	if err != nil {
		return nil, err
	}
	tradingDays, _ := s.tradingDaysToExpiry(ctx, position, s.now())
	fromQuote, fromErr := s.quotes.FuturesQuote(ctx, position.ContractCode)
	toQuote, toErr := s.quotes.FuturesQuote(ctx, next)
	fromPrice, toPrice := 0.0, 0.0
	if fromErr == nil {
		fromPrice = fromQuote.Price
	}
	if toErr == nil {
		toPrice = toQuote.Price
	}
	initialEquity := position.InitialEquity
	if initialEquity <= 0 {
		initialEquity = position.AccountEquity
	}
	multiplier, _ := ContractMultiplier(position.ContractCode)
	feeBase := position.EntryPrice * multiplier * float64(position.Lots)
	exchangeFeePerSide := feeBase * exchangeFeeRate
	fixedFeePerSide := position.Fees - exchangeFeePerSide
	if fixedFeePerSide < 0 {
		fixedFeePerSide = 0
	}
	afterFeeEquity := initialEquity - position.Fees

	var currentMetrics *Metrics
	if fromErr == nil {
		marginReference := s.now()
		if !fromQuote.QuoteAt.IsZero() {
			marginReference = fromQuote.QuoteAt
		}
		marginPrice, sameDaySettlement := s.marginPrice(ctx, position, marginReference)
		valuationQuote := fromQuote
		if sameDaySettlement {
			valuationQuote.Price = marginPrice
		}
		if calculated, err := Calculate(position, valuationQuote, client.Quote{}, s.now(), tradingDays, marginPrice); err == nil {
			currentMetrics = &calculated
		}
	}
	currentEquity := position.AccountEquity
	if currentMetrics != nil {
		currentEquity = currentMetrics.Equity
	} else if initialEquity > 0 {
		currentEquity = afterFeeEquity
	}
	currentDate := s.now().In(timezone.Shanghai).Format(time.DateOnly)
	if fromErr == nil && !fromQuote.QuoteAt.IsZero() {
		currentDate = fromQuote.QuoteAt.In(timezone.Shanghai).Format(time.DateOnly)
	}

	rows := make([]Roll, 0, 3)
	if len(history) == 0 {
		entryAt, err := ParseEntryTime(position.EntryAt)
		if err != nil {
			return nil, err
		}
		rows = append(rows, Roll{
			Lots: position.Lots, FromContract: "-", ToContract: position.ContractCode,
			ExecutedDate: entryAt.Format(time.DateOnly), ToPrice: position.EntryPrice,
			Fees: position.Fees, ExchangeFee: exchangeFeePerSide, FixedFee: fixedFeePerSide,
			OpeningEquity: initialEquity, ClosingEquity: afterFeeEquity, Equity: afterFeeEquity,
			Status: "open", Note: "初始开仓",
		})
	} else {
		for index := range history {
			history[index].Lots = position.Lots
		}
		rows = append(rows, history...)
	}

	if currentMetrics != nil {
		rows = append(rows, Roll{
			Lots: position.Lots, FromContract: position.ContractCode, ToContract: position.ContractCode,
			ExecutedDate: currentDate, FromPrice: position.EntryPrice, ToPrice: fromPrice,
			Spread: fromPrice - position.EntryPrice, OpeningEquity: afterFeeEquity, ClosingEquity: currentEquity,
			Equity: currentEquity, PriceChange: fromPrice - position.EntryPrice,
			PnL: currentMetrics.PnL, NetPnL: currentMetrics.NetPnL, ReturnOnMargin: currentMetrics.ReturnOnMargin,
			Status: "holding", Note: "最新收盘",
		})
	}

	futureExchangeFee := exchangeFeePerSide * 2
	futureFixedFee := fixedFeePerSide * 2
	futureFees := futureExchangeFee + futureFixedFee
	rows = append(rows, Roll{
		Lots: position.Lots, FromContract: position.ContractCode, ToContract: next,
		PlannedDate: expiry.Format(time.DateOnly), FromPrice: fromPrice, ToPrice: toPrice,
		Spread: toPrice - fromPrice, Fees: futureFees, ExchangeFee: futureExchangeFee, FixedFee: futureFixedFee,
		OpeningEquity: currentEquity, ClosingEquity: currentEquity - futureFees, Equity: currentEquity - futureFees,
		PriceChange: toPrice - fromPrice, Status: "planned",
		Note: fmt.Sprintf("剩余 %d 个交易日，准备窗口 %d 个交易日", tradingDays, position.RolloverTradingDays),
	})
	return rows, nil
}

// CheckRisk 检查风险度是否达到阈值，并生成当天首次提醒。
// 输入：ctx 控制数据库和行情请求。
// 输出：返回检查摘要和可选提醒；行情或数据库失败时返回错误。
// 副作用：读取数据库、调用东方财富并写入提醒状态。
func (s *Service) CheckRisk(ctx context.Context) (CheckResult, error) {
	// 1. 非交易日不读取行情，也不发送提醒。
	now := s.now().In(timezone.Shanghai)
	trading, err := s.store.IsTradingDay(ctx, now.Format(time.DateOnly))
	if err != nil {
		return CheckResult{}, fmt.Errorf("判断交易日: %w", err)
	}
	if !trading {
		return CheckResult{Message: "今天不是交易日"}, nil
	}

	// 2. 刷新行情并记录当日快照；没有持仓时不发送提醒。
	overview, err := s.Refresh(ctx)
	if err != nil {
		return CheckResult{}, err
	}
	if overview.Position == nil {
		return CheckResult{Message: "当前没有期货持仓"}, nil
	}
	position := *overview.Position
	if overview.QuoteError != "" {
		return CheckResult{}, fmt.Errorf("读取期货行情: %s", overview.QuoteError)
	}
	metrics := overview.Metrics
	if metrics == nil {
		return CheckResult{}, fmt.Errorf("期货风险指标为空")
	}
	if metrics.RiskDegree < position.RiskThreshold {
		return CheckResult{Message: fmt.Sprintf("风险度 %.2f%% 未达到阈值 %.2f%%",
			metrics.RiskDegree*100, position.RiskThreshold*100)}, nil
	}

	// 3. 同一持仓同一天只发送一次，避免重复检查刷屏。
	marked, err := s.store.MarkAlert(ctx, position.ID, riskAlertType, now.Format(time.DateOnly), now)
	if err != nil {
		return CheckResult{}, fmt.Errorf("标记期货风险提醒: %w", err)
	}
	if !marked {
		return CheckResult{Message: "今天已经发送过期货风险提醒"}, nil
	}
	return CheckResult{
		Message: fmt.Sprintf("风险度 %.2f%% 已达到阈值 %.2f%%", metrics.RiskDegree*100, position.RiskThreshold*100),
		Alert: &Alert{
			Title: []string{"监控", defaultRiskTitle},
			Body: fmt.Sprintf("合约：%s 多 %d 手\n现价：%.2f\n开仓价：%.2f\n浮动盈亏：%+.2f\n动态权益：%.2f\n风险度：%.2f%%（阈值 %.2f%%）",
				position.ContractCode, position.Lots, overview.Quote.Price, position.EntryPrice,
				metrics.PnL, metrics.Equity, metrics.RiskDegree*100, position.RiskThreshold*100),
		},
	}, nil
}

// CheckRollover 检查是否进入移仓准备窗口，并生成当天首次提醒。
// 输入：ctx 控制数据库查询。
// 输出：返回检查摘要和可选提醒；数据库失败时返回错误。
// 副作用：读取数据库并写入提醒状态。
func (s *Service) CheckRollover(ctx context.Context) (CheckResult, error) {
	// 1. 非交易日不检查移仓窗口。
	now := s.now().In(timezone.Shanghai)
	trading, err := s.store.IsTradingDay(ctx, now.Format(time.DateOnly))
	if err != nil {
		return CheckResult{}, fmt.Errorf("判断交易日: %w", err)
	}
	if !trading {
		return CheckResult{Message: "今天不是交易日"}, nil
	}

	// 2. 没有持仓时不发送任何提醒。
	position, err := s.store.Active(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return CheckResult{Message: "当前没有期货持仓"}, nil
	}
	if err != nil {
		return CheckResult{}, fmt.Errorf("读取期货持仓: %w", err)
	}
	tradingDays, err := s.tradingDaysToExpiry(ctx, position, s.now())
	if err != nil {
		return CheckResult{}, err
	}
	if tradingDays > position.RolloverTradingDays {
		return CheckResult{Message: fmt.Sprintf("距离最后交易日还有 %d 个交易日，未进入 %d 日提醒窗口",
			tradingDays, position.RolloverTradingDays)}, nil
	}

	// 2. 同一持仓同一天只发送一次。
	marked, err := s.store.MarkAlert(ctx, position.ID, rolloverAlert, now.Format(time.DateOnly), now)
	if err != nil {
		return CheckResult{}, fmt.Errorf("标记期货移仓提醒: %w", err)
	}
	if !marked {
		return CheckResult{Message: "今天已经发送过期货移仓提醒"}, nil
	}
	expiry, _ := ContractExpiry(position.ContractCode)
	return CheckResult{
		Message: fmt.Sprintf("距离最后交易日 %d 个交易日，已进入 %d 日提醒窗口", tradingDays, position.RolloverTradingDays),
		Alert: &Alert{
			Title: []string{"监控", "移仓提醒"},
			Body: fmt.Sprintf("合约：%s\n最后交易日：%s\n剩余交易日：%d\n移仓准备：%d 个交易日",
				position.ContractCode, expiry.Format("2006-01-02"), tradingDays, position.RolloverTradingDays),
		},
	}, nil
}

func (s *Service) overviewForPosition(ctx context.Context, position Position) (Overview, error) {
	// 0. 费率只依赖持仓参数，即使行情失败也返回。
	feeRate, feeMultiple, feeFixed := feeStats(position)

	// 1. 期货行情是风险计算的必需数据；行情失败时保留持仓，让页面可以显式提示。
	quote, err := s.quotes.FuturesQuote(ctx, position.ContractCode)
	if err != nil {
		return Overview{Position: &position, BrokerName: defaultBrokerName, FeeRate: feeRate, FeeMultiple: feeMultiple, FeeFixed: feeFixed, QuoteError: err.Error()}, nil
	}

	// 2. 页面不再展示基差，风险计算只使用 IC 估值价。
	overview := Overview{Position: &position, BrokerName: defaultBrokerName, FeeRate: feeRate, FeeMultiple: feeMultiple, FeeFixed: feeFixed}

	// 3. 交易日历失败时按工作日估算，不阻断风险结果。
	now := s.now().In(timezone.Shanghai)
	tradingDays, err := s.tradingDaysToExpiry(ctx, position, now)
	if err != nil {
		tradingDays = 0
	}
	marginReference := now
	if !quote.QuoteAt.IsZero() {
		marginReference = quote.QuoteAt
	}
	sameDaySettlement, settlementReady, previousSettlement := s.settlementPrices(ctx, position, marginReference)
	marginPrice := previousSettlement
	valuationQuote := quote
	if settlementReady {
		marginPrice = sameDaySettlement
		valuationQuote.Price = sameDaySettlement
	}
	metrics, err := Calculate(position, valuationQuote, client.Quote{}, now, tradingDays, marginPrice)
	if err != nil {
		return Overview{}, fmt.Errorf("计算期货风险: %w", err)
	}
	overview.Quote = &valuationQuote
	overview.ClosePrice = quote.Price
	overview.CloseMarginPrice = previousSettlement
	overview.SettlementReady = settlementReady
	overview.Metrics = &metrics
	return overview, nil
}

func (s *Service) marginPrice(ctx context.Context, position Position, reference time.Time) (float64, bool) {
	// 1. 结算后优先用行情当日结算价；当日结算未发布时回退上一交易日结算价。
	sameDay, ready, previous := s.settlementPrices(ctx, position, reference)
	if ready {
		return sameDay, true
	}
	return previous, false
}

func (s *Service) settlementPrices(ctx context.Context, position Position, reference time.Time) (float64, bool, float64) {
	// 1. 同时读取当日结算价和上一交易日结算价，供结算口径与收盘口径使用。
	if s.settlements == nil {
		return position.EntryPrice, false, position.EntryPrice
	}
	date := reference.In(timezone.Shanghai).Format(time.DateOnly)
	sameDay := 0.0
	ready := false
	if price, err := s.settlements.Settlement(ctx, position.ContractCode, date); err == nil && price > 0 {
		sameDay, ready = price, true
	}
	previous := 0.0
	if previousDate, err := s.store.PreviousTradingDay(ctx, date); err == nil && previousDate != "" {
		if price, err := s.settlements.Settlement(ctx, position.ContractCode, previousDate); err == nil && price > 0 {
			previous = price
		}
	}
	if previous <= 0 {
		previous = position.EntryPrice
	}
	return sameDay, ready, previous
}

func (s *Service) tradingDaysToExpiry(ctx context.Context, position Position, now time.Time) (int, error) {
	// 1. 从今天起算到合约最后交易日，开始日不计。
	expiry, err := ContractExpiry(position.ContractCode)
	if err != nil {
		return 0, err
	}
	from := now.In(timezone.Shanghai).Format(time.DateOnly)
	to := expiry.Format(time.DateOnly)
	if to <= from {
		return 0, nil
	}
	days, err := s.store.TradingDaysBetween(ctx, from, to)
	if err != nil {
		return 0, fmt.Errorf("计算剩余交易日: %w", err)
	}
	return days, nil
}
