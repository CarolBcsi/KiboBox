package app

import (
	"context"
	"fmt"
	"os"
	"strings"

	"kogyokubox/internal/wallpaper"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	wallpaperPacksModalW    float32 = 680
	wallpaperPacksModalH    float32 = 630
	wallpaperSettingsModalW float32 = 540
	wallpaperSettingsModalH float32 = 520
)

func (a *nativeApp) openWallpaperPacksModal(anchors ...ui.Element) {
	ws := &a.wallpaperState
	ws.engines = wallpaper.AllEngineStatuses()
	ws.installed = wallpaper.LoadInstalledPacks(wallpaper.DefaultWallpapersDir())
	anchor := ws.packsAnchor
	if len(anchors) > 0 {
		anchor = anchors[0]
	}
	tw, th := wallpaperPacksModalW, wallpaperPacksModalH
	if a.win != nil {
		w, h := a.win.ContentSize()
		if w > 0 {
			tw = min32(wallpaperPacksModalW, max32(float32(w)-48, 360))
		}
		if h > 0 {
			th = min32(wallpaperPacksModalH, max32(float32(h)-72, 380))
		}
	}
	a.prepareDialogGrow(&ws.packsGrow, anchor, tw, th)
	ws.packsOpen.Set(true)
	a.invalidate()
	if ws.manifest == nil && !ws.manifestLoading {
		a.fetchWallpaperManifestAsync()
	}
}

func (a *nativeApp) openWallpaperSettingsModal(anchors ...ui.Element) {
	ws := &a.wallpaperState
	ws.monitors, _ = wallpaper.ListMonitors()
	ws.dirInput.Set(strings.TrimSpace(a.settings.WallpaperDir))
	anchor := ws.settingsAnchor
	if len(anchors) > 0 {
		anchor = anchors[0]
	}
	tw, th := wallpaperSettingsModalW, wallpaperSettingsModalH
	if a.win != nil {
		w, h := a.win.ContentSize()
		if w > 0 {
			tw = min32(wallpaperSettingsModalW, max32(float32(w)-48, 360))
		}
		if h > 0 {
			th = min32(wallpaperSettingsModalH, max32(float32(h)-72, 360))
		}
	}
	a.prepareDialogGrow(&ws.settingsGrow, anchor, tw, th)
	ws.settingsOpen.Set(true)
	a.invalidate()
}

func (a *nativeApp) fetchWallpaperManifestAsync() {
	ws := &a.wallpaperState
	if ws.manifestLoading {
		return
	}
	ws.manifestLoading = true
	ws.manifestErr = ""
	a.invalidate()

	go func() {
		m, err := wallpaper.FetchManifest(context.Background())
		a.runOnUI(func() {
			ws.manifestLoading = false
			if err != nil {
				ws.manifestErr = err.Error()
			} else {
				ws.manifest = m
				ws.manifestErr = ""
			}
			a.invalidate()
		})
	}()
}

func (a *nativeApp) wallpaperDownloadProgress(key string) (wallpaper.DownloadProgress, bool) {
	ws := &a.wallpaperState
	ws.dlMu.Lock()
	p, ok := ws.downloading[key]
	ws.dlMu.Unlock()
	return p, ok
}

func (a *nativeApp) cancelWallpaperDownload(key string) {
	ws := &a.wallpaperState
	ws.dlMu.Lock()
	cancel := ws.dlCancels[key]
	ws.dlMu.Unlock()
	if cancel != nil {
		cancel()
	}
}

