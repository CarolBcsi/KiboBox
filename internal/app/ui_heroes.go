package app

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"kogyokubox/internal/data"
)

// nativeHeroesState 保存「我的角色」页的筛选与选中项。
type nativeHeroesState struct {
	selected    string
	selectedSig *ui.Signal[string]
	backdropSig *ui.Signal[string]
	portraitAlt map[string]bool
	buildLevel  map[string]int // 角色手动切换的配装档位（0 表示按角色等级自适应）
	filter      int            // 0 全部 / 1 我的角色 / 2 未拥有
	tip         string         // 当前展开品质说明的锚点键，同一时刻只开一个
	graduation  bool           // 是否处于「毕业」传奇品质对比模式
	detailTab   int            // 右侧详情面板分页：0 配装 / 1 定弦 / 2 技能 / 3 档案
	constFocus  int            // 定弦分页当前聚焦的命座序号（0 表示全部 6 命总览，1~6 表示聚焦单命）
	skillTab    int            // 技能分页当前选中的技能下标
}

type heroPortraitVariant struct {
	label string
	asset string
}

var heroPortraitVariants = map[int][]heroPortraitVariant{
	101010: {
		{label: "桃玉衔香", asset: "portraits/101010.webp"},
		{label: "桃兔绮乐", asset: "portraits/101029.webp"},
	},
	107003: {
		{label: "云间青空", asset: "portraits/107003.webp"},
		{label: "羽梦颂歌", asset: "portraits/107003_p1.webp"},
	},
}

