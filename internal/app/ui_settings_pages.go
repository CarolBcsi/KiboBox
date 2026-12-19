package app

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"strings"
	"time"

	"kogyokubox/assets"
	"kogyokubox/internal/netproxy"

	"github.com/egoist/mygo"
	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (a *nativeApp) settingsAppearancePage(title, query string) bool {
	category := settingsQueryHit(query, title)
	themeShown := query == "" || category || settingsQueryHit(query, "主题", "跟随系统", "浅色", "深色")
	artShown := query == "" || category || settingsQueryHit(query, "奇波图标风格", "高清风", "像素风")
	if !themeShown && !artShown {
		return false
	}
	a.settingsPageTitle(title)
	a.settingsCard(func() {
		first := true
		if themeShown {
			theme := a.settings.Theme
			if theme == "" {
				theme = "auto"
			}
			a.settingsRow(first, func() {
				a.settingsLabel("主题")
				ui.Box().Style(mygostyle.Grow(1))
				a.settingsSegmented([]string{"跟随系统", "浅色", "深色"}, []string{"auto", "light", "dark"}, &theme, a.setThemePreference)
			})
			first = false
		}
		if artShown {
			style := a.settings.PetArtStyle
			if style != "hd" {
				style = "pixel"
			}
			a.settingsRow(first, func() {
				a.settingsLabel("奇波图标风格")
				ui.Box().Style(mygostyle.Grow(1))
				a.settingsSegmented([]string{"高清风", "像素风"}, []string{"hd", "pixel"}, &style, func(v string) {
					a.settings.PetArtStyle = v
					_ = (SettingsService{}).Save(a.settings)
					a.invalidate()
				})
			})
		}
	})
	return true
}

// settingsSegmented 是按 main 的分段控件尺寸复刻的版本：整组由文字撑开，
// 内层 3px 轨道、30px 高，白色滑块只在选中项下面。
// 使用局部信号与稳定 Key 驱动选中态切换，首次出现时静态落位，避免重建外层
// ScrollView 或首次展开时药丸从窗口原点/外部飞入。
func (a *nativeApp) settingsSegmented(labels, values []string, selected *string, onChange func(string)) {
	group := "settings-seg:" + strings.Join(values, "|")
	// 每次挂载使用独立 Match Key：组件存活期间点击切换仍命中同一 Key 平滑滑动，
	// 外层重建或首次进入页面时则静态落位，避免选中胶囊从旧位置/窗口原点飞入。
	pillMatchKey := nextPillMountKey(group)
	trackBG, thumbBG := settingsSegColors(a.dark, a.pal)
	initial := ""
	if selected != nil {
		initial = *selected
	}
	curSig := ui.NewSignal(initial)
	ui.Row().Key(group).Style(mygostyle.Height(30), mygostyle.Padding(3), mygostyle.Radius(15), mygostyle.Gap(0), mygostyle.NoShrink(true), mygostyle.Background(trackBG)).Children(func() {
		for i, label := range labels {
			value := values[i]
			text := label
			ui.Dynamic(func() {
				cur := curSig.Get()
				active := cur == value
				segAttrs := []mygostyle.Attr{mygostyle.Height(24), mygostyle.Padding(4, 9), mygostyle.Radius(12), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Center), mygostyle.Background(mygostyle.Transparent), mygostyle.Position(mygostyle.Relative)}
				if !active {
					segAttrs = append(segAttrs, mygostyle.Hover(mygostyle.Background(a.pal.surface)))
				}
				seg := motionButton().Key("seg-" + value).Style(segAttrs...)
				seg.Children(func() {
					if active {
						shadow := mygostyle.Shadow(mygostyle.BoxShadow{Y: 1, Blur: 4, Color: mygostyle.RGBA(0, 0, 0, 0.16)})
						a.selectionPill(pillMatchKey, 12, thumbBG, settingsSegmentMotion, shadow).Key("pill")
					}
					attrs := []mygostyle.Attr{mygostyle.Position(mygostyle.Relative), mygostyle.ZIndex(1), mygostyle.FontSize(12)}
					if active {
						attrs = append(attrs, mygostyle.TextColor(a.pal.ink), mygostyle.FontWeight(mygostyle.Bold))
					} else {
						attrs = append(attrs, mygostyle.TextColor(a.pal.muted))
					}
					ui.Text(text).Key("label").Style(attrs...)
				})
				seg.OnClick(func() {
					if curSig.Peek() == value {
						return
					}
					curSig.Set(value)
					if selected != nil {
						*selected = value
					}
					if onChange != nil {
						onChange(value)
					}
				})
			})
		}
	})
}

