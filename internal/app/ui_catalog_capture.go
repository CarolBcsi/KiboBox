package app

import (
	"bytes"
	"fmt"
	"image"
	"math"
	"strings"

	"kogyokubox/assets"

	_ "golang.org/x/image/webp"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	captureViewWidth  = 1020
	captureViewHeight = 650
	captureThumbW     = 340
	captureThumbH     = 217
	captureListLimit  = 6
)

// captureCrop 是旧版 previewCropForPoints 的结果：以地图像素为单位的取景框。
type captureCrop struct {
	mapID    string
	size     float64
	x, y     float64
	w, h     float64
	points   []nativeCapturePoint
	markers  []captureMarker
	landmark *captureLandmark
}

type captureMarker struct {
	x, y   float64
	labels []string
}

type captureLandmark struct {
	x, y float64
	name string
}

type capturePointRef struct {
	index int
	point nativeCapturePoint
	mx    float64
	my    float64
}

func captureMapPixelSize(mapID string) float64 {
	if mapID == "tc-200000" {
		return 2048
	}
	return 8192
}

// capturePointRefs 只保留带地图像素坐标的点位，坐标缺失的点画不上。
func capturePointRefs(points []nativeCapturePoint) []capturePointRef {
	refs := make([]capturePointRef, 0, len(points))
	for index, point := range points {
		if len(point.Map) < 2 {
			continue
		}
		refs = append(refs, capturePointRef{index: index, point: point, mx: point.Map[0], my: point.Map[1]})
	}
	return refs
}

// captureClusters 复刻旧版的贪心聚类：先按顺序取点，再把 620 像素内的邻居并进来。
func captureClusters(refs []capturePointRef) [][]capturePointRef {
	const radius = 620.0
	clusters := [][]capturePointRef{}
	remaining := make([]bool, len(refs))
	for i := range remaining {
		remaining[i] = true
	}
	for i := 0; i < len(refs); i++ {
		if !remaining[i] {
			continue
		}
		remaining[i] = false
		cluster := []capturePointRef{refs[i]}
		for j := i + 1; j < len(refs); j++ {
			if !remaining[j] {
				continue
			}
			if math.Hypot(refs[i].mx-refs[j].mx, refs[i].my-refs[j].my) <= radius {
				cluster = append(cluster, refs[j])
				remaining[j] = false
			}
		}
		clusters = append(clusters, cluster)
	}
	return clusters
}

// captureMergeMarkers 把 32 像素内的点位并成一个标记，号数用斜杠连接。
func captureMergeMarkers(refs []capturePointRef) []captureMarker {
	groups := [][]capturePointRef{}
	for _, ref := range refs {
		placed := false
		for i := range groups {
			for _, member := range groups[i] {
				if math.Hypot(member.mx-ref.mx, member.my-ref.my) <= 32 {
					groups[i] = append(groups[i], ref)
					placed = true
					break
				}
			}
			if placed {
				break
			}
		}
		if !placed {
			groups = append(groups, []capturePointRef{ref})
		}
	}
	markers := make([]captureMarker, 0, len(groups))
	for _, group := range groups {
		var sx, sy float64
		labels := make([]string, 0, len(group))
		for _, member := range group {
			sx += member.mx
			sy += member.my
			labels = append(labels, fmt.Sprintf("%d", member.index+1))
		}
		markers = append(markers, captureMarker{
			x:      sx / float64(len(group)),
			y:      sy / float64(len(group)),
			labels: labels,
		})
	}
	return markers
}

