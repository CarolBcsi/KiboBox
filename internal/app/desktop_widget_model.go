package app

import (
	"fmt"
	"slices"
	"time"
)

// 窗口尺寸和视图共用同一份展示数据，避免水滴恰好过期时两次取时产生空行。
const (
	desktopWidgetW = 344
	widgetMargin   = 6
	widgetPadding  = 14
	widgetGap      = 10
	widgetHeaderH  = 26
	widgetStaminaH = 54
	widgetEmptyH   = 36
	widgetDropletH = 30
	widgetWeeklyH  = 48
	widgetGridGap  = 6
	widgetAssetsH  = 44
)

type widgetItem struct {
	key, value string
	done       bool
}

type desktopWidgetModel struct {
	dark, pinned       bool
	opacity            int
	current, maximum   int
	fullAt, countdown  string
	droplets           int
	expiry             string
	weekly, currencies []widgetItem
}

func (m desktopWidgetModel) height() int {
	h := 2*(widgetMargin+widgetPadding) + widgetHeaderH + widgetGap
	if m.maximum == 0 {
		return h + widgetEmptyH
	}
	h += widgetStaminaH
	if m.droplets > 0 {
		h += widgetGap + widgetDropletH
	}
	if len(m.weekly) > 0 {
		h += widgetGap + widgetWeeklyH
		if len(m.weekly) == 4 {
			h += widgetGridGap + widgetWeeklyH
		}
	}
	if len(m.currencies) > 0 {
		h += widgetGap + widgetAssetsH
	}
	return h
}

func sameDesktopWidget(a, b desktopWidgetModel) bool {
	return a.dark == b.dark && a.pinned == b.pinned && a.opacity == b.opacity &&
		a.current == b.current && a.maximum == b.maximum && a.fullAt == b.fullAt && a.countdown == b.countdown &&
		a.droplets == b.droplets && a.expiry == b.expiry && slices.Equal(a.weekly, b.weekly) && slices.Equal(a.currencies, b.currencies)
}

func (a *nativeApp) desktopWidgetModelAt(now time.Time, st staminaViewState) desktopWidgetModel {
	m := desktopWidgetModel{dark: a.hudIsDark(), pinned: a.settings.DesktopWidgetPinTop, opacity: a.desktopWidgetOpacity()}
	if a.inventory == nil || st.Max == 0 {
		return m
	}
	m.current, m.maximum = st.Current, st.Max
	if !st.IsFull {
		m.fullAt = formatFullAtTime(st.FullAt, now) + " 回满"
		// 桌面以分钟为单位向上取整，不让常驻卡片把体力定时器变成每秒轮询。
		minutes := int((st.FullRecoverIn + time.Minute - 1) / time.Minute)
		if minutes >= 60 {
			m.countdown = fmt.Sprintf("还需 %d 小时 %02d 分", minutes/60, minutes%60)
		} else {
			m.countdown = fmt.Sprintf("还需 %d 分钟", minutes)
		}
	}
	if a.desktopWidgetShowDroplet() && st.TimedDropletRemain > 0 {
		m.droplets = st.TimedDroplets
		m.expiry = formatDropletRemain(st.TimedDropletRemain)
	}
	if wk := a.inventory.Weekly; a.desktopWidgetShowWeekly() && wk != nil {
		progress := weeklyWithDefaults(*wk)
		for _, key := range a.desktopWidgetWeeklyItems() {
			if key == "home_sell" && !wk.HomeSellValid {
				continue
			}
			m.weekly = append(m.weekly, a.widgetWeeklyItem(&progress, key, now))
		}
	}
	if cur := a.inventory.Currencies; a.desktopWidgetShowCurrencies() && cur != nil {
		for _, key := range a.desktopWidgetCurrencyItems() {
			var value int64
			switch key {
			case "rainbow_crystal":
				value = cur.RainbowCrystal
			case "star_rainbow":
				value = cur.StarRainbow
			case "yuni":
				value = cur.Yuni
			case "home_coin":
				value = cur.HomeCoin
			}
			m.currencies = append(m.currencies, widgetItem{key: key, value: formatIntWithCommas(value)})
		}
	}
	return m
}

func (a *nativeApp) widgetWeeklyItem(wk *nativeWeekly, key string, now time.Time) widgetItem {
	item := widgetItem{key: key}
	switch key {
	case "nebula", "velvet":
		id, count := "500220", wk.NebulaObtainCount
		if key == "velvet" {
			id, count = "500313", wk.VelvetObtainCount
		}
		remain, known := a.rareKiboRemain(wk, id, count, now)
		switch {
		case !known:
			item.value = "待同步"
		case remain == 0:
			item.value, item.done = "已捕获", true
		default:
			item.value = "未捕获"
		}
	case "weekly_boss":
		item.value = fmt.Sprintf("剩 %d/%d", wk.WeeklyBossRemain, wk.WeeklyBossMax)
		item.done = wk.WeeklyBossRemain == 0
	case "home_sell":
		item.done = wk.HomeSellIncome >= wk.HomeSellLimit
		item.value = widgetIncome(wk.HomeSellIncome) + "/" + widgetIncome(wk.HomeSellLimit)
	case "crisis_key":
		item.value = fmt.Sprintf("%d/%d", wk.CrisisKey, wk.CrisisKeyMax)
		item.done = wk.CrisisKey == 0
	case "abyss":
		remain := abyssPeriodEnd(wk, now).Sub(now)
		if remain <= 0 {
			item.value = "已结束"
			break
		}
		days := (remain + 24*time.Hour - 1) / (24 * time.Hour)
		item.value = fmt.Sprintf("%d/%d · 剩%d天", wk.AbyssStar, wk.AbyssStarMax, days)
		item.done = wk.AbyssStar >= wk.AbyssStarMax
	}
	return item
}

// 只截去不足千的零头，不把尚未达标的收入四舍五入成上限。
func widgetIncome(n int64) string {
	if n < 10000 {
		return fmt.Sprint(n)
	}
	if tenths := n / 1000 % 10; tenths != 0 {
		return fmt.Sprintf("%d.%d万", n/10000, tenths)
	}
	return fmt.Sprintf("%d万", n/10000)
}