func (a *nativeApp) setThemePreference(mode string) {
	a.settings.Theme = mode
	_ = (SettingsService{}).Save(a.settings)
	// SetSource 会等主循环处理外观切换；从渲染回调里同步调用会把这帧
	// 自己卡住，因此放进 goroutine，外观由框架随后触发重绘。
	go func() {
		switch mode {
		case "light":
			mygo.Theme.SetSource(mygo.ThemeLight)
		case "dark":
			mygo.Theme.SetSource(mygo.ThemeDark)
		default:
			mygo.Theme.SetSource(mygo.ThemeSystem)
		}
		if a.win != nil {
			a.win.Update(func() {
				dark := mygo.Theme.IsDark()
				switch mode {
				case "dark":
					dark = true
				case "light":
					dark = false
				}
				a.applyCurrentTheme(dark)
				a.refreshHUDTheme()
				a.invalidate()
			})
		}
	}()
}

func (a *nativeApp) currentIconVariant() string {
	for _, variant := range iconVariants {
		if variant.value == a.settings.IconVariant {
			return variant.value
		}
	}
	return "500609"
}

var iconPixelGrid = ui.MustParseSVG([]byte(`<svg viewBox="0 0 16 16" fill="currentColor"><rect x="1.5" y="1.5" width="3.5" height="3.5" rx="0.5"/><rect x="6.25" y="1.5" width="3.5" height="3.5" rx="0.5"/><rect x="11" y="1.5" width="3.5" height="3.5" rx="0.5" opacity="0.45"/><rect x="1.5" y="6.25" width="3.5" height="3.5" rx="0.5"/><rect x="6.25" y="6.25" width="3.5" height="3.5" rx="0.5" opacity="0.45"/><rect x="11" y="6.25" width="3.5" height="3.5" rx="0.5"/><rect x="1.5" y="11" width="3.5" height="3.5" rx="0.5" opacity="0.45"/><rect x="6.25" y="11" width="3.5" height="3.5" rx="0.5"/><rect x="11" y="11" width="3.5" height="3.5" rx="0.5"/></svg>`))

func (a *nativeApp) iconPath(variant string) string {
	dir := "data/art/"
	if a.settings.IconPixel {
		dir = "data/art-pixel/"
	}
	name := "500609"
	for _, item := range iconVariants {
		if item.value == variant {
			name = variant
			break
		}
	}
	for _, ext := range []string{".webp", ".png"} {
		if assets.Exists(dir + name + ext) {
			return dir + name + ext
		}
	}
	return dir + name + ".webp"
}

func (a *nativeApp) iconBitmap(variant string, size int) *ui.Bitmap {
	path := a.iconPath(variant)
	if a.settings.IconPixel {
		return a.assets.pixelBitmap(path, size)
	}
	return a.assets.bitmap(path, size)
}

func (a *nativeApp) currentIconPath() string {
	return a.iconPath(a.currentIconVariant())
}

func (a *nativeApp) currentIconPNG() ([]byte, error) {
	path := a.currentIconPath()
	raw, err := assets.ReadFile(path)
	if err != nil {
		return nil, err
	}
	iconPNG := raw
	if strings.HasSuffix(strings.ToLower(path), ".webp") {
		img, _, err := image.Decode(bytes.NewReader(raw))
		if err != nil {
			return nil, err
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			return nil, err
		}
		iconPNG = buf.Bytes()
	}
	return iconPNG, nil
}

func (a *nativeApp) applySavedIcon() error {
	iconPNG, err := a.currentIconPNG()
	if err != nil {
		return err
	}
	if a.win != nil {
		return a.win.SetIcon(iconPNG)
	}
	return nil
}

