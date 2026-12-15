package app

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	staminaDefaultMax      = 300
	staminaDefaultInterval = 360
	staminaDropletValue    = 60
	staminaPanelWidth      = 292
	staminaPanelHeight     = 268
	staminaIconPath        = "data/icons/tex_icon_currency_stamina.webp"
	dropletNormalIconPath  = "data/icons/tex_icon_item_carddroplet.webp"
	dropletTimedIconPath   = "data/icons/tex_icon_item_monthlycarddroplet.webp"
)

type staminaViewState struct {
	Current         int
	Max             int
	RecoverInterval int
	IsNearFull      bool
	IsFull          bool
	NextRecoverIn   time.Duration
	FullRecoverIn   time.Duration
	FullAt          time.Time
	TimedDroplets        int
	NormalDroplets       int
	DropletStamina       int
	TimedDropletExpireAt time.Time
	TimedDropletRemain   time.Duration
}

func computeStaminaState(st *nativeStamina, inv *nativeInventory, fallbackAt, now time.Time) (staminaViewState, bool) {
	if st == nil {
		return staminaViewState{}, false
	}
	maxVal := st.Max
	if maxVal <= 0 {
		maxVal = staminaDefaultMax
	}
	interval := st.RecoverInterval
	if interval <= 0 {
		interval = staminaDefaultInterval
	}
	cur := st.Current
	if cur < 0 {
		cur = 0
	}

	baseAt := now
	if st.CollectedAt > 0 {
		baseAt = time.Unix(st.CollectedAt, 0)
	} else if !fallbackAt.IsZero() {
		baseAt = fallbackAt
	}

	var nextIn, fullIn time.Duration
	var fullAt time.Time
	if cur < maxVal {
		delta := now.Sub(baseAt).Seconds()
		if delta < 0 {
			delta = 0
		}
		elapsed := st.RecoverElapsed
		if elapsed < 0 {
			elapsed = 0
		}
		totalElapsed := elapsed + delta
		gained := int(math.Floor(totalElapsed / float64(interval)))
		cur += gained
		if cur >= maxVal {
			cur = maxVal
		} else {
			mod := math.Mod(totalElapsed, float64(interval))
			rem := float64(interval) - mod
			nextSec := int(math.Ceil(rem))
			if nextSec <= 0 {
				nextSec = interval
			}
			nextIn = time.Duration(nextSec) * time.Second
			missingAfterNext := maxVal - cur - 1
			if missingAfterNext < 0 {
				missingAfterNext = 0
			}
			fullIn = nextIn + time.Duration(missingAfterNext*interval)*time.Second
			fullAt = now.Add(fullIn)
		}
	}

	normalDroplets, timedDroplets := 0, 0
	if inv != nil {
		for _, it := range inv.Items {
			cnt := int(math.Round(it.Count))
			if cnt <= 0 {
				continue
			}
			switch it.ID {
			case 100000:
				normalDroplets += cnt
			case 100010, 100011, 100012:
				timedDroplets += cnt
			}
		}
	}

	nearThreshold := int(math.Ceil(float64(maxVal) * 0.9))
	isFull := cur >= maxVal
	isNearFull := !isFull && cur >= nearThreshold

	var dropletExpireAt time.Time
	var dropletRemain time.Duration
	if timedDroplets > 0 && st.DropletExpireAt > 0 {
		dropletExpireAt = time.Unix(st.DropletExpireAt, 0)
		if rem := dropletExpireAt.Sub(now); rem > 0 {
			dropletRemain = rem
		}
	}

	return staminaViewState{
		Current:              cur,
		Max:                  maxVal,
		RecoverInterval:      interval,
		IsNearFull:           isNearFull,
		IsFull:               isFull,
		NextRecoverIn:        nextIn,
		FullRecoverIn:        fullIn,
		FullAt:               fullAt,
		TimedDroplets:        timedDroplets,
		NormalDroplets:       normalDroplets,
		DropletStamina:       (normalDroplets + timedDroplets) * staminaDropletValue,
		TimedDropletExpireAt: dropletExpireAt,
		TimedDropletRemain:   dropletRemain,
	}, true
}