func (a *nativeApp) startEngineDownload(eng wallpaper.EngineStatus) {
	ws := &a.wallpaperState
	key := "engine:" + eng.DLLName

	ws.dlMu.Lock()
	if _, busy := ws.downloading[key]; busy {
		ws.dlMu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	ws.downloading[key] = wallpaper.DownloadProgress{Stage: "downloading", Message: "正在连接..."}
	ws.dlCancels[key] = cancel
	manifest := ws.manifest
	ws.dlMu.Unlock()
	a.invalidate()

	go func() {
		_, err := wallpaper.DownloadEngineDLL(ctx, manifest, eng.DLLName, func(p wallpaper.DownloadProgress) {
			ws.dlMu.Lock()
			ws.downloading[key] = p
			ws.dlMu.Unlock()
			a.runOnUI(func() { a.invalidate() })
		})

		ws.dlMu.Lock()
		delete(ws.downloading, key)
		delete(ws.dlCancels, key)
		ws.dlMu.Unlock()

		a.runOnUI(func() {
			ws.engines = wallpaper.AllEngineStatuses()
			if err != nil {
				if ctx.Err() == context.Canceled {
					a.pushToast(ToastItem{Key: key, Level: ToastInfo, Title: "已取消下载 " + eng.DLLName})
				} else {
					a.pushToast(ToastItem{Key: key, Level: ToastError, Title: "下载引擎失败：" + eng.DLLName, Subtitle: err.Error()})
				}
			} else {
				a.pushToast(ToastItem{Key: key, Level: ToastSuccess, Title: eng.Label + "已就绪"})
			}
			a.invalidate()
		})
	}()
}

func (a *nativeApp) startMissingEnginesDownload() {
	for _, eng := range a.wallpaperState.engines {
		if !eng.Installed {
			a.startEngineDownload(eng)
		}
	}
}

func (a *nativeApp) startPackDownload(pack wallpaper.PackInfo) {
	if pack.IsVideoPack() {
		return
	}
	ws := &a.wallpaperState
	key := "pack:" + pack.ID

	ws.dlMu.Lock()
	if _, busy := ws.downloading[key]; busy {
		ws.dlMu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	ws.downloading[key] = wallpaper.DownloadProgress{Stage: "downloading", Message: "正在连接..."}
	ws.dlCancels[key] = cancel
	ws.dlMu.Unlock()
	a.invalidate()

	go func() {
		err := wallpaper.DownloadAndInstallPack(ctx, wallpaper.DefaultWallpapersDir(), pack, func(p wallpaper.DownloadProgress) {
			ws.dlMu.Lock()
			ws.downloading[key] = p
			ws.dlMu.Unlock()
			a.runOnUI(func() { a.invalidate() })
		})

		ws.dlMu.Lock()
		delete(ws.downloading, key)
		delete(ws.dlCancels, key)
		ws.dlMu.Unlock()

		a.runOnUI(func() {
			if err != nil {
				if ctx.Err() == context.Canceled {
					a.pushToast(ToastItem{Key: key, Level: ToastInfo, Title: "已取消下载：" + pack.Name})
				} else {
					a.pushToast(ToastItem{Key: key, Level: ToastError, Title: "安装壁纸包失败：" + pack.Name, Subtitle: err.Error()})
				}
				a.invalidate()
				return
			}
			a.refreshWallpaperLibrary(false)
			a.pushToast(ToastItem{
				Key:      key,
				Level:    ToastSuccess,
				Title:    "壁纸包已安装：" + pack.Name,
				Subtitle: fmt.Sprintf("新增 %d %s壁纸，已自动扫描入库", pack.Count, pack.CountUnit),
			})
		})
	}()
}

func (a *nativeApp) uninstallWallpaperPack(pack wallpaper.PackInfo) {
	if err := wallpaper.UninstallPack(wallpaper.DefaultWallpapersDir(), pack); err != nil {
		a.pushToast(ToastItem{
			Key:      "pack-uninstall-" + pack.ID,
			Level:    ToastError,
			Title:    "卸载失败：" + pack.Name,
			Subtitle: err.Error(),
		})
		return
	}
	a.refreshWallpaperLibrary(true)
	a.pushToast(ToastItem{
		Key:   "pack-uninstall-" + pack.ID,
		Level: ToastInfo,
		Title: "已卸载壁纸包：" + pack.Name,
	})
}

func (a *nativeApp) wallpaperPacksModal() {
	ws := &a.wallpaperState
	winSize := ui.Current().Size()
	panelW := func() float32 {
		if w := winSize.Get().Width; w > 0 {
			return min32(wallpaperPacksModalW, max32(w-48, 360))
		}
		return wallpaperPacksModalW
	}
	panelH := func() float32 {
		if h := winSize.Get().Height; h > 0 {
			return min32(wallpaperPacksModalH, max32(h-72, 380))
		}
		return wallpaperPacksModalH
	}
	a.anchoredDialog(ws.packsOpen, &ws.packsGrow, radiusDialog, panelW, panelH, func(panel ui.Element) {
		panel.Children(func() {
			// 顶栏
			ui.Row().Style(
				s.Width(s.Fill),
				s.Padding(16, 20),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
				s.Gap(12),
				s.NoShrink(true),
			).Children(func() {
				ui.Column().Style(s.Gap(2)).Children(func() {
					ui.Text("壁纸包与渲染引擎管理").Style(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(a.pal.ink))
					sub := "按需从 KogyokuBox-Wallpapers Release 下载，保持小玉本体单文件轻量化"
					if ws.manifest != nil && ws.manifest.ReleaseTag != "" {
						sub = fmt.Sprintf("清单版本：%s（更新于 %s）", ws.manifest.ReleaseTag, ws.manifest.UpdatedAt)
					}
					ui.Text(sub).Style(s.FontSize(12), s.TextColor(a.pal.muted))
				})
				ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
					motionButton().Style(
						s.Padding(6, 10), s.Radius(radiusControl),
						s.Background(a.pal.surface), s.BorderWidth(1), s.BorderColor(a.pal.line),
						s.Cursor(s.CursorPointer),
					).OnClick(func() {
						a.fetchWallpaperManifestAsync()
					}).Children(func() {
						ui.Text("刷新清单").Style(s.FontSize(12), s.TextColor(a.pal.ink))
					})
					a.detailCloseButton(func() { ws.packsOpen.Set(false) })
				})
			})

			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(a.pal.line), s.NoShrink(true))

			// 滚动主体
			ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(16, 20, 22, 20), s.Gap(16)).Children(func() {
					a.wallpaperEnginesSection()
					ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(a.pal.line))
					a.wallpaperPacksSection()
				})
			})
		})
	})
}