func (a *nativeApp) settingsIconPage(title, query string) bool {
	if query != "" && !settingsQueryHit(query, title, "青华幼狐", "绮华灵狐", "梦华九尾", "应用图标") {
		return false
	}
	a.optH4(title)
	ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Padding(12), mygostyle.Background(a.pal.surface), mygostyle.BorderWidth(1), mygostyle.BorderColor(a.pal.line), mygostyle.Radius(14), mygostyle.Overflow(mygostyle.Clip)).Children(func() {
		ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Gap(8)).Children(func() {
			for _, variant := range iconVariants {
				value := variant.value
				selected := a.currentIconVariant() == value
				tileAttrs := []mygostyle.Attr{mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Height(110), mygostyle.Padding(10, 5, 10, 5), mygostyle.Radius(14), mygostyle.BorderWidth(1)}
				if selected {
					tileAttrs = append(tileAttrs, mygostyle.Background(a.pal.accentSoft), mygostyle.BorderColor(a.pal.accent))
				} else {
					tileAttrs = append(tileAttrs, mygostyle.Background(a.pal.paper), mygostyle.BorderColor(a.pal.line), mygostyle.Hover(mygostyle.Background(a.pal.hover), mygostyle.BorderColor(a.pal.muted)))
				}
				tile := motionButton().Style(tileAttrs...)
				tile.Children(func() {
					ui.Column().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Height(90), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.Start)).Children(func() {
						if bmp := a.iconBitmap(value, 128); bmp != nil {
							ui.Image(bmp).Fit(ui.Contain).Style(mygostyle.Width(64), mygostyle.Height(64))
						} else {
							ui.Box().Style(mygostyle.Width(64), mygostyle.Height(64))
						}
						ui.Text(variant.label).Style(mygostyle.FontSize(12), mygostyle.TextColor(a.pal.ink), mygostyle.Margin(5, 0, 0, 0))
					})
				})
				tile.OnClick(func() {
					next := a.settings
					next.IconVariant = value
					toastMsg := ""
					if value == "500609" {
						now := time.Now()
						if !a.iconEggLastAt.IsZero() && now.Sub(a.iconEggLastAt) <= 800*time.Millisecond {
							a.iconEggCount++
						} else {
							a.iconEggCount = 1
						}
						a.iconEggLastAt = now
						if a.iconEggCount >= 5 {
							a.iconEggCount = 0
							next.IconPixel = !next.IconPixel
							if next.IconPixel {
								toastMsg = "您已启用像素小狐狸"
							} else {
								toastMsg = "您已启用高清小狐狸"
							}
						}
					} else {
						a.iconEggCount = 0
					}
					if err := (SettingsService{}).Save(next); err != nil {
						a.settingsError = "保存失败：" + err.Error()
						a.invalidate()
						return
					}
					a.settings = next
					a.settingsError = ""
					if err := a.applySavedIcon(); err != nil {
						a.settingsError = "应用图标失败：" + err.Error()
					}
					if toastMsg != "" {
						hint := "再次连点 5 次可切回高清"
						if next.IconPixel {
							hint = "再次连点 5 次可切回像素风"
						}
						a.pushToast(ToastItem{
							Key:      "icon-egg",
							Level:    ToastInfo,
							Title:    toastMsg,
							Subtitle: hint,
						})
						return
					}
					a.invalidate()
				})
			}
		})
		if a.settingsError != "" {
			ui.Text(a.settingsError).Style(mygostyle.FontSize(12), mygostyle.TextColor(a.pal.accent), mygostyle.Margin(8, 0, 0, 0))
		}
	})
	return true
}

func (a *nativeApp) settingsKeycap(text string) {
	ui.Box().Style(
		mygostyle.Padding(3, 8),
		mygostyle.Radius(7),
		mygostyle.Background(a.pal.paper),
		mygostyle.BorderWidth(1),
		mygostyle.BorderColor(a.pal.line),
		mygostyle.NoShrink(true),
	).Children(func() {
		ui.Text(text).Style(
			mygostyle.FontSize(11.5),
			mygostyle.FontWeight(mygostyle.Bold),
			mygostyle.TextColor(a.pal.ink),
			mygostyle.NoWrap(true),
		)
	})
}