func (a *nativeApp) currentStaminaState(now time.Time) (staminaViewState, bool) {
	if a.inventory == nil || a.inventory.Stamina == nil {
		return staminaViewState{}, false
	}
	return computeStaminaState(a.inventory.Stamina, a.inventory, a.petPluginSavedAt, now)
}

func (a *nativeApp) wakeStaminaTicker() {
	if a.staminaWake == nil {
		return
	}
	select {
	case a.staminaWake <- struct{}{}:
	default:
	}
}

// nextStaminaWakeDelay 根据浮层是否展开及距离下次体力 +1 的剩余时间决定下一次唤醒间隔：
// 浮层打开时保持 1s 倒计时刷新；关闭时按需精准休眠，减少后台空转唤醒。
func nextStaminaWakeDelay(open bool, st staminaViewState, ok bool) time.Duration {
	if open {
		return time.Second
	}
	if !ok || st.IsFull {
		return 30 * time.Second
	}
	if st.NextRecoverIn > 0 {
		d := st.NextRecoverIn + 150*time.Millisecond
		if d < time.Second {
			return time.Second
		}
		if d > 60*time.Second {
			return 60 * time.Second
		}
		return d
	}
	return 30 * time.Second
}

func (a *nativeApp) ensureStaminaTicker() {
	if a.staminaTickerActive || a.win == nil {
		return
	}
	a.staminaTickerActive = true
	if a.staminaWake == nil {
		a.staminaWake = make(chan struct{}, 1)
	}
	wake := a.staminaWake
	go func() {
		timer := time.NewTimer(time.Second)
		defer timer.Stop()
		lastCur := -1
		lastTier := -1
		for {
			select {
			case <-timer.C:
			case <-wake:
				if !timer.Stop() {
					select {
					case <-timer.C:
					default:
					}
				}
			}
			win := a.win
			if win == nil {
				return
			}
			nextDelay := make(chan time.Duration, 1)
			win.Update(func() {
				now := time.Now()
				open := (a.staminaOpen != nil && a.staminaOpen.Peek()) || (a.weeklyOpen != nil && a.weeklyOpen.Peek())
				st, ok := a.currentStaminaState(now)
				a.updateDesktopWidget(now, st)
				if !ok {
					if open && a.staminaTick != nil {
						a.staminaTick.Set(now.Unix())
					}
					nextDelay <- nextStaminaWakeDelay(open, st, false)
					return
				}
				tier := 0
				if st.IsFull {
					tier = 2
				} else if st.IsNearFull {
					tier = 1
				}
				if open || (lastCur >= 0 && st.Current != lastCur) {
					if a.staminaTick != nil {
						a.staminaTick.Set(now.Unix())
					}
				}
				if lastTier >= 0 && tier != lastTier {
					a.invalidate()
				}
				lastCur = st.Current
				lastTier = tier
				delay := nextStaminaWakeDelay(open, st, true)
				if a.desktopWidget != nil {
					// 用同一只定时器对齐分钟倒计时和水滴失效，不额外启动轮询。
					if !st.IsFull {
						boundary := staminaMinuteBoundary(st.FullRecoverIn)
						delay = min(delay, boundary+150*time.Millisecond)
					}
					if a.desktopWidgetShowDroplet() && st.TimedDropletRemain > 0 {
						delay = min(delay, st.TimedDropletRemain+50*time.Millisecond)
					}
				}
				nextDelay <- delay
			})
			delay := <-nextDelay
			timer.Reset(delay)
		}
	}()
}

// staminaMinuteBoundary 返回分钟倒计时数字下一次变化前的等待时间。
// FullRecoverIn 的分钟数按向上取整显示，因此 60.x 秒应在 0.x 秒后变化。
func staminaMinuteBoundary(fullRecoverIn time.Duration) time.Duration {
	boundary := fullRecoverIn % time.Minute
	if boundary == 0 {
		return time.Minute
	}
	return boundary
}

func formatCountdownShort(d time.Duration) string {
	if d <= 0 {
		return "00:00"
	}
	total := int(d.Seconds())
	h := total / 3600
	m := (total % 3600) / 60
	sec := total % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, sec)
	}
	return fmt.Sprintf("%02d:%02d", m, sec)
}

