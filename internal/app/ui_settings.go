package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 设置弹窗照 main 的 settings-dialog[data-grow]：从齿轮按钮的位置和大小
// 长到居中的设置面板；关闭时按 260ms 缩回按钮。主面板本身固定尺寸，
// 所以这里按 DIP 计算按钮中心相对面板中心的偏移。
// 参照 Cloudy growOpen / growClose：外层玻璃框走纯 Pose 物理弹簧（不挂外层 Opacity，
// 避免整个动画期间为 920×640 玻璃面板开离屏合成层掉帧），内层缓存内容错峰淡入/先淡出。
var settingsGrowMotion = &ui.Transition{
	Animation:    ui.Animation{Spring: ui.SpringOptions{Duration: 360 * time.Millisecond, Bounce: 0.10}},
	Pose:         true,
	ExitDuration: 240 * time.Millisecond,
	ExitEase:     ui.CubicBezier(.32, 0, .2, 1),
}

var settingsBodyFadeMotion = &ui.Transition{
	Animation:    ui.Animation{Duration: 180 * time.Millisecond, Delay: 45 * time.Millisecond, Ease: ui.EaseOut},
	Opacity:      true,
	ExitDuration: 110 * time.Millisecond,
	ExitEase:     ui.CubicBezier(.4, 0, 1, 1),
}

const (
	settingsPagePets          = "pets"
	settingsPageRelease       = "release"
	settingsPageAppearance    = "appearance"
	settingsPageDesktopWidget = "desktop-widget"
	settingsPageShortcuts     = "shortcuts"
	settingsPageAbout         = "about"
	settingsPagePlugins       = "plugins"
	settingsPageCloudSync     = "cloud-sync"
	settingsPanelWidth        = 920
	settingsPanelHeight       = 640
)

var settingsTabs = []struct {
	key   string
	label string
}{
	{settingsPagePets, "我的奇波"},
	{settingsPageRelease, "放生助手"},
	{settingsPageAppearance, "外观"},
	{settingsPageDesktopWidget, "桌面小组件"},
	{settingsPageShortcuts, "快捷键"},
	{settingsPagePlugins, "插件"},
	{settingsPageCloudSync, "云同步（实验性）"},
	{settingsPageAbout, "关于与更新"},
}

var iconVariants = []struct {
	value string
	label string
}{
	{"500609", "青华幼狐"},
	{"500610", "绮华灵狐"},
	{"500611", "梦华九尾"},
}

func (a *nativeApp) openSettings() {
	if a.settingsTab == "" {
		a.settingsTab = settingsPagePets
	}
	a.settingsOpenSeq++
	a.settingsTabSeq++
	a.settingsQuery = ""
	a.settingsSpotlight = ""
	a.loadReleaseDraft(a.releaseConfig)
	a.settingsError = ""
	a.settingsShiftX, a.settingsShiftY, a.settingsScale = 0, 0, 1
	// 从齿轮按钮长出：按钮中心到弹窗中心的距离就是起始位移，按钮尺寸
	// 和面板尺寸的比值是起始缩放，最低按 main 夹到 0.06。
	if a.win != nil {
		width, height := a.win.ContentSize()
		bounds := a.settingsAnchor.Bounds()
		if width > 0 && height > 0 && bounds.W > 0 && bounds.H > 0 {
			a.settingsShiftX = bounds.X + bounds.W/2 - float32(width)/2
			a.settingsShiftY = bounds.Y + bounds.H/2 - float32(height)/2
			scale := min32(bounds.W/settingsPanelWidth, bounds.H/settingsPanelHeight)
			a.settingsScale = min32(max32(scale, 0.06), 1)
		}
	}
	a.scrollState("settings-content").ScrollTo(0, 0)
	a.settingsOpen.Set(true)
	if !a.settings.DataSyncNoticeShown {
		if a.win != nil {
			time.AfterFunc(400*time.Millisecond, func() {
				if a.win == nil {
					return
				}
				a.win.Update(func() {
					if a.settingsOpen.Peek() {
						a.initDataSyncNotice()
					}
				})
			})
		} else {
			a.initDataSyncNotice()
		}
	}
}