func (a *nativeApp) settingsShortcutsPage(title, query string) bool {
	ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Align(mygostyle.Center), mygostyle.Justify(mygostyle.SpaceBetween)).Children(func() {
		a.settingsPageTitle(title)
		resetBtn := motionButton().Label("恢复默认快捷键").Style(
			mygostyle.Height(28),
			mygostyle.Padding(0, 10),
			mygostyle.Radius(8),
			mygostyle.Background(a.pal.surface),
			mygostyle.BorderWidth(1),
			mygostyle.BorderColor(a.pal.line),
			mygostyle.Align(mygostyle.Center),
			mygostyle.Hover(mygostyle.Background(a.pal.hover)),
		).Children(func() {
			ui.Text("恢复默认").Style(mygostyle.FontSize(12), mygostyle.TextColor(a.pal.muted), mygostyle.NoWrap(true))
		})
		resetBtn.OnClick(func() {
			a.resetAppShortcuts()
			a.showToast("已恢复默认快捷键")
		})
	})

	if a.shortcutSearchSig == nil {
		a.shortcutSearchSig = ui.NewSignal(a.searchShortcut())
	} else if cur := a.searchShortcut(); a.shortcutSearchSig.Peek().Accelerator() != cur.Accelerator() {
		a.shortcutSearchSig.Set(cur)
	}
	if a.shortcutRefreshSig == nil {
		a.shortcutRefreshSig = ui.NewSignal(a.refreshShortcut())
	} else if cur := a.refreshShortcut(); a.shortcutRefreshSig.Peek().Accelerator() != cur.Accelerator() {
		a.shortcutRefreshSig.Set(cur)
	}

	showSearch := query == "" || settingsQueryHit(query, title, "窗口内快捷键", "聚焦搜索框", "搜索", a.searchShortcut().String(), "Ctrl+K")
	showRefresh := query == "" || settingsQueryHit(query, title, "窗口内快捷键", "刷新数据", "同步", a.refreshShortcut().String(), "Ctrl+R")
	showEsc := query == "" || settingsQueryHit(query, title, "窗口内快捷键", "关闭浮层", "详情", "Esc")
	if showSearch || showRefresh || showEsc {
		a.optH4("窗口内快捷键")
		a.settingsCard(func() {
			first := true
			if showSearch {
				a.settingsRow(first, func() {
					ui.Column().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Gap(2)).Children(func() {
						a.settingsLabel("聚焦搜索框")
						ui.Text("快速定位当前页面或设置弹窗的搜索栏，点击右侧录入新按键").Style(mygostyle.FontSize(11.5), mygostyle.TextColor(a.pal.muted))
					})
					sig := a.shortcutSearchSig
					rec := ui.ShortcutRecorder(sig)
					rec.Label("聚焦搜索框快捷键")
					rec.Placeholder("Ctrl+K")
					rec.Style(mygostyle.Width(132), mygostyle.Height(28))
					rec.OnRecording(func(recording bool) { a.shortcutRecording = recording })
					ui.Effect(func() {
						key := sig.Get()
						acc := key.Accelerator()
						if acc == "" {
							sig.Set(a.searchShortcut())
							return
						}
						if acc != a.searchShortcut().Accelerator() {
							a.setSearchShortcut(key)
						}
					})
				})
				first = false
			}
			if showRefresh {
				a.settingsRow(first, func() {
					ui.Column().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Gap(2)).Children(func() {
						a.settingsLabel("刷新数据")
						ui.Text("立即触发一次全量数据同步或重载，点击右侧录入新按键").Style(mygostyle.FontSize(11.5), mygostyle.TextColor(a.pal.muted))
					})
					sig := a.shortcutRefreshSig
					rec := ui.ShortcutRecorder(sig)
					rec.Label("刷新数据快捷键")
					rec.Placeholder("Ctrl+R")
					rec.Style(mygostyle.Width(132), mygostyle.Height(28))
					rec.OnRecording(func(recording bool) { a.shortcutRecording = recording })
					ui.Effect(func() {
						key := sig.Get()
						acc := key.Accelerator()
						if acc == "" {
							sig.Set(a.refreshShortcut())
							return
						}
						if acc != a.refreshShortcut().Accelerator() {
							a.setRefreshShortcut(key)
						}
					})
				})
				first = false
			}
			if showEsc {
				a.settingsRow(first, func() {
					ui.Column().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Gap(2)).Children(func() {
						a.settingsLabel("关闭浮层 / 详情")
						ui.Text("系统通用关闭键：收起弹窗、顶栏体力/周常面板或侧栏详情").Style(mygostyle.FontSize(11.5), mygostyle.TextColor(a.pal.muted))
					})
					a.settingsKeycap("Esc")
				})
			}
		})
	}

	hudKey := a.hudHotkey()
	if query == "" || settingsQueryHit(query, title, "全局热键", "切换游戏内 HUD", "HUD", "雷达", hudKey, "F8") {
		a.optH4("全局热键")
		a.settingsCard(func() {
			a.settingsRow(true, func() {
				ui.Column().Style(mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Gap(2)).Children(func() {
					a.settingsLabel("切换游戏内 HUD")
					ui.Text("游戏前台可用，点击右侧直接修改全局显隐热键").Style(mygostyle.FontSize(11.5), mygostyle.TextColor(a.pal.muted))
				})
				var sig *ui.Signal[ui.KeyShortcut]
				if a.hud != nil && a.hud.hotkeySig != nil {
					sig = a.hud.hotkeySig
				} else {
					parsed, err := ui.ParseKeyShortcut(hudKey)
					if err != nil {
						parsed = ui.KeyShortcut{Key: ui.KeyF8}
					}
					sig = ui.NewSignal(parsed)
				}
				rec := ui.ShortcutRecorder(sig)
				rec.Label("HUD 全局热键")
				rec.Placeholder("F8")
				rec.Style(mygostyle.Width(132), mygostyle.Height(28))
				rec.OnRecording(func(recording bool) {
					a.shortcutRecording = recording
					a.pauseHUDHotkey(recording)
				})
				ui.Effect(func() {
					key := sig.Get()
					acc := key.Accelerator()
					if acc == "" {
						if old, err := ui.ParseKeyShortcut(a.hudHotkey()); err == nil {
							sig.Set(old)
						}
						return
					}
					if a.hud != nil {
						if acc != a.hud.hotkey {
							if !a.setHUDHotkey(acc) {
								if old, err := ui.ParseKeyShortcut(a.hud.hotkey); err == nil {
									sig.Set(old)
								}
							}
						}
					} else if acc != a.hudHotkey() {
						a.settings.HUDHotkey = acc
						_ = (SettingsService{}).Save(a.settings)
					}
				})
			})
		})
	}
	return true
}

