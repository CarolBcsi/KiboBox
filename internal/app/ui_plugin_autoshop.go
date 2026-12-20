package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"kogyokubox/assets"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const autoShopModID = "kogyoku.autoshop"

type autoShopCurrencies struct {
	Home string `json:"home"`
	Uni  string `json:"uni"`
}

type autoShopGoods struct {
	ID          int    `json:"id"`
	Name        string `json:"name"`
	Price       int    `json:"price"`
	Currency    int    `json:"currency"`
	Limit       int    `json:"limit"`
	RefreshType int    `json:"refresh_type"`
}

type autoShopGroup struct {
	ID    int             `json:"id"`
	Tab   string          `json:"tab"` // "home" | "uni"
	Name  string          `json:"name"`
	Goods []autoShopGoods `json:"goods"`
}

type autoShopCatalog struct {
	Schema     int                `json:"schema"`
	Currencies autoShopCurrencies `json:"currencies"`
	Shops      []autoShopGroup    `json:"shops"`
	FromLive   bool               `json:"-"`
}

type autoShopRuntime struct {
	Schema       int  `json:"schema"`
	Buying       bool `json:"buying"`
	Purchased    int  `json:"purchased"`
	Pending      int  `json:"pending"`
	Skipped      int  `json:"skipped"`
	CatalogCount int  `json:"catalog_count"`
	Balances     struct {
		Home *float64 `json:"home"`
		Uni  *float64 `json:"uni"`
	} `json:"balances"`
	Stocks     map[string]int `json:"stocks"`
	LastResult string         `json:"last_result"`
}

type autoShopUIState struct {
	open        *ui.Signal[bool]
	anchor      dialogGrowAnchor
	digest      string
	tab         string // "home" | "uni"
	tabSlide    *ui.Animated
	tabDir      int
	query       string
	showOneTime bool
}

func (a *nativeApp) playAutoShopTabSlide(dir int) {
	if a.autoShopState.tabSlide == nil {
		a.autoShopState.tabSlide = ui.NewAnimated(1, ui.Animation{
			Duration: 220 * time.Millisecond,
			Ease:     ui.CubicBezier(.22, 1, .36, 1),
		})
	}
	a.autoShopState.tabDir = dir
	a.autoShopState.tabSlide.Jump(0)
	a.autoShopState.tabSlide.Play([]ui.Keyframe{
		{At: 0, Value: 0},
		{At: 220 * time.Millisecond, Value: 1, Ease: ui.CubicBezier(.22, 1, .36, 1)},
	})
}

func (a *nativeApp) resetAutoShopTabSlide() {
	a.autoShopState.tabDir = 0
	if a.autoShopState.tabSlide != nil {
		a.autoShopState.tabSlide.Jump(1)
	}
}

func (a *nativeApp) autoShopTabSlideStyle() s.Attr {
	return s.Dynamic(func() s.Attr {
		if a.autoShopState.tabSlide == nil {
			return s.Opacity(1)
		}
		out := 1 - a.autoShopState.tabSlide.Get()
		if out <= 0 {
			return s.Of()
		}
		dx := float32(a.autoShopState.tabDir) * 20 * out
		return s.Of(
			s.Translate(dx, 0),
			s.Opacity(1-0.55*out),
		)
	})
}

func (a *nativeApp) autoShopOpenSignal() *ui.Signal[bool] {
	if a.autoShopState.open == nil {
		a.autoShopState.open = ui.NewSignal(false)
	}
	return a.autoShopState.open
}

var (
	autoShopFallbackOnce sync.Once
	autoShopFallbackData autoShopCatalog
)

func loadAutoShopFallback() autoShopCatalog {
	autoShopFallbackOnce.Do(func() {
		if raw, err := assets.ReadFile("data/shops.json"); err == nil {
			_ = json.Unmarshal(raw, &autoShopFallbackData)
		}
		normalizeAutoShopCatalog(&autoShopFallbackData)
	})
	return autoShopFallbackData
}

func loadAutoShopCatalog(digest string) autoShopCatalog {
	fallback := loadAutoShopFallback()
	if digest != "" {
		if dir, err := petPluginPackageDir(configRoot(), digest); err == nil {
			livePath := filepath.Join(dir, "runtime", "state", autoShopModID, "catalog.json")
			if raw, err := os.ReadFile(livePath); err == nil && len(raw) > 0 {
				var cat autoShopCatalog
				if json.Unmarshal(raw, &cat) == nil && len(cat.Shops) > 0 {
					cat.FromLive = true
					normalizeAutoShopCatalog(&cat)
					// 兼容旧版实机 catalog.json（未输出 refresh_type）：按商品 ID 从内置表补齐。
					fillMissingRefreshTypes(&cat, fallback)
					return cat
				}
			}
		}
	}
	return fallback
}