// reloadSettingsData 在设置页更新配置后只重读受影响的快照与索引。
func (a *nativeApp) reloadSettingsData() {
	if loaded, err := (SettingsService{}).Load(); err == nil {
		a.settings = loaded
	}
	a.syncCookPlotsFromInventory()
	a.syncRareKiboBaselines(time.Now())
	a.buildCookIndexes()
	a.invalidateCook()
	a.homeState.selected = ""
	a.recomputeRelease()
	a.buildStorageRows()
	a.buildStorageGroups()
}

func (a *nativeApp) initDataSyncNotice() {
	if a.settings.DataSyncNoticeShown {
		return
	}
	a.settings.DataSyncNoticeShown = true
	_ = (SettingsService{}).Save(a.settings)
	if a.dataSyncNoticeOpen != nil {
		a.dataSyncNoticeOpen.Set(true)
	}
}

func (a *nativeApp) dataSyncNoticeModal() {
	if a.dataSyncNoticeOpen == nil || !a.dataSyncNoticeOpen.Get() {
		return
	}
	ui.DialogBase(a.dataSyncNoticeOpen, func(backdrop, panel ui.Element) {
		a.styleGlassDialogBackdrop(backdrop)
		styleDialogPanelMotion(panel)
		panel.Style(mygostyle.Background(mygostyle.Transparent), mygostyle.Padding(0), mygostyle.BorderWidth(0)).Children(func() {
			shell := ui.Column().Style(mygostyle.Width(460), mygostyle.Padding(20))
			a.applyGlassDialogSurface(shell, 20).Label("data-sync-notice-panel").Children(func() {
				ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(32), mygostyle.Align(mygostyle.Center), mygostyle.Margin(0, 0, 12, 0)).Children(func() {
					ui.Text("数据同步方式已迁移").Style(mygostyle.FontSize(18), mygostyle.FontWeight(mygostyle.Bold))
					ui.Box().Style(mygostyle.Grow(1))
					a.modalCloseButton(func() {
						a.dataSyncNoticeOpen.Set(false)
					})
				})
				ui.Text("数据与同步现在已经转移至自有插件方式实现，原「数据与同步」设置页已移除。\n\n如需安装、启用或管理数据同步插件，可前往「设置 → 插件」。").
					Style(mygostyle.FontSize(13.5), mygostyle.TextColor(a.pal.muted), mygostyle.Width(mygostyle.Fill), mygostyle.LineHeight(1.65))
				ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Margin(18, 0, 0, 0), mygostyle.Padding(13, 0, 0, 0), mygostyle.BorderWidth(1, 0, 0, 0), mygostyle.BorderColor(a.pal.line), mygostyle.Align(mygostyle.Center), mygostyle.Gap(8)).Children(func() {
					ui.Box().Style(mygostyle.Grow(1))
					a.updateQuietButton("知道了", false, func() {
						a.dataSyncNoticeOpen.Set(false)
					})
					a.updatePrimaryButton("前往插件设置", func() {
						a.dataSyncNoticeOpen.Set(false)
						if !a.settingsOpen.Peek() {
							a.openSettings()
						}
						a.selectSettingsPage(settingsPagePlugins, "", "")
					})
				})
			})
		})
	})
}

func (a *nativeApp) clearShortcutRecording() {
	if a.shortcutRecording {
		a.shortcutRecording = false
		a.pauseHUDHotkey(false)
	}
}