func (a *nativeApp) settingsAboutPage(title, query string) bool {
	category := settingsQueryHit(query, title)
	versionTitle := settingsQueryHit(query, "版本与更新")
	gameVersion := "未读取"
	if a.homestead != nil && a.homestead.Version != "" {
		gameVersion = "蓝色星原：旅谣 · " + a.homestead.Version
	} else if a.catalog != nil && a.catalog.Version != "" {
		gameVersion = "蓝色星原：旅谣 · " + a.catalog.Version
	}
	currentShown := query == "" || category || versionTitle || settingsQueryHit(query, "当前版本", a.build.Display)
	gameShown := query == "" || category || versionTitle || settingsQueryHit(query, "游戏版本", "蓝色星原", gameVersion)
	updateShown := query == "" || category || versionTitle || settingsQueryHit(query, "软件更新", "检查更新")
	mirrorShown := query == "" || category || versionTitle || settingsQueryHit(query, "下载加速", "镜像", "GitHub 加速", "自动加速", "仅直连", "自定义")
	ghShown := query == "" || category || versionTitle || settingsQueryHit(query, "GitHub Releases", "打开 ↗")
	versionShown := currentShown || gameShown || updateShown || mirrorShown || ghShown

	sourceTitle := settingsQueryHit(query, "数据与素材来源")
	sourceAll := query == "" || category || sourceTitle
	starShown := sourceAll || settingsQueryHit(query, "星原档案室", "奇波图鉴", "插画与行情")
	bwikiShown := sourceAll || settingsQueryHit(query, "BWiki", "进化路线", "弗利斯点位")
	sourceShown := starShown || bwikiShown

	stackTitle := settingsQueryHit(query, "技术栈")
	stackShown := query == "" || category || stackTitle || settingsQueryHit(query, "MyGo", "Windows 桌面框架")
	if !versionShown && !sourceShown && !stackShown {
		return false
	}
	a.settingsPageTitle(title)

	if versionShown {
		a.settingsSubheading("版本与更新")
		a.settingsCard(func() {
			first := true
			if currentShown {
				a.settingsInlineRow(first, "当前版本", "小玉工具箱 "+a.build.Display, false, "", nil)
				first = false
			}
			if gameShown {
				a.settingsInlineRow(first, "游戏版本", gameVersion, false, "", nil)
				first = false
			}
			if updateShown {
				a.settingsUpdateRow(first)
				first = false
			}
			if mirrorShown {
				a.settingsMirrorRows(first)
				first = false
			}
			if ghShown {
				a.settingsLinkRow(first, "GitHub Releases", "https://github.com/kato-megumi-0923/KogyokuBox/releases/latest")
			}
		})
	}
	if sourceShown {
		a.settingsSubheading("数据与素材来源")
		a.settingsCard(func() {
			first := true
			if starShown {
				a.settingsLinkRow(first, "星原档案室 · 奇波图鉴、插画与行情", "https://promilia.wiki/pet")
				first = false
			}
			if bwikiShown {
				a.settingsLinkRow(first, "BWiki 蓝色星原 · 进化路线与弗利斯点位", "https://wiki.biligame.com/ap/")
			}
		})
		if query == "" || category || sourceTitle {
			ui.Text("图鉴、图标和地图数据已随程序本地打包；仅行情同步和外部详情链接会访问对应站点。").
				Style(mygostyle.FontSize(13), mygostyle.TextColor(a.pal.muted), mygostyle.Width(mygostyle.Fill), mygostyle.Margin(0, 2, 0, 0), mygostyle.LineHeight(1.6))
		}
	}
	if stackShown {
		a.settingsSubheading("技术栈")
		a.settingsCard(func() {
			a.settingsLinkRow(true, "MyGo · Windows 桌面框架", "https://github.com/egoist/mygo")
		})
	}
	if a.settingsError != "" {
		ui.Text(a.settingsError).Style(mygostyle.FontSize(13), mygostyle.TextColor(a.pal.accent), mygostyle.Margin(8, 0, 0, 0))
	}
	return true
}

