package client

import (
	"context"
	"encoding/json"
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

const (
	defaultSinaFuturesHistoryURL = "https://vip.stock.finance.sina.com.cn/q/view/vFutures_History.php"
	defaultSinaIndexKLineURL     = "https://quotes.sina.cn/cn/api/json_v2.php/CN_MarketDataService.getKLineData"
)

// Quote 描述东方财富或新浪返回的单个行情。
type Quote struct {
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	Price     float64   `json:"price"`
	PrevClose float64   `json:"prev_close"`
	Change    float64   `json:"change"`
	PctChange float64   `json:"pct_change"`
	QuoteAt   time.Time `json:"quote_at"`
	Source    string    `json:"source"`
}

// SinaFuturesClient 从新浪公开页面读取国内期货日线和指数日线。
type SinaFuturesClient struct {
	futuresURL string
	indexURL   string
	httpClient *http.Client
	now        func() time.Time
}

// NewSinaFuturesClient 创建默认地址的新浪行情客户端。
func NewSinaFuturesClient(httpClient *http.Client) *SinaFuturesClient {
	return NewSinaFuturesClientWithBaseURLs(defaultSinaFuturesHistoryURL, defaultSinaIndexKLineURL, httpClient)
}

// NewSinaFuturesClientWithBaseURL 创建只替换期货历史页地址的客户端，供测试使用。
func NewSinaFuturesClientWithBaseURL(baseURL string, httpClient *http.Client) *SinaFuturesClient {
	return NewSinaFuturesClientWithBaseURLs(baseURL, defaultSinaIndexKLineURL, httpClient)
}

// NewSinaFuturesClientWithBaseURLs 创建可替换期货和指数地址的客户端。
func NewSinaFuturesClientWithBaseURLs(futuresURL, indexURL string, httpClient *http.Client) *SinaFuturesClient {
	futuresURL = strings.TrimRight(strings.TrimSpace(futuresURL), "/")
	indexURL = strings.TrimRight(strings.TrimSpace(indexURL), "/")
	if futuresURL == "" {
		futuresURL = defaultSinaFuturesHistoryURL
	}
	if indexURL == "" {
		indexURL = defaultSinaIndexKLineURL
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	return &SinaFuturesClient{futuresURL: futuresURL, indexURL: indexURL, httpClient: httpClient, now: time.Now}
}

// FuturesQuote 读取合约最新一条历史日线收盘价。
func (c *SinaFuturesClient) FuturesQuote(ctx context.Context, contract string) (Quote, error) {
	// 1. 新浪历史页需要合约代码、结束日期和固定的市场参数。
	contract = strings.ToUpper(strings.TrimSpace(contract))
	values := url.Values{}
	values.Set("breed", contract)
	values.Set("end", c.now().In(timezone.Shanghai).Format(time.DateOnly))
	values.Set("jys", "0")
	values.Set("pz", "0")
	values.Set("hy", "0")
	values.Set("name", contract)
	body, err := c.get(ctx, c.futuresURL+"?"+values.Encode(), 2<<20)
	if err != nil {
		return Quote{}, fmt.Errorf("请求新浪期货: %w", err)
	}
	quote, err := parseSinaFuturesRow(string(body), contract)
	if err != nil {
		return Quote{}, err
	}
	return quote, nil
}

// IndexQuote 读取中证500等指数的最新日线收盘价。
func (c *SinaFuturesClient) IndexQuote(ctx context.Context, code string) (Quote, error) {
	// 1. 新浪 K 线接口使用 sh000905 形式的代码。
	code = strings.TrimSpace(code)
	values := url.Values{}
	values.Set("symbol", "sh"+code)
	values.Set("scale", "240")
	values.Set("ma", "no")
	values.Set("datalen", "1")
	body, err := c.get(ctx, c.indexURL+"?"+values.Encode(), 1<<20)
	if err != nil {
		return Quote{}, fmt.Errorf("请求新浪指数: %w", err)
	}
	var rows []struct {
		Day   string `json:"day"`
		Close string `json:"close"`
	}
	if err := json.Unmarshal(body, &rows); err != nil {
		return Quote{}, fmt.Errorf("解析新浪指数: %w", err)
	}
	if len(rows) == 0 {
		return Quote{}, fmt.Errorf("新浪指数没有 %s 数据", code)
	}
	price, err := strconv.ParseFloat(rows[0].Close, 64)
	if err != nil || price <= 0 {
		return Quote{}, fmt.Errorf("解析新浪指数收盘价失败: %s", rows[0].Close)
	}
	quoteAt, err := time.ParseInLocation("2006-01-02 15:04:05", rows[0].Day+" 15:00:00", timezone.Shanghai)
	if err != nil {
		return Quote{}, fmt.Errorf("解析新浪指数日期: %w", err)
	}
	return Quote{Code: code, Name: code, Price: price, QuoteAt: quoteAt, Source: "sina_index"}, nil
}

func (c *SinaFuturesClient) get(ctx context.Context, endpoint string, limit int64) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, fmt.Errorf("创建新浪行情请求: %w", err)
	}
	request.Header.Set("User-Agent", "Mozilla/5.0")
	response, err := c.httpClient.Do(request)
	if err != nil {
		return nil, fmt.Errorf("请求新浪行情: %w", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, limit))
	if err != nil {
		return nil, fmt.Errorf("读取新浪行情: %w", err)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return nil, fmt.Errorf("新浪行情 HTTP %d", response.StatusCode)
	}
	return body, nil
}

var sinaFuturesRowPattern = regexp.MustCompile(`(?s)<td><div align="center">(\d{4}-\d{2}-\d{2})</div></td>\s*<td><div align="center">([0-9.]+)</div></td>`)

func parseSinaFuturesRow(body, contract string) (Quote, error) {
	matches := sinaFuturesRowPattern.FindStringSubmatch(body)
	if len(matches) < 3 {
		return Quote{}, fmt.Errorf("新浪期货历史页没有 %s 数据", contract)
	}
	closePrice, err := strconv.ParseFloat(matches[2], 64)
	if err != nil || closePrice <= 0 {
		return Quote{}, fmt.Errorf("解析新浪期货收盘价失败: %s", matches[2])
	}
	quoteAt, err := time.ParseInLocation("2006-01-02 15:04:05", matches[1]+" 15:00:00", timezone.Shanghai)
	if err != nil {
		return Quote{}, fmt.Errorf("解析新浪期货日期: %w", err)
	}
	return Quote{
		Code: contract, Name: contract, Price: closePrice,
		QuoteAt: quoteAt, Source: "sina_history",
	}, nil
}