func (a *nativeApp) wallpaperEnginesSection() {
	ws := &a.wallpaperState
	missingCount := 0
	for _, eng := range ws.engines {
		if !eng.Installed {
			missingCount++
		}
	}

	ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Column().Style(s.Gap(2)).Children(func() {
				ui.Text("渲染引擎组件").Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(a.pal.ink))
				ui.Text("下载后自动保存在本机托管目录，无需手动配置环境变量").Style(s.FontSize(12), s.TextColor(a.pal.muted))
			})
			if missingCount > 0 {
				motionButton().Style(
					s.Padding(6, 12), s.Radius(radiusControl),
					s.Background(a.pal.accentSoft), s.BorderWidth(1), s.BorderColor(a.pal.accent),
					s.Cursor(s.CursorPointer),
				).OnClick(func() {
					a.startMissingEnginesDownload()
				}).Children(func() {
					ui.Text(fmt.Sprintf("一键下载缺失引擎 (%d)", missingCount)).Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(a.pal.accent))
				})
			}
		})

		for _, eng := range ws.engines {
			e := eng
			key := "engine:" + e.DLLName
			prog, isDownloading := a.wallpaperDownloadProgress(key)

			ui.Column().Style(
				s.Width(s.Fill), s.Padding(11, 14), s.Radius(radiusCard),
				s.Background(a.pal.surface), s.BorderWidth(1), s.BorderColor(a.pal.lineSubtle), s.Gap(8),
			).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
					ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Text(e.Label).Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(a.pal.ink))
							ui.Text(e.DLLName).Style(s.FontSize(11.5), s.TextColor(a.pal.muted))
						})
						ui.Text(e.Description).Style(s.FontSize(12), s.TextColor(a.pal.muted))
					})

					if isDownloading {
						motionButton().Style(
							s.Padding(5, 11), s.Radius(radiusControl),
							s.Background(a.pal.dangerSoft),
							s.Cursor(s.CursorPointer),
						).OnClick(func() {
							a.cancelWallpaperDownload(key)
						}).Children(func() {
							ui.Text("取消").Style(s.FontSize(12), s.TextColor(a.pal.danger))
						})
					} else if e.Installed {
						ui.Box().Style(
							s.Padding(3, 10), s.Radius(radiusPill),
							s.Background(a.pal.successSoft),
						).Children(func() {
							ui.Text("已就绪").Style(s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(a.pal.success))
						})
					} else {
						btnLabel := "下载"
						if e.Optional {
							btnLabel = "下载（可选）"
						}
						motionButton().Style(
							s.Padding(5, 12), s.Radius(radiusControl),
							s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(a.pal.line),
							s.Cursor(s.CursorPointer),
							s.Hover(s.Background(a.pal.hover)),
						).OnClick(func() {
							a.startEngineDownload(e)
						}).Children(func() {
							ui.Text(btnLabel).Style(s.FontSize(12), s.TextColor(a.pal.ink))
						})
					}
				})

				if isDownloading {
					a.wallpaperProgressBar(prog)
				}
			})
		}
	})
}

