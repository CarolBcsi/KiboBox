package app

import (
	"fmt"
	"sort"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// 小屋左右切换照 main 的 enterView(cards, { x: 18 * direction, opacity: .38 }):
// 190ms，cubic-bezier(.22, 1, .36, 1)，只让卡片区滑入，小屋导航和详情不动。

func (a *nativeApp) petsPage() {
	if a.pets != nil && !a.petsState.boxReady {
		if boxes := a.petBoxes(); len(boxes) > 0 {
			a.petsState.box = boxes[0]
		}
		a.petsState.boxReady = true
	}
	if a.pets != nil && a.petsState.box != "" {
		found := false
		boxes := a.petBoxes()
		for _, box := range boxes {
			if box == a.petsState.box {
				found = true
				break
			}
		}
		if !found && len(boxes) > 0 {
			a.petsState.box = boxes[0]
		}
	}
	pets := a.filteredPets()
	detailMaxHeight := a.detailPanelMaxHeight()
	ui.ScrollView().TrackScroll(a.scrollState("page:pets")).Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Padding(28, 36, 48, 36)).Children(func() {
			tabSig := ui.NewSignal(a.petsState.tab)
			ui.Row().Style(s.Width(s.Fill), s.Height(36), s.Align(s.Center), s.Gap(12)).Children(func() {
				ui.Dynamic(func() {
					activeTab := tabSig.Get()
					a.catalogSegmented(activeTab, []catalogSegment{{Label: "小屋"}, {Label: "星结补漏"}}, func(index int) {
						if index == activeTab {
							return
						}
						if index > activeTab {
							a.innerDirection = -1
						} else {
							a.innerDirection = 1
						}
						a.petsState.tab = index
						a.scrollState("page:pets").ScrollTo(0, 0)
						tabSig.Set(index)
					})
				})
				// 旧版切到星结补漏后会藏掉整条工具栏和计数，只留分段控件。
				ui.Dynamic(func() {
					if tabSig.Get() == 1 {
						return
					}
					ui.Box().Style(s.Grow(1))
					if a.pets != nil {
						ui.Text(a.petCountText(pets)).Style(s.FontSize(13), s.TextColor(a.pal.muted))
					}
				})
			})
			if a.pets == nil {
				pluginReady := a.settings.PetPluginEnabled && a.settings.PetPluginPackage != ""
				msg := "奇波数据尚未同步。请先在设置中安装并启用数据同步插件，进入游戏大世界后刷新读取。"
				if pluginReady {
					msg = "奇波数据尚未同步。请先启动游戏并进入大世界，再点击同步数据。"
				}
				ui.Column().Style(s.Width(s.Fill), s.Padding(24), s.Gap(12), s.Background(a.pal.paper), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Radius(14), s.Align(s.Start)).Children(func() {
					ui.Text(msg+a.errorSuffix(a.petsErr)).Style(s.FontSize(13), s.TextColor(a.pal.muted))
					ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
						if pluginReady {
							collectBtn := motionButton().Style(s.Padding(7, 14), s.Radius(9), s.Background(a.pal.accentFill), s.Hover(s.Background(primaryButtonHover))).Children(func() {
								ui.Text("立即同步数据").Style(s.FontSize(12.5), s.FontWeight(s.Bold), s.TextColor(s.Hex("#ffffff")))
							})
							collectBtn.OnClick(a.refreshData)

							pluginBtn := motionButton().Style(s.Padding(7, 14), s.Radius(9), s.Background(a.pal.surface), s.BorderWidth(1), s.BorderColor(a.pal.line), s.Hover(s.Background(a.pal.hover))).Children(func() {
								ui.Text("插件设置").Style(s.FontSize(12.5), s.TextColor(a.pal.ink))
							})
							pluginBtn.OnClick(func() {
								a.settingsTab = settingsPagePlugins
								a.openSettings()
							})
						} else {
							pluginBtn := motionButton().Style(s.Padding(7, 14), s.Radius(9), s.Background(a.pal.accentFill), s.Hover(s.Background(primaryButtonHover))).Children(func() {
								ui.Text("前往插件设置").Style(s.FontSize(12.5), s.FontWeight(s.Bold), s.TextColor(s.Hex("#ffffff")))
							})
							pluginBtn.OnClick(func() {
								a.settingsTab = settingsPagePlugins
								a.openSettings()
							})
						}
					})
				})
				return
			}
			a.innerSwap(tabSig, false, 0, func(tab int) {
				a.petsState.tab = tab
				if tab == 1 {
					a.starPage()
					return
				}
				ui.Box().Style(s.Height(22))
				a.petsToolbar()
				ui.Box().Style(s.Height(8))
				a.petsContent(pets, detailMaxHeight)
			})
		})
	})
}

