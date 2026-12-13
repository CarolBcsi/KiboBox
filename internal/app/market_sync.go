package app

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"kogyokubox/internal/netproxy"
)

type onlineMarketResult struct {
	Date         string         `json:"date"`
	TodayTags    []string       `json:"todayTags"`
	TomorrowTags []string       `json:"tomorrowTags"`
	DefaultMult  float64        `json:"defaultMult"`
	ItemPrices   map[string]int `json:"itemPrices"`
	ItemPercents map[string]int `json:"itemPercents"`
}

func splitEventTags(s string) []string {
	var out []string
	for _, part := range strings.FieldsFunc(s, func(r rune) bool {
		return r == '、' || r == ',' || r == '，' || r == ' '
	}) {
		p := strings.TrimSpace(part)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func syncOnlineMarket() (onlineMarketResult, error) {
	// promilia.wiki 在部分网络下只能通过 Windows 系统代理访问（Clash/v2rayN
	// 默认只改系统代理，不设置环境变量），所以复用更新器那套代理选择。
	client := netproxy.HTTPClient(12 * time.Second)
	req, err := http.NewRequest("GET", "https://promilia.wiki/api/home/v1/market", nil)
	if err != nil {
		return onlineMarketResult{}, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 HomesteadCalc/2.0")
	resp, err := client.Do(req)
	if err != nil {
		return onlineMarketResult{}, fmt.Errorf("联网获取行情失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return onlineMarketResult{}, fmt.Errorf("行情接口返回状态 %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return onlineMarketResult{}, err
	}

	var apiResp struct {
		Status   string `json:"status"`
		Snapshot struct {
			Date          string `json:"date"`
			TodayEvent    string `json:"todayEvent"`
			TomorrowEvent string `json:"tomorrowEvent"`
			Prices        []struct {
				ItemID          string `json:"itemId"`
				MarketPercent   int    `json:"marketPercent"`
				CalculatedPrice int    `json:"calculatedPrice"`
			} `json:"prices"`
		} `json:"snapshot"`
	}
	if err := json.Unmarshal(body, &apiResp); err != nil {
		return onlineMarketResult{}, fmt.Errorf("行情数据解析失败: %w", err)
	}

	itemPrices := map[string]int{}
	itemPercents := map[string]int{}
	percentCounts := map[int]int{}
	defaultMult := 1.35
	for _, p := range apiResp.Snapshot.Prices {
		if p.ItemID == "" {
			continue
		}
		if p.CalculatedPrice > 0 {
			itemPrices[p.ItemID] = p.CalculatedPrice
		}
		if p.MarketPercent > 0 {
			itemPercents[p.ItemID] = p.MarketPercent
			percentCounts[p.MarketPercent]++
		}
	}
	// 接口可能给不同商品返回不同加成；取出现次数最多的比例作为默认倍率，
	// 次数相同则取较高的比例，避免结果依赖商品遍历顺序。
	bestPercent, bestCount := 0, 0
	for percent, count := range percentCounts {
		if count > bestCount || (count == bestCount && percent > bestPercent) {
			bestPercent, bestCount = percent, count
		}
	}
	if bestPercent > 0 {
		defaultMult = 1.0 + float64(bestPercent)/100.0
	}

	return onlineMarketResult{
		Date:         apiResp.Snapshot.Date,
		TodayTags:    splitEventTags(apiResp.Snapshot.TodayEvent),
		TomorrowTags: splitEventTags(apiResp.Snapshot.TomorrowEvent),
		DefaultMult:  defaultMult,
		ItemPrices:   itemPrices,
		ItemPercents: itemPercents,
	}, nil
}