func (a *nativeApp) wallpaperPacksSection() {
	ws := &a.wallpaperState

	ui.Column().Style(s.Width(s.Fill), s.Gap(10)).Children(func() {
		ui.Text("精选壁纸包").Style(s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(a.pal.ink))

		if ws.manifestLoading {
			a.notice("正在从 GitHub Release 拉取壁纸包清单...")
			return
		}
		if ws.manifestErr != "" {
			ui.Column().Style(
				s.Width(s.Fill), s.Padding(14), s.Radius(radiusCard),
				s.Background(a.pal.dangerSoft), s.BorderWidth(1), s.BorderColor(a.pal.danger), s.Gap(8),
			).Children(func() {
				ui.Text("拉取壁纸清单失败：" + ws.manifestErr).Style(s.FontSize(12.5), s.TextColor(a.pal.danger))
				motionButton().Style(
					s.Padding(5, 12), s.Radius(radiusControl),
					s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(a.pal.line),
					s.Cursor(s.CursorPointer),
				).OnClick(func() {
					a.fetchWallpaperManifestAsync()
				}).Children(func() {
					ui.Text("重试").Style(s.FontSize(12), s.TextColor(a.pal.ink))
				})
			})
			return
		}
		if ws.manifest == nil || len(ws.manifest.Packs) == 0 {
			a.notice("尚未加载到壁纸包清单，请点击右上角「刷新清单」。")
			return
		}

		for _, pack := range ws.manifest.Packs {
			p := pack
			key := "pack:" + p.ID
			prog, isDownloading := a.wallpaperDownloadProgress(key)
			_, isInstalled := ws.installed.Packs[p.ID]
			isVideo := p.IsVideoPack()

			ui.Column().Style(
				s.Width(s.Fill), s.Padding(12, 14), s.Radius(radiusCard),
				s.Background(a.pal.surface), s.BorderWidth(1), s.BorderColor(a.pal.lineSubtle), s.Gap(8),
			).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
					ui.Column().Style(s.Gap(3), s.Grow(1), s.MinWidth(0)).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Text(p.Name).Style(s.FontSize(13.5), s.FontWeight(s.Semibold), s.TextColor(a.pal.ink))
							meta := fmt.Sprintf("%d %s · %s", p.Count, p.CountUnit, wallpaper.FormatBytes(p.SizeBytes))
							ui.Text(meta).Style(s.FontSize(11.5), s.TextColor(a.pal.muted))
						})
						if p.Description != "" {
							ui.Text(p.Description).Style(s.FontSize(12), s.TextColor(a.pal.muted))
						}
					})

					if isVideo {
						ui.Box().Style(
							s.Padding(4, 10), s.Radius(radiusPill),
							s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(a.pal.lineSubtle),
						).Children(func() {
							ui.Text("暂不支持视频壁纸，后续开放").Style(s.FontSize(11.5), s.TextColor(a.pal.muted))
						})
					} else if isDownloading {
						motionButton().Style(
							s.Padding(5, 11), s.Radius(radiusControl),
							s.Background(a.pal.dangerSoft),
							s.Cursor(s.CursorPointer),
						).OnClick(func() {
							a.cancelWallpaperDownload(key)
						}).Children(func() {
							ui.Text("取消").Style(s.FontSize(12), s.TextColor(a.pal.danger))
						})
					} else if isInstalled {
						ui.Row().Style(s.Align(s.Center), s.Gap(8)).Children(func() {
							ui.Box().Style(
								s.Padding(3, 10), s.Radius(radiusPill),
								s.Background(a.pal.successSoft),
							).Children(func() {
								ui.Text("已安装").Style(s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(a.pal.success))
							})
							motionButton().Style(
								s.Padding(5, 10), s.Radius(radiusControl),
								s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(a.pal.line),
								s.Cursor(s.CursorPointer),
							).OnClick(func() {
								a.uninstallWallpaperPack(p)
							}).Children(func() {
								ui.Text("卸载").Style(s.FontSize(12), s.TextColor(a.pal.danger))
							})
						})
					} else {
						motionButton().Style(
							s.Padding(6, 14), s.Radius(radiusControl),
							s.Background(a.pal.accentFill),
							s.Cursor(s.CursorPointer),
						).OnClick(func() {
							a.startPackDownload(p)
						}).Children(func() {
							ui.Text("下载安装").Style(s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(s.Hex("#ffffff")))
						})
					}
				})

				if isDownloading {
					a.wallpaperProgressBar(prog)
				}
			})
		}
	})
}