func fillMissingRefreshTypes(cat *autoShopCatalog, fallback autoShopCatalog) {
	refByID := map[int]int{}
	for _, s := range fallback.Shops {
		for _, g := range s.Goods {
			if g.RefreshType != 0 {
				refByID[g.ID] = g.RefreshType
			}
		}
	}
	for si := range cat.Shops {
		for gi := range cat.Shops[si].Goods {
			if cat.Shops[si].Goods[gi].RefreshType == 0 {
				if rt, ok := refByID[cat.Shops[si].Goods[gi].ID]; ok {
					cat.Shops[si].Goods[gi].RefreshType = rt
				}
			}
		}
	}
}

func normalizeAutoShopCatalog(cat *autoShopCatalog) {
	if strings.TrimSpace(cat.Currencies.Home) == "" {
		cat.Currencies.Home = "闪亮的硬币"
	}
	if strings.TrimSpace(cat.Currencies.Uni) == "" {
		cat.Currencies.Uni = "尤尼"
	}
}

func readAutoShopRuntime(digest string) (autoShopRuntime, bool) {
	if digest == "" {
		return autoShopRuntime{}, false
	}
	dir, err := petPluginPackageDir(configRoot(), digest)
	if err != nil {
		return autoShopRuntime{}, false
	}
	path := filepath.Join(dir, "runtime", "state", autoShopModID, "runtime.json")
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) == 0 {
		return autoShopRuntime{}, false
	}
	var rt autoShopRuntime
	if json.Unmarshal(raw, &rt) != nil {
		return autoShopRuntime{}, false
	}
	return rt, true
}

func parseAutoShopGoods(raw string) map[int]bool {
	out := map[int]bool{}
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if id, err := strconv.Atoi(part); err == nil && id > 0 {
			out[id] = true
		}
	}
	return out
}

func formatAutoShopGoods(selected map[int]bool) string {
	ids := make([]int, 0, len(selected))
	for id, on := range selected {
		if on && id > 0 {
			ids = append(ids, id)
		}
	}
	sort.Ints(ids)
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = strconv.Itoa(id)
	}
	return strings.Join(parts, ",")
}

func isOneTimeGoods(g autoShopGoods) bool {
	return g.RefreshType == 1
}

func autoShopLimitLabel(g autoShopGoods) string {
	switch g.RefreshType {
	case 1:
		return fmt.Sprintf("永久限购 %d", g.Limit)
	case 4:
		return fmt.Sprintf("每日限购 %d", g.Limit)
	case 5:
		return fmt.Sprintf("每周限购 %d", g.Limit)
	default:
		return fmt.Sprintf("限购 %d", g.Limit)
	}
}

// splitAutoShopByRefresh 按是否周期刷新把商店商品拆成「周期刷新」与「永久限购（一次性）」两组；
// 主列表仅展示周期刷新商品，永久限购商品（含果树种子、书籍等）默认折叠在底部。
func splitAutoShopByRefresh(shops []autoShopGroup) (recurring, oneTime []autoShopGroup) {
	for _, shop := range shops {
		var rec, once []autoShopGoods
		for _, g := range shop.Goods {
			if isOneTimeGoods(g) {
				once = append(once, g)
			} else {
				rec = append(rec, g)
			}
		}
		if len(rec) > 0 {
			recurring = append(recurring, autoShopGroup{
				ID:    shop.ID,
				Tab:   shop.Tab,
				Name:  shop.Name,
				Goods: rec,
			})
		}
		if len(once) > 0 {
			oneTime = append(oneTime, autoShopGroup{
				ID:    shop.ID,
				Tab:   shop.Tab,
				Name:  shop.Name,
				Goods: once,
			})
		}
	}
	return recurring, oneTime
}

func autoShopCounts(cat autoShopCatalog, selected map[int]bool) (homeSel, homeTot, uniSel, uniTot int) {
	for _, shop := range cat.Shops {
		for _, g := range shop.Goods {
			if shop.Tab == "home" {
				homeTot++
				if selected[g.ID] {
					homeSel++
				}
			} else {
				uniTot++
				if selected[g.ID] {
					uniSel++
				}
			}
		}
	}
	return
}

