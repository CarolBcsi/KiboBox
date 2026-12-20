package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/plugins/glass"
	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// ToastLevel 区分通知语义，决定默认停留时长与状态色点。
type ToastLevel int

const (
	ToastInfo ToastLevel = iota
	ToastSuccess
	ToastWarn
	ToastError
)

// ToastItem 描述一条全局顶部轻提示；靠字段是否为空自动决定单行胶囊或双行卡片形态。
type ToastItem struct {
	Key      string        // 非空时同 Key 原地覆盖并重置计时
	Level    ToastLevel    // Info / Success / Warn / Error
	Title    string        // 必填；只有它时自动渲染为紧凑单行胶囊
	Subtitle string        // 可选；有值时自动切为双行布局
	Duration time.Duration // 为 0 则按 Level 与 OnClick 走默认（轻提示 2.5s，Warn/Error 4s，可点通知 5s）
	OnClick  func()        // 非空时右侧自动显示 "›" 并切换手型光标，点击后关闭
}

const (
	toastMaxVisible   = 2
	toastTickInterval = 100 * time.Millisecond
)

var toastCardMotion = &ui.Transition{
	Animation:    ui.Animation{Spring: ui.SpringOptions{Duration: 280 * time.Millisecond, Bounce: 0.12}},
	Pose:         true,
	Opacity:      true,
	ExitDuration: 180 * time.Millisecond,
}

type activeToast struct {
	id     int
	item   ToastItem
	remain time.Duration
}

func defaultToastDuration(item ToastItem) time.Duration {
	if item.Duration > 0 {
		return item.Duration
	}
	if item.OnClick != nil {
		return 5 * time.Second
	}
	switch item.Level {
	case ToastWarn, ToastError:
		return 4 * time.Second
	default:
		return 2500 * time.Millisecond
	}
}

func (a *nativeApp) showToast(message string) {
	a.pushToast(ToastItem{
		Level: ToastInfo,
		Title: message,
	})
}

func (a *nativeApp) showToastWithHint(message, hint string) {
	a.pushToast(ToastItem{
		Level:    ToastInfo,
		Title:    message,
		Subtitle: hint,
	})
}

func (a *nativeApp) showToastAction(message, hint string, onClick func()) {
	a.pushToast(ToastItem{
		Level:    ToastInfo,
		Title:    message,
		Subtitle: hint,
		OnClick:  onClick,
	})
}

func (a *nativeApp) bumpToastRev() {
	if a.toastRev != nil {
		a.toastRev.Set(a.toastRev.Peek() + 1)
	}
}

// pushToast 推入一条顶部通知：同 Key 原地覆盖并重置倒计时，最新置顶，超出上限时优先淘汰普通轻提示。
func (a *nativeApp) pushToast(item ToastItem) {
	if item.Title == "" {
		return
	}
	dur := defaultToastDuration(item)
	a.toastText = item.Title
	a.toastHint = item.Subtitle

	if item.Key != "" {
		for _, t := range a.toasts {
			if t.item.Key == item.Key {
				t.item = item
				t.remain = dur
				a.ensureToastTicker()
				a.bumpToastRev()
				return
			}
		}
	}

	a.toastSeq++
	entry := &activeToast{
		id:     a.toastSeq,
		item:   item,
		remain: dur,
	}
	a.toasts = append([]*activeToast{entry}, a.toasts...)
	a.evictOverflowToasts()
	a.ensureToastTicker()
	a.bumpToastRev()
}

func (a *nativeApp) evictOverflowToasts() {
	for len(a.toasts) > toastMaxVisible {
		victim := -1
		// 优先从最旧往回找无 OnClick 的普通轻提示淘汰，尽量保留可点击重要通知。
		for i := len(a.toasts) - 1; i >= 0; i-- {
			if a.toasts[i].item.OnClick == nil {
				victim = i
				break
			}
		}
		if victim < 0 {
			victim = len(a.toasts) - 1
		}
		a.removeToastAt(victim)
	}
}

func (a *nativeApp) removeToastAt(idx int) {
	if idx < 0 || idx >= len(a.toasts) {
		return
	}
	id := a.toasts[idx].id
	if a.toastHovered != nil {
		delete(a.toastHovered, id)
	}
	a.toasts = append(a.toasts[:idx], a.toasts[idx+1:]...)
}

func (a *nativeApp) closeToastByID(id int) {
	if a.toastHovered != nil {
		delete(a.toastHovered, id)
	}
	for i, t := range a.toasts {
		if t.id == id {
			a.toasts = append(a.toasts[:i], a.toasts[i+1:]...)
			a.bumpToastRev()
			return
		}
	}
}

