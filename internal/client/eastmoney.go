package client

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/howiedata/aowugong-go/internal/timezone"
)

const (
	defaultEastmoneyBaseURL  = "https://push2.eastmoney.com"
	fallbackEastmoneyBaseURL = "https://push2delay.eastmoney.com"
)

// EastmoneyQuote 描述东方财富返回的单只期货或指数行情。
type EastmoneyQuote struct {
	Code      string    `json:"code"`
	Name      string    `json:"name"`
	Price     float64   `json:"price"`
	PrevClose float64   `json:"prev_close"`
	Change    float64   `json:"change"`
	PctChange float64   `json:"pct_change"`
	QuoteAt   time.Time `json:"quote_at"`
	Source    string    `json:"source"`
}

// EastmoneyClient 使用东方财富免费行情接口读取期货和指数报价。
type EastmoneyClient struct {
	baseURLs   []string
	httpClient *http.Client
}

// NewEastmoneyClient 创建使用默认接口地址的东方财富客户端。
// 输入：httpClient 提供超时与连接复用，可为空。
// 输出：返回可并发复用的客户端。
// 副作用：无，不发起网络请求。
func NewEastmoneyClient(httpClient *http.Client) *EastmoneyClient {
	// 1. 主接口失败时切换到东方财富延迟行情域名。
	return NewEastmoneyClientWithBaseURLs([]string{defaultEastmoneyBaseURL, fallbackEastmoneyBaseURL}, httpClient)
}

// NewEastmoneyClientWithBaseURL 创建可替换接口地址的东方财富客户端。
// 输入：baseURL 是接口根地址，httpClient 可为空。
// 输出：返回可并发复用的客户端。
// 副作用：无，不发起网络请求。
func NewEastmoneyClientWithBaseURL(baseURL string, httpClient *http.Client) *EastmoneyClient {
	// 1. 测试和特殊部署只使用一个显式地址。
	return NewEastmoneyClientWithBaseURLs([]string{baseURL}, httpClient)
}