func (a *nativeApp) openAutoShopModal(digest string, anchor ui.Element) {
	a.autoShopState.digest = digest
	if a.autoShopState.tab != "home" && a.autoShopState.tab != "uni" {
		a.autoShopState.tab = "home"
	}
	a.autoShopState.query = ""
	a.resetAutoShopTabSlide()
	a.prepareDialogGrow(&a.autoShopState.anchor, anchor, 740, 620)
	a.autoShopOpenSignal().Set(true)
	a.invalidate()
}

func (a *nativeApp) saveAutoShopGoods(digest string, selected map[int]bool) {
	if err := writeModOption(digest, autoShopModID, "goods", formatAutoShopGoods(selected)); err != nil {
		a.petPluginMessage = "保存自动购买清单失败：" + err.Error()
	}
	a.invalidate()
}

// autoShopInlineRows 渲染「设置 → 插件 → 商店自动购买」展开区内的专属商品清单入口与余额摘要。
func (a *nativeApp) autoShopInlineRows(digest string, cfg petModConfig) {
	cat := loadAutoShopCatalog(digest)
	selected := parseAutoShopGoods(cfg.Values["goods"])
	homeSel, homeTot, uniSel, uniTot := autoShopCounts(cat, selected)
	totalSel := homeSel + uniSel
	sourceTag := "内置目录"
	if cat.FromLive {
		sourceTag = "实机目录"
	}
	sub := fmt.Sprintf("已选 %d 件（家园 %d/%d · 尤尼 %d/%d）· %s", totalSel, homeSel, homeTot, uniSel, uniTot, sourceTag)
	a.settingsRow(true, func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2), s.Padding(4, 14, 4, 2)).Children(func() {
			ui.Text("商品清单").Style(s.FontSize(13), s.TextColor(a.pal.ink))
			ui.Text(sub).Style(s.FontSize(11.5), s.TextColor(a.pal.muted), s.Width(s.Fill))
		})
		var btn ui.Element
		btn = motionButton().Label("配置商品清单").Style(
			s.Height(30), s.Padding(0, 12), s.Radius(15), s.NoShrink(true),
			s.Background(a.pal.accentSoft), s.Hover(s.Background(a.pal.hover)),
		).Children(func() {
			ui.Text("配置商品清单…").Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(a.pal.accent))
		})
		btn.OnClick(func() {
			a.openAutoShopModal(digest, btn)
		})
	})

	if rt, ok := readAutoShopRuntime(digest); ok {
		parts := []string{}
		if rt.Balances.Home != nil {
			parts = append(parts, fmt.Sprintf("%s %s", cat.Currencies.Home, a.fmtCount(*rt.Balances.Home)))
		}
		if rt.Balances.Uni != nil {
			parts = append(parts, fmt.Sprintf("%s %s", cat.Currencies.Uni, a.fmtCount(*rt.Balances.Uni)))
		}
		if rt.Buying {
			parts = append(parts, fmt.Sprintf("购买中：已购 %d · 待购 %d · 跳过 %d", rt.Purchased, rt.Pending, rt.Skipped))
		} else if strings.TrimSpace(rt.LastResult) != "" {
			parts = append(parts, rt.LastResult)
		}
		if len(parts) > 0 {
			a.settingsRow(false, func() {
				ui.Text(strings.Join(parts, "  ·  ")).Style(
					s.FontSize(11.5), s.TextColor(a.pal.muted), s.Width(s.Fill), s.Padding(2, 14, 2, 2),
				)
			})
		}
	}
}