func (a *nativeApp) captureCropFor(mapID string, refs []capturePointRef) *captureCrop {
	if len(refs) == 0 {
		return nil
	}
	size := captureMapPixelSize(mapID)
	minX, maxX := refs[0].mx, refs[0].mx
	minY, maxY := refs[0].my, refs[0].my
	for _, ref := range refs {
		minX = math.Min(minX, ref.mx)
		maxX = math.Max(maxX, ref.mx)
		minY = math.Min(minY, ref.my)
		maxY = math.Max(maxY, ref.my)
	}
	const pad = 80.0
	aspect := float64(captureViewWidth) / float64(captureViewHeight)
	width := math.Max(captureViewWidth, maxX-minX+pad*2)
	height := math.Max(captureViewHeight, maxY-minY+pad*2)
	if width/height > aspect {
		height = width / aspect
	} else {
		width = height * aspect
	}
	if width > size {
		width = size
		height = width / aspect
	}
	if height > size {
		height = size
		width = height * aspect
	}
	centerX := (minX + maxX) / 2
	centerY := (minY + maxY) / 2
	x := math.Min(math.Max(centerX-width/2, 0), size-width)
	y := math.Min(math.Max(centerY-height/2, 0), size-height)

	points := make([]nativeCapturePoint, 0, len(refs))
	for _, ref := range refs {
		points = append(points, ref.point)
	}
	crop := &captureCrop{
		mapID:   mapID,
		size:    size,
		x:       x,
		y:       y,
		w:       width,
		h:       height,
		points:  points,
		markers: captureMergeMarkers(refs),
	}
	crop.landmark = a.captureLandmarkFor(crop)
	return crop
}

// captureLandmarkFor 找取景框内离中心最近的中文地名，旧版用它标蓝点。
func (a *nativeApp) captureLandmarkFor(crop *captureCrop) *captureLandmark {
	a.ensureCaptureData()
	set, ok := a.mapLandmarks[crop.mapID]
	if !ok {
		return nil
	}
	centerX := crop.x + crop.w/2
	centerY := crop.y + crop.h/2
	best := math.Inf(1)
	var found *captureLandmark
	for _, point := range set.Points {
		if point.Type == "" || len(point.Map) < 2 || !hasHan(point.Type) {
			continue
		}
		x, y := point.Map[0], point.Map[1]
		if x < crop.x || x > crop.x+crop.w || y < crop.y || y > crop.y+crop.h {
			continue
		}
		distance := (x-centerX)*(x-centerX) + (y-centerY)*(y-centerY)
		if distance < best {
			best = distance
			found = &captureLandmark{x: x, y: y, name: point.Type}
		}
	}
	return found
}

func hasHan(text string) bool {
	for _, r := range text {
		if r >= 0x3400 && r <= 0x9fff {
			return true
		}
	}
	return false
}

// captureCropKey 生成与文件名兼容的取景框唯一键，例如 tc-101000_1200_3400_1020_650。
func captureCropKey(crop *captureCrop) string {
	return fmt.Sprintf("%s_%d_%d_%d_%d",
		crop.mapID,
		int(math.Round(crop.x)),
		int(math.Round(crop.y)),
		int(math.Round(crop.w)),
		int(math.Round(crop.h)),
	)
}

// captureBitmap 直接读取离线预裁切好的局部地图 WebP，画布只负责叠画标记。
func (a *nativeApp) captureBitmap(crop *captureCrop) *ui.Bitmap {
	if crop == nil {
		return nil
	}
	key := captureCropKey(crop)
	if bmp, ok := a.captureCache[key]; ok {
		return bmp
	}
	raw, err := assets.ReadFile("data/capture-crops/" + key + ".webp")
	if err != nil {
		return nil
	}
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil
	}
	bmp := ui.NewBitmap(img)
	if a.captureCache == nil {
		a.captureCache = map[string]*ui.Bitmap{}
	}
	if len(a.captureCache) >= 8 {
		a.captureCache = map[string]*ui.Bitmap{}
	}
	a.captureCache[key] = bmp
	return bmp
}