func maskPetDataPath(path string) string {
	if path == "" {
		return ""
	}
	marker := "\\state\\home.inventory\\"
	lower := strings.ToLower(path)
	index := strings.Index(lower, strings.ToLower(marker))
	if index < 0 {
		return path
	}
	tail := path[index+len(marker):]
	parts := strings.FieldsFunc(tail, func(r rune) bool { return r == '\\' || r == '/' })
	if len(parts) > 1 && strings.ToLower(parts[0]) != "data.json" {
		parts[0] = "账号目录"
		return path[:index+len(marker)] + strings.Join(parts, "\\")
	}
	return path
}

func (a *nativeApp) petBridgeSyncEnabled() bool {
	if !a.settings.PetPluginEnabled || a.settings.PetPluginPackage == "" {
		return false
	}
	for _, mod := range a.loadPetPluginMods(a.settings.PetPluginPackage) {
		if mod.ID == "kogyoku.petbridge" {
			return mod.Enabled
		}
	}
	return true
}

func (a *nativeApp) petBridgeSyncSignal() *ui.Signal[bool] {
	cur := a.petBridgeSyncEnabled()
	if a.petBridgeSyncSig == nil {
		a.petBridgeSyncSig = ui.NewSignal(cur)
	} else if a.petBridgeSyncSig.Peek() != cur {
		a.petBridgeSyncSig.Set(cur)
	}
	return a.petBridgeSyncSig
}

func (a *nativeApp) petSourceLine() {
	if !a.petPluginSnapshot {
		return
	}
	lastSig := a.petPluginLastReadSignal()
	syncSig := a.petBridgeSyncSignal()
	ui.Dynamic(func() {
		_ = a.rev.Get()
		_ = syncSig.Get()
		label := "数据来源：数据同步插件"
		if !a.petBridgeSyncEnabled() {
			label += "（已关闭）"
		}
		syncedAt := lastSig.Get()
		if syncedAt == "" {
			syncedAt = a.petPluginCachedAt
		}
		if syncedAt != "" {
			label += " · 同步时间：" + syncedAt
		}
		ui.Text(label).Style(s.FontSize(12.5), s.TextColor(a.pal.muted))
	})
}

func (a *nativeApp) petElementLabels() []string {
	labels := []string{"全部元素"}
	seen := map[string]bool{}
	if a.pets != nil {
		for _, pet := range a.pets.Pets {
			item := a.catalogItemByID(fmt.Sprint(pet.PetID))
			if item == nil {
				continue
			}
			for _, element := range item.Facets["元素"] {
				if element != "" && !seen[element] {
					seen[element] = true
					labels = append(labels, element)
				}
			}
		}
	}
	sort.Strings(labels[1:])
	return labels
}

type petBoxInfo struct {
	Index         int
	Name          string
	Count         int
	Limit         int
	ReportedCount int
}

func (a *nativeApp) petObservedLimit(name string) int {
	limit := 0
	if a.pets == nil {
		return limit
	}
	for _, pet := range a.pets.Pets {
		if pet.BoxName == name && pet.BoxSlot > limit {
			limit = pet.BoxSlot
		}
	}
	return limit
}

func (a *nativeApp) petBoxInfos() []petBoxInfo {
	out := []petBoxInfo{}
	if a.pets != nil {
		for _, box := range a.pets.Boxes {
			name := strings.TrimSpace(box.Name)
			if name == "" {
				continue
			}
			limit := box.Limit
			if limit <= 0 {
				limit = a.pets.BoxLimit
			}
			if limit <= 0 {
				limit = a.petObservedLimit(name)
			}
			out = append(out, petBoxInfo{Index: box.Index, Name: name, Limit: limit, ReportedCount: box.Count})
		}
	}
	if len(out) == 0 {
		seen := map[string]bool{}
		if a.pets != nil {
			for _, pet := range a.pets.Pets {
				name := fallback(pet.BoxName, "未分小屋")
				if !seen[name] {
					seen[name] = true
					limit := a.pets.BoxLimit
					if limit <= 0 {
						limit = a.petObservedLimit(name)
					}
					out = append(out, petBoxInfo{Name: name, Limit: limit})
				}
			}
		}
	}
	if a.pets != nil {
		counts := make(map[string]int, len(out))
		for _, pet := range a.pets.Pets {
			counts[fallback(pet.BoxName, "未分小屋")]++
		}
		for i := range out {
			out[i].Count = counts[out[i].Name]
		}
	}
	return out
}

