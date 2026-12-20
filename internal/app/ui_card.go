package app

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// cardView 是图鉴卡片的独立组件，对应旧版 .card / renderCard：
// 元素色大图区（双圈装饰 + 编号 + 元素徽章）、名称与阶段、标签、两行摘要。
// 页面只负责把 nativeCatalogItem 折成 cardModel，不再各自拼卡片。

type cardSummaryRow struct {
	Label string
	Value string
}

// cardBadgeModel 是卡片上的一枚强度徽章：T0 用金底，其余用蓝底。
type cardBadgeModel struct {
	Text string
	Tier string
}

type cardModel struct {
	ID       string
	Name     string
	Number   string
	Stage    string
	Element  string
	Elements []string
	Art      string
	PixelArt bool
	Fallback string
	Badges   []cardBadgeModel
	Tags     []string
	Summary  []cardSummaryRow
}

const (
	cardArtHeight float32 = 160
	cardMinWidth  float32 = 175
)

// main 的卡片 hover 是 140ms：上浮 3px，同时出现大范围浅阴影。
var cardHoverMotion = &ui.Transition{
	Animation: ui.Animation{Duration: 140 * time.Millisecond, Ease: ui.EaseOut},
	Pose:      true,
}

// cardArtGlow composites main's white radial highlight onto the element tint.
func cardArtGlow(tint s.Color) ui.RadialGradient {
	return ui.RadialGradient{
		Stops: []ui.GradientStop{
			{Color: mixColor(s.Hex("#ffffff"), tint, 0.6), At: 0.06},
			{Color: tint, At: 0.65},
		},
		Center: ui.Point{X: 0.5, Y: 0.46},
		Radius: 120,
	}
}

type elementTint struct {
	tint s.Color
	tone s.Color
}

func elementPalette(element string, dark bool) elementTint {
	light := map[string][2]string{
		"木": {"#e1ebd5", "#436345"},
		"火": {"#f2e1d4", "#904d3d"},
		"水": {"#dfeaf1", "#345d79"},
		"风": {"#dcebe5", "#366b61"},
		"冰": {"#deedf0", "#356b82"},
		"雷": {"#eae1f3", "#635189"},
		"地": {"#eee5d1", "#795c38"},
		"光": {"#f2ead1", "#7c642c"},
		"暗": {"#e6e3ee", "#594c74"},
	}
	darkSet := map[string][2]string{
		"木": {"#263b34", "#a3d8bd"},
		"火": {"#432d2c", "#ffb4a7"},
		"水": {"#253745", "#a7d8f1"},
		"风": {"#263b34", "#a3d8bd"},
		"冰": {"#253745", "#a7d8f1"},
		"雷": {"#382d48", "#d4bcf6"},
		"地": {"#413728", "#ead29e"},
		"光": {"#413728", "#ead29e"},
		"暗": {"#382d48", "#d4bcf6"},
	}
	pair, ok := light[element]
	if dark {
		pair, ok = darkSet[element]
	}
	if !ok {
		if dark {
			return elementTint{tint: s.Hex("#2e2e36"), tone: s.Hex("#dedee8")}
		}
		return elementTint{tint: s.Hex("#e3ebe0"), tone: s.Hex("#4e6b55")}
	}
	return elementTint{tint: s.Hex(pair[0]), tone: s.Hex(pair[1])}
}

// catalogCardArt uses the base pixel pose in pixel mode and falls back to
// the illustration when a species has no pixel asset.
func catalogCardArt(item *nativeCatalogItem, style string) (path string, pixel bool) {
	if style != "hd" {
		if path := nativeCatalogPixelArtPath(*item); path != "" {
			return path, true
		}
	}
	return nativeCatalogArtPath(*item), false
}

func (a *nativeApp) catalogPicture(item *nativeCatalogItem, width, height float32) {
	path, pixel := catalogCardArt(item, a.settings.PetArtStyle)
	size := int(max32(width, height))
	var bitmap *ui.Bitmap
	if pixel {
		bitmap = a.assets.pixelBitmap(path, size)
	} else {
		bitmap = a.assets.bitmap(path, size)
	}
	if bitmap == nil {
		a.image("", width, height, nativeInitial(item.Name))
		return
	}
	ui.Image(bitmap).Fit(ui.Contain).Style(s.Width(width), s.Height(height))
}