func (a *nativeApp) settingsModal() {
	ui.Effect(func() {
		if !a.settingsOpen.Get() {
			a.clearShortcutRecording()
		}
	})
	winSize := ui.Current().Size()
	panelW := func() float32 {
		if w := winSize.Get().Width; w > 0 {
			return min32(settingsPanelWidth, max32(w-48, 360))
		}
		return settingsPanelWidth
	}
	panelH := func() float32 {
		if h := winSize.Get().Height; h > 0 {
			return max32(h-72, 420)
		}
		return settingsPanelHeight
	}
	ui.DialogBase(a.settingsOpen, func(backdrop, panel ui.Element) {
		a.styleGlassDialogBackdrop(backdrop)
		panel.Style(mygostyle.Width(panelW), mygostyle.Height(panelH), mygostyle.MaxWidth(settingsPanelWidth),
			mygostyle.Padding(0), mygostyle.Background(mygostyle.RGBA(0, 0, 0, 0)), mygostyle.BorderWidth(0),
			ui.Animate(settingsGrowMotion),
			mygostyle.Enter(
				mygostyle.Translate(a.settingsShiftX, a.settingsShiftY),
				mygostyle.Scale(a.settingsScale),
			),
			mygostyle.Exit(
				mygostyle.Translate(a.settingsShiftX, a.settingsShiftY),
				mygostyle.Scale(a.settingsScale),
			))
		panel.Children(func() {
			// 玻璃外壳与淡入缓存容器放在 Dynamic 之外，防止后台刷新或弹窗内操作重建离屏缓存并重播淡入动画。
			shell := ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill))
			a.applyGlassDialogSurface(shell, 20).Children(func() {
				// 参照 Cloudy scalingBody：GPU 缓存子树 + 错峰淡入（展开时玻璃先滑出，
				// 随后内容柔顺浮现；关闭时内容先淡出，纯净玻璃片干脆缩回齿轮）。
				ui.Column().Style(
					mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill),
					ui.Animate(settingsBodyFadeMotion),
					mygostyle.Enter(mygostyle.Opacity(0)),
					mygostyle.Exit(mygostyle.Opacity(0)),
				).Cache().Children(func() {
					ui.Dynamic(func() {
						_ = a.rev.Get()
						ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(mygostyle.Fill)).Children(func() {
							ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(66), mygostyle.NoShrink(true),
								mygostyle.Padding(0, 20), mygostyle.Gap(14), mygostyle.Align(mygostyle.Center),
								mygostyle.BorderWidth(0, 0, 1, 0), mygostyle.BorderColor(a.pal.line)).Children(func() {
								ui.Text("设置").Style(mygostyle.FontSize(22), mygostyle.FontWeight(mygostyle.Bold))
								ui.Box().Style(mygostyle.Grow(1))
								a.settingsSearchField()
								a.settingsCloseButton()
							})
							ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Grow(1), mygostyle.MinHeight(0),
								mygostyle.Align(mygostyle.Stretch)).Children(func() {
								a.settingsSidebar()
								ui.Column().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.MinHeight(0)).Children(func() {
									ui.ScrollView().TrackScroll(a.scrollState("settings-content")).
										Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.MinHeight(0), mygostyle.Padding(22, 24, 20, 24)).Children(func() {
										ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(10)).Children(a.settingsPages)
									})
									if a.releaseDraftDirty() {
										a.settingsReleaseFooter()
									}
								})
							})
						})
					})
				})
			})
		})
	})
}

func (a *nativeApp) modalCloseButton(close func()) {
	b := closeButton().Label("关闭弹窗").Style(mygostyle.Width(32), mygostyle.Height(32), mygostyle.Radius(16), mygostyle.Background(mygostyle.RGBA(128, 128, 128, 0.11)), mygostyle.Hover(mygostyle.Background(a.pal.hover))).Children(func() {
		ui.Icon(iconClose).Style(mygostyle.Width(16), mygostyle.Height(16), mygostyle.TextColor(a.pal.muted))
	})
	b.OnClick(close)
}

func (a *nativeApp) settingsCloseButton() {
	a.modalCloseButton(func() {
		a.settingsOpen.Set(false)
	})
}

func (a *nativeApp) settingsSearchField() {
	querySig := ui.NewSignal(a.settingsQuery)
	a.searchField("搜索设置", querySig, mygostyle.Width(300), mygostyle.Height(36))
	ui.Effect(func() {
		if v := querySig.Get(); v != a.settingsQuery {
			a.settingsQuery = v
			a.settingsSpotlight = ""
			a.scrollState("settings-content").ScrollTo(0, 0)
			a.invalidateSearch("搜索设置")
		}
	})
}

