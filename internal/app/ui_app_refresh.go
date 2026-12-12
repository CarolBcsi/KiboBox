package app

import (
	"sync/atomic"
	"time"
)

func (a *nativeApp) refreshData() {
	if a.refreshBusy || a.petPluginRefreshing || a.petAutoSyncBusy {
		return
	}
	a.refreshStarted = time.Now()
	a.refreshBusy = true
	a.beginRefreshPhase("loading")
	if a.settings.PetPluginEnabled {
		a.refreshMyPets()
		return
	}
	a.loadLocalData()
	a.startLiveWatcher()
	a.finishRefresh(false, nil)
}

// beginRefreshPhase 切到某个刷新状态并（必要时）启动帧循环。
func (a *nativeApp) beginRefreshPhase(phase string) {
	a.refreshPhase = phase
	a.refreshT = 0
	if phase == "loading" {
		a.refreshFade = 0
	} else {
		a.refreshFade = 1
	}
	if a.refreshLoop || a.win == nil {
		return
	}
	a.refreshLoop = true
	var stopped atomic.Bool
	go func() {
		last := time.Now()
		for !stopped.Load() {
			time.Sleep(16 * time.Millisecond)
			if stopped.Load() || a.win == nil {
				return
			}
			now := time.Now()
			dt := float32(now.Sub(last).Seconds())
			last = now
			a.win.Update(func() {
				if stopped.Load() {
					return
				}
				t := a.refreshT + dt
				fade := a.refreshFade
				phase := a.refreshPhase
				switch phase {
				case "loading":
					fade = minF32(fade+dt/0.09, 1)
				case "success", "error":
					hold := float32(refreshHoldSuccess.Seconds())
					if phase == "error" {
						hold = float32(refreshHoldError.Seconds())
					}
					if t > hold {
						fade = maxF32(fade-dt/0.12, 0)
					}
				default:
					if fade <= 0 {
						a.refreshLoop = false
						stopped.Store(true)
						return
					}
				}
				done := (phase == "success" || phase == "error") && fade <= 0
				a.refreshT = t
				a.refreshFade = fade
				if done {
					a.refreshPhase = ""
					a.refreshT = 0
					a.refreshLoop = false
					stopped.Store(true)
				}
				a.invalidateRefresh()
			})
		}
	}()
}

func (a *nativeApp) invalidateRefresh() {
	if a.refreshTick != nil {
		a.refreshTick.Update(func(v int) int { return v + 1 })
	}
}

// finishRefresh 收尾：先保证加载状态至少一个涟漪周期，再定格对勾或叉，之后淡回箭头。
func (a *nativeApp) finishRefresh(fail bool, after func()) {
	a.finishRefreshWith(fail, true, after)
}

// finishRefreshQuiet 仅驱动右上角刷新图标收尾，不触发整棵页面树重建（用于后台同步无变化场景）。
func (a *nativeApp) finishRefreshQuiet(fail bool, after func()) {
	a.finishRefreshWith(fail, false, after)
}

func (a *nativeApp) finishRefreshWith(fail, fullInvalidate bool, after func()) {
	go func() {
		if remain := refreshSpinMinimum - time.Since(a.refreshStarted); remain > 0 {
			time.Sleep(remain)
		}
		if a.win == nil {
			return
		}
		a.win.Update(func() {
			a.refreshBusy = false
			a.petPluginRefreshing = false
			phase := "success"
			if fail {
				phase = "error"
			}
			a.beginRefreshPhase(phase)
			if after != nil {
				after()
			}
			if fullInvalidate {
				a.invalidate()
			} else {
				a.invalidateRefresh()
			}
		})
	}()
}

func maxF32(v, limit float32) float32 {
	if v > limit {
		return v
	}
	return limit
}

// pinButton 照 main 的 .pin-trigger：未钉住时图钉斜放 -45°、中性色；
// 钉住后转正、换成强调色和强调底色。状态以窗口实际返回为准。