func formatDurationCN(d time.Duration) string {
	if d <= 0 {
		return "已满"
	}
	total := int(d.Seconds())
	h := total / 3600
	m := (total % 3600) / 60
	sec := total % 60
	if h > 0 {
		return fmt.Sprintf("%d小时%d分", h, m)
	}
	if m > 0 {
		return fmt.Sprintf("%d分%d秒", m, sec)
	}
	return fmt.Sprintf("%d秒", sec)
}

func formatFullAtTime(fullAt, now time.Time) string {
	if fullAt.IsZero() {
		return "已满"
	}
	ny, nm, nd := now.Date()
	fy, fm, fd := fullAt.Date()
	today := time.Date(ny, nm, nd, 0, 0, 0, 0, now.Location())
	target := time.Date(fy, fm, fd, 0, 0, 0, 0, fullAt.Location())
	days := int(target.Sub(today).Hours() / 24)
	hm := fullAt.Format("15:04")
	switch days {
	case 0:
		return "今天 " + hm
	case 1:
		return "明天 " + hm
	default:
		return fullAt.Format("01-02 15:04")
	}
}

func formatDropletRemain(d time.Duration) string {
	if d <= 0 {
		return ""
	}
	totalMin := int(d.Minutes())
	if totalMin <= 0 {
		return "1分钟后过期"
	}
	days := totalMin / (24 * 60)
	hours := (totalMin % (24 * 60)) / 60
	mins := totalMin % 60
	if days > 0 {
		if hours == 0 {
			return fmt.Sprintf("%d天后过期", days)
		}
		return fmt.Sprintf("%d天%d小时后过期", days, hours)
	}
	if hours > 0 {
		if mins == 0 {
			return fmt.Sprintf("%d小时后过期", hours)
		}
		return fmt.Sprintf("%d小时%d分钟后过期", hours, mins)
	}
	return fmt.Sprintf("%d分钟后过期", mins)
}

func (a *nativeApp) staminaAccentColors(st staminaViewState) (bg, border, text s.Color, status string) {
	dark := a.dark
	switch {
	case st.IsFull:
		if dark {
			return s.RGBA(248, 113, 113, 0.16), s.RGBA(248, 113, 113, 0.48), s.Hex("#f87171"), "已满"
		}
		return s.RGBA(220, 38, 38, 0.10), s.RGBA(220, 38, 38, 0.42), s.Hex("#dc2626"), "已满"
	case st.IsNearFull:
		if dark {
			return s.RGBA(251, 191, 36, 0.14), s.RGBA(251, 191, 36, 0.42), s.Hex("#fbbf24"), "即将满值"
		}
		return s.RGBA(217, 119, 6, 0.10), s.RGBA(217, 119, 6, 0.42), s.Hex("#d97706"), "即将满值"
	default:
		return a.pal.surface, a.pal.line, a.pal.ink, "恢复中"
	}
}

// computeTopGroupPopoverLayout 计算以「用户名胶囊 + 体力胶囊」联合区域水平居中、从指定胶囊长出的浮层坐标与缩放参数。
func (a *nativeApp) computeTopGroupPopoverLayout(originAnchor ui.Element, panelW, panelH float32) (px, py, shiftX, shiftY, scale float32) {
	px, py = 8, 56
	shiftX, shiftY, scale = 0, 0, 1
	var width float32
	if a.win != nil {
		w, _ := a.win.ContentSize()
		width = float32(w)
	}
	originBounds := originAnchor.Bounds()
	if originBounds.W <= 0 || originBounds.H <= 0 {
		return px, py, shiftX, shiftY, scale
	}

	groupLeft := originBounds.X
	groupRight := originBounds.X + originBounds.W
	for _, el := range []ui.Element{a.playerNameAnchor, a.staminaAnchor} {
		b := el.Bounds()
		if b.W > 0 && b.H > 0 {
			if b.X < groupLeft {
				groupLeft = b.X
			}
			if b.X+b.W > groupRight {
				groupRight = b.X + b.W
			}
		}
	}

	px = (groupLeft+groupRight)/2 - panelW/2
	if width > 0 && px+panelW > width-8 {
		px = width - panelW - 8
	}
	if px < 8 {
		px = 8
	}
	py = originBounds.Y + originBounds.H + 6
	shiftX = (originBounds.X + originBounds.W/2) - (px + panelW/2)
	shiftY = (originBounds.Y + originBounds.H/2) - (py + panelH/2)
	rawScale := min32(originBounds.W/panelW, originBounds.H/panelH)
	scale = min32(max32(rawScale, 0.06), 1)
	return px, py, shiftX, shiftY, scale
}

