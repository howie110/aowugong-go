package futures

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/howiedata/aowugong-go/internal/timezone"
)

var contractPattern = regexp.MustCompile(`^(IC|IF|IH|IM)\d{4}$`)

// ContractMultiplier 返回中金所股指期货合约乘数。
// 输入：contract 形如 IC2703。
// 输出：返回每点金额；未知合约返回错误。
// 副作用：无。
func ContractMultiplier(contract string) (float64, error) {
	// 1. 只接受当前业务支持的中金所股指期货代码。
	contract = strings.ToUpper(strings.TrimSpace(contract))
	if !contractPattern.MatchString(contract) {
		return 0, fmt.Errorf("合约代码无效: %s", contract)
	}
	switch contract[:2] {
	case "IC", "IM":
		return 200, nil
	case "IF", "IH":
		return 300, nil
	default:
		return 0, fmt.Errorf("不支持的合约: %s", contract)
	}
}

// ContractExpiry 计算股指期货最后交易日，默认取合约月第三个星期五。
// 输入：contract 形如 IC2703。
// 输出：返回上海时区的最后交易日；格式错误时返回错误。
// 副作用：无。
func ContractExpiry(contract string) (time.Time, error) {
	// 1. 解析合约年月并定位当月第一天。
	contract = strings.ToUpper(strings.TrimSpace(contract))
	if !contractPattern.MatchString(contract) {
		return time.Time{}, fmt.Errorf("合约代码无效: %s", contract)
	}
	year, err := strconv.Atoi("20" + contract[2:4])
	if err != nil {
		return time.Time{}, fmt.Errorf("解析合约年份: %w", err)
	}
	month, err := strconv.Atoi(contract[4:6])
	if err != nil || month < 1 || month > 12 {
		return time.Time{}, fmt.Errorf("解析合约月份: %s", contract[4:6])
	}
	first := time.Date(year, time.Month(month), 1, 0, 0, 0, 0, timezone.Shanghai)

	// 2. 当月第一个星期五加 14 天即第三个星期五。
	offset := (int(time.Friday) - int(first.Weekday()) + 7) % 7
	return first.AddDate(0, 0, offset+14), nil
}

// NextContract 返回当前季月合约的下一季月合约。
// 输入：contract 形如 IC2703。
// 输出：返回下一季月代码；格式错误时返回错误。
// 副作用：无。
func NextContract(contract string) (string, error) {
	// 1. 按 3、6、9、12 月滚动，12 月进入下一年 3 月。
	contract = strings.ToUpper(strings.TrimSpace(contract))
	if !contractPattern.MatchString(contract) {
		return "", fmt.Errorf("合约代码无效: %s", contract)
	}
	year, err := strconv.Atoi("20" + contract[2:4])
	if err != nil {
		return "", fmt.Errorf("解析合约年份: %w", err)
	}
	month, err := strconv.Atoi(contract[4:6])
	if err != nil || month < 1 || month > 12 {
		return "", fmt.Errorf("解析合约月份: %s", contract[4:6])
	}
	nextMonth := month + 3
	if nextMonth > 12 {
		year++
		nextMonth = 3
	}
	return fmt.Sprintf("%s%02d%02d", contract[:2], year%100, nextMonth), nil
}

// CalendarDaysBetween 返回两个日期之间的自然日数，开始日不计。
func CalendarDaysBetween(from, to time.Time) int {
	from = time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, timezone.Shanghai)
	to = time.Date(to.Year(), to.Month(), to.Day(), 0, 0, 0, 0, timezone.Shanghai)
	return int(to.Sub(from).Hours() / 24)
}

// weekdaysBetween 在交易日历缺失时按工作日估算交易日数。
func weekdaysBetween(from, to time.Time) int {
	from = time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, timezone.Shanghai)
	to = time.Date(to.Year(), to.Month(), to.Day(), 0, 0, 0, 0, timezone.Shanghai)
	if !from.Before(to) {
		return 0
	}
	count := 0
	for current := from.AddDate(0, 0, 1); !current.After(to); current = current.AddDate(0, 0, 1) {
		if current.Weekday() != time.Saturday && current.Weekday() != time.Sunday {
			count++
		}
	}
	return count
}