func (a *nativeApp) settingsSubheading(text string) {
	ui.Text(text).Style(mygostyle.FontSize(13), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(a.pal.muted), mygostyle.Margin(16, 0, 8, 0))
}

func (a *nativeApp) settingsMirrorRows(first bool) {
	mode := netproxy.NormalizeMirrorMode(a.settings.GitHubMirrorMode)
	a.settingsRow(first, func() {
		ui.Column().Style(mygostyle.Grow(1), mygostyle.Gap(2)).Children(func() {
			a.settingsLabel("GitHub 下载加速")
			hint := "用于软件更新与奇波插件下载，自动选择可用镜像并校对 SHA-256"
			if mode == netproxy.MirrorModeDirect {
				hint = "已关闭镜像加速，将直接连接 GitHub"
			} else if mode == netproxy.MirrorModeCustom {
				hint = "优先使用自定义镜像前缀，失败时回退直连"
			}
			ui.Text(hint).Style(mygostyle.FontSize(11.5), mygostyle.TextColor(a.pal.muted))
		})
		a.settingsSegmented(
			[]string{"自动加速", "仅直连", "自定义"},
			[]string{netproxy.MirrorModeAuto, netproxy.MirrorModeDirect, netproxy.MirrorModeCustom},
			&mode,
			func(v string) {
				next := a.settings
				next.GitHubMirrorMode = netproxy.NormalizeMirrorMode(v)
				if err := (SettingsService{}).Save(next); err != nil {
					a.settingsError = "保存失败：" + err.Error()
					a.invalidate()
					return
				}
				a.settings = next
				a.settingsError = ""
				netproxy.SetGitHubMirror(next.GitHubMirrorMode, next.GitHubMirrorCustom)
				a.invalidate()
			},
		)
	})
	if mode != netproxy.MirrorModeCustom {
		return
	}
	if a.mirrorCustomSig == nil {
		a.mirrorCustomSig = ui.NewSignal(a.settings.GitHubMirrorCustom)
	}
	a.settingsRow(false, func() {
		a.settingsLabel("自定义镜像前缀")
		borderColor := mygostyle.RGBA(0, 0, 0, 0.1)
		if a.dark {
			borderColor = mygostyle.RGBA(255, 255, 255, 0.12)
		}
		ui.Row().Style(
			mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Height(30),
			mygostyle.Radius(8), mygostyle.Padding(0, 10),
			mygostyle.Align(mygostyle.Center), mygostyle.Background(a.pal.paper),
			mygostyle.BorderWidth(1), mygostyle.BorderColor(borderColor),
		).Children(func() {
			ui.TextInput(a.mirrorCustomSig).Placeholder("https://gh-proxy.org/").Style(
				mygostyle.Grow(1), mygostyle.MinWidth(0), mygostyle.Height(mygostyle.Fill),
				mygostyle.Padding(0), mygostyle.BorderWidth(0), mygostyle.Background(mygostyle.Transparent),
				mygostyle.FontSize(12.5), mygostyle.TextColor(a.pal.ink),
			)
		})
		a.settingsAction("保存", func() {
			prefix, err := netproxy.NormalizeMirrorPrefix(a.mirrorCustomSig.Peek())
			if err != nil {
				a.settingsError = err.Error()
				a.invalidate()
				return
			}
			next := a.settings
			next.GitHubMirrorMode = netproxy.MirrorModeCustom
			next.GitHubMirrorCustom = prefix
			if err := (SettingsService{}).Save(next); err != nil {
				a.settingsError = "保存失败：" + err.Error()
				a.invalidate()
				return
			}
			a.settings = next
			a.settingsError = ""
			a.mirrorCustomSig.Set(prefix)
			netproxy.SetGitHubMirror(next.GitHubMirrorMode, next.GitHubMirrorCustom)
			a.pushToast(ToastItem{
				Key:   "mirror-save",
				Level: ToastSuccess,
				Title: "已保存自定义镜像",
			})
		})
	})
}