func (a *nativeApp) openStaminaModal() {
	a.staminaPanelX, a.staminaPanelY, a.staminaShiftX, a.staminaShiftY, a.staminaScale =
		a.computeTopGroupPopoverLayout(a.staminaAnchor, staminaPanelWidth, staminaPanelHeight)
	a.staminaOpen.Set(true)
	a.wakeStaminaTicker()
}

func (a *nativeApp) topStaminaBadge() {
	a.staminaAnchor = ui.Element{}
	st, ok := a.currentStaminaState(time.Now())
	if !ok {
		return
	}
	a.ensureStaminaTicker()

	bg, border, _, _ := a.staminaAccentColors(st)
	btn := motionButton().Label("原初之流").Style(
		s.Height(28),
		s.Padding(0, 9),
		s.Radius(999),
		s.Background(bg),
		s.BorderColor(border),
		s.BorderWidth(1),
		s.Gap(5),
		s.Align(s.Center),
		s.Margin(0, 4, 0, 0),
		s.Hover(s.Background(a.pal.hover)),
	).Children(func() {
		if bmp := a.assets.bitmap(staminaIconPath, 24); bmp != nil {
			ui.Image(bmp).Fit(ui.Contain).Style(s.Width(15), s.Height(15), s.NoShrink(true))
		}
		ui.Dynamic(func() {
			if a.staminaTick != nil {
				_ = a.staminaTick.Get()
			}
			curSt, ok := a.currentStaminaState(time.Now())
			if !ok {
				curSt = st
			}
			_, _, curTextColor, _ := a.staminaAccentColors(curSt)
			textAttrs := []s.Attr{
				s.FontSize(12),
				s.TextColor(curTextColor),
				s.NoWrap(true),
			}
			if curSt.IsNearFull || curSt.IsFull {
				textAttrs = append(textAttrs, s.FontWeight(s.Bold))
			}
			ui.Text(fmt.Sprintf("%d/%d", curSt.Current, curSt.Max)).Style(textAttrs...)
			if curSt.IsNearFull || curSt.IsFull {
				ui.Box().Style(s.Width(6), s.Height(6), s.Radius(999), s.NoShrink(true), s.Background(curTextColor))
			}
		})
	})

	a.staminaAnchor = btn
	btn.OnClick(func() {
		if a.staminaOpen.Peek() {
			a.staminaOpen.Set(false)
			return
		}
		if a.weeklyOpen != nil && a.weeklyOpen.Peek() {
			a.weeklyOpen.Set(false)
		}
		a.openStaminaModal()
	})
}

func (a *nativeApp) staminaModal() {
	ui.DialogBase(a.staminaOpen, func(backdrop, panel ui.Element) {
		backdrop.Style(s.Background(s.Transparent), s.Padding(0), s.Align(s.Start), s.Justify(s.Start))
		panel.Style(
			s.Position(s.Absolute),
			s.Left(a.staminaPanelX),
			s.Top(a.staminaPanelY),
			s.Width(staminaPanelWidth),
			s.MaxWidth(staminaPanelWidth),
			s.Padding(0),
			s.Background(s.RGBA(0, 0, 0, 0)),
			s.BorderWidth(0),
			ui.Animate(settingsGrowMotion),
			s.Enter(
				s.Translate(a.staminaShiftX, a.staminaShiftY),
				s.Scale(a.staminaScale),
			),
			s.Exit(
				s.Translate(a.staminaShiftX, a.staminaShiftY),
				s.Scale(a.staminaScale),
			),
		).Label("stamina-popover")
		panel.Children(func() {
			tint := s.RGBA(250, 251, 255, 0.42)
			border := s.RGBA(255, 255, 255, 0.78)
			shadow := s.BoxShadow{X: 0, Y: 16, Blur: 40, Color: s.RGBA(0, 0, 0, 0.20)}
			if a.dark {
				tint = s.RGBA(22, 24, 30, 0.55)
				border = s.RGBA(255, 255, 255, 0.18)
				shadow = s.BoxShadow{X: 0, Y: 18, Blur: 44, Color: s.RGBA(0, 0, 0, 0.45)}
			}
			ui.Column().Style(
				s.Width(s.Fill), s.Radius(18), s.Overflow(s.Clip),
				s.BorderWidth(1), s.BorderColor(border), s.Shadow(shadow),
			).Material(glass.Glass{
				Style:   glass.Regular,
				Tint:    tint,
				Clarity: 0.65,
			}).Children(func() {
				ui.Column().Style(
					s.Width(s.Fill),
					ui.Animate(settingsBodyFadeMotion),
					s.Enter(s.Opacity(0)),
					s.Exit(s.Opacity(0)),
				).Cache().Children(func() {
					a.staminaPopoverBody(staminaPanelWidth)
				})
			})
		})
	})
}