func (a *nativeApp) catalogCardModel(item *nativeCatalogItem) cardModel {
	first := func(key string) string {
		if values := item.Facets[key]; len(values) > 0 {
			return values[0]
		}
		return ""
	}
	join := func(key, empty string) string {
		text := nativeJoin(item.Facets[key], " · ")
		if text == "" {
			return empty
		}
		return text
	}
	art, pixel := catalogCardArt(item, a.settings.PetArtStyle)
	return cardModel{
		ID:       item.ID,
		Name:     item.Name,
		Number:   item.Number,
		Stage:    join("阶段", ""),
		Element:  first("元素"),
		Elements: item.Facets["元素"],
		Art:      art,
		PixelArt: pixel,
		Fallback: nativeInitial(item.Name),
		Tags:     item.Facets["对决标签"],
		Summary: []cardSummaryRow{
			{Label: "家园", Value: join("家园工种", "—")},
			{Label: "捕捉", Value: join("捕捉地图", "暂无地区")},
		},
	}
}

func (a *nativeApp) cardView(model cardModel, width float32, selected bool, onClick func()) {
	border := a.pal.line
	bg := a.pal.paper
	if selected {
		border = a.pal.accent
	}
	b := ui.ButtonBase().Style(ui.Animate(cardHoverMotion), s.Width(width), s.Radius(15), s.Background(bg), s.BorderWidth(1), s.BorderColor(border), s.Padding(0), s.Align(s.Stretch), s.Justify(s.Start), s.Overflow(s.Clip), s.Hover(s.BorderColor(a.pal.muted), s.Translate(0, -3), s.Shadow(s.BoxShadow{Y: 8, Blur: 22, Color: s.RGBA(22, 22, 31, 0.082)}))).Children(func() {
		ui.Column().Style(s.Width(s.Fill)).Children(func() {
			a.cardArtwork(model)
			ui.Column().Style(s.Width(s.Fill), s.Padding(12, 13, 13, 13), s.Gap(0), s.Justify(s.Start)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Baseline), s.Gap(7)).Children(func() {
					ui.Text(model.Name).Style(s.FontSize(16), s.FontWeight(s.Bold), s.Grow(1))
					if model.Stage != "" {
						ui.Text(model.Stage).Style(s.FontSize(11), s.TextColor(a.pal.muted), s.NoWrap(true))
					}
				})
				if len(model.Badges) > 0 {
					ui.Row().Style(s.Width(s.Fill), s.Gap(5), s.Padding(5, 0, 0, 0)).Children(func() {
						for _, badge := range model.Badges {
							a.cardBadgeModel(badge)
						}
					})
				}
				a.cardTags(model.Tags)
				a.cardSummary(model.Summary)
			})
		})
	})
	if onClick != nil {
		b.OnClick(onClick)
	}
}

// The circle centers follow main's top:50% + translateY(-44%).
var (
	cardArtInnerRing = new(ui.Path).Circle(0, 116*0.06, 57.5)
	cardArtOuterRing = new(ui.Path).Circle(0, 139*0.06, 69).Dash(0, 3, 3)
)