func (a *nativeApp) settingsLinkRow(first bool, label, url string) {
	a.settingsRow(first, func() {
		a.settingsLabel(label)
		ui.Box().Style(mygostyle.Grow(1))
		a.settingsAction("打开 ↗", func() {
			if err := (SettingsService{}).OpenExternal(url); err != nil {
				a.settingsError = err.Error()
				a.invalidate()
			}
		})
	})
}

func (a *nativeApp) settingsUpdateRow(first bool) {
	st := a.updateStatus
	actionLabel := "检查更新"
	switch st.State {
	case "downloading":
		actionLabel = "查看详情"
	case "ready":
		actionLabel = "查看更新"
	}

	attrs := []mygostyle.Attr{
		mygostyle.Width(mygostyle.Fill),
		mygostyle.Padding(12, 0),
		mygostyle.Gap(8),
	}
	if !first {
		attrs = append(attrs, mygostyle.BorderWidth(1, 0, 0, 0), mygostyle.BorderColor(a.pal.line))
	}
	ui.Column().Style(attrs...).Children(func() {
		ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Align(mygostyle.Center), mygostyle.Gap(12)).Children(func() {
			a.settingsLabel("软件更新")
			ui.Box().Style(mygostyle.Grow(1))
			a.settingsAction(actionLabel, func() {
				a.startUpdateCheck()
			})
		})

		switch st.State {
		case "checking":
			ui.Text("正在检查新版本…").Style(mygostyle.FontSize(12.5), mygostyle.TextColor(a.pal.muted), mygostyle.Width(mygostyle.Fill))
		case "downloading":
			pct := updateProgressPercent(st)
			title := "正在后台下载新版本…"
			if st.LatestLabel != "" {
				title = "正在后台下载 " + st.LatestLabel
			}
			right := fmt.Sprintf("%d%%", pct)
			if st.Total > 0 {
				right = fmt.Sprintf("%d%% · %s / %s", pct, formatUpdateMB(st.Downloaded), formatUpdateMB(st.Total))
			}
			ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Align(mygostyle.Center), mygostyle.Gap(8)).Children(func() {
				ui.Text(title).Style(mygostyle.FontSize(12.5), mygostyle.TextColor(a.pal.muted), mygostyle.Grow(1), mygostyle.MaxLines(1))
				ui.Text(right).Style(mygostyle.FontSize(12), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(a.pal.accent), mygostyle.NoWrap(true))
			})
			a.updateProgressBar(pct)
		case "ready":
			title := "新版本已下载完成，下次启动将自动更新"
			if st.LatestLabel != "" {
				title = fmt.Sprintf("新版本 %s 已就绪，下次启动将自动更新", st.LatestLabel)
			}
			ui.Row().Style(mygostyle.Width(mygostyle.Fill), mygostyle.Align(mygostyle.Center), mygostyle.Gap(8)).Children(func() {
				ui.Text(title).Style(mygostyle.FontSize(12.5), mygostyle.TextColor(a.pal.muted), mygostyle.Grow(1), mygostyle.MaxLines(1))
				ui.Text("100%").Style(mygostyle.FontSize(12), mygostyle.FontWeight(mygostyle.Bold), mygostyle.TextColor(a.pal.accent), mygostyle.NoWrap(true))
			})
			a.updateProgressBar(100)
		case "applied":
			ui.Text("新版本已就位，请关闭并重新打开程序。").Style(mygostyle.FontSize(12.5), mygostyle.TextColor(a.pal.muted), mygostyle.Width(mygostyle.Fill))
		}
	})
}