func (a *nativeApp) staminaPopoverBody(innerW float32) {
	initSt, ok := a.currentStaminaState(time.Now())
	if !ok {
		return
	}
	ui.Column().Style(s.Width(innerW), s.Padding(12, 14), s.Gap(10)).Children(func() {
		// 1. 标题与实时数值
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
			if bmp := a.staminaWarmIcon(staminaIconPath, 32); bmp != nil {
				ui.Image(bmp).Fit(ui.Contain).Style(s.Width(20), s.Height(20), s.NoShrink(true))
			} else {
				ui.Box().Style(s.Width(20), s.Height(20), s.NoShrink(true))
			}
			ui.Text("原初之流").Style(s.FontSize(13.5), s.FontWeight(s.Bold), s.TextColor(a.pal.ink))
			ui.Dynamic(func() {
				if a.staminaTick != nil {
					_ = a.staminaTick.Get()
				}
				st, ok := a.currentStaminaState(time.Now())
				if !ok {
					st = initSt
				}
				badgeBg, _, accent, statusLabel := a.staminaAccentColors(st)
				statusBg := badgeBg
				if !st.IsNearFull && !st.IsFull {
					statusBg = a.pal.surface
				}
				statusText := accent
				if !st.IsNearFull && !st.IsFull {
					statusText = a.pal.muted
				}
				ui.Text(statusLabel).Style(
					s.FontSize(10.5),
					s.TextColor(statusText),
					s.Background(statusBg),
					s.Padding(2, 6),
					s.Radius(999),
				)
				ui.Box().Style(s.Grow(1))
				ui.Text(fmt.Sprintf("%d / %d", st.Current, st.Max)).Style(
					s.FontSize(13.5),
					s.FontWeight(s.Bold),
					s.TextColor(accent),
				)
			})
		})

		// 2. 进度条
		barW := innerW - 28
		cardBG := s.RGBA(0, 0, 0, 0.045)
		trackBG := s.RGBA(0, 0, 0, 0.08)
		if a.dark {
			cardBG = s.RGBA(255, 255, 255, 0.06)
			trackBG = s.RGBA(255, 255, 255, 0.12)
		}
		ui.Dynamic(func() {
			if a.staminaTick != nil {
				_ = a.staminaTick.Get()
			}
			st, ok := a.currentStaminaState(time.Now())
			if !ok {
				st = initSt
			}
			_, _, accent, _ := a.staminaAccentColors(st)
			ratio := float32(st.Current) / float32(st.Max)
			if ratio < 0 {
				ratio = 0
			}
			if ratio > 1 {
				ratio = 1
			}
			barColor := a.pal.accent
			if st.IsNearFull || st.IsFull {
				barColor = accent
			}
			fillW := barW * ratio
			ui.Box().Style(s.Width(barW), s.Height(6), s.Radius(3), s.Background(trackBG)).Children(func() {
				if fillW > 0 {
					ui.Box().Style(s.Width(fillW), s.Height(6), s.Radius(3), s.Background(barColor))
				}
			})
		})

		// 3. 恢复时间详情
		ui.Column().Style(s.Width(s.Fill), s.Padding(8, 10), s.Radius(10), s.Background(cardBG), s.Gap(5)).Children(func() {
			ui.Dynamic(func() {
				if a.staminaTick != nil {
					_ = a.staminaTick.Get()
				}
				now := time.Now()
				st, ok := a.currentStaminaState(now)
				if !ok {
					st = initSt
				}
				_, _, accent, _ := a.staminaAccentColors(st)
				if st.IsFull {
					ui.Text("原初之流已满，记得及时消耗以免溢出。").Style(
						s.FontSize(12),
						s.TextColor(accent),
						s.FontWeight(s.Bold),
					)
				} else {
					a.staminaKVRow("下次恢复", formatCountdownShort(st.NextRecoverIn), a.pal.ink)
					a.staminaKVRow("全部回满", formatDurationCN(st.FullRecoverIn), a.pal.ink)
					a.staminaKVRow("预计回满", formatFullAtTime(st.FullAt, now), a.pal.muted)
					ui.Text(fmt.Sprintf("每 %d 分钟恢复 1 点", st.RecoverInterval/60)).Style(
						s.FontSize(11),
						s.TextColor(a.pal.muted),
						s.Margin(2, 0, 0, 0),
					)
				}
			})
		})

		// 4. 背包原初水滴
		ui.Column().Style(s.Width(s.Fill), s.Padding(8, 10), s.Radius(10), s.Background(cardBG), s.Gap(6)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
				ui.Text("背包原初水滴").Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(a.pal.ink))
				ui.Box().Style(s.Grow(1))
				if initSt.DropletStamina > 0 {
					ui.Text(fmt.Sprintf("可恢复 +%d", initSt.DropletStamina)).Style(s.FontSize(11), s.TextColor(a.pal.accent))
				} else {
					ui.Text("暂无存货").Style(s.FontSize(11), s.TextColor(a.pal.muted))
				}
			})
			ui.Dynamic(func() {
				if a.staminaTick != nil {
					_ = a.staminaTick.Get()
				}
				st, ok := a.currentStaminaState(time.Now())
				if !ok {
					st = initSt
				}
				expireText := ""
				if st.TimedDroplets > 0 && st.TimedDropletRemain > 0 {
					expireText = formatDropletRemain(st.TimedDropletRemain)
				}
				a.staminaDropletRow(dropletTimedIconPath, "凝萃原初水滴", st.TimedDroplets, expireText, st.TimedDropletRemain > 0 && st.TimedDropletRemain < 24*time.Hour)
			})
			a.staminaDropletRow(dropletNormalIconPath, "原初水滴", initSt.NormalDroplets, "", false)
		})
	})
}