// captureDraw 画取景：底图 + 蓝点地名 + 红点号数，参数按旧版画布的比例放大。
func (a *nativeApp) captureDraw(p *ui.Painter, rect ui.Rect, crop *captureCrop, dotRadius float32, showLabel bool) {
	if crop == nil {
		return
	}
	bmp := a.captureBitmap(crop)
	p.Fill(rect, a.pal.surface, 10)
	if bmp == nil {
		return
	}
	scale := p.Scale()
	if scale <= 0 {
		scale = 1
	}
	p.Clip(rect, 10, func() {
		p.Image(bmp, rect, ui.Cover)
		scaleX := rect.W / float32(crop.w)
		scaleY := rect.H / float32(crop.h)
		dot := func(cx, cy, radius float32, color s.Color, label string, labelSize float32) {
			p.Fill(ui.Rect{X: cx - radius, Y: cy - radius, W: radius * 2, H: radius * 2},
				s.RGBA(255, 255, 255, 1), radius)
			inner := radius - 2
			p.Fill(ui.Rect{X: cx - inner, Y: cy - inner, W: inner * 2, H: inner * 2},
				color, inner)
			if label == "" {
				return
			}
			span := ui.Span{Text: label, Style: s.Of(s.FontSize(labelSize), s.FontWeight(700), s.TextColor(s.RGBA(255, 255, 255, 1)))}
			lay := ui.ShapeText(label, s.Of(s.FontSize(labelSize), s.FontWeight(700)), radius*3)
			width, height := lay.Width, lay.Height
			p.RichText(cx-width/2, cy-height/2, radius*3, span)
		}
		if crop.landmark != nil {
			lx := rect.X + float32(crop.landmark.x-crop.x)*scaleX
			ly := rect.Y + float32(crop.landmark.y-crop.y)*scaleY
			dot(lx, ly, dotRadius-1.5, s.Hex("#2f6fd0"), "", 0)
			if showLabel {
				span := ui.Span{Text: crop.landmark.name, Style: s.Of(s.FontSize(14), s.FontWeight(600), s.TextColor(a.pal.ink))}
				lay := ui.ShapeText(crop.landmark.name, s.Of(s.FontSize(14), s.FontWeight(600)), 160)
				width, height := lay.Width, lay.Height
				bx := lx + dotRadius + 4
				if bx+width+8 > rect.X+rect.W {
					bx = lx - dotRadius - 4 - width - 8
				}
				by := ly - height/2
				p.Fill(ui.Rect{X: bx - 4, Y: by - 2, W: width + 8, H: height + 4}, s.RGBA(255, 255, 255, 0.92), 4)
				p.RichText(bx, by, width+8, span)
			}
		}
		for _, marker := range crop.markers {
			mx := rect.X + float32(marker.x-crop.x)*scaleX
			my := rect.Y + float32(marker.y-crop.y)*scaleY
			radius := dotRadius
			if len(marker.labels) > 1 {
				radius += 2
			}
			label := strings.Join(marker.labels, "/")
			size := radius + 2
			if len(marker.labels) > 1 {
				size = radius + 0.5
			}
			dot(mx, my, radius, s.Hex("#cf372f"), label, size)
		}
	})
}

// catalogDetailCapture 是「捕捉点位」分区：每个地区一张卡，卡里是局部地图和点位列。
func (a *nativeApp) catalogDetailCapture(item *nativeCatalogItem) bool {
	a.ensureCaptureData()
	groups := a.capturePoints[item.ID]
	if len(groups) == 0 {
		return false
	}
	a.catalogSectionTitle("捕捉点位")
	ui.Text("公测地图候选点，坐标为候选记录，实际出现受刷新和解锁条件影响。").
		Style(s.FontSize(13), s.TextColor(a.pal.muted), s.Margin(-3, 0, 10, 0))
	for _, group := range groups {
		a.captureRegionCard(item, group)
	}
	ui.Box().Style(s.Width(s.Fill), s.Height(24))
	return true
}