func (a *nativeApp) settingsSidebar() {
	sideBG := mygostyle.RGBA(20, 24, 32, 0.04)
	if a.dark {
		sideBG = mygostyle.RGBA(255, 255, 255, 0.04)
	}
	ui.Column().Style(mygostyle.Width(196), mygostyle.Height(mygostyle.Fill), mygostyle.NoShrink(true),
		mygostyle.Padding(17, 12), mygostyle.Background(sideBG),
		mygostyle.BorderColor(a.pal.line), mygostyle.BorderWidth(0, 1, 0, 0)).Children(func() {
		ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(3), mygostyle.Padding(3)).Children(func() {
			pillKey := fmt.Sprintf("settings-sidebar#%d", a.settingsOpenSeq)
			for _, tab := range settingsTabs {
				key := tab.key
				selected := a.settingsQuery == "" && a.settingsTab == key
				btnAttrs := []mygostyle.Attr{
					mygostyle.Position(mygostyle.Relative),
					mygostyle.Width(mygostyle.Fill),
					mygostyle.Height(36),
					mygostyle.Padding(4, 10),
					mygostyle.Radius(8),
					mygostyle.Align(mygostyle.Center),
					mygostyle.Justify(mygostyle.Start),
					mygostyle.Background(mygostyle.Transparent),
				}
				if selected {
					btnAttrs = append(btnAttrs, mygostyle.ZIndex(1))
				} else {
					btnAttrs = append(btnAttrs, mygostyle.Hover(mygostyle.Background(a.pal.surface), mygostyle.TextColor(a.pal.ink)))
				}
				b := motionButton().Style(btnAttrs...).Label("设置分类 " + tab.label)
				b.Children(func() {
					if selected {
						a.selectionPill(pillKey, 8, a.pal.accentSoft, selectionPillMotion, mygostyle.ZIndex(0))
					}
					attrs := []mygostyle.Attr{mygostyle.Position(mygostyle.Relative), mygostyle.ZIndex(1), mygostyle.FontSize(13)}
					if selected {
						attrs = append(attrs, mygostyle.TextColor(a.pal.accent), mygostyle.FontWeight(mygostyle.Bold))
					} else {
						attrs = append(attrs, mygostyle.TextColor(a.pal.muted))
					}
					ui.Text(tab.label).Style(attrs...)
				})
				b.OnClick(func() {
					a.selectSettingsPage(key, "", "")
				})
			}
		})
	})
}

func (a *nativeApp) selectSettingsPage(page, group, spotlight string) {
	a.clearShortcutRecording()
	if a.settingsTab != page {
		a.settingsTabSeq++
	}
	a.settingsTab = page
	a.settingsQuery = ""
	a.settingsSpotlight = spotlight
	a.settingsError = ""
	if group != "" {
		a.settingsReleaseTab = group
	}
	a.scrollState("settings-content").ScrollTo(0, 0)
	a.invalidate()
}

func (a *nativeApp) settingsPages() {
	query := strings.ToLower(strings.TrimSpace(a.settingsQuery))
	if query != "" {
		a.settingsSearchResults(query)
		return
	}
	spotlight := strings.ToLower(a.settingsSpotlight)
	if spotlight != "" {
		ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Align(mygostyle.Center), mygostyle.Gap(8)).Children(func() {
			ui.Text(a.settingsSpotlight).Style(mygostyle.FontSize(12), mygostyle.TextColor(a.pal.accent))
			ui.Box().Style(mygostyle.Grow(1))
			a.settingsAction("查看全部设置项", func() { a.selectSettingsPage(a.settingsTab, "", "") })
		})
	}
	switch a.settingsTab {
	case settingsPagePets:
		a.settingsPageTitle("我的奇波")
		a.petOptionsCardsPage(spotlight, true)
		a.petOptionsDetailPage(spotlight, false)
		if a.settingsError != "" {
			ui.Text(a.settingsError).Style(mygostyle.FontSize(12), mygostyle.TextColor(a.pal.accent))
		}
	case settingsPageRelease:
		a.settingsRulesPage(spotlight)
	case settingsPageAppearance:
		if !a.settingsAppearancePage("外观", spotlight) {
			a.settingsPageTitle("外观")
		}
		a.settingsIconPage("程序图标", spotlight)
	case settingsPageDesktopWidget:
		a.settingsDesktopWidgetPage(spotlight)
	case settingsPageShortcuts:
		a.settingsShortcutsPage("快捷键", spotlight)
	case settingsPageAbout:
		a.settingsAboutPage("关于与更新", spotlight)
	case settingsPagePlugins:
		a.settingsPluginsPage()
	case settingsPageCloudSync:
		a.settingsCloudSyncPage()
	}
}

func settingsQueryHit(query string, texts ...string) bool {
	if query == "" {
		return false
	}
	for _, text := range texts {
		if strings.Contains(strings.ToLower(text), query) {
			return true
		}
	}
	return false
}

func (a *nativeApp) settingsPageTitle(title string) {
	ui.Text(title).Style(mygostyle.FontSize(21), mygostyle.FontWeight(mygostyle.Bold), mygostyle.Margin(0, 0, 14, 0))
}

