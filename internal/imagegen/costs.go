package imagegen

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type CostRow struct {
	Date     string       `json:"date"`
	Item     string       `json:"item"`
	Amount   string       `json:"amountUSD"`
	Quantity *json.Number `json:"quantity"`
	Unit     string       `json:"unit"`
}

// CostProxy validates the same saved value on write and before either query.
func CostProxy(raw string) (*url.URL, error) {
	if raw == "" {
		return nil, nil
	}
	proxy, err := url.Parse(raw)
	if err != nil || proxy.Host == "" || proxy.User != nil || proxy.RawQuery != "" || proxy.Fragment != "" || (proxy.Scheme != "http" && proxy.Scheme != "https") {
		return nil, fmt.Errorf("代理须为不含凭据的HTTP/HTTPS地址")
	}
	return proxy, nil
}

// NewCostClient is independent of the image generation URL, key and proxy.
func NewCostClient(proxyURL string) (*http.Client, error) {
	proxy, err := CostProxy(proxyURL)
	if err != nil {
		return nil, err
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	if proxy != nil {
		tr.Proxy = http.ProxyURL(proxy)
	}
	return &http.Client{Transport: tr, Timeout: 20 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}, nil
}

// ProjectImageCosts returns only image lines. An empty project must never
// accidentally expand a management page query to the entire organization.
func ProjectImageCosts(ctx context.Context, client *http.Client, key, project, keyID string, start, end time.Time) ([]CostRow, string, error) {
	if project == "" {
		return nil, "", fmt.Errorf("请指定费用项目")
	}
	rows, total, err := fetchCosts(ctx, client, key, project, keyID, start, end)
	if err != nil {
		return nil, "", err
	}
	return rows, total.FloatString(9), nil
}

// OrganizationCosts includes every line item. Round the final sum up once,
// keeping the exact decimal representation until the ledger boundary.
func OrganizationCosts(ctx context.Context, client *http.Client, key string, start, end time.Time) (string, error) {
	_, total, err := fetchCosts(ctx, client, key, "", "", start, end)
	if err != nil {
		return "", err
	}
	if total.Sign() < 0 || total.Cmp(big.NewRat(100000, 1)) > 0 {
		return "", fmt.Errorf("组织累计费用超出额度账本范围")
	}
	micro := new(big.Rat).Mul(total, big.NewRat(USD, 1))
	n, rem := new(big.Int), new(big.Int)
	n.QuoRem(micro.Num(), micro.Denom(), rem)
	if rem.Sign() > 0 {
		n.Add(n, big.NewInt(1))
	}
	return CreditDollars(n.Int64()), nil
}

// Only the organization audit uses the empty project scope.
func fetchCosts(ctx context.Context, client *http.Client, key, project, keyID string, start, end time.Time) ([]CostRow, *big.Rat, error) {
	if key == "" || !end.After(start) {
		return nil, nil, fmt.Errorf("缺少费用密钥或日期范围无效")
	}
	rows := []CostRow{}
	var lastBucketEnd int64
	total := new(big.Rat)
	page := ""
	seen := map[string]bool{}
	for n := 0; n < 20; n++ {
		q := url.Values{"start_time": {fmt.Sprint(start.Unix())}, "end_time": {fmt.Sprint(end.Unix())}, "bucket_width": {"1d"}, "limit": {"31"}, "group_by": {"line_item"}}
		if project != "" {
			q.Add("group_by", "project_id")
			q.Set("project_ids", project)
		}
		if keyID != "" {
			q.Set("api_key_ids", keyID)
		}
		if page != "" {
			q.Set("page", page)
		}
		req, err := http.NewRequestWithContext(ctx, "GET", "https://api.openai.com/v1/organization/costs?"+q.Encode(), nil)
		if err != nil {
			return nil, nil, fmt.Errorf("无法创建费用查询请求")
		}
		req.Header.Set("Authorization", "Bearer "+key)
		resp, e := client.Do(req)
		if e != nil {
			return nil, nil, fmt.Errorf("费用查询连接失败或超时，未取得账单")
		}
		raw, e := io.ReadAll(io.LimitReader(resp.Body, (4<<20)+1))
		resp.Body.Close()
		if resp.StatusCode != 200 {
			return nil, nil, fmt.Errorf("费用接口HTTP %d；401/403请检查Admin Key及组织权限，429请稍后查询", resp.StatusCode)
		}
		if e != nil || len(raw) > 4<<20 {
			return nil, nil, fmt.Errorf("费用响应读取失败或过大")
		}
		var data struct {
			Data []struct {
				Start   int64 `json:"start_time"`
				End     int64 `json:"end_time"`
				Results []struct {
					Amount struct {
						Value    json.Number `json:"value"`
						Currency string      `json:"currency"`
					} `json:"amount"`
					Item     string       `json:"line_item"`
					Project  string       `json:"project_id"`
					Quantity *json.Number `json:"quantity"`
					Unit     string       `json:"quantity_unit"`
				} `json:"results"`
			} `json:"data"`
			More *bool  `json:"has_more"`
			Next string `json:"next_page"`
		}
		if json.Unmarshal(raw, &data) != nil || data.Data == nil || data.More == nil {
			return nil, nil, fmt.Errorf("费用接口返回无效JSON")
		}
		for _, bucket := range data.Data {
			if bucket.Start < start.Unix() || bucket.End > end.Unix() || bucket.End <= bucket.Start {
				return nil, nil, fmt.Errorf("费用响应日期范围不一致")
			}
			if bucket.Results == nil || (project == "" && bucket.Start < lastBucketEnd) {
				return nil, nil, fmt.Errorf("费用明细缺失或日期重叠")
			}
			lastBucketEnd = bucket.End
			for _, row := range bucket.Results {
				if project != "" && !strings.HasPrefix(row.Item, "gpt-image-") {
					continue
				}
				if (project != "" && row.Project != project) || row.Amount.Currency != "usd" {
					return nil, nil, fmt.Errorf("费用响应项目或币种不一致")
				}
				amount, parseErr := ParseProviderUSD(string(row.Amount.Value))
				if parseErr != nil || len(row.Item) > 256 || len(row.Unit) > 40 {
					return nil, nil, fmt.Errorf("费用响应金额无效")
				}
				total.Add(total, amount)
				if project == "" {
					continue
				}
				rows = append(rows, CostRow{Date: time.Unix(bucket.Start, 0).UTC().Format("2006-01-02"), Item: row.Item, Amount: amount.FloatString(9), Quantity: row.Quantity, Unit: row.Unit})
				if len(rows) > 10000 {
					return nil, nil, fmt.Errorf("费用明细过多，请缩短日期范围")
				}
			}
		}
		if !*data.More {
			if project == "" && lastBucketEnd == 0 {
				return nil, nil, fmt.Errorf("未取得组织费用记录")
			}
			return rows, total, nil
		}
		if data.Next == "" || seen[data.Next] || len(data.Next) > 2048 {
			return nil, nil, fmt.Errorf("费用分页异常，未保存部分结果")
		}
		seen[data.Next] = true
		page = data.Next
	}
	return nil, nil, fmt.Errorf("费用分页过多，请缩短日期范围")
}