func (a *nativeApp) petBoxes() []string {
	infos := a.petBoxInfos()
	boxes := make([]string, 0, len(infos))
	for _, box := range infos {
		boxes = append(boxes, box.Name)
	}
	return boxes
}

func (a *nativeApp) petBoxInfoByName(name string) (petBoxInfo, bool) {
	for _, box := range a.petBoxInfos() {
		if box.Name == name {
			return box, true
		}
	}
	return petBoxInfo{}, false
}

// setPetSelection also remembers the selection for the current house.
func (a *nativeApp) setPetSelection(guid string) {
	a.petsState.selected = guid
	if guid != "" {
		a.petsState.selectedByHouse[a.petsState.box] = guid
	}
}

func (a *nativeApp) pickPet(guid string) {
	if a.petsState.detailOpen && a.petsState.selected != guid {
		a.playPetDetailEnter(0, 6, 0.75)
	}
	a.setPetSelection(guid)
	a.invalidate()
}

func (a *nativeApp) setPetHouse(box string) bool {
	if a.petsState.box == box {
		return false
	}
	a.petsState.box = box
	a.petsState.collection.lastN = -1
	pets := a.filteredPets()
	if len(pets) == 0 {
		a.setPetSelection("")
		return true
	}

	selected := pets[0].GUID
	remembered := a.petsState.selectedByHouse[box]
	for _, pet := range pets {
		if pet.GUID == remembered {
			selected = remembered
			break
		}
	}
	a.setPetSelection(selected)
	return true
}

func (a *nativeApp) switchPetHouse(box string, direction int) {
	a.petsState.filterDraft.Open = ""
	previous := a.petsState.selected
	if a.setPetHouse(box) {
		a.playPetHouseSwap(direction)
		if a.petsState.detailOpen && a.petsState.selected != "" && a.petsState.selected != previous {
			a.playPetDetailEnter(0, 6, 0.75)
		}
		a.scrollState("page:pets").ScrollTo(0, 0)
	}
	a.invalidate()
}

func (a *nativeApp) petHouseNav(boxes []petBoxInfo, index int) {
	if len(boxes) == 0 {
		return
	}
	title := a.petsState.box
	position := ""
	if index >= 0 {
		position = fmt.Sprintf("%d / %d", index+1, len(boxes))
	} else {
		title = "全部小屋"
		position = fmt.Sprintf("%d 间小屋", len(boxes))
	}
	canSwitch := len(boxes) > 1 || (len(boxes) == 1 && a.petsState.box == "")
	ui.Row().Style(s.Width(s.Fill), s.Height(40), s.Align(s.Center), s.Gap(8)).Children(func() {
		a.petHouseButton("‹", !canSwitch, func() {
			if len(boxes) > 0 {
				prev := len(boxes) - 1
				if index >= 0 {
					prev = (index - 1 + len(boxes)) % len(boxes)
				}
				a.switchPetHouse(boxes[prev].Name, -1)
			}
		})
		ui.Box().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			titleBtn := motionButton().Label("选择小屋").Style(
				s.Padding(3, 14), s.Radius(10), s.Background(s.Transparent),
				s.Align(s.Center), s.Justify(s.Center),
				s.Hover(s.Background(a.pal.hover)),
			).Children(func() {
				ui.Column().Style(s.Align(s.Center), s.Gap(1)).Children(func() {
					ui.Text(title).Style(s.FontSize(15.5), s.FontWeight(s.Bold))
					ui.Text(position).Style(s.FontSize(11.5), s.TextColor(a.pal.muted))
				})
			})
			titleBtn.OnClick(func() {
				a.openPetHousePicker()
			})
			a.petsState.housePickerAnchor = titleBtn
		})
		a.petHouseButton("›", !canSwitch, func() {
			if len(boxes) > 0 {
				next := 0
				if index >= 0 {
					next = (index + 1) % len(boxes)
				}
				a.switchPetHouse(boxes[next].Name, 1)
			}
		})
	})
}