// cardArtwork layers the rings between the element background and the artwork.
func (a *nativeApp) cardArtwork(model cardModel) {
	tones := elementPalette(model.Element, a.dark)
	ui.Box().Style(s.Height(cardArtHeight), s.Margin(7, 7, 0, 7), s.Radius(10), s.Position(s.Relative),
		s.Background(tones.tint), s.Overflow(s.Clip), ui.GradientFill(cardArtGlow(tones.tint))).
		Draw(func(p *ui.Painter, r ui.Rect) {
			p.Transform(ui.Translation(r.X+r.W/2, r.Y+r.H/2), func() {
				p.StrokePath(cardArtInnerRing, 1, s.RGBA(tones.tone.R, tones.tone.G, tones.tone.B, 0.26))
				p.StrokePath(cardArtOuterRing, 1, s.RGBA(tones.tone.R, tones.tone.G, tones.tone.B, 0.16))
			})
		}).Children(func() {
		ui.Box().Style(s.Position(s.Absolute), s.Top(9), s.Left(9), s.Right(9), s.ZIndex(1)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				ui.Text("No. "+model.Number).Style(s.FontSize(11), s.FontWeight(s.Bold), s.LetterSpacing(0.55), s.TextColor(tones.tone))
				ui.Box().Style(s.Grow(1))
				elements := model.Elements
				if len(elements) == 0 && model.Element != "" {
					elements = []string{model.Element}
				}
				if len(elements) > 0 {
					ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
						for _, elem := range elements {
							a.cardElementBadge(elem, elementPalette(elem, a.dark))
						}
					})
				}
			})
		})
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Padding(12, 0, 0, 0)).Children(func() {
			if bmp := a.assets.cardArtBitmap(model.Art, 126, model.PixelArt); bmp != nil {
				ui.Image(bmp).Fit(ui.Contain).Style(s.Width(150), s.Height(150))
				return
			}
			a.image(model.Art, 126, 126, model.Fallback)
		})
	})
}

// cardElementBadge 是 23×23 的元素方徽章：淡色底、元素色描边和字。
func (a *nativeApp) cardElementBadge(element string, tones elementTint) {
	label := element
	if runes := []rune(element); len(runes) > 1 {
		label = string(runes[0])
	}
	fill := tintOnWhite(tones.tint)
	if a.dark {
		fill = mixColor(tones.tint, a.pal.surface, 0.75)
	}
	ui.Box().Style(s.Width(23), s.Height(23), s.Radius(6), s.Align(s.Center), s.Justify(s.Center), s.Background(fill), s.BorderWidth(1), s.BorderColor(s.RGBA(tones.tone.R, tones.tone.G, tones.tone.B, 0.24))).Children(func() {
		ui.Text(label).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(tones.tone))
	})
}

// tintOnWhite 对应 main 的 color-mix(in srgb, var(--tint) 52%, white)。
func tintOnWhite(tint s.Color) s.Color {
	mix := func(v uint8) uint8 {
		return uint8((float32(v)*0.52 + 255*0.48) + 0.5)
	}
	return s.RGB(mix(tint.R), mix(tint.G), mix(tint.B))
}

// cardTags 是对决标签行，旧版会自动换行；原生没有 wrap 布局，超出就裁掉。
func (a *nativeApp) cardTags(tags []string) {
	ui.Row().Style(s.Width(s.Fill), s.Height(22), s.Gap(5), s.Align(s.Center), s.Margin(7, 0, 7, 0), s.Overflow(s.Clip)).Children(func() {
		for _, tag := range tags {
			ui.Text(tag).Style(s.FontSize(11), s.TextColor(a.pal.muted), s.NoWrap(true), s.Padding(3, 6), s.Radius(5), s.Background(a.pal.surface))
		}
	})
}

func (a *nativeApp) cardBadgeModel(badge cardBadgeModel) {
	bg, text := a.pal.infoSoft, a.pal.info
	if badge.Tier == "T0" {
		bg, text = a.pal.goldSoft, a.pal.gold
	}
	border := s.RGBA(text.R, text.G, text.B, 0.24)
	ui.Text(badge.Text).Style(s.FontSize(11), s.FontWeight(s.Bold), s.NoWrap(true), s.Padding(3, 7), s.Radius(5), s.Background(bg), s.TextColor(text), s.BorderWidth(1), s.BorderColor(border))
}

func (a *nativeApp) cardBadge(text string) {
	a.cardBadgeModel(cardBadgeModel{Text: text})
}

// cardSummary 是卡片底部的两行摘要，上边框分隔，label 灰、值加粗。
func (a *nativeApp) cardSummary(rows []cardSummaryRow) {
	ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(a.pal.line))
	ui.Column().Style(s.Width(s.Fill), s.Gap(3), s.Padding(7, 0, 0, 0)).Children(func() {
		for _, row := range rows {
			ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.Text(row.Label).Style(s.FontSize(11), s.TextColor(a.pal.muted), s.NoWrap(true))
				ui.Text(row.Value).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(a.pal.ink), s.Grow(1), s.MaxLines(1))
			})
		}
	})
}