func (a *nativeApp) updateProgressBar(pct int) {
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	ui.Box().Label("update-progress-bar").Style(
		mygostyle.Width(mygostyle.Fill), mygostyle.Height(6),
		mygostyle.Background(a.pal.line), mygostyle.Radius(3), mygostyle.Overflow(mygostyle.Clip),
	).Draw(func(p *ui.Painter, r ui.Rect) {
		if pct <= 0 {
			return
		}
		p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W * float32(pct) / 100, H: r.H}, a.pal.accent, 3)
	})
}

func (a *nativeApp) settingsUpdateHint() string {
	// 设置页的提示比弹窗短，main 是单独一份文案。
	switch a.updateStatus.State {
	case "downloading":
		return "正在后台下载新版本…"
	case "ready":
		return "新版本已下载完成，下次启动将自动更新。"
	case "applied":
		return "新版本已就位，请关闭并重新打开程序。"
	}
	return ""
}

func updateProgressPercent(st UpdateStatus) int {
	if st.Total <= 0 {
		return 0
	}
	pct := int((st.Downloaded*100 + st.Total/2) / st.Total)
	if pct < 0 {
		return 0
	}
	if pct > 100 {
		return 100
	}
	return pct
}

func formatUpdateMB(bytes int64) string {
	return fmt.Sprintf("%.1f MB", float64(bytes)/(1024*1024))
}

// updateHintFor 是检查更新弹窗的状态句，文案照 main 的 renderUpdateStatus。
func (a *nativeApp) updateHintFor(st UpdateStatus) string {
	switch st.State {
	case "checking":
		return "正在检查 GitHub Releases…"
	case "downloading":
		if st.Total > 0 {
			return fmt.Sprintf("发现新版本，正在静默下载（%d%% · %s / %s）",
				updateProgressPercent(st), formatUpdateMB(st.Downloaded), formatUpdateMB(st.Total))
		}
		return "发现新版本，正在静默下载…"
	case "ready":
		return "新版本已下载完成，下次启动时将自动更新。"
	case "up_to_date":
		return "当前已是最新版本。"
	case "applied":
		return "新版本已替换就位，请手动关闭并重新打开小玉工具箱。"
	case "error":
		return "检查更新未完成。"
	}
	return "点击下方按钮检查新版本。"
}

func updateErrorFor(st UpdateStatus) string {
	switch st.State {
	case "ready", "applied":
		return st.Error
	case "error":
		if st.Error != "" {
			return st.Error
		}
		return "连接 GitHub 失败，请稍后重试。"
	}
	return ""
}

func updateRecheckDisabled(st UpdateStatus) bool {
	return st.State == "checking" || st.State == "downloading" || st.State == "applied"
}
