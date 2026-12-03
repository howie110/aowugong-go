package futures

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/howiedata/aowugong-go/internal/client"
	"github.com/howiedata/aowugong-go/internal/timezone"
)

const (
	csi500Code       = "000905"
	defaultRiskTitle = "持仓风险"
	riskAlertType    = "risk"
	rolloverAlert    = "rollover"
)

// Store 定义期货服务需要的持仓、提醒和交易日历能力。
type Store interface {
	Active(ctx context.Context) (Position, error)
	UpsertActive(ctx context.Context, input Input, now time.Time) (Position, error)
	MarkAlert(ctx context.Context, positionID int64, alertType, day string, now time.Time) (bool, error)
	IsTradingDay(ctx context.Context, date string) (bool, error)
	TradingDaysBetween(ctx context.Context, from, to string) (int, error)
}

// QuoteSource 定义期货和指数行情读取能力。
type QuoteSource interface {
	FuturesQuote(ctx context.Context, contract string) (client.EastmoneyQuote, error)
	IndexQuote(ctx context.Context, code string) (client.EastmoneyQuote, error)
}

// Service 统一处理持仓保存、页面概览和每日提醒检查。
type Service struct {
	store  Store
	quotes QuoteSource
	now    func() time.Time
}

// NewService 创建期货业务服务。
// 输入：store 提供持久化，quotes 提供行情，now 是可测试时钟。
// 输出：返回可并发复用的服务。
// 副作用：无。
func NewService(store Store, quotes QuoteSource, now func() time.Time) *Service {
	// 1. 应用稳定时钟默认值。
	if now == nil {
		now = time.Now
	}
	return &Service{store: store, quotes: quotes, now: now}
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

// SavePosition 校验并保存当前持仓，再返回最新概览。
// 输入：ctx 控制数据库和行情请求，input 是页面参数。
// 输出：保存成功返回概览；参数、数据库或行情失败时返回错误。
// 副作用：写入数据库并调用东方财富。
func (s *Service) SavePosition(ctx context.Context, input Input, entryAt, equityAt string) (Overview, error) {
	// 1. 规范化并校验页面参数后更新唯一启用持仓。
	normalized, err := normalizeInput(input, entryAt, equityAt, s.now())
	if err != nil {
		return Overview{}, err
	}
	position, err := s.store.UpsertActive(ctx, normalized, s.now())
	if err != nil {
		return Overview{}, fmt.Errorf("保存期货持仓: %w", err)
	}
	return s.overviewForPosition(ctx, position)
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

	// 2. 没有持仓时不发送任何提醒。
	position, err := s.store.Active(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return CheckResult{Message: "当前没有期货持仓"}, nil
	}
	if err != nil {
		return CheckResult{}, fmt.Errorf("读取期货持仓: %w", err)
	}
	overview, err := s.overviewForPosition(ctx, position)
	if err != nil {
		return CheckResult{}, err
	}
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

	// 2. 同一持仓同一天只发送一次，避免重复检查刷屏。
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
	// 1. 期货行情是风险计算的必需数据；行情失败时保留持仓，让页面可以显式提示。
	quote, err := s.quotes.FuturesQuote(ctx, position.ContractCode)
	if err != nil {
		return Overview{Position: &position, QuoteError: err.Error()}, nil
	}

	// 2. 中证500只用于基差和贴水展示，失败时保留风险计算结果。
	spot, spotErr := s.quotes.IndexQuote(ctx, csi500Code)
	var spotValue client.EastmoneyQuote
	overview := Overview{Position: &position, Quote: &quote}
	if spotErr != nil {
		overview.SpotError = spotErr.Error()
	} else {
		spotValue = spot
		overview.Spot = &spot
	}

	// 3. 交易日历失败时按工作日估算，不阻断风险结果。
	now := s.now().In(timezone.Shanghai)
	tradingDays, err := s.tradingDaysToExpiry(ctx, position, now)
	if err != nil {
		tradingDays = 0
	}
	metrics, err := Calculate(position, quote, spotValue, now, tradingDays)
	if err != nil {
		return Overview{}, fmt.Errorf("计算期货风险: %w", err)
	}
	overview.Metrics = &metrics
	return overview, nil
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

func normalizeInput(input Input, entryAt, equityAt string, now time.Time) (Input, error) {
	// 1. 合约、手数和价格必须满足当前业务范围。
	input.ContractCode = strings.ToUpper(strings.TrimSpace(input.ContractCode))
	if _, err := ContractMultiplier(input.ContractCode); err != nil {
		return Input{}, err
	}
	if input.Lots < 1 || input.Lots > 100 {
		return Input{}, fmt.Errorf("手数必须在 1 到 100 之间")
	}
	if input.EntryPrice <= 0 || input.AccountEquity <= 0 || input.EquityPrice <= 0 {
		return Input{}, fmt.Errorf("开仓价、账户权益和权益基准价必须大于零")
	}
	if input.MarginRate <= 0 || input.MarginRate >= 1 {
		return Input{}, fmt.Errorf("保证金率必须在 0 到 1 之间")
	}
	if input.RiskThreshold <= 0 || input.RiskThreshold >= 1 {
		return Input{}, fmt.Errorf("风险阈值必须在 0 到 1 之间")
	}
	if input.RolloverTradingDays < 0 || input.RolloverTradingDays > 250 {
		return Input{}, fmt.Errorf("移仓准备日数必须在 0 到 250 之间")
	}
	if input.Fees < 0 {
		return Input{}, fmt.Errorf("手续费不能为负数")
	}

	// 2. 统一保存为上海时区的秒级文本，避免页面时区差异。
	if strings.TrimSpace(entryAt) == "" {
		entryAt = input.EntryAt
	}
	entryTime, err := ParseEntryTime(entryAt)
	if err != nil {
		return Input{}, fmt.Errorf("开仓时间: %w", err)
	}
	if strings.TrimSpace(equityAt) == "" {
		equityAt = input.EquityAt
	}
	if strings.TrimSpace(equityAt) == "" {
		equityAt = now.Format("2006-01-02 15:04:05")
	}
	equityTime, err := ParseEntryTime(equityAt)
	if err != nil {
		return Input{}, fmt.Errorf("权益时间: %w", err)
	}
	input.EntryAt = entryTime.In(timezone.Shanghai).Format("2006-01-02 15:04:05")
	input.EquityAt = equityTime.In(timezone.Shanghai).Format("2006-01-02 15:04:05")
	return input, nil
}