// stepToasts 推进一个时间片：任意卡片悬停时暂停所有卡片的倒计时；否则扣减剩余时间并移除到期项。
func (a *nativeApp) stepToasts(dt time.Duration) bool {
	if len(a.toasts) == 0 {
		return false
	}
	if len(a.toastHovered) > 0 {
		return true
	}
	changed := false
	next := a.toasts[:0]
	for _, t := range a.toasts {
		t.remain -= dt
		if t.remain <= 0 {
			if a.toastHovered != nil {
				delete(a.toastHovered, t.id)
			}
			changed = true
			continue
		}
		next = append(next, t)
	}
	a.toasts = next
	if changed {
		a.bumpToastRev()
	}
	return len(a.toasts) > 0
}

func (a *nativeApp) ensureToastTicker() {
	if a.toastTickerActive || a.win == nil {
		return
	}
	a.toastTickerActive = true
	go func() {
		ticker := time.NewTicker(toastTickInterval)
		defer ticker.Stop()
		for range ticker.C {
			win := a.win
			if win == nil {
				return
			}
			keepGoing := make(chan bool, 1)
			win.Update(func() {
				more := a.stepToasts(toastTickInterval)
				if !more {
					a.toastTickerActive = false
				}
				keepGoing <- more
			})
			if !<-keepGoing {
				return
			}
		}
	}()
}

func (a *nativeApp) toastLevelColor(level ToastLevel) (mygostyle.Color, bool) {
	switch level {
	case ToastSuccess:
		if a.dark {
			return mygostyle.Hex("#34d399"), true
		}
		return mygostyle.Hex("#16a34a"), true
	case ToastWarn:
		if a.dark {
			return mygostyle.Hex("#fbbf24"), true
		}
		return mygostyle.Hex("#d97706"), true
	case ToastError:
		if a.dark {
			return mygostyle.Hex("#f87171"), true
		}
		return mygostyle.Hex("#dc2626"), true
	default:
		return mygostyle.Transparent, false
	}
}

// toastOverlay 是液态玻璃风格的全局顶部轻提示栈（位于顶栏正下方居中，最多 2 条）：
// 无副标题时渲染为紧凑单行胶囊，有副标题时渲染为双行卡片；外层空白透传，悬停任意卡片暂停全栈倒计时。
func (a *nativeApp) toastOverlay() {
	if a.toastRev == nil {
		return
	}
	ui.Dynamic(func() {
		_ = a.toastRev.Get()
		_ = a.rev.Get()
		if a.sidebarCollapsed != nil {
			_ = a.sidebarCollapsed.Get()
		}
		if len(a.toasts) == 0 {
			return
		}
		ui.Overlay(func() {
			ui.Column().PassThrough(true).Style(
				mygostyle.Position(mygostyle.Absolute),
				mygostyle.Top(topBarHeight+12), mygostyle.Left(a.sidebarWidth()), mygostyle.Right(0),
				mygostyle.Align(mygostyle.Center),
				mygostyle.Gap(8),
				mygostyle.ZIndex(999),
			).Children(func() {
				for _, entry := range a.toasts {
					a.renderToastCard(entry)
				}
			})
		})
	})
}

