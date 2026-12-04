package client

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/howiedata/aowugong-go/internal/timezone"
)

const defaultSinaFuturesHistoryURL = "https://vip.stock.finance.sina.com.cn/q/view/vFutures_History.php"

// SinaFuturesClient 从新浪期货历史页读取国内期货日线收盘价。
type SinaFuturesClient struct {
	baseURL    string
	httpClient *http.Client
	now        func() time.Time
}

// NewSinaFuturesClient 创建新浪期货历史页客户端。
func NewSinaFuturesClient(httpClient *http.Client) *SinaFuturesClient {
	return NewSinaFuturesClientWithBaseURL(defaultSinaFuturesHistoryURL, httpClient)
}

// NewSinaFuturesClientWithBaseURL 创建可替换地址的新浪期货历史客户端。
func NewSinaFuturesClientWithBaseURL(baseURL string, httpClient *http.Client) *SinaFuturesClient {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = defaultSinaFuturesHistoryURL
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	return &SinaFuturesClient{baseURL: baseURL, httpClient: httpClient, now: time.Now}
}

// FuturesQuote 读取合约最新一条历史日线收盘价。
func (c *SinaFuturesClient) FuturesQuote(ctx context.Context, contract string) (EastmoneyQuote, error) {
	// 1. 新浪历史页需要合约代码、结束日期和固定的市场参数。
	contract = strings.ToUpper(strings.TrimSpace(contract))
	values := url.Values{}
	values.Set("breed", contract)
	values.Set("end", c.now().In(timezone.Shanghai).Format(time.DateOnly))
	values.Set("jys", "0")
	values.Set("pz", "0")
	values.Set("hy", "0")
	values.Set("name", contract)
	endpoint := c.baseURL + "?" + values.Encode()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return EastmoneyQuote{}, fmt.Errorf("创建新浪期货请求: %w", err)
	}
	request.Header.Set("User-Agent", "Mozilla/5.0")

	// 2. 读取并限制页面大小。
	response, err := c.httpClient.Do(request)
	if err != nil {
		return EastmoneyQuote{}, fmt.Errorf("请求新浪期货: %w", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 2<<20))
	if err != nil {
		return EastmoneyQuote{}, fmt.Errorf("读取新浪期货响应: %w", err)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return EastmoneyQuote{}, fmt.Errorf("新浪期货 HTTP %d", response.StatusCode)
	}

	// 3. 从历史表格首个数据行读取日期和收盘价。
	quote, err := parseSinaFuturesRow(string(body), contract)
	if err != nil {
		return EastmoneyQuote{}, err
	}
	return quote, nil
}

// IndexQuote 表示新浪历史页不提供指数备用行情。
func (c *SinaFuturesClient) IndexQuote(context.Context, string) (EastmoneyQuote, error) {
	return EastmoneyQuote{}, fmt.Errorf("新浪期货历史页不提供指数行情")
}

var sinaFuturesRowPattern = regexp.MustCompile(`(?s)<td><div align="center">(\d{4}-\d{2}-\d{2})</div></td>\s*<td><div align="center">([0-9.]+)</div></td>`)

func parseSinaFuturesRow(body, contract string) (EastmoneyQuote, error) {
	matches := sinaFuturesRowPattern.FindStringSubmatch(body)
	if len(matches) < 3 {
		return EastmoneyQuote{}, fmt.Errorf("新浪期货历史页没有 %s 数据", contract)
	}
	closePrice, err := strconv.ParseFloat(matches[2], 64)
	if err != nil || closePrice <= 0 {
		return EastmoneyQuote{}, fmt.Errorf("解析新浪期货收盘价失败: %s", matches[2])
	}
	quoteAt, err := time.ParseInLocation("2006-01-02 15:04:05", matches[1]+" 15:00:00", timezone.Shanghai)
	if err != nil {
		return EastmoneyQuote{}, fmt.Errorf("解析新浪期货日期: %w", err)
	}
	return EastmoneyQuote{
		Code: contract, Name: contract, Price: closePrice,
		QuoteAt: quoteAt, Source: "sina_history",
	}, nil
}

// FallbackQuoteClient 优先调用主行情源，失败后回退到新浪日线。
type FallbackQuoteClient struct {
	Primary interface {
		FuturesQuote(context.Context, string) (EastmoneyQuote, error)
		IndexQuote(context.Context, string) (EastmoneyQuote, error)
	}
	Fallback interface {
		FuturesQuote(context.Context, string) (EastmoneyQuote, error)
	}
}

// FuturesQuote 先请求主源，失败后读取新浪历史日线。
func (c *FallbackQuoteClient) FuturesQuote(ctx context.Context, contract string) (EastmoneyQuote, error) {
	quote, primaryErr := c.Primary.FuturesQuote(ctx, contract)
	if primaryErr == nil {
		return quote, nil
	}
	fallbackQuote, fallbackErr := c.Fallback.FuturesQuote(ctx, contract)
	if fallbackErr == nil {
		return fallbackQuote, nil
	}
	return EastmoneyQuote{}, fmt.Errorf("主行情源失败: %v；备用行情源失败: %w", primaryErr, fallbackErr)
}

// IndexQuote 只使用主源；新浪历史页不提供指数行情。
func (c *FallbackQuoteClient) IndexQuote(ctx context.Context, code string) (EastmoneyQuote, error) {
	return c.Primary.IndexQuote(ctx, code)
}
