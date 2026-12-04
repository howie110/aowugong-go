package client

import (
	"context"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const defaultCFFEXDailyURL = "http://www.cffex.com.cn/sj/hqsj/rtj"

// CFFEXClient 读取中金所日统计 XML 中的结算价。
type CFFEXClient struct {
	baseURL    string
	httpClient *http.Client
}

// NewCFFEXClient 创建中金所日统计客户端。
func NewCFFEXClient(httpClient *http.Client) *CFFEXClient {
	return NewCFFEXClientWithBaseURL(defaultCFFEXDailyURL, httpClient)
}

// NewCFFEXClientWithBaseURL 创建可替换地址的中金所客户端。
func NewCFFEXClientWithBaseURL(baseURL string, httpClient *http.Client) *CFFEXClient {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = defaultCFFEXDailyURL
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: 15 * time.Second}
	}
	return &CFFEXClient{baseURL: baseURL, httpClient: httpClient}
}

type cffexDailyRoot struct {
	Data []struct {
		InstrumentID    string  `xml:"instrumentid"`
		SettlementPrice float64 `xml:"settlementprice"`
	} `xml:"dailydata"`
}

// Settlement 读取指定日期和合约的结算价。
// 输入：ctx 控制请求，contract 形如 IC2703，date 是 YYYY-MM-DD。
// 输出：返回结算价；日期或合约无数据时返回错误。
// 副作用：调用中金所 HTTP 接口。
func (c *CFFEXClient) Settlement(ctx context.Context, contract, date string) (float64, error) {
	// 1. 中金所日统计路径为 /YYYYMM/DD/index.xml。
	parsed, err := time.Parse(time.DateOnly, date)
	if err != nil {
		return 0, fmt.Errorf("中金所日期无效: %w", err)
	}
	endpoint := fmt.Sprintf("%s/%s/%s/index.xml", c.baseURL, parsed.Format("200601"), parsed.Format("02"))
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return 0, fmt.Errorf("创建中金所请求: %w", err)
	}
	request.Header.Set("User-Agent", "Mozilla/5.0")
	response, err := c.httpClient.Do(request)
	if err != nil {
		return 0, fmt.Errorf("请求中金所: %w", err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(io.LimitReader(response.Body, 5<<20))
	if err != nil {
		return 0, fmt.Errorf("读取中金所响应: %w", err)
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return 0, fmt.Errorf("中金所 HTTP %d", response.StatusCode)
	}

	// 2. 解析 XML 并查找合约结算价。
	var payload cffexDailyRoot
	if err := xml.Unmarshal(body, &payload); err != nil {
		return 0, fmt.Errorf("解析中金所 XML: %w", err)
	}
	contract = strings.ToUpper(strings.TrimSpace(contract))
	for _, item := range payload.Data {
		if strings.EqualFold(strings.TrimSpace(item.InstrumentID), contract) && item.SettlementPrice > 0 {
			return item.SettlementPrice, nil
		}
	}
	return 0, fmt.Errorf("中金所 %s %s 无结算价", contract, date)
}