func (a *nativeApp) renderToastCard(entry *activeToast) {
	item := entry.item
	compact := item.Subtitle == ""
	clickable := item.OnClick != nil

	tint := mygostyle.RGBA(250, 251, 255, 0.54)
	border := mygostyle.RGBA(15, 23, 42, 0.10)
	iconBG := mygostyle.RGBA(255, 255, 255, 0.65)
	iconBorder := mygostyle.RGBA(15, 23, 42, 0.07)
	shadow := mygostyle.BoxShadow{X: 0, Y: 10, Blur: 28, Color: mygostyle.RGBA(15, 23, 42, 0.13)}
	if a.dark {
		tint = mygostyle.RGBA(22, 24, 30, 0.60)
		border = mygostyle.RGBA(255, 255, 255, 0.16)
		iconBG = mygostyle.RGBA(255, 255, 255, 0.08)
		iconBorder = mygostyle.RGBA(255, 255, 255, 0.12)
		shadow = mygostyle.BoxShadow{X: 0, Y: 12, Blur: 32, Color: mygostyle.RGBA(0, 0, 0, 0.45)}
	}

	dotColor, hasDot := a.toastLevelColor(item.Level)
	radius := float32(18)
	minW := float32(220)
	if compact {
		radius = 999
		minW = 0
	}

	cardAttrs := []mygostyle.Attr{
		mygostyle.MinWidth(minW),
		mygostyle.MaxWidth(380),
		mygostyle.Radius(radius),
		mygostyle.Overflow(mygostyle.Clip),
		mygostyle.BorderWidth(1),
		mygostyle.BorderColor(border),
		mygostyle.Shadow(shadow),
		ui.Animate(toastCardMotion),
		mygostyle.Enter(
			mygostyle.Translate(0, -10),
			mygostyle.Scale(0.94),
			mygostyle.Opacity(0),
		),
		mygostyle.Exit(
			mygostyle.Translate(0, -8),
			mygostyle.Scale(0.96),
			mygostyle.Opacity(0),
		),
	}

	renderBody := func() {
		if compact {
			ui.Row().Style(
				mygostyle.Height(36),
				mygostyle.Padding(0, 14, 0, 10),
				mygostyle.Gap(8),
				mygostyle.Align(mygostyle.Center),
			).Children(func() {
				if bmp := a.iconBitmap(a.currentIconVariant(), 64); bmp != nil {
					ui.Image(bmp).Fit(ui.Contain).Style(
						mygostyle.Width(20), mygostyle.Height(20),
						mygostyle.Radius(6), mygostyle.NoShrink(true),
					)
				}
				if hasDot {
					ui.Box().Style(
						mygostyle.Width(6), mygostyle.Height(6),
						mygostyle.Radius(999), mygostyle.NoShrink(true),
						mygostyle.Background(dotColor),
					)
				}
				ui.Text(item.Title).Style(
					mygostyle.FontSize(12.5),
					mygostyle.FontWeight(mygostyle.Bold),
					mygostyle.TextColor(a.pal.ink),
					mygostyle.NoWrap(true),
				)
				if clickable {
					ui.Text("›").Style(
						mygostyle.FontSize(16),
						mygostyle.TextColor(a.pal.muted),
						mygostyle.Margin(0, 0, 1, 0),
						mygostyle.NoShrink(true),
					)
				}
			})
			return
		}

		ui.Row().Style(
			mygostyle.Padding(11, 15, 11, 12),
			mygostyle.Gap(11),
			mygostyle.Align(mygostyle.Center),
		).Children(func() {
			ui.Box().Style(
				mygostyle.Position(mygostyle.Relative),
				mygostyle.Width(38), mygostyle.Height(38),
				mygostyle.Radius(11),
				mygostyle.NoShrink(true),
				mygostyle.Background(iconBG),
				mygostyle.BorderWidth(1),
				mygostyle.BorderColor(iconBorder),
				mygostyle.Align(mygostyle.Center),
				mygostyle.Justify(mygostyle.Center),
			).Children(func() {
				if bmp := a.iconBitmap(a.currentIconVariant(), 96); bmp != nil {
					ui.Image(bmp).Fit(ui.Contain).Style(mygostyle.Width(30), mygostyle.Height(30))
				}
				if hasDot {
					ui.Box().Style(
						mygostyle.Position(mygostyle.Absolute),
						mygostyle.Right(2), mygostyle.Bottom(2),
						mygostyle.Width(7), mygostyle.Height(7),
						mygostyle.Radius(999),
						mygostyle.Background(dotColor),
					)
				}
			})
			ui.Column().Style(
				mygostyle.Gap(2),
				mygostyle.Align(mygostyle.Start),
				mygostyle.Justify(mygostyle.Center),
			).Children(func() {
				ui.Text(item.Title).Style(
					mygostyle.FontSize(13.5),
					mygostyle.FontWeight(mygostyle.Bold),
					mygostyle.TextColor(a.pal.ink),
				)
				ui.Text(item.Subtitle).Style(
					mygostyle.FontSize(11.5),
					mygostyle.TextColor(a.pal.muted),
				)
			})
			if clickable {
				ui.Text("›").Style(
					mygostyle.FontSize(18),
					mygostyle.TextColor(a.pal.muted),
					mygostyle.Margin(0, 0, 1, 2),
					mygostyle.NoShrink(true),
				)
			}
		})
	}

	label := "toast-card"
	if item.Key != "" {
		label = "toast-" + item.Key
	}
	id := entry.id
	onHover := func(in bool) {
		if a.toastHovered == nil {
			a.toastHovered = map[int]bool{}
		}
		if in {
			a.toastHovered[id] = true
		} else {
			delete(a.toastHovered, id)
		}
	}

	card := ui.Box().Key(fmt.Sprintf("toast-%d", id)).Style(cardAttrs...).Material(glass.Glass{
		Style:   glass.Regular,
		Tint:    tint,
		Clarity: 0.65,
	}).OnHover(onHover)
	if clickable {
		action := item.OnClick
		card.Children(func() {
			btn := ui.ButtonBase().Label(label).Style(
				mygostyle.Width(mygostyle.Fill),
				mygostyle.Padding(0),
				mygostyle.Background(mygostyle.Transparent),
				mygostyle.Cursor(mygostyle.CursorPointer),
				mygostyle.Pressed(mygostyle.Opacity(0.85)),
			).Children(renderBody)
			btn.OnClick(func() {
				a.closeToastByID(id)
				action()
			})
		})
		return
	}
	card.Label(label).Children(renderBody)
}