// NewEastmoneyClientWithBaseURLs 创建带多个候选接口地址的东方财富客户端。
// 输入：baseURLs 是候选根地址，httpClient 可为空。
// 输出：返回可并发复用的客户端。
// 副作用：无，不发起网络请求。
func NewEastmoneyClientWithBaseURLs(baseURLs []string, httpClient *http.Client) *EastmoneyClient {
	// 1. 清理空地址并应用默认超时。
	cleaned := make([]string, 0, len(baseURLs))
	for _, baseURL := range baseURLs {
		baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
		if baseURL != "" {
			cleaned = append(cleaned, baseURL)
		}
	}
	if len(cleaned) == 0 {
		cleaned = []string{defaultEastmoneyBaseURL}
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	return &EastmoneyClient{baseURLs: cleaned, httpClient: httpClient}
}

// FuturesQuote 读取中金所股指期货合约行情。
// 输入：ctx 控制请求，contract 形如 IC2703。
// 输出：返回按合约点位缩放后的报价；接口或数据异常时返回错误。
// 副作用：调用东方财富 HTTP 接口。
func (c *EastmoneyClient) FuturesQuote(ctx context.Context, contract string) (EastmoneyQuote, error) {
	// 1. 期货市场编号为 220，价格字段按 10 倍缩放。
	quote, err := c.quote(ctx, "220."+strings.TrimSpace(contract), 10)
	if err != nil {
		return EastmoneyQuote{}, fmt.Errorf("读取 %s 期货行情: %w", contract, err)
	}
	return quote, nil
}

// IndexQuote 读取中证500等指数行情。
// 输入：ctx 控制请求，code 形如 000905。
// 输出：返回按指数点位缩放后的报价；接口或数据异常时返回错误。
// 副作用：调用东方财富 HTTP 接口。
func (c *EastmoneyClient) IndexQuote(ctx context.Context, code string) (EastmoneyQuote, error) {
	// 1. 上海市场编号为 1，指数价格字段按 100 倍缩放。
	quote, err := c.quote(ctx, "1."+strings.TrimSpace(code), 100)
	if err != nil {
		return EastmoneyQuote{}, fmt.Errorf("读取 %s 指数行情: %w", code, err)
	}
	return quote, nil
}

type eastmoneyResponse struct {
	RC   int `json:"rc"`
	Data *struct {
		F43  float64 `json:"f43"`
		F57  string  `json:"f57"`
		F58  string  `json:"f58"`
		F60  float64 `json:"f60"`
		F86  int64   `json:"f86"`
		F169 float64 `json:"f169"`
		F170 float64 `json:"f170"`
	} `json:"data"`
}

func (c *EastmoneyClient) quote(ctx context.Context, secid string, priceScale float64) (EastmoneyQuote, error) {
	// 1. 每个地址最多尝试一次，主接口失败后切换延迟域名；整轮最多三轮。
	var lastErr error
	for attempt := 0; attempt < 3; attempt++ {
		for _, baseURL := range c.baseURLs {
			quote, err := c.fetchQuote(ctx, baseURL, secid, priceScale)
			if err == nil {
				return quote, nil
			}
			lastErr = err
			if ctx.Err() != nil {
				return EastmoneyQuote{}, fmt.Errorf("请求行情已取消: %w", ctx.Err())
			}
		}
		if attempt < 2 {
			timer := time.NewTimer(time.Duration(200*(attempt+1)) * time.Millisecond)
			select {
			case <-timer.C:
			case <-ctx.Done():
				if !timer.Stop() {
					<-timer.C
				}
				return EastmoneyQuote{}, fmt.Errorf("等待行情重试: %w", ctx.Err())
			}
		}
	}
	return EastmoneyQuote{}, fmt.Errorf("行情请求失败: %w", lastErr)
}

func (c *EastmoneyClient) fetchQuote(ctx context.Context, baseURL, secid string, priceScale float64) (EastmoneyQuote, error) {
	// 1. 组装固定字段请求，只读取风险计算需要的价格字段。
	values := url.Values{}
	values.Set("secid", secid)
	values.Set("fields", "f43,f44,f45,f46,f47,f48,f57,f58,f60,f86,f169,f170")
	endpoint := baseURL + "/api/qt/stock/get?" + values.Encode()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return EastmoneyQuote{}, fmt.Errorf("创建行情请求: %w", err)
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "Mozilla/5.0")
	request.Header.Set("Referer", "https://quote.eastmoney.com/")

	// 2. 执行请求并限制响应大小。
	response, err := c.httpClient.Do(request)
	if err != nil {
		return EastmoneyQuote{}, fmt.Errorf("请求行情: %w", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return EastmoneyQuote{}, fmt.Errorf("读取行情响应: %w", err)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return EastmoneyQuote{}, fmt.Errorf("行情接口 HTTP %d", response.StatusCode)
	}

	// 3. 解码并校验价格，避免把空数据当成零价格。
	var payload eastmoneyResponse
	if err := json.Unmarshal(body, &payload); err != nil {
		return EastmoneyQuote{}, fmt.Errorf("解析行情响应: %w", err)
	}
	if payload.RC != 0 || payload.Data == nil {
		return EastmoneyQuote{}, fmt.Errorf("行情数据为空: rc=%d", payload.RC)
	}
	if payload.Data.F43 <= 0 {
		return EastmoneyQuote{}, fmt.Errorf("行情价格为 0")
	}
	quoteAt := time.Now().In(timezone.Shanghai)
	if payload.Data.F86 > 0 {
		quoteAt = time.Unix(payload.Data.F86, 0).In(timezone.Shanghai)
	}
	return EastmoneyQuote{
		Code: payload.Data.F57, Name: payload.Data.F58,
		Price: payload.Data.F43 / priceScale, PrevClose: payload.Data.F60 / priceScale,
		Change: payload.Data.F169 / 100, PctChange: payload.Data.F170 / 100,
		QuoteAt: quoteAt, Source: "eastmoney",
	}, nil
}