func (a *nativeApp) settingsCard(content func()) {
	ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.NoShrink(true), mygostyle.Padding(0, 12, 0, 12), mygostyle.Background(a.pal.surface), mygostyle.BorderWidth(1), mygostyle.BorderColor(a.pal.line), mygostyle.Radius(14), mygostyle.Overflow(mygostyle.Clip)).Children(content)
}

func (a *nativeApp) settingsRow(first bool, content func()) {
	attrs := []mygostyle.Attr{mygostyle.Width(mygostyle.Fill), mygostyle.MinHeight(48), mygostyle.Padding(4, 2, 4, 2), mygostyle.Gap(10), mygostyle.Align(mygostyle.Center)}
	if !first {
		attrs = append(attrs, mygostyle.BorderWidth(1, 0, 0, 0), mygostyle.BorderColor(a.pal.line))
	}
	ui.Row().Style(attrs...).Children(content)
}

func (a *nativeApp) settingsLabel(label string) {
	ui.Text(label).Style(mygostyle.FontSize(13), mygostyle.MinWidth(0))
}

func (a *nativeApp) settingsValue(value string, accent bool) {
	attrs := []mygostyle.Attr{mygostyle.FontSize(13), mygostyle.SingleLine(true), mygostyle.Shrink(1)}
	if accent {
		attrs = append(attrs, mygostyle.TextColor(a.pal.accent))
	} else {
		attrs = append(attrs, mygostyle.TextColor(a.pal.muted))
	}
	ui.Text(value).Style(attrs...)
}

func (a *nativeApp) settingsAction(label string, action func()) {
	b := motionButton().Style(mygostyle.Height(30), mygostyle.Padding(4, 7), mygostyle.Radius(8), mygostyle.NoShrink(true), mygostyle.Background(mygostyle.Transparent), mygostyle.Hover(mygostyle.Background(a.pal.hover))).
		Children(func() {
			ui.Text(label).Style(mygostyle.FontSize(13), mygostyle.TextColor(a.pal.accent))
		})
	if action != nil {
		b.OnClick(action)
	}
}

// settingsIconAction 是设置行里的纯图标按钮，尺寸和文字动作对齐。
func (a *nativeApp) settingsIconAction(icon *ui.SVG, label string, action func()) {
	b := motionButton().Style(mygostyle.Width(30), mygostyle.Height(30), mygostyle.Radius(8), mygostyle.NoShrink(true),
		mygostyle.Background(mygostyle.Transparent), mygostyle.Hover(mygostyle.Background(a.pal.hover)),
		mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center)).
		Children(func() {
			ui.Icon(icon).Style(mygostyle.Width(16), mygostyle.Height(16), mygostyle.TextColor(a.pal.accent))
		})
	b.Label(label)
	if action != nil {
		b.OnClick(action)
	}
}

func (a *nativeApp) settingsInlineRow(first bool, label, value string, accent bool, actionLabel string, action func()) {
	a.settingsRow(first, func() {
		a.settingsLabel(label)
		ui.Row().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Gap(10), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.End)).Children(func() {
			a.settingsValue(value, accent)
			if actionLabel != "" {
				a.settingsAction(actionLabel, action)
			}
		})
	})
}

func (a *nativeApp) startUpdateCheck() {
	a.settingsOpen.Set(false)
	a.updateOpen.Set(true)
	if a.updateStatus.State == "ready" || a.updateStatus.State == "applied" {
		a.updateHint = a.updateHintFor(a.updateStatus)
		a.invalidate()
		return
	}
	if a.updateChecking || a.updateStatus.State == "downloading" || a.updateStatus.State == "checking" {
		a.updateHint = a.updateHintFor(a.updateStatus)
		a.invalidate()
		a.pollUpdateProgress()
		return
	}
	a.updateChecking = true
	a.updateStatus.State = "checking"
	a.updateHint = "正在检查 GitHub Releases…"
	a.invalidate()
	a.runUpdateCheck()
}

// initStartupUpdateCheck 照 main 的启动节奏：立刻回显上次状态，2 秒后静默检查。
func (a *nativeApp) initStartupUpdateCheck() {
	go func() {
		status := (UpdateService{}).Status()
		if a.win != nil {
			a.win.Update(func() {
				a.updateStatus = status
				a.updateHint = a.updateHintFor(status)
				a.invalidate()
			})
		}
		if status.State == "downloading" || status.State == "checking" {
			a.pollUpdateProgress()
		}
	}()
	time.AfterFunc(2*time.Second, func() {
		status := (UpdateService{}).Check(false)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.updateStatus = status
			a.updateHint = a.updateHintFor(status)
			a.invalidate()
		})
		if status.State == "downloading" || status.State == "checking" {
			a.pollUpdateProgress()
		}
	})
}