func (a *nativeApp) wallpaperProgressBar(p wallpaper.DownloadProgress) {
	pct := float32(p.Percent)
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Justify(s.SpaceBetween)).Children(func() {
			ui.Text(p.Message).Style(s.FontSize(11.5), s.TextColor(a.pal.muted))
			ui.Text(fmt.Sprintf("%.0f%%", pct)).Style(s.FontSize(11.5), s.FontWeight(s.Semibold), s.TextColor(a.pal.accent))
		})
		ui.Box().Style(
			s.Width(s.Fill), s.Height(6), s.Radius(radiusPill),
			s.Background(a.pal.paper), s.Overflow(s.Clip),
		).Children(func() {
			ui.Box().Style(
				s.Width(s.Percent(pct)), s.Height(s.Fill), s.Radius(radiusPill),
				s.Background(a.pal.accentFill),
			)
		})
	})
}

func (a *nativeApp) wallpaperSettingsModal() {
	ws := &a.wallpaperState
	winSize := ui.Current().Size()
	panelW := func() float32 {
		if w := winSize.Get().Width; w > 0 {
			return min32(wallpaperSettingsModalW, max32(w-48, 360))
		}
		return wallpaperSettingsModalW
	}
	panelH := func() float32 {
		if h := winSize.Get().Height; h > 0 {
			return min32(wallpaperSettingsModalH, max32(h-72, 360))
		}
		return wallpaperSettingsModalH
	}
	a.anchoredDialog(ws.settingsOpen, &ws.settingsGrow, radiusDialog, panelW, panelH, func(panel ui.Element) {
		panel.Children(func() {
			// 顶栏
			ui.Row().Style(
				s.Width(s.Fill), s.Padding(16, 20),
				s.Align(s.Center), s.Justify(s.SpaceBetween),
				s.NoShrink(true),
			).Children(func() {
				ui.Text("壁纸设置").Style(s.FontSize(16), s.FontWeight(s.Semibold), s.TextColor(a.pal.ink))
				a.detailCloseButton(func() { ws.settingsOpen.Set(false) })
			})

			ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(a.pal.line), s.NoShrink(true))

			ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(18, 20, 22, 20), s.Gap(16)).Children(func() {
				// 1. 目标显示器选择
				ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
						ui.Text("目标显示器").Style(s.FontSize(13.5), s.FontWeight(s.Semibold), s.TextColor(a.pal.ink))
						motionButton().Style(
							s.Padding(4, 10), s.Radius(radiusControl),
							s.Background(a.pal.surface), s.BorderWidth(1), s.BorderColor(a.pal.line),
							s.Cursor(s.CursorPointer),
						).OnClick(func() {
							ws.monitors, _ = wallpaper.ListMonitors()
							a.invalidate()
						}).Children(func() {
							ui.Text("重新检测").Style(s.FontSize(11.5), s.TextColor(a.pal.muted))
						})
					})

					if len(ws.monitors) == 0 {
						a.notice("未检测到可用显示器（当前仅 Windows 桌面环境支持挂载）。")
					} else {
						ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Wrap(true)).Children(func() {
							curMon := strings.TrimSpace(a.settings.WallpaperMonitorID)
							for _, m := range ws.monitors {
								mon := m
								selected := (curMon == "" && mon.IsPrimary) || strings.EqualFold(curMon, mon.ID)
								label := fmt.Sprintf("%s (%dx%d)", mon.Name, mon.Width, mon.Height)
								if mon.IsPrimary {
									label += " · 主屏"
								}
								a.chip(label, selected, "", func() {
									a.setWallpaperMonitor(mon.ID)
								})
							}
						})
					}
				})

				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(a.pal.lineSubtle))

				// 2. 全屏自动暂停
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
					ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
						ui.Text("全屏或最大化时自动暂停").Style(s.FontSize(13.5), s.FontWeight(s.Semibold), s.TextColor(a.pal.ink))
						ui.Text("玩游戏或看视频全屏时自动暂停渲染，零 GPU 占用").Style(s.FontSize(12), s.TextColor(a.pal.muted))
					})
					a.pluginSwitch("wallpaper-fullscreen-pause", a.wallpaperPauseOnFullscreen(), true, func(v bool) {
						a.setWallpaperPauseOnFullscreen(v)
					})
				})

				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(a.pal.lineSubtle))

				// 3. 自定义本地壁纸目录
				ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					ui.Text("额外本地壁纸目录（只读扫描）").Style(s.FontSize(13.5), s.FontWeight(s.Semibold), s.TextColor(a.pal.ink))
					ui.Text("可填写已有本地壁纸文件夹路径（如 E:\\蓝色星原旅瑶壁纸精选），将与托管壁纸库自动合并展示").Style(s.FontSize(12), s.TextColor(a.pal.muted))
					ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.TextInput(ws.dirInput).Placeholder("例如 E:\\蓝色星原旅瑶壁纸精选").Style(
							s.Grow(1),
							s.Padding(8, 11),
							s.Radius(radiusControl),
							s.Background(a.pal.surface),
							s.BorderWidth(1), s.BorderColor(a.pal.line),
							s.TextColor(a.pal.ink),
							s.FontSize(12.5),
						)
						motionButton().Style(
							s.Padding(8, 14), s.Radius(radiusControl),
							s.Background(a.pal.accentFill),
							s.Cursor(s.CursorPointer),
						).OnClick(func() {
							dir := strings.TrimSpace(ws.dirInput.Get())
							a.settings.WallpaperDir = dir
							_ = (SettingsService{}).Save(a.settings)
							a.refreshWallpaperLibrary(true)
							a.pushToast(ToastItem{
								Key:   "wallpaper-dir-saved",
								Level: ToastSuccess,
								Title: fmt.Sprintf("已更新本地目录，扫描到 %d 个壁纸", len(a.wallpaperState.items)),
							})
						}).Children(func() {
							ui.Text("应用并扫描").Style(s.FontSize(12.5), s.FontWeight(s.Semibold), s.TextColor(s.Hex("#ffffff")))
						})
					})
				})

				ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(a.pal.lineSubtle))

				// 4. 托管壁纸库目录
				managedDir := wallpaper.DefaultWallpapersDir()
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(12)).Children(func() {
					ui.Column().Style(s.Gap(2), s.Grow(1), s.MinWidth(0)).Children(func() {
						ui.Text("小玉托管壁纸库目录").Style(s.FontSize(13), s.FontWeight(s.Semibold), s.TextColor(a.pal.ink))
						ui.Text(managedDir).Style(s.FontSize(11.5), s.TextColor(a.pal.muted), s.NoWrap(true), s.Ellipsis(managedDir))
					})
					motionButton().Style(
						s.Padding(6, 12), s.Radius(radiusControl),
						s.Background(a.pal.surface), s.BorderWidth(1), s.BorderColor(a.pal.line),
						s.Cursor(s.CursorPointer),
					).OnClick(func() {
						_ = os.MkdirAll(managedDir, 0o755)
						_ = (SettingsService{}).OpenExternal(managedDir)
					}).Children(func() {
						ui.Text("打开目录").Style(s.FontSize(12), s.TextColor(a.pal.ink))
					})
				})

				// 5. 托盘驻留说明
				a.notice("开启壁纸时，点击主窗口关闭按钮将自动隐藏到系统托盘以保持壁纸运行；右键托盘图标可随时暂停/恢复壁纸或彻底退出软件。")
				})
			})
		})
	})
}