var (
	iconCrescentMoon = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path d="M20.354 15.354A9 9 0 0 1 8.646 3.646 9.003 9.003 0 0 0 12 21a9.003 9.003 0 0 0 8.354-5.646z"/></svg>`))
	iconFullMoon     = ui.MustParseSVG([]byte(`<svg viewBox="0 0 24 24" fill="currentColor"><circle cx="12" cy="12" r="8"/></svg>`))
)

var heroBackdropMotion = &ui.Transition{
	Animation:    ui.Animation{Duration: 380 * time.Millisecond, Ease: ui.CubicBezier(.22, 1, .36, 1)},
	Pose:         true,
	Opacity:      true,
	ExitDuration: 260 * time.Millisecond,
	ExitEase:     ui.CubicBezier(.22, .61, .36, 1),
}

var heroRomaji = map[int]string{
	101003: "KAN YUYU",
	101007: "PONPON",
	101008: "PEIPEI",
	101010: "TOSAN KOGYOKU",
	101014: "RANKOSHI",
	102001: "RIRII",
	103002: "RUBINA",
	104001: "MINAMOTO CHIYO",
	107001: "SHINFORIA",
	107002: "METSA",
	107003: "ABII",
	108001: "TERARA",
	108002: "RURUKA",
	108003: "MIITI",
	108005: "KATARU",
	109001: "MOREN",
	109002: "SHARU",
	111001: "FARANTA",
	112001: "KYASUBERU",
	112002: "ANISU",
	199001: "SEIRINSHA",
	199002: "SEIRINSHA",
	199003: "NONO",
	199008: "MEIPURU",
}

func heroSubtitleName(h data.HeroEquip) string {
	if r := heroRomaji[h.ID]; r != "" {
		return r
	}
	return h.English
}

func (a *nativeApp) heroSelectedSignal() *ui.Signal[string] {
	if a.heroesState.selectedSig == nil {
		a.heroesState.selectedSig = ui.NewSignal(a.heroesState.selected)
	}
	return a.heroesState.selectedSig
}

func (a *nativeApp) heroPortraitIndex(id int) int {
	variants := heroPortraitVariants[id]
	if len(variants) <= 1 {
		return 0
	}
	if a.heroesState.portraitAlt[fmt.Sprint(id)] {
		return 1
	}
	return 0
}

func (a *nativeApp) heroPortraitAsset(id int) string {
	if variants := heroPortraitVariants[id]; len(variants) > 0 {
		return variants[a.heroPortraitIndex(id)].asset
	}
	return fmt.Sprintf("portraits/%d.webp", id)
}

func (a *nativeApp) heroBackdropKey() string {
	sel := a.heroesState.selected
	if sel == "" {
		return ""
	}
	if a.heroesState.portraitAlt[sel] {
		return sel + ":1"
	}
	return sel + ":0"
}

func (a *nativeApp) heroBackdropSignal() *ui.Signal[string] {
	if a.heroesState.backdropSig == nil {
		a.heroesState.backdropSig = ui.NewSignal(a.heroBackdropKey())
	}
	return a.heroesState.backdropSig
}

func (a *nativeApp) toggleHeroPortrait(id int) {
	if len(heroPortraitVariants[id]) <= 1 {
		return
	}
	if a.heroesState.portraitAlt == nil {
		a.heroesState.portraitAlt = map[string]bool{}
	}
	key := fmt.Sprint(id)
	next := !a.heroesState.portraitAlt[key]
	if next {
		a.heroesState.portraitAlt[key] = true
	} else {
		delete(a.heroesState.portraitAlt, key)
	}
	if len(a.heroesState.portraitAlt) > 0 {
		saved := make(map[string]bool, len(a.heroesState.portraitAlt))
		for k, v := range a.heroesState.portraitAlt {
			if v {
				saved[k] = true
			}
		}
		a.settings.HeroPortraitAlt = saved
	} else {
		a.settings.HeroPortraitAlt = nil
	}
	_ = (SettingsService{}).Save(a.settings)
	a.heroBackdropSignal().Set(a.heroBackdropKey())
	a.invalidate()
}

func (a *nativeApp) heroActiveBuildLevel(r heroRow) int {
	if lv := a.heroesState.buildLevel[fmt.Sprint(r.hero.ID)]; lv > 0 {
		return lv
	}
	return data.RecommendedBuildLevel(r.owned, r.lv)
}

func (a *nativeApp) setHeroBuildLevel(heroID, lv int) {
	if a.heroesState.buildLevel == nil {
		a.heroesState.buildLevel = map[string]int{}
	}
	key := fmt.Sprint(heroID)
	wasGrad := a.heroesState.graduation
	a.heroesState.graduation = false
	if a.heroesState.buildLevel[key] == lv && !wasGrad {
		return
	}
	a.heroesState.buildLevel[key] = lv
	a.heroesState.tip = ""
	a.invalidate()
}

func (a *nativeApp) selectHero(id string) {
	if a.heroesState.selected == id {
		return
	}
	a.heroesState.selected = id
	a.heroesState.tip = ""
	a.heroesState.constFocus = 0
	a.heroesState.skillTab = 0
	a.heroSelectedSignal().Set(id)
	a.heroBackdropSignal().Set(a.heroBackdropKey())
}

type heroRow struct {
	hero        data.HeroEquip
	owned       bool
	lv          int
	grade       int
	ownedPieces int
	pieceTotal  int
}

var heroElementColor = map[string]string{
	"火": "#ff6364", "风": "#ff9537", "地": "#ce8556", "木": "#9ed948",
	"冰": "#59d7d4", "水": "#60bbff", "雷": "#708bff", "光": "#e2ca2a",
	"暗": "#8e65da", "无": "#a3c3d0",
}

// tint 把 #rrggbb 拆成带透明度的颜色，用于头像底色与描边。
func tint(hex string, alpha float32) s.Color {
	if len(hex) == 7 && hex[0] == '#' {
		var r, g, b uint8
		fmt.Sscanf(hex[1:3], "%02x", &r)
		fmt.Sscanf(hex[3:5], "%02x", &g)
		fmt.Sscanf(hex[5:7], "%02x", &b)
		return s.RGBA(r, g, b, alpha)
	}
	return s.RGBA(163, 195, 208, alpha)
}

func (a *nativeApp) heroRows(d *data.EquipmentData) []heroRow {
	var owned []data.OwnedHero
	if a.inventory != nil {
		owned = a.inventory.Heroes
	}
	byID := make(map[string]data.OwnedHero, len(owned))
	for _, o := range owned {
		byID[o.ID] = o
	}
	// 星临者（199001 女版 / 199002 男版）同局只能二选一：若已拥有男版则只显示男版，否则只显示女版。
	_, hasFemale := byID["199001"]
	_, hasMale := byID["199002"]
	hiddenStarbornID := "199002"
	if hasMale && !hasFemale {
		hiddenStarbornID = "199001"
	}

	index := data.OwnedAccessoryIndex(a.inventory)
	rows := make([]heroRow, 0, len(d.Heroes))
	for id, h := range d.Heroes {
		if id == hiddenStarbornID {
			continue
		}
		o, ok := byID[id]
		row := heroRow{hero: h, owned: ok, lv: o.Level, grade: o.Grade}
		if build, has := h.BuildForLevel(a.heroActiveBuildLevel(row)); has {
			row.pieceTotal = len(build.Pieces)
			row.ownedPieces = build.OwnedPieceCount(index)
		}
		rows = append(rows, row)
	}
	sort.Slice(rows, func(i, j int) bool {
		if rows[i].owned != rows[j].owned {
			return rows[i].owned
		}
		if rows[i].owned && rows[i].lv != rows[j].lv {
			return rows[i].lv > rows[j].lv
		}
		if rows[i].hero.Profession != rows[j].hero.Profession {
			return rows[i].hero.Profession < rows[j].hero.Profession
		}
		return rows[i].hero.Name < rows[j].hero.Name
	})
	return rows
}

func (a *nativeApp) heroesPage() {
	d, err := data.LoadEquipment()
	if err != nil || d == nil {
		ui.Column().Style(s.Width(s.Fill), s.Padding(24), s.Gap(10)).Children(func() {
			ui.Text("配装数据没有载入。").Style(s.FontSize(13), s.TextColor(a.pal.muted))
			if err != nil {
				ui.Text(err.Error()).Style(s.FontSize(12), s.TextColor(a.pal.muted))
			}
		})
		return
	}

	rows := a.heroRows(d)
	if a.heroesState.selected == "" {
		for _, r := range rows {
			if r.owned {
				a.heroesState.selected = fmt.Sprint(r.hero.ID)
				break
			}
		}
	}
	selectedSig := a.heroSelectedSignal()
	if selectedSig.Get() != a.heroesState.selected {
		selectedSig.Set(a.heroesState.selected)
	}
	backdropSig := a.heroBackdropSignal()
	if key := a.heroBackdropKey(); backdropSig.Get() != key {
		backdropSig.Set(key)
	}

	ownedCount := 0
	for _, r := range rows {
		if r.owned {
			ownedCount++
		}
	}

	c := ui.Current()
	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		a.heroBackdrop(c, rows)
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(24, 30, 0, 30)).Children(func() {
			// 页头
			ui.Row().Style(s.Width(s.Fill), s.Height(34), s.Align(s.Center), s.Gap(12)).Children(func() {
				ui.Text("我的角色").Style(s.FontSize(18), s.FontWeight(s.Bold))
				subtitle := fmt.Sprintf("%d 个角色 · 按角色等级自适应配装", len(rows))
				ui.Text(subtitle).Style(s.FontSize(12), s.TextColor(a.pal.muted))
				ui.Box().Style(s.Grow(1))
				labels := []string{
					fmt.Sprintf("全部 %d", len(rows)),
					fmt.Sprintf("我的角色 %d", ownedCount),
					fmt.Sprintf("未拥有 %d", len(rows)-ownedCount),
				}
				ui.Row().Style(
					s.Background(a.pal.surface), s.Radius(10), s.Padding(3), s.Gap(2),
					s.BorderWidth(1), s.BorderColor(a.pal.line),
				).Children(func() {
					for i, label := range labels {
						idx, text := i, label
						active := a.heroesState.filter == idx
						fg := a.pal.muted
						weight := s.Medium
						if active {
							fg = a.pal.ink
							weight = s.Semibold
						}
						b := ui.ButtonBase().Style(
							s.Height(24), s.Padding(0, 11), s.Radius(7),
							s.Position(s.Relative), s.Align(s.Center), s.Justify(s.Center),
						).Children(func() {
							if active {
								a.selectionPill("heroes-filter", 7, a.pal.paper, selectionPillMotion,
									s.ZIndex(0), s.Shadow(pillIndicatorShadow)).Key("pill")
							}
							ui.Text(text).Style(
								s.FontSize(12), s.FontWeight(weight), s.TextColor(fg),
								s.NoWrap(true), s.Position(s.Relative), s.ZIndex(1),
							)
						})
						b.OnClick(func() {
							if a.heroesState.filter != idx {
								a.heroesState.filter = idx
								a.invalidate()
							}
						})
					}
				})
			})
			ui.Box().Style(s.Height(14))

			// 左网格 + 右详情
			ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.Gap(18), s.Align(s.Start)).Children(func() {
				ui.ScrollView().TrackScroll(a.scrollState("page:heroes")).Style(s.Grow(1), s.Height(s.Fill)).Children(func() {
					ui.Column().Style(s.Width(s.Fill), s.Padding(0, 0, 20, 0)).Children(func() {
						a.heroGrid(rows)
					})
				})
				ui.Dynamic(func() {
					_ = selectedSig.Get()
					a.heroDetailPanel(d, rows)
				})
			})
		})
	})
}

// heroBackdropRect 计算背景立绘的摆放矩形：等比铺满容器（Cover），并以底边对齐（top = ch - dh），
// 只从顶部裁掉多余留白，确保底部人物腿部画面完整贴底。
func heroBackdropRect(cw, ch float32, imgW, imgH int) (left, top, dw, dh float32) {
	if cw <= 0 || ch <= 0 || imgW <= 0 || imgH <= 0 {
		return 0, 0, cw, ch
	}
	scale := max(cw/float32(imgW), ch/float32(imgH))
	dw = float32(imgW) * scale
	dh = float32(imgH) * scale
	return (cw - dw) / 2, ch - dh, dw, dh
}

// heroBackdrop 把选中角色的立绘铺成整个页面的背景，点谁换谁，切换时做柔和交叉叠化与微缩沉降。
func (a *nativeApp) heroBackdrop(host *ui.Context, rows []heroRow) {
	rowIDs := make(map[string]int, len(rows))
	for _, r := range rows {
		rowIDs[fmt.Sprint(r.hero.ID)] = r.hero.ID
	}
	backdropSig := a.heroBackdropSignal()
	ui.Box().Style(
		s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
		s.Width(s.Fill), s.Overflow(s.Clip),
	).Children(func() {
		ui.DynamicOn(backdropSig.Get, func(key string) {
			sel, _, _ := strings.Cut(key, ":")
			id := rowIDs[sel]
			if id == 0 {
				return
			}
			bmp := a.assets.fullBitmap(a.heroPortraitAsset(id))
			if bmp == nil {
				return
			}
			imgW, imgH := bmp.Size()
			ui.Box().Style(
				s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
				s.Overflow(s.Clip),
				ui.Animate(heroBackdropMotion),
				s.Enter(s.Opacity(0), s.TranslatePercent(3.5, 0), s.Scale(1.04)),
				s.Exit(s.Opacity(0), s.TranslatePercent(-2.5, 0)),
			).Children(func() {
				ui.Image(bmp).Style(
					s.Position(s.Absolute),
					s.Dynamic(func() s.Attr {
						sz := host.Size().Get()
						if sz.Width <= 0 || sz.Height <= 0 {
							return s.Of(s.Left(0), s.Bottom(0), s.Width(s.Fill), s.Height(s.Fill))
						}
						left, _, dw, dh := heroBackdropRect(sz.Width, sz.Height, imgW, imgH)
						return s.Of(s.Left(left), s.Bottom(0), s.Width(dw), s.Height(dh))
					}),
				)
			})
		})
		// 一层薄纱把画面压柔，上面的半透明卡片才压得住字。
		ui.Box().Style(
			s.Position(s.Absolute), s.Top(0), s.Left(0), s.Right(0), s.Bottom(0),
			s.Background(a.heroBackdropVeil()),
		)
	})
}

// heroBackdropVeil 是整页背景的柔化层。
func (a *nativeApp) heroBackdropVeil() s.Color {
	if a.dark {
		return s.RGBA(20, 20, 22, 0.55)
	}
	return s.RGBA(247, 247, 249, 0.68)
}

// heroGlass 是浮在背景上的卡片底色。
func (a *nativeApp) heroGlass(alpha float32) s.Color {
	if a.dark {
		return s.RGBA(28, 28, 31, alpha+0.16)
	}
	return s.RGBA(255, 255, 255, alpha)
}

func (a *nativeApp) heroGrid(rows []heroRow) {
	visible := make([]heroRow, 0, len(rows))
	for _, r := range rows {
		switch a.heroesState.filter {
		case 1:
			if !r.owned {
				continue
			}
		case 2:
			if r.owned {
				continue
			}
		}
		visible = append(visible, r)
	}
	if len(visible) == 0 {
		ui.Text("这个筛选下没有角色。").Style(s.FontSize(13), s.TextColor(a.pal.muted), s.Padding(8, 2))
		return
	}
	ui.Row().Style(s.Width(s.Fill), s.Wrap(true), s.Gap(12)).Children(func() {
		for _, r := range visible {
			a.heroCard(r)
		}
	})
}

// heroAvatar 优先用 wiki 抓下来的角色头像，缺图时退回元素字圆底。
func (a *nativeApp) heroAvatar(heroID int, element string, name string, size float32, font float32) {
	if bmp := a.assets.bitmap(fmt.Sprintf("heroes/%d.webp", heroID), int(size*3)); bmp != nil {
		ui.Image(bmp).Fit(ui.Cover).Style(
			s.Width(size), s.Height(size), s.Radius(size/2),
			s.Overflow(s.Clip), s.NoShrink(true),
		)
		return
	}
	color := heroElementColor[element]
	if color == "" {
		color = "#a3c3d0"
	}
	initial := []rune(element)
	label := "?"
	if len(initial) > 0 {
		label = string(initial[0])
	}
	ui.Row().Style(
		s.Width(size), s.Height(size), s.Radius(size/2),
		s.Background(tint(color, 0.14)),
		s.BorderWidth(1), s.BorderColor(tint(color, 0.28)),
		s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true),
	).Children(func() {
		ui.Text(label).Style(s.FontSize(font), s.FontWeight(s.Bold), s.TextColor(s.Hex(color)))
	})
}

func (a *nativeApp) heroCard(r heroRow) {
	heroID := fmt.Sprint(r.hero.ID)
	selectedSig := a.heroSelectedSignal()
	build, hasBuild := r.hero.BuildForLevel(a.heroActiveBuildLevel(r))
	motion := motionButton().Style(
		s.Width(214), s.Padding(11, 12), s.Radius(12),
		s.Background(a.heroGlass(0.58)), s.BorderWidth(1),
		s.Dynamic(func() s.Attr {
			if selectedSig.Get() == heroID {
				return s.BorderColor(a.pal.accent)
			}
			return s.BorderColor(a.pal.line)
		}),
		s.Hover(s.Background(a.heroGlass(0.74))),
	).Children(func() {
		// 按钮内容是横向布局，卡片必须自己包一层列。
		ui.Column().Style(s.Width(s.Fill), s.MinWidth(0)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(9)).Children(func() {
				a.heroAvatar(r.hero.ID, r.hero.Element, r.hero.Name, 38, 13)
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
					ui.Text(r.hero.Name).Style(s.FontSize(13.5), s.FontWeight(s.Bold))
					if r.owned {
						ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
							ui.Text(fmt.Sprintf("Lv %d", r.lv)).Style(s.FontSize(11), s.TextColor(a.pal.muted))
							a.heroGradeTag(r.grade)
						})
					} else {
						ui.Text("未拥有").Style(s.FontSize(11), s.TextColor(a.pal.muted))
					}
				})
				a.rarityTag(r.hero.Rarity)
			})
			var boundPet *nativePet
			if r.owned {
				boundPet = a.heroBoundPet(r.hero.ID)
			}
			ui.Row().Style(s.Width(s.Fill), s.Align(s.End), s.Gap(6), s.Margin(7, 0, 0, 0)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
					ui.Text(fmt.Sprintf("%s · %s", r.hero.ElementLabel(), r.hero.Profession)).Style(
						s.FontSize(11), s.TextColor(a.pal.muted), s.MaxLines(1), s.Ellipsis("…"),
					)
					if hasBuild {
						setName := build.SetName
						if setName == "" {
							setName = "散件过渡配装"
						}
						line := fmt.Sprintf("%s · %d 个本", setName, len(build.Dungeons))
						if r.pieceTotal > 0 {
							line = fmt.Sprintf("%s · 已有 %d/%d", setName, r.ownedPieces, r.pieceTotal)
						}
						ui.Text(line).Style(
							s.FontSize(11), s.TextColor(a.pal.muted), s.MaxLines(1), s.Ellipsis("…"),
						)
					}
				})
				if boundPet != nil {
					item := a.catalogItemByID(fmt.Sprint(boundPet.PetID))
					firstElement := ""
					if item != nil && len(item.Facets["元素"]) > 0 {
						firstElement = item.Facets["元素"][0]
					}
					tones := elementPalette(firstElement, a.dark)
					glow := a.petPortraitGlow(tones.tint, true)
					ui.Box().Style(
						s.Width(32), s.Height(32), s.Radius(8), s.Overflow(s.Clip), s.NoShrink(true),
						s.BorderWidth(1), s.BorderColor(a.pal.line),
						s.Align(s.Center), s.Justify(s.Center), ui.GradientFill(glow),
					).Children(func() {
						a.petArtElementFiltered(boundPet, 28, false, false)
					})
				}
			})
		})
	})
	motion.OnClick(func() {
		a.selectHero(heroID)
	})
}

// rarityTag 显示角色星级。配表里的 rarity 是 0 基档位（3 → 4★、4 → 5★），所以要 +1。
func (a *nativeApp) rarityTag(rarity int) {
	stars := rarity + 1
	bg, fg := s.Hex("#eef0f5"), s.Hex("#6b6f80")
	if stars >= 5 {
		bg, fg = s.Hex("#fdf3e3"), s.Hex("#a5661b")
	}
	ui.Row().Style(s.Padding(1, 5), s.Radius(5), s.Background(bg), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
		ui.Text(fmt.Sprintf("%d★", stars)).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(fg))
	})
}

// heroGradeTag 显示角色命座（heroGrade：0~6 命）。满命用主题红柔底高亮，1~5 命用暖色徽章，0 命低对比灰底。
func (a *nativeApp) heroGradeTag(grade int) {
	if grade < 0 {
		grade = 0
	}
	bg, fg := s.RGBA(128, 128, 128, 0.12), a.pal.muted
	bold := false
	if grade >= 6 {
		bg, fg = a.pal.accentSoft, a.pal.accent
		bold = true
	} else if grade > 0 {
		if a.dark {
			bg, fg = s.RGBA(245, 158, 11, 0.18), s.Hex("#fbbf24")
		} else {
			bg, fg = s.Hex("#fef3c7"), s.Hex("#b45309")
		}
		bold = true
	}
	attrs := []s.Attr{s.FontSize(10), s.TextColor(fg), s.NoWrap(true)}
	if bold {
		attrs = append(attrs, s.FontWeight(s.Bold))
	}
	ui.Row().Style(s.Padding(1, 5), s.Radius(5), s.Background(bg), s.Align(s.Center), s.Justify(s.Center), s.NoShrink(true)).Children(func() {
		ui.Text(fmt.Sprintf("%d命", grade)).Style(attrs...)
	})
}

func (a *nativeApp) heroDetailPanel(d *data.EquipmentData, rows []heroRow) {
	var current *heroRow
	for i := range rows {
		if fmt.Sprint(rows[i].hero.ID) == a.heroesState.selected {
			current = &rows[i]
			break
		}
	}
	ui.Column().Style(
		s.Width(392), s.NoShrink(true), s.MaxHeight(s.Fill), s.MinHeight(0),
		s.Background(a.heroGlass(0.68)), s.Radius(12), s.BorderWidth(1), s.BorderColor(a.pal.line),
		s.Margin(0, 0, 20, 0), s.Overflow(s.Clip),
	).Children(func() {
		if current == nil {
			ui.Text("选一个角色。").Style(s.FontSize(13), s.TextColor(a.pal.muted), s.Padding(16))
			return
		}
		ui.Column().Style(s.Width(s.Fill), s.MinHeight(0)).Children(func() {
			a.heroDetailHead(*current)
			a.heroDetailTabs()
			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(a.pal.line))
			ui.ScrollView().Style(s.Width(s.Fill), s.MinHeight(0)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(14, 16, 16, 16)).Children(func() {
					switch a.heroesState.detailTab {
					case 1:
						a.heroConstellationsBody(*current)
					case 2:
						a.heroSkillsBody(*current)
					case 3:
						a.heroProfileBody(*current)
					default:
						a.heroDetailBody(d, *current)
					}
				})
			})
		})
	})
}

func (a *nativeApp) heroDetailHead(r heroRow) {
	ui.Row().Style(s.Width(s.Fill), s.Padding(14, 16, 13, 16), s.Gap(11), s.Align(s.Center)).Children(func() {
		a.heroAvatar(r.hero.ID, r.hero.Element, r.hero.Name, 50, 16)
		ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Gap(3)).Children(func() {
			ui.Row().Style(s.Gap(7), s.Align(s.Center)).Children(func() {
				ui.Text(r.hero.Name).Style(s.FontSize(16), s.FontWeight(s.Bold))
				if variants := heroPortraitVariants[r.hero.ID]; len(variants) > 1 {
					idx := a.heroPortraitIndex(r.hero.ID)
					icon := iconCrescentMoon
					fg := a.pal.muted
					if idx == 1 {
						icon = iconFullMoon
						fg = a.pal.accent
					}
					btn := motionButton().Style(
						s.Width(22), s.Height(22), s.Radius(6),
						s.Align(s.Center), s.Justify(s.Center),
						s.Hover(s.Background(s.RGBA(128, 128, 128, 0.12))),
					).Children(func() {
						ui.Icon(icon).Style(s.Width(13), s.Height(13), s.TextColor(fg))
					})
					btn.OnClick(func() {
						a.toggleHeroPortrait(r.hero.ID)
					})
				}
				ui.Text(heroSubtitleName(r.hero)).Style(s.FontSize(11), s.TextColor(a.pal.muted))
				a.rarityTag(r.hero.Rarity)
				if r.owned {
					a.heroGradeTag(r.grade)
				}
			})
			line := fmt.Sprintf("%s · %s", r.hero.ElementLabel(), r.hero.Profession)
			if r.owned {
				line = fmt.Sprintf("Lv %d · %s", r.lv, line)
			} else {
				line = "未拥有 · " + line
			}
			if r.pieceTotal > 0 {
				line = fmt.Sprintf("%s · 配装 %d/%d", line, r.ownedPieces, r.pieceTotal)
			}
			ui.Text(line).Style(s.FontSize(11.5), s.TextColor(a.pal.muted))
		})
	})
}

// heroBoundPet 查找该角色当前编队携带的出战奇波。
func (a *nativeApp) heroBoundPet(heroID int) *nativePet {
	if a.pets == nil || heroID <= 0 {
		return nil
	}
	idStr := fmt.Sprint(heroID)
	for i := range a.pets.Pets {
		p := &a.pets.Pets[i]
		hid := petHeroID(p)
		if hid == "" {
			continue
		}
		if hero, ok := a.pets.HeroNames[hid]; ok && hero.ConfigID == heroID {
			return p
		}
		if hid == idStr {
			return p
		}
	}
	return nil
}

// heroBoundPetCard 在角色详情「配装」页顶部展示当前编队出战的奇波，点击可直达「我的奇波」详情。
func (a *nativeApp) heroBoundPetCard(r heroRow) {
	if !r.owned || a.pets == nil {
		return
	}
	pet := a.heroBoundPet(r.hero.ID)
	if pet == nil {
		ui.Row().Style(
			s.Width(s.Fill), s.Padding(8, 11), s.Radius(10),
			s.Background(a.heroGlass(0.60)), s.BorderWidth(1), s.BorderColor(a.pal.line),
			s.Align(s.Center), s.Gap(8),
		).Children(func() {
			ui.Text("出战奇波").Style(s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(a.pal.muted))
			ui.Box().Style(s.Grow(1))
			ui.Text("暂未编队").Style(s.FontSize(11), s.TextColor(a.pal.muted))
		})
		ui.Box().Style(s.Height(10))
		return
	}

	item := a.catalogItemByID(fmt.Sprint(pet.PetID))
	firstElement := ""
	if item != nil && len(item.Facets["元素"]) > 0 {
		firstElement = item.Facets["元素"][0]
	}
	tones := elementPalette(firstElement, a.dark)
	portraitGlow := a.petPortraitGlow(tones.tint, true)

	btn := motionButton().Style(
		s.Width(s.Fill), s.Padding(9, 11), s.Radius(11),
		s.Background(a.heroGlass(0.84)), s.BorderWidth(1), s.BorderColor(a.pal.line),
		s.Align(s.Center), s.Gap(10),
		s.Hover(s.BorderColor(a.pal.accent), s.Background(a.heroGlass(0.94))),
	).Children(func() {
		// 左侧带元素柔光的奇波原画
		ui.Box().Style(
			s.Width(46), s.Height(46), s.Radius(10), s.Overflow(s.Clip), s.NoShrink(true),
			s.Align(s.Center), s.Justify(s.Center), ui.GradientFill(portraitGlow),
		).Children(func() {
			a.petArtElementFiltered(pet, 42, false, false)
		})

		// 中间奇波名称、等级、评级、特殊标记与评分
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(5)).Children(func() {
				ui.Text("出战").Style(
					s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(a.pal.accent),
					s.Padding(1, 5), s.Radius(5), s.Background(a.pal.accentSoft), s.NoWrap(true),
				)
				name := strings.TrimSpace(pet.Name)
				if name == "" && item != nil {
					name = item.Name
				}
				if name == "" {
					name = fmt.Sprintf("奇波 #%d", pet.PetID)
				}
				ui.Text(name).Style(
					s.FontSize(13), s.FontWeight(s.Bold), s.TextColor(a.pal.ink),
					s.MaxLines(1), s.Ellipsis("…"),
				)
				ui.Text(fmt.Sprintf("Lv.%d", pet.Lv)).Style(
					s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(a.pal.muted), s.NoWrap(true),
				)
				if grade := petGradeLetter(pet.GradeRank); grade != "" {
					letterBG, letterFG := s.Hex("#e8efe4"), s.Hex("#3c6a4f")
					if a.dark {
						letterBG, letterFG = s.Hex("#28362c"), s.Hex("#9cd0ad")
					}
					if grade == "S" || grade == "SS" || grade == "SSS" {
						letterBG, letterFG = s.Hex("#f8ecd0"), s.Hex("#815414")
						if a.dark {
							letterBG, letterFG = s.Hex("#3d311c"), s.Hex("#f0c476")
						}
					}
					ui.Box().Style(s.Padding(1, 5), s.Radius(4), s.Background(letterBG), s.NoShrink(true)).Children(func() {
						ui.Text(grade).Style(s.FontSize(9.5), s.FontWeight(s.Bold), s.TextColor(letterFG), s.NoWrap(true))
					})
				}
			})

			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(5)).Children(func() {
				meta := fmt.Sprintf("评分 %s", a.fmtCount(pet.Grade))
				if pet.FavorLV > 0 {
					meta += fmt.Sprintf(" · 好感 %d", pet.FavorLV)
				}
				if pet.Rank > 0 {
					meta += fmt.Sprintf(" · %d阶", pet.Rank)
				}
				ui.Text(meta).Style(s.FontSize(11), s.TextColor(a.pal.muted), s.NoWrap(true))
				for _, flag := range petFlags(pet) {
					a.petFlagBadge(flag, flag == "星彩")
				}
			})
		})

		ui.Text("›").Style(s.FontSize(16), s.TextColor(a.pal.muted), s.NoShrink(true))
	})
	petGUID := pet.GUID
	btn.OnClick(func() {
		if petGUID == "" {
			return
		}
		a.petsState.box = ""
		a.pickPet(petGUID)
		a.setPage(nativePagePets)
	})
	ui.Box().Style(s.Height(10))
}

func (a *nativeApp) heroDetailBody(d *data.EquipmentData, r heroRow) {
	a.heroBoundPetCard(r)

	graduating := a.heroesState.graduation
	var (
		build data.HeroBuild
		ok    bool
	)
	if graduating {
		build, ok = r.hero.FinalBuild()
	} else {
		build, ok = r.hero.BuildForLevel(a.heroActiveBuildLevel(r))
	}
	if !ok {
		ui.Text("这个角色还没有配装数据。").Style(s.FontSize(12.5), s.TextColor(a.pal.muted))
		return
	}

	// 套装块
	set, hasSet := d.Sets[fmt.Sprint(build.SetID)]
	setTitle := build.SetName
	if setTitle == "" {
		setTitle = "散件过渡配装"
	}
	ui.Column().Style(s.Width(s.Fill), s.Padding(10, 11), s.Radius(10), s.Background(a.heroGlass(0.80)), s.Gap(6)).Children(func() {
		ui.Row().Style(s.Gap(7), s.Align(s.Center)).Children(func() {
			ui.Text(setTitle).Style(s.FontSize(13), s.FontWeight(s.Bold))
			if build.SetID > 0 {
				ui.Text("4 件套").Style(s.FontSize(11), s.TextColor(a.pal.muted))
			}
		})
		if hasSet {
			for _, key := range []string{"2", "4"} {
				if text := set.Effects[key]; text != "" {
					ui.Row().Style(s.Width(s.Fill), s.Gap(6)).Children(func() {
						ui.Text(key+"件").Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(a.pal.accent), s.NoShrink(true))
						ui.Text(text).Style(s.FontSize(11.5), s.TextColor(a.pal.muted))
					})
				}
			}
		}
	})
	ui.Box().Style(s.Height(12))

	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
		modeTitle := fmt.Sprintf("推荐配装 · %d 级档", build.Level)
		if graduating {
			modeTitle = "毕业配装 · 传奇品质"
		}
		ui.Text(modeTitle).Style(s.FontSize(11), s.TextColor(a.pal.muted))
		ui.Box().Style(s.Grow(1))
		ui.Row().Style(
			s.Background(a.pal.surface), s.Radius(8), s.Padding(2), s.Gap(2),
			s.BorderWidth(1), s.BorderColor(a.pal.line), s.Align(s.Center),
		).Children(func() {
			if levels := r.hero.BuildLevels(); len(levels) > 1 {
				for _, lv := range levels {
					targetLv := lv
					active := !graduating && build.Level == targetLv
					fg := a.pal.muted
					if active {
						fg = a.pal.accent
					}
					b := ui.ButtonBase().Style(
						s.Height(20), s.Padding(0, 7), s.Radius(6),
						s.Position(s.Relative), s.Align(s.Center), s.Justify(s.Center),
					).Children(func() {
						if active {
							a.selectionPill("hero-build-tier", 6, a.pal.paper, selectionPillMotion,
								s.ZIndex(0), s.BorderWidth(1), s.BorderColor(a.pal.accent)).Key("pill")
						}
						ui.Text(fmt.Sprintf("%d级", targetLv)).Style(
							s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(fg),
							s.NoWrap(true), s.Position(s.Relative), s.ZIndex(1),
						)
					})
					b.OnClick(func() {
						a.setHeroBuildLevel(r.hero.ID, targetLv)
					})
				}
			}
			gradFG := a.pal.muted
			if graduating {
				gradFG = a.pal.accent
			}
			gradBtn := ui.ButtonBase().Style(
				s.Height(20), s.Padding(0, 7), s.Radius(6),
				s.Position(s.Relative), s.Align(s.Center), s.Justify(s.Center),
			).Children(func() {
				if graduating {
					a.selectionPill("hero-build-tier", 6, a.pal.paper, selectionPillMotion,
						s.ZIndex(0), s.BorderWidth(1), s.BorderColor(a.pal.accent)).Key("pill")
				}
				ui.Text("毕业").Style(
					s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(gradFG),
					s.NoWrap(true), s.Position(s.Relative), s.ZIndex(1),
				)
			})
			gradBtn.OnClick(func() {
				a.heroesState.graduation = !a.heroesState.graduation
				a.invalidate()
			})
		})
	})
	ui.Box().Style(s.Height(8))

	for _, piece := range build.Pieces {
		a.heroPieceRow(d, build.Level, piece, graduating)
	}

	// 汇总
	ui.Box().Style(s.Height(12))
	ui.Column().Style(s.Width(s.Fill), s.Padding(11, 12), s.Radius(10), s.Background(s.RGBA(251, 234, 240, 0.74)), s.Gap(6)).Children(func() {
		ui.Text(fmt.Sprintf("这套要刷 %d 个本", len(build.Dungeons))).Style(s.FontSize(12.5), s.FontWeight(s.Bold), s.TextColor(s.Hex("#ae2e43")))
		ui.Row().Style(s.Wrap(true), s.Gap(5)).Children(func() {
			for _, dun := range build.Dungeons {
				ui.Row().Style(s.Padding(3, 8), s.Radius(6), s.Background(s.RGBA(255, 255, 255, 0.50)), s.Align(s.Center)).Children(func() {
					ui.Text(dun).Style(s.FontSize(10.5), s.FontWeight(s.Bold), s.TextColor(s.Hex("#ae2e43")))
				})
			}
		})
		ui.Row().Style(s.Width(s.Fill), s.Gap(2), s.Align(s.Center)).Children(func() {
			ui.Text("同一件装备还要掷品质，金色按一局 3 次判定折算。").Style(s.FontSize(11), s.TextColor(s.Hex("#8b4a58")))
		})
	})
}

func (a *nativeApp) heroEquipIconStyle(hasOwned bool, quality int) (bg, border s.Color) {
	if !hasOwned {
		return a.pal.surface, a.pal.line
	}
	hex := ""
	switch quality {
	case 5: // 传奇
		hex = "#e5a63b"
	case 4: // 史诗
		hex = "#9e6be6"
	case 3: // 精良
		hex = "#4f9be8"
	case 2: // 进阶
		hex = "#4caf7a"
	default: // 新手或未知
		return a.pal.surface, a.pal.line
	}
	bgAlpha, borderAlpha := float32(0.18), float32(0.48)
	if a.dark {
		bgAlpha, borderAlpha = 0.24, 0.55
	}
	return tint(hex, bgAlpha), tint(hex, borderAlpha)
}

func heroEquipTargetQuality(buildLevel int, piece data.EquipPiece) int {
	if buildLevel >= 45 || piece.LegendPerRun > 0 {
		return 5
	}
	if buildLevel >= 30 {
		return 4
	}
	if piece.Rarity > 0 {
		return piece.Rarity
	}
	return 1
}

func (a *nativeApp) heroPieceRow(d *data.EquipmentData, buildLevel int, piece data.EquipPiece, graduating bool) {
	ownedIdx, hasOwned := data.OwnedAccessoryIndex(a.inventory)[piece.ID]
	iconBg, iconBorder := a.heroEquipIconStyle(true, heroEquipTargetQuality(buildLevel, piece))
	ui.Row().Style(
		s.Width(s.Fill), s.Padding(8, 10), s.Radius(9), s.Gap(8), s.Align(s.Center),
		s.Background(a.heroGlass(0.70)), s.BorderWidth(1), s.BorderColor(a.pal.line),
		s.Margin(0, 0, 7, 0),
	).Children(func() {
		ui.Text(piece.Slot).Style(s.FontSize(10.5), s.TextColor(a.pal.muted), s.Width(24), s.NoShrink(true))
		if bmp := a.assets.bitmap(fmt.Sprintf("equipment/%d.webp", piece.ID), 96); bmp != nil {
			ui.Box().Style(
				s.Width(34), s.Height(34), s.Radius(7), s.NoShrink(true),
				s.Background(iconBg), s.BorderWidth(1), s.BorderColor(iconBorder),
				s.Align(s.Center), s.Justify(s.Center), s.Overflow(s.Clip),
			).Children(func() {
				ui.Image(bmp).Fit(ui.Contain).Style(s.Width(30), s.Height(30))
			})
		}
		ui.Column().Style(s.Grow(1), s.MinHeight(0), s.Gap(3)).Children(func() {
			ui.Text(piece.Name).Style(s.FontSize(12.5), s.FontWeight(s.Bold))
			ui.Row().Style(s.Wrap(true), s.Gap(4)).Children(func() {
				for _, dun := range piece.Dungeons {
					ui.Row().Style(s.Padding(2, 6), s.Radius(5), s.Background(s.RGBA(255, 255, 255, 0.55)), s.Align(s.Center)).Children(func() {
						ui.Text(dun).Style(s.FontSize(10), s.TextColor(s.Hex("#5a6072")))
					})
				}
			})
		})
		if graduating {
			if hasOwned && ownedIdx.BestQuality >= 5 {
				ui.Row().Style(s.Gap(3), s.Align(s.Center), s.NoShrink(true)).Children(func() {
					ui.Text("传奇").Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(s.Hex("#2f7d4f")))
					ui.Icon(iconCheck).Style(s.Width(11), s.Height(11), s.TextColor(s.Hex("#2f7d4f")))
				})
			} else {
				ui.Row().Style(s.Gap(5), s.Align(s.Center), s.NoShrink(true)).Children(func() {
					if hasOwned {
						quality := d.QualityName(ownedIdx.BestQuality)
						text := "传奇（已有）"
						if quality != "" {
							text = "传奇（已有" + quality + "）"
						}
						ui.Text(text).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(s.Hex("#b57f24")), s.NoShrink(true))
					} else {
						ui.Text("传奇（未获取）").Style(s.FontSize(10), s.TextColor(a.pal.muted), s.NoShrink(true))
					}
					a.heroLegendInfoButton(fmt.Sprintf("grad:%d", piece.ID), piece)
				})
			}
		} else if hasOwned {
			quality := d.QualityName(ownedIdx.BestQuality)
			label := "已有"
			if quality != "" {
				label = "已有 · " + quality
			}
			ui.Text(label).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(s.Hex("#2f7d4f")), s.NoShrink(true))
		} else {
			a.heroLegendTag(fmt.Sprintf("piece:%d", piece.ID), piece)
		}
	})
}

// heroLegendTag 显示这件装备的金色（传奇）概率；没有掉落数据时退回「暂未获取」。
// 概率是一局 1 倍（3 次判定）至少出一件金色的值，点感叹号能看到口径。
func (a *nativeApp) heroLegendTag(key string, piece data.EquipPiece) {
	ui.Row().Style(s.Gap(5), s.Align(s.Center), s.NoShrink(true)).Children(func() {
		if piece.LegendPerRun > 0 {
			ui.Text(fmt.Sprintf("金 %.1f%%", piece.LegendPerRun*100)).Style(
				s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(s.Hex("#b57f24")), s.NoShrink(true))
		} else {
			ui.Text("暂未获取").Style(s.FontSize(10), s.TextColor(a.pal.muted), s.NoShrink(true))
		}
		a.heroLegendInfoButton(key, piece)
	})
}

func (a *nativeApp) heroLegendInfoButton(key string, piece data.EquipPiece) {
	open := ui.NewSignal(a.heroesState.tip == key)
	hasRate := piece.LegendPerRun > 0
	btn := motionButton().Style(
		s.Width(13), s.Height(13), s.Radius(7), s.NoShrink(true),
		s.Background(s.Transparent), s.BorderWidth(1), s.BorderColor(a.pal.muted),
		s.Align(s.Center), s.Justify(s.Center),
		s.Hover(s.Background(a.pal.hover)),
	)
	btn.Children(func() {
		ui.Text("!").Style(s.FontSize(9), s.FontWeight(s.Bold), s.TextColor(a.pal.muted))
	})
	btn.OnClick(func() {
		if a.heroesState.tip == key {
			a.heroesState.tip = ""
		} else {
			a.heroesState.tip = key
		}
		open.Set(a.heroesState.tip == key)
		a.invalidate()
	})
	ui.PopoverBase(btn, open, func(panel ui.Element) {
		panel.Style(append([]s.Attr{s.Width(272)}, popoverEnter(false)...)...)
		a.glassPopoverCard(272, 1, func() {
			ui.Column().Style(s.Width(262), s.Padding(7, 8), s.Gap(7)).Children(func() {
				ui.Text("金色概率").Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(a.pal.ink))
				if !hasRate {
					ui.Text("这件装备还没匹配到掉落池，概率暂时算不出来。").Style(s.FontSize(11), s.TextColor(a.pal.muted), s.LineHeight(1.5))
					return
				}
				ui.Text(fmt.Sprintf("副本 %s，这件占该局掉落池的 %.1f%%，其中传奇权重 %.1f%%，单次约 %.2f%%。",
					piece.Dungeon, piece.DropRate*100, piece.LegendOnce/piece.DropRate*100, piece.LegendOnce*100)).Style(s.FontSize(11), s.TextColor(a.pal.muted), s.LineHeight(1.5))
				ui.Text(fmt.Sprintf("一局 1 倍给 3 次判定，约 %.1f%% 至少出一件金色；三倍 9 次约 %.1f%%。",
					piece.LegendPerRun*100, (1-math.Pow(1-piece.LegendOnce, 9))*100)).Style(s.FontSize(11), s.TextColor(a.pal.muted), s.LineHeight(1.5))
				ui.Text("客户端表里没有“每局最多几件金色”的配置，上限还没实测出来。").Style(s.FontSize(11), s.TextColor(a.pal.muted), s.LineHeight(1.5))
			})
		})
	}, ui.Placement{Side: ui.SideBottom, Align: s.Center, Offset: 6, EdgeMargin: 8})
	ui.Effect(func() {
		if !open.Get() && a.heroesState.tip == key {
			a.heroesState.tip = ""
		}
	})
}