func (a *nativeApp) runUpdateCheck() {
	go func() {
		status := (UpdateService{}).Check(true)
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.updateStatus = status
			a.updateHint = a.updateHintFor(status)
			if status.State != "downloading" && status.State != "checking" {
				a.updateChecking = false
			}
			a.invalidate()
		})
		if status.State == "downloading" || status.State == "checking" {
			a.pollUpdateProgress()
		}
	}()
}

func (a *nativeApp) pollUpdateProgress() {
	if !a.updatePolling.CompareAndSwap(false, true) {
		return
	}
	go func() {
		defer a.updatePolling.Store(false)
		ticker := time.NewTicker(400 * time.Millisecond)
		defer ticker.Stop()
		for range ticker.C {
			status := (UpdateService{}).Status()
			if a.win == nil {
				return
			}
			done := status.State != "downloading" && status.State != "checking"
			a.win.Update(func() {
				a.updateStatus = status
				a.updateHint = a.updateHintFor(status)
				if done {
					a.updateChecking = false
				}
				a.invalidate()
			})
			if done {
				return
			}
		}
	}()
}

func (a *nativeApp) updateModal() {
	if !a.updateOpen.Get() {
		return
	}
	st := a.updateStatus
	statusText := a.updateHintFor(st)
	if a.updateHint != "" {
		statusText = a.updateHint
	}
	errorText := updateErrorFor(st)
	linkURL := st.ReleaseURL
	if linkURL == "" {
		linkURL = "https://github.com/kato-megumi-0923/KogyokuBox/releases/latest"
	}
	ui.DialogBase(a.updateOpen, func(backdrop, panel ui.Element) {
		a.styleGlassDialogBackdrop(backdrop)
		styleDialogPanelMotion(panel)
		panel.Style(mygostyle.Background(mygostyle.Transparent), mygostyle.Padding(0), mygostyle.BorderWidth(0)).Children(func() {
			shell := ui.Column().Style(mygostyle.Width(540), mygostyle.Padding(20))
			a.applyGlassDialogSurface(shell, 20).Label("update-panel").Children(func() {
				ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(32), mygostyle.Align(mygostyle.Center), mygostyle.Margin(0, 0, 12, 0)).Children(func() {
					ui.Text("检查更新").Style(mygostyle.FontSize(20), mygostyle.FontWeight(mygostyle.Bold))
					ui.Box().Style(mygostyle.Grow(1))
					a.modalCloseButton(func() {
						a.updateOpen.Set(false)
					})
				})

				// 正文照 main 的 .update-body：状态句、版本、进度、更新说明、错误各占一行。
				ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(8)).Children(func() {
					ui.Text(statusText).Style(mygostyle.FontSize(14), mygostyle.FontWeight(mygostyle.Bold), mygostyle.Width(mygostyle.Fill), mygostyle.LineHeight(1.45))
					current := st.CurrentDisplay
					if current == "" {
						current = a.build.Display
					}
					meta := ""
					if current != "" {
						meta = "当前：" + current
					}
					if st.LatestLabel != "" {
						if meta != "" {
							meta += " · 最新：" + st.LatestLabel
						} else {
							meta = "最新：" + st.LatestLabel
						}
					}
					if meta != "" {
						ui.Text(meta).Style(mygostyle.FontSize(13), mygostyle.TextColor(a.pal.muted), mygostyle.Width(mygostyle.Fill))
					}
					if st.State == "downloading" {
						pct := updateProgressPercent(st)
						ui.Box().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(6), mygostyle.Background(a.pal.line), mygostyle.Radius(3), mygostyle.Overflow(mygostyle.Clip)).Draw(func(p *ui.Painter, r ui.Rect) {
							if pct <= 0 {
								return
							}
							p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * float32(pct) / 100, H: r.H}, a.pal.accent, 3)
						})
					}
					if st.Notes != "" {
						ui.ScrollView().Style(mygostyle.Width(mygostyle.Fill), mygostyle.MaxHeight(220), mygostyle.MinHeight(0), mygostyle.Margin(4, 0, 0, 0), mygostyle.Padding(10, 12), mygostyle.Background(a.pal.surface), mygostyle.BorderWidth(1), mygostyle.BorderColor(a.pal.line), mygostyle.Radius(10)).Children(func() {
							ui.Text(st.Notes).Style(mygostyle.FontSize(12.5), mygostyle.LineHeight(1.55), mygostyle.Width(mygostyle.Fill))
						})
					}
					if errorText != "" {
						ui.Text(errorText).Style(mygostyle.FontSize(13), mygostyle.TextColor(a.pal.accent), mygostyle.Width(mygostyle.Fill), mygostyle.LineHeight(1.5), mygostyle.Margin(7, 0, 0, 0))
					}
				})

				ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Margin(16, 0, 0, 0), mygostyle.Padding(13, 0, 0, 0), mygostyle.BorderWidth(1, 0, 0, 0), mygostyle.BorderColor(a.pal.line), mygostyle.Align(mygostyle.Center), mygostyle.Gap(5)).Children(func() {
					link := motionButton().Style(mygostyle.Height(28), mygostyle.Padding(0), mygostyle.Background(mygostyle.Transparent), mygostyle.NoShrink(true), mygostyle.Radius(8)).Children(func() {
						ui.Text("发布页 ↗").Style(mygostyle.FontSize(13), mygostyle.TextColor(a.pal.muted), mygostyle.Hover(mygostyle.TextColor(a.pal.ink), mygostyle.Underline(true)))
					})
					link.OnClick(func() {
						_ = (SettingsService{}).OpenExternal(linkURL)
					})
					ui.Box().Style(mygostyle.Grow(1))
					disabled := updateRecheckDisabled(st)
					a.updateQuietButton("重新检查", disabled, func() {
						if a.updateChecking {
							return
						}
						a.updateChecking = true
						a.updateStatus.State = "checking"
						a.updateHint = "正在检查 GitHub Releases…"
						a.invalidate()
						a.runUpdateCheck()
					})
					if st.State == "ready" {
						a.updatePrimaryButton("立即重启更新", func() {
							if a.updateChecking {
								return
							}
							a.updateChecking = true
							a.updateHint = "正在重启并应用更新…"
							a.invalidate()
							go func() {
								err := (UpdateService{}).ApplyNow(context.Background())
								if a.win != nil {
									a.win.Update(func() {
										a.updateChecking = false
										if err != nil {
											a.updateStatus.Error = err.Error()
											a.updateHint = a.updateHintFor(a.updateStatus)
											a.invalidate()
											return
										}
										a.updateStatus.State = "applied"
										a.updateHint = a.updateHintFor(a.updateStatus)
										a.invalidate()
									})
								}
							}()
						})
					}
				})
			})
		})
	})
}