func (a *nativeApp) autoShopModal() {
	openSig := a.autoShopOpenSignal()
	winSize := ui.Current().Size()
	panelW := func() float32 {
		if w := winSize.Get().Width; w > 0 {
			return min32(740, max32(w-48, 420))
		}
		return 740
	}
	panelH := func() float32 {
		if h := winSize.Get().Height; h > 0 {
			return min32(620, max32(h-80, 420))
		}
		return 620
	}

	a.anchoredDialog(openSig, &a.autoShopState.anchor, 20, panelW, panelH, func(panel ui.Element) {
		panel.Children(func() {
			digest := a.autoShopState.digest
			if digest == "" {
				digest = a.settings.PetPluginPackage
			}
			cat := loadAutoShopCatalog(digest)
			cfg, _ := readPetModConfig(digest, autoShopModID)
			selected := parseAutoShopGoods(cfg.Values["goods"])
			rt, hasRT := readAutoShopRuntime(digest)
			tab := a.autoShopState.tab
			if tab != "home" && tab != "uni" {
				tab = "home"
			}
			homeSel, homeTot, uniSel, uniTot := autoShopCounts(cat, selected)
			query := strings.ToLower(strings.TrimSpace(a.autoShopState.query))
			curName := cat.Currencies.Home
			var curBal *float64
			if tab == "uni" {
				curName = cat.Currencies.Uni
				if hasRT {
					curBal = rt.Balances.Uni
				}
			} else if hasRT {
				curBal = rt.Balances.Home
			}

			// 标题栏
			ui.Row().Style(
				s.Width(s.Fill), s.Height(58), s.NoShrink(true),
				s.Padding(0, 20), s.Gap(10), s.Align(s.Center),
				s.BorderWidth(0, 0, 1, 0), s.BorderColor(a.pal.line),
			).Children(func() {
				ui.Text("商店自动购买清单").Style(s.FontSize(17), s.FontWeight(s.Bold), s.TextColor(a.pal.ink))
				srcLabel := "内置目录"
				if cat.FromLive {
					srcLabel = "实机目录"
				}
				a.tag(srcLabel, !cat.FromLive)
				ui.Box().Style(s.Grow(1))
				a.modalCloseButton(func() {
					openSig.Set(false)
				})
			})

			// 分页与搜索栏
			ui.Row().Style(
				s.Width(s.Fill), s.NoShrink(true),
				s.Padding(12, 20, 10, 20), s.Gap(10), s.Align(s.Center),
			).Children(func() {
				ui.Row().Key("autoshop-tab-seg").Style(
					s.Gap(2), s.Padding(3), s.Radius(999), s.NoShrink(true),
					s.Background(mixColor(a.pal.paper, a.pal.line, 0.25)),
					s.BorderWidth(1), s.BorderColor(a.pal.line),
				).Children(func() {
					tabBtn := func(key, label string, dirOnSelect int) {
						active := tab == key
						b := motionButton().Key("autoshop-tab-"+key).Label(label).Style(
							s.Padding(5, 13), s.Radius(999), s.NoShrink(true),
							s.Position(s.Relative), s.Background(s.Transparent),
						).Children(func() {
							if active {
								a.selectionPill("autoshop-tab-pill", 999, a.pal.accentSoft, selectionPillMotion,
									s.BorderWidth(1), s.BorderColor(mixColor(a.pal.accent, a.pal.line, 0.45))).Key("pill")
							}
							tc := a.pal.muted
							fw := s.Regular
							if active {
								tc = a.pal.accent
								fw = s.Bold
							}
							ui.Text(label).Key("label").Style(
								s.Position(s.Relative), s.ZIndex(1),
								s.FontSize(12.5), s.FontWeight(fw), s.TextColor(tc), s.NoWrap(true),
							)
						})
						b.OnClick(func() {
							if a.autoShopState.tab != key {
								a.autoShopState.tab = key
								a.playAutoShopTabSlide(dirOnSelect)
								a.invalidate()
							}
						})
					}
					tabBtn("home", fmt.Sprintf("家园商店 %d/%d", homeSel, homeTot), -1)
					tabBtn("uni", fmt.Sprintf("尤尼商店 %d/%d", uniSel, uniTot), 1)
				})

				ui.Box().Style(s.Grow(1))

				if curBal != nil {
					a.tag(fmt.Sprintf("%s %s", curName, a.fmtCount(*curBal)), false)
				}

				a.searchBox("搜索商店或商品", &a.autoShopState.query)
			})

			// 商店与商品列表
			ui.ScrollView().TrackScroll(a.scrollState("autoshop-goods")).
				Style(s.Width(s.Fill), s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Padding(4, 20, 14, 20)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Gap(12), a.autoShopTabSlideStyle()).Children(func() {
					renderShopCard := func(shop autoShopGroup, visibleGoods []autoShopGoods, shopSel int) {
						curShop := shop
						ui.Column().Style(
							s.Width(s.Fill), s.Radius(14),
							s.Background(a.pal.surface), s.BorderWidth(1), s.BorderColor(a.pal.line),
							s.Padding(12, 14), s.Gap(6),
						).Children(func() {
							// 商店头
							ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
								ui.Text(curShop.Name).Style(s.FontSize(13.5), s.FontWeight(s.Bold), s.TextColor(a.pal.ink))
								ui.Text(fmt.Sprintf("%d/%d", shopSel, len(curShop.Goods))).Style(s.FontSize(11.5), s.TextColor(a.pal.muted))
								ui.Box().Style(s.Grow(1))
								allSelected := shopSel == len(curShop.Goods) && len(curShop.Goods) > 0
								toggleLabel := "全选本铺"
								if allSelected {
									toggleLabel = "清空本铺"
								}
								tb := motionButton().Label(toggleLabel).Style(
									s.Height(24), s.Padding(0, 10), s.Radius(12), s.NoShrink(true),
									s.Background(a.pal.hover),
								).Children(func() {
									ui.Text(toggleLabel).Style(s.FontSize(11.5), s.TextColor(a.pal.ink))
								})
								tb.OnClick(func() {
									next := map[int]bool{}
									for k, v := range selected {
										next[k] = v
									}
									for _, g := range curShop.Goods {
										if allSelected {
											delete(next, g.ID)
										} else {
											next[g.ID] = true
										}
									}
									a.saveAutoShopGoods(digest, next)
								})
							})

							// 商品两列网格
							renderGoodsCell := func(item autoShopGoods) {
								checked := selected[item.ID]
								cellBg := s.Transparent
								cellBorder := a.pal.line
								if checked {
									cellBg = a.pal.accentSoft
									cellBorder = a.pal.accent
								}
								row := motionButton().Label(item.Name).Style(
									s.Grow(1), s.Basis(0), s.MinWidth(0), s.Padding(8, 10), s.Radius(10),
									s.Background(cellBg), s.Hover(s.Background(a.pal.hover)),
									s.BorderWidth(1), s.BorderColor(cellBorder),
									s.Align(s.Center), s.Gap(10),
								).Children(func() {
									boxBg := s.Transparent
									boxBorder := a.pal.line
									if checked {
										boxBg = a.pal.accent
										boxBorder = a.pal.accent
									}
									ui.Row().Style(
										s.Width(18), s.Height(18), s.Radius(5), s.NoShrink(true),
										s.Background(boxBg), s.BorderWidth(1.5), s.BorderColor(boxBorder),
										s.Align(s.Center), s.Justify(s.Center),
									).Children(func() {
										if checked {
											ui.Text("✓").Style(s.FontSize(11.5), s.FontWeight(s.Bold), s.TextColor(s.Hex("#ffffff")))
										}
									})
									priceText := "免费"
									if item.Price > 0 {
										priceText = fmt.Sprintf("%s %s", a.fmtCount(float64(item.Price)), curName)
									}
									ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
										ui.Text(item.Name).Style(s.FontSize(13), s.TextColor(a.pal.ink), s.Width(s.Fill))
										ui.Text(fmt.Sprintf("%s · %s", priceText, autoShopLimitLabel(item))).Style(
											s.FontSize(11.5), s.TextColor(a.pal.muted), s.Width(s.Fill),
										)
									})
									if hasRT && rt.Stocks != nil {
										if stock, known := rt.Stocks[strconv.Itoa(item.ID)]; known {
											if stock <= 0 {
												a.tag("已购买", true)
											} else if stock < item.Limit {
												a.tag(fmt.Sprintf("余 %d", stock), true)
											}
										}
									}
								})
								row.OnClick(func() {
									next := map[int]bool{}
									for k, v := range selected {
										next[k] = v
									}
									if checked {
										delete(next, item.ID)
									} else {
										next[item.ID] = true
									}
									a.saveAutoShopGoods(digest, next)
								})
							}
							for i := 0; i < len(visibleGoods); i += 2 {
								left := visibleGoods[i]
								hasRight := i+1 < len(visibleGoods)
								var right autoShopGoods
								if hasRight {
									right = visibleGoods[i+1]
								}
								ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Stretch)).Children(func() {
									renderGoodsCell(left)
									if hasRight {
										renderGoodsCell(right)
									} else {
										ui.Box().Style(
											s.Grow(1), s.Basis(0), s.MinWidth(0),
											s.Padding(8, 10), s.BorderWidth(1), s.BorderColor(s.Transparent),
										)
									}
								})
							}
						})
					}

					filterGroups := func(groups []autoShopGroup) ([]autoShopGroup, [][]autoShopGoods, []int, int, int) {
						var matched []autoShopGroup
						var goodsList [][]autoShopGoods
						var sels []int
						totalCount, totalSel := 0, 0
						for _, shop := range groups {
							if shop.Tab != tab {
								continue
							}
							shopMatch := query == "" || strings.Contains(strings.ToLower(shop.Name), query)
							visible := make([]autoShopGoods, 0, len(shop.Goods))
							shopSel, visibleSel := 0, 0
							for _, g := range shop.Goods {
								if selected[g.ID] {
									shopSel++
								}
								if shopMatch || strings.Contains(strings.ToLower(g.Name), query) {
									visible = append(visible, g)
									if selected[g.ID] {
										visibleSel++
									}
								}
							}
							if len(visible) == 0 {
								continue
							}
							matched = append(matched, shop)
							goodsList = append(goodsList, visible)
							sels = append(sels, shopSel)
							totalCount += len(visible)
							totalSel += visibleSel
						}
						return matched, goodsList, sels, totalCount, totalSel
					}

					recAll, onceAll := splitAutoShopByRefresh(cat.Shops)
					recGroups, recGoods, recSels, _, _ := filterGroups(recAll)
					onceGroups, onceGoods, onceSels, onceTotal, onceSel := filterGroups(onceAll)

					for i, shop := range recGroups {
						renderShopCard(shop, recGoods[i], recSels[i])
					}

					if len(onceGroups) > 0 {
						expanded := a.autoShopState.showOneTime || query != ""
						caret := "▸"
						if expanded {
							caret = "▾"
						}
						hdrLabel := fmt.Sprintf("%s 永久限购 / 一次性商品（%d 件，已选 %d 件）", caret, onceTotal, onceSel)
						hdr := motionButton().Label(hdrLabel).Style(
							s.Width(s.Fill), s.Height(36), s.Padding(0, 14), s.Radius(12),
							s.Background(a.pal.surface), s.Hover(s.Background(a.pal.hover)),
							s.BorderWidth(1), s.BorderColor(a.pal.line),
							s.Align(s.Center), s.Gap(8),
						).Children(func() {
							ui.Text(hdrLabel).Style(s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(a.pal.muted))
							ui.Box().Style(s.Grow(1))
							hint := "点击展开"
							if expanded {
								hint = "点击收起"
							}
							if query == "" {
								ui.Text(hint).Style(s.FontSize(11.5), s.TextColor(a.pal.muted))
							}
						})
						hdr.OnClick(func() {
							a.autoShopState.showOneTime = !a.autoShopState.showOneTime
							a.invalidate()
						})
						if expanded {
							ui.Column().Key("autoshop-onetime-body").Style(
								s.Width(s.Fill), s.Gap(12),
								ui.Animate(iosDialogBodyFadeMotion),
								s.Enter(s.Opacity(0), s.Translate(0, -6)),
								s.Exit(s.Opacity(0)),
							).Children(func() {
								for i, shop := range onceGroups {
									renderShopCard(shop, onceGoods[i], onceSels[i])
								}
							})
						}
					}

					if len(recGroups) == 0 && len(onceGroups) == 0 {
						a.emptyState("没有匹配的商店或商品")
					}
				})
			})

			// 底部栏
			ui.Row().Style(
				s.Width(s.Fill), s.Height(54), s.NoShrink(true),
				s.Padding(0, 20), s.Gap(10), s.Align(s.Center),
				s.BorderWidth(1, 0, 0, 0), s.BorderColor(a.pal.line),
			).Children(func() {
				ui.Text(fmt.Sprintf("共已选 %d 件 · 勾选实时保存，无需重启游戏", homeSel+uniSel)).Style(
					s.FontSize(12), s.TextColor(a.pal.muted),
				)
				ui.Box().Style(s.Grow(1))
				clearBtn := motionButton().Label("清空当前分页").Style(
					s.Height(30), s.Padding(0, 12), s.Radius(15), s.NoShrink(true),
					s.Background(a.pal.hover),
				).Children(func() {
					ui.Text("清空当前分页").Style(s.FontSize(12), s.TextColor(a.pal.ink))
				})
				clearBtn.OnClick(func() {
					next := map[int]bool{}
					for k, v := range selected {
						next[k] = v
					}
					for _, shop := range cat.Shops {
						if shop.Tab == tab {
							for _, g := range shop.Goods {
								delete(next, g.ID)
							}
						}
					}
					a.saveAutoShopGoods(digest, next)
				})
				doneBtn := motionButton().Label("完成").Style(
					s.Height(30), s.Padding(0, 16), s.Radius(15), s.NoShrink(true),
					s.Background(a.pal.accent),
				).Children(func() {
					ui.Text("完成").Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.Hex("#ffffff")))
				})
				doneBtn.OnClick(func() {
					openSig.Set(false)
				})
			})
		})
	})
}