func (a *nativeApp) captureRegionCard(item *nativeCatalogItem, group nativeCaptureGroup) {
	refs := capturePointRefs(group.Points)
	ui.Column().Style(s.Width(s.Fill), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Radius(10), s.Padding(11), s.Margin(0, 0, 8, 0)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Start), s.Justify(s.SpaceBetween), s.Gap(10), s.Margin(0, 0, 8, 0)).Children(func() {
			ui.Column().Style(s.Gap(2)).Children(func() {
				ui.Text(group.Name).Style(s.FontSize(13), s.FontWeight(s.Bold), s.NoWrap(true))
				ui.Textf("%d 个点位", len(group.Points)).Style(s.FontSize(11), s.TextColor(a.pal.muted))
			})
		})

		if len(refs) > 0 {
			ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
				for _, cluster := range captureClusters(refs) {
					crop := a.captureCropFor(group.MapID, cluster)
					if crop == nil {
						continue
					}
					a.capturePreviewButton(item, group, crop)
				}
			})
		}

		a.capturePointList(item, group)
	})
}

// capturePreviewButton 是 340×217 的局部地图缩略图，点开看大图。
func (a *nativeApp) capturePreviewButton(item *nativeCatalogItem, group nativeCaptureGroup, crop *captureCrop) {
	button := ui.ButtonBase().Style(s.Width(captureThumbW), s.Height(captureThumbH), s.Padding(0), s.Radius(9), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Background(a.pal.paper), s.Overflow(s.Clip), s.Hover(s.BorderColor(a.pal.accent))).Children(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
			a.captureDraw(p, r, crop, 8, false)
		})
	})
	button.OnClick(func() {
		a.catalogState.mapOpen.Set(true)
		a.catalogState.mapPreview = crop
		a.catalogState.mapTitle = item.Name + " · " + group.Name
		a.catalogState.mapMeta = fmt.Sprintf("%d 个点位", len(crop.points))
	})
}

// capturePointList 列点位卡片：先放 6 个，多的收在「展开其余」后面。
func (a *nativeApp) capturePointList(item *nativeCatalogItem, group nativeCaptureGroup) {
	key := item.ID + "|" + group.Name
	expanded := a.catalogState.captureExpanded != nil && a.catalogState.captureExpanded[key]
	limit := len(group.Points)
	if !expanded && limit > captureListLimit {
		limit = captureListLimit
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(8), s.Margin(10, 0, 0, 0)).Children(func() {
		for i := 0; i < limit; i += 2 {
			ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Start)).Children(func() {
				a.capturePointCell(item, group, i)
				if i+1 < limit {
					a.capturePointCell(item, group, i+1)
				}
			})
		}
	})
	if len(group.Points) > captureListLimit {
		label := fmt.Sprintf("展开其余 %d 个点位", len(group.Points)-captureListLimit)
		if expanded {
			label = "收起点位"
		}
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.Margin(10, 0, 0, 0)).Children(func() {
			more := motionButton().Style(s.Padding(5, 12), s.Radius(8), s.Background(s.Transparent), s.Hover(s.Background(a.pal.hover))).Children(func() {
				ui.Text(label).Style(s.FontSize(12), s.TextColor(a.pal.muted))
			})
			more.OnClick(func() {
				if a.catalogState.captureExpanded == nil {
					a.catalogState.captureExpanded = map[string]bool{}
				}
				a.catalogState.captureExpanded[key] = !expanded
				a.invalidate()
			})
		})
	}
}