// updateQuietButton 照 main 的 .quiet：透明底、灰字；不可用时只压淡，不接点击。
func (a *nativeApp) updateQuietButton(label string, disabled bool, action func()) {
	attrs := []mygostyle.Attr{
		mygostyle.Height(38), mygostyle.Padding(8, 11), mygostyle.Radius(8),
		mygostyle.Background(mygostyle.Transparent), mygostyle.NoShrink(true),
	}
	var b ui.Element
	if disabled {
		attrs = append(attrs, mygostyle.Opacity(0.35), mygostyle.Cursor(mygostyle.CursorDefault))
		b = ui.ButtonBase().Style(attrs...)
	} else {
		attrs = append(attrs, mygostyle.Hover(mygostyle.Background(a.pal.hover)))
		b = motionButton().Style(attrs...)
	}
	b.Children(func() {
		ui.Text(label).Style(mygostyle.FontSize(13.5), mygostyle.TextColor(a.pal.muted))
	})
	if !disabled && action != nil {
		b.OnClick(action)
	}
}

// updatePrimaryButton 照 main 的 .primary：强调色实底、白字。
func (a *nativeApp) updatePrimaryButton(label string, action func()) {
	b := motionButton().Style(mygostyle.Height(38), mygostyle.Padding(10, 15), mygostyle.Radius(8), mygostyle.Background(a.pal.accentFill), mygostyle.NoShrink(true), mygostyle.Hover(mygostyle.Background(primaryButtonHover))).Children(func() {
		ui.Text(label).Style(mygostyle.FontSize(13.5), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(mygostyle.Hex("#ffffff")))
	})
	if action != nil {
		b.OnClick(action)
	}
}