func (a *nativeApp) staminaKVRow(label, value string, valColor s.Color) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center)).Children(func() {
		ui.Text(label).Style(s.FontSize(12), s.TextColor(a.pal.muted))
		ui.Box().Style(s.Grow(1))
		ui.Text(value).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(valColor))
	})
}

func (a *nativeApp) staminaWarmIcon(path string, size int) *ui.Bitmap {
	if a.assets == nil {
		return nil
	}
	return a.assets.warmBitmap(path, size)
}

func (a *nativeApp) staminaDropletRow(iconPath, name string, count int, badge string, urgent bool) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
		if bmp := a.staminaWarmIcon(iconPath, 24); bmp != nil {
			ui.Image(bmp).Fit(ui.Contain).Style(s.Width(17), s.Height(17), s.NoShrink(true))
		} else {
			ui.Box().Style(s.Width(17), s.Height(17), s.NoShrink(true))
		}
		ui.Text(name).Style(s.FontSize(12), s.TextColor(a.pal.ink))
		if badge != "" {
			badgeBg := s.RGBA(217, 119, 6, 0.12)
			badgeText := s.Hex("#d97706")
			if a.dark {
				badgeBg = s.RGBA(251, 191, 36, 0.16)
				badgeText = s.Hex("#fbbf24")
			}
			if urgent {
				badgeBg = s.RGBA(220, 38, 38, 0.12)
				badgeText = s.Hex("#dc2626")
				if a.dark {
					badgeBg = s.RGBA(248, 113, 113, 0.18)
					badgeText = s.Hex("#f87171")
				}
			}
			ui.Text(badge).Style(
				s.FontSize(10.5),
				s.FontWeight(s.Bold),
				s.TextColor(badgeText),
				s.Background(badgeBg),
				s.Padding(1, 5),
				s.Radius(4),
				s.NoWrap(true),
			)
		}
		ui.Box().Style(s.Grow(1))
		cColor := a.pal.ink
		if count == 0 {
			cColor = a.pal.muted
		}
		ui.Text(fmt.Sprintf("× %d", count)).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(cColor))
	})
}