func (a *nativeApp) capturePointCell(item *nativeCatalogItem, group nativeCaptureGroup, index int) {
	point := group.Points[index]
	ui.Box().Style(s.Grow(1), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Radius(9), s.Background(a.pal.paper), s.Padding(8, 10)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.Box().Style(s.Height(18), s.MinWidth(18), s.Radius(5), s.Background(a.pal.surface), s.Align(s.Center), s.Justify(s.Center), s.Padding(0, 4)).Children(func() {
					ui.Textf("%d", index+1).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(a.pal.muted))
				})
				ui.Text(capturePositionText(point)).Style(s.FontSize(12.5), s.FontWeight(s.Bold), s.NoWrap(true), s.Ellipsis(capturePositionText(point)))
			})
			if point.Type != "" && point.Type != "可捕捉奇波" && point.Type != item.Name {
				ui.Text(point.Type).Style(s.FontSize(11), s.TextColor(a.pal.muted), s.Ellipsis(point.Type))
			}
			if point.Appearance != "" {
				ui.Text(point.Appearance).Style(s.FontSize(11), s.TextColor(a.pal.muted), s.Ellipsis(point.Appearance))
			}
		})
	})
}

func capturePositionText(point nativeCapturePoint) string {
	if len(point.Position) < 3 {
		if len(point.Position) >= 1 {
			return fmt.Sprintf("X %d · Z %d", int(math.Round(point.Position[0])), 0)
		}
		return ""
	}
	return fmt.Sprintf("%d, %d, %d",
		int(math.Round(point.Position[0])), int(math.Round(point.Position[1])), int(math.Round(point.Position[2])))
}

// catalogMapDialog 是点缩略图后的大图弹窗：最高 1060 宽，小屏按窗口等比缩放。
func (a *nativeApp) catalogMapDialog(panel ui.Element) {
	vp := ui.Current().Size().Get()
	panelW := float32(1060)
	if vp.Width > 0 {
		panelW = min32(1060, max32(vp.Width-48, 360))
	}
	viewW := panelW - 32
	viewH := float32(captureViewHeight) * (viewW / float32(captureViewWidth))
	if vp.Height > 0 {
		if maxH := max32(vp.Height-170, 220); viewH > maxH {
			viewH = maxH
		}
	}
	a.applyGlassDialogSurface(panel.Style(s.Width(panelW), s.Padding(0)), 20).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Padding(14, 16, 10, 16), s.Align(s.Start), s.Gap(12)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Gap(3)).Children(func() {
				ui.Text(a.catalogState.mapTitle).Style(s.FontSize(17), s.FontWeight(s.Bold))
				ui.Text(a.catalogState.mapMeta).Style(s.FontSize(12), s.TextColor(a.pal.muted))
			})
			a.catalogCloseButton(func() { a.catalogState.mapOpen.Set(false) })
		})
		ui.Box().Style(s.Width(s.Fill), s.Padding(0, 16)).Children(func() {
			crop := a.catalogState.mapPreview
			ui.Box().Style(s.Width(viewW), s.Height(viewH), s.Radius(10), s.Overflow(s.Clip), s.Background(a.pal.surface)).Draw(func(p *ui.Painter, r ui.Rect) {
				a.captureDraw(p, r, crop, 12, true)
			})
		})
		ui.Row().Style(s.Width(s.Fill), s.Padding(9, 16, 14, 16), s.Align(s.Center), s.Gap(8)).Children(func() {
			if a.catalogState.mapPreview != nil && a.catalogState.mapPreview.mapID == "tc-101000" {
				ui.Text("底图与点位：").Style(s.FontSize(12), s.TextColor(a.pal.muted))
				link := ui.ButtonBase().Style(s.Padding(0), s.Background(s.Transparent), s.Cursor(s.CursorPointer)).Children(func() {
					ui.Text("BWiki 弗利斯大地图 ↗").Style(s.FontSize(12), s.TextColor(a.pal.accent))
				})
				link.OnClick(func() {
					_ = (SettingsService{}).OpenExternal("https://wiki.biligame.com/azurpromilia/%E5%BC%97%E5%88%A9%E6%96%AF%E5%A4%A7%E5%9C%B0%E5%9B%BE")
				})
				return
			}
			ui.Text("底图与点位：内置地图数据").Style(s.FontSize(12), s.TextColor(a.pal.muted))
		})
	})
}
