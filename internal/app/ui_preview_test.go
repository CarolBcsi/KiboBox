package app

import (
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"kogyokubox/internal/data"
)

// 无窗口预览：把 nativeApp.view 画进离屏画布并落成 PNG，用于改动后的截图验收。
// 不启动真实窗口、不注入系统输入，因此不会抢鼠标或焦点。
//
//	PREVIEW=filter          go test -run TestPreview -v ./internal/app
//	PREVIEW=grade           go test -run TestPreview -v ./internal/app
//	PREVIEW=grade-scrolled  go test -run TestPreview -v ./internal/app
//	PREVIEW=labor           go test -run TestPreview -v ./internal/app
//	PREVIEW=labor-picked    go test -run TestPreview -v ./internal/app
//
// 产物在 build/preview/<场景>.png。
// previewHeight lets a scene render at a taller window, as PREVIEW_HEIGHT=1333.
func previewHeight() int {
	if value, err := strconv.Atoi(os.Getenv("PREVIEW_HEIGHT")); err == nil && value > 0 {
		return value
	}
	return 900
}

func previewWidth() int {
	if value, err := strconv.Atoi(os.Getenv("PREVIEW_WIDTH")); err == nil && value > 0 {
		return value
	}
	return 1260
}

func TestPreview(t *testing.T) {
	name := os.Getenv("PREVIEW")
	if name == "" {
		t.Skip("set PREVIEW=<scene> to render a preview")
	}

	app := newNativeApp(buildInfo{Version: "0.4.0", Display: "0.4.0"}, false)
	app.loadLocalData()

	tt := ui.NewTester(app.view, float32(previewWidth()), float32(previewHeight()))
	tt.Frame()

	// openFilter 走真实入口同一条路径：先把筛选条件克隆进草稿，再打开弹窗。
	openFilter := func(menu string) {
		app.petsState.filterDraft = app.petsState.filter.clone()
		app.petsState.filterOpen.Set(true)
		app.petsState.filterDraft.Open = menu
		app.invalidate()
		tt.Frame()
	}

	// loadHeroSnapshot 用真实采集快照渲染「我的角色」，确认「已有」标记走的是真数据。
	loadHeroSnapshot := func() {
		path := os.Getenv("PREVIEW_SNAPSHOT")
		if path == "" {
			t.Skip("set PREVIEW_SNAPSHOT=<snapshot.json>")
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read snapshot: %v", err)
		}
		inv, err := data.ParseNativeInventoryRaw(raw)
		if err != nil {
			t.Fatalf("parse snapshot: %v", err)
		}
		app.inventory = inv
	}

	switch name {
	case "heroes":
		app.page.Set(nativePageHeroes)
		app.invalidate()
		tt.Frame()
		tt.Advance(420 * time.Millisecond)
		tt.Frame()
	case "heroes-bag":
		loadHeroSnapshot()
		app.heroesState.selected = "101010"
		app.page.Set(nativePageHeroes)
		app.invalidate()
		tt.Frame()
		tt.Advance(420 * time.Millisecond)
		tt.Frame()
	case "heroes-tip":
		// 打开一件未拥有装备的品质说明，确认弹层位置与文案。
		loadHeroSnapshot()
		app.heroesState.selected = "101008"
		app.heroesState.tip = "piece:1462611"
		app.page.Set(nativePageHeroes)
		app.invalidate()
		tt.Frame()
		tt.Advance(420 * time.Millisecond)
		tt.Frame()
		tt.Advance(260 * time.Millisecond)
		tt.Frame()
	case "pets":
		// 列表页首帧。
	case "pets-compact":
		app.releaseConfig.CompactView = true
		app.petsState.detailOpen = false
		app.invalidate()
		tt.Frame()
	case "pets-all":
		app.petsState.box = ""
		app.petsState.boxReady = true
		tt.Frame()
	case "pets-cards-with-empty", "pets-cards-with-empty-compact":
		if name == "pets-cards-with-empty-compact" {
			app.releaseConfig.CompactView = true
		}
		boxes := app.petBoxInfos()
		if len(boxes) == 0 {
			t.Fatal("need a house to preview")
		}
		// Move a pet in the preview copy to demonstrate a gap before the
		// final slot. The underlying save data is left as loaded.
		house := boxes[0]
		preview := *app.pets
		preview.Pets = append([]nativePet(nil), app.pets.Pets...)
		var lastSlotPet *nativePet
		for i := range preview.Pets {
			pet := &preview.Pets[i]
			if pet.BoxName == house.Name && (lastSlotPet == nil || pet.BoxSlot > lastSlotPet.BoxSlot) {
				lastSlotPet = pet
			}
		}
		if lastSlotPet == nil {
			t.Fatal("need a pet to preview")
		}
		lastSlotPet.BoxSlot = house.Limit
		app.pets = &preview
		app.petsState.box = house.Name
		app.releaseConfig.ShowEmptyPetSlots = true
		app.petsState.detailOpen = true
		app.setPetSelection(lastSlotPet.GUID)
		app.invalidate()
		tt.Frame()
		tt.Advance(450 * time.Millisecond)
		tt.Frame()
	case "pets-options-cards":
		app.settingsTab = settingsPagePets
		app.openSettings()
		app.invalidate()
		tt.Advance(450 * time.Millisecond)
		tt.Frame()
	case "pets-house-mid":
		tt.Frame()
		if err := tt.Click("›"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if !tt.Animating() {
			t.Fatal("小屋切换没有播放动画")
		}
		tt.Advance(40 * time.Millisecond)
		tt.Frame()
	case "pets-filter-chips":
		app.petsState.filter.High = "2"
		app.petsState.filter.Favor = "3"
		app.petsState.filter.Six["生命"] = map[string]bool{"S": true, "SS": true}
		app.petsState.filter.Values["工种"] = map[string]bool{"伐木": true}
		app.petsState.filter.LaborScore = "50"
		app.petsState.filter.Values["特殊"] = map[string]bool{"星彩": true, "异色": true, "闪光": true}
		app.petsState.filter.SpecialAll = true
		app.invalidate()
		tt.Frame()
	case "pets-release-selected":
		tt.Frame()
		if err := tt.Click("放生评估"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if err := tt.Click("放心放生"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if !app.petsState.release["safe_release"] {
			t.Fatalf("release=%v, want safe_release", app.petsState.release)
		}
	case "pets-element-picked":
		tt.Frame()
		if err := tt.Click("全部元素"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if err := tt.Click("火"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if !app.petsState.filter.has("元素", "火") {
			t.Fatal("element 火 not selected")
		}
	case "pets-assignment-picked":
		tt.Frame()
		if err := tt.Click("全部派驻"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if err := tt.Click("劳作"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if !app.petsState.assignments["home"] {
			t.Fatal("assignment home not selected")
		}
	case "pets-house-menu":
		tt.Frame()
		if err := tt.Click("主力 · 20/30"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	case "pets-release-menu":
		tt.Frame()
		if err := tt.Click("放生评估"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Advance(350 * time.Millisecond)
		tt.Frame()
	case "pets-release-multi":
		app.petsState.release["safe_release"] = true
		app.petsState.release["fodder_optional"] = true
		app.petsState.box = ""
		app.petsState.boxReady = true
		app.petsState.collection.lastN = -1
		app.invalidate()
		tt.Frame()
		label, _, _ := petReleaseMenuSummary(app.petsState.release, app.petReleaseTierCounts())
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		tt.Advance(350 * time.Millisecond)
		tt.Frame()
	case "pets-element-menu":
		tt.Frame()
		if err := tt.Click("全部元素"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	case "pets-assignment-menu":
		tt.Frame()
		if err := tt.Click("全部派驻"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	case "pets-sort-menu":
		tt.Frame()
		if err := tt.Click("小屋顺序"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	case "pets-house-all":
		tt.Frame()
		if err := tt.Click("主力 · 20/30"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if err := tt.Click("全部小屋"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if app.petsState.box != "" {
			t.Fatalf("切到全部小屋后 box = %q, want empty", app.petsState.box)
		}
		if got := len(app.filteredPets()); got != 474 {
			t.Fatalf("全部小屋数量 = %d, want 474", got)
		}
	case "pets-live":
		app.petsState.live = true
		tt.Frame()
	case "pets-detail":
		app.setPage(nativePagePets)
		app.petsState.box = ""
		app.petsState.boxReady = true
		pets := app.filteredPets()
		if len(pets) > 0 {
			app.petsState.selected = pets[0].GUID
		}
		for _, pet := range pets {
			if pet.PetID == 500611 {
				app.petsState.selected = pet.GUID
				break
			}
		}
		app.petsState.detailOpen = true
		for _, key := range []string{"skills", "six", "genes", "talents", "labor", "evolution", "species"} {
			app.petsState.sections[key] = true
		}
		app.invalidate()
		tt.Frame()
	case "pets-detail-end":
		app.setPage(nativePagePets)
		app.petsState.selected = app.filteredPets()[0].GUID
		app.petsState.detailOpen = true
		tt.Frame()
		for i := 0; i < 6; i++ {
			tt.Wheel(ui.Point{X: 500, Y: 500}, 0, 200, false, 0)
			tt.Advance(120 * time.Millisecond)
		}
		for i := 0; i < 30; i++ {
			tt.Wheel(ui.Point{X: 1100, Y: 500}, 0, 200, false, 0)
			tt.Advance(120 * time.Millisecond)
		}
		tt.Advance(800 * time.Millisecond)
		tt.Frame()
	case "pets-scrolled":
		app.petsState.detailOpen = true
		tt.Frame()
		tt.MoveTo(ui.Point{X: 400, Y: 600})
		for i := 0; i < 5; i++ {
			tt.Wheel(ui.Point{X: 400, Y: 600}, 0, 200, false, 0)
			tt.Advance(120 * time.Millisecond)
		}
		tt.Frame()
	case "pets-live-pulse":
		app.petsState.live = true
		app.liveDotAt = time.Now().Add(-time.Second)
		app.livePulseStart = time.Now().Add(-600 * time.Millisecond)
		tt.Frame()
	case "star":
		app.petsState.tab = 1
		tt.Frame()
	case "star-one":
		app.petsState.tab = 1
		app.starState.onlyOne = true
		tt.Frame()
	case "star-none":
		app.petsState.tab = 1
		app.starState.open[starBucketNone] = true
		app.starState.open[starBucketOne] = false
		app.starState.open[starBucketMid] = false
		tt.Frame()
	case "star-detail":
		app.petsState.tab = 1
		if gaps := app.starGaps(); len(gaps) > 0 {
			app.starState.detail = gaps[0].item.ID
		}
		tt.Frame()
	case "catalog", "catalog-pixel", "catalog-pixel-narrow", "catalog-hd":
		if name == "catalog-hd" {
			app.settings.PetArtStyle = "hd"
		} else if name != "catalog" {
			app.settings.PetArtStyle = "pixel"
		}
		app.setPage(nativePageCatalog)
		if len(app.catalog.Items) > 0 {
			app.catalogState.selected = app.catalog.Items[0].ID
		}
		app.invalidate()
		tt.Frame()
		tt.Advance(300 * time.Millisecond)
		tt.Frame()
	case "catalog-select-open":
		app.setPage(nativePageCatalog)
		tt.Frame()
		tt.Advance(300 * time.Millisecond)
		if err := tt.Click(catalogDefaultStrength); err != nil {
			t.Fatal(err)
		}
		tt.Advance(300 * time.Millisecond)
		tt.Frame()
	case "catalog-card-hover":
		app.setPage(nativePageCatalog)
		if len(app.catalog.Items) > 0 {
			app.catalogState.selected = app.catalog.Items[0].ID
		}
		tt.Frame()
		tt.Advance(300 * time.Millisecond)
		tt.MoveTo(ui.Point{X: 130, Y: 400})
		tt.Advance(200 * time.Millisecond)
		tt.Frame()
	case "catalog-scrolled":
		app.setPage(nativePageCatalog)
		tt.Frame()
		tt.MoveTo(ui.Point{X: 600, Y: 500})
		for i := 0; i < 5; i++ {
			tt.Wheel(ui.Point{X: 600, Y: 500}, 0, 120, false, 0)
			tt.Advance(120 * time.Millisecond)
		}
		tt.Frame()
	case "catalog-detail":
		app.setPage(nativePageCatalog)
		app.catalogState.selected = "500132"
		app.catalogState.detailOpen.Set(true)
		app.invalidate()
		tt.Frame()
		tt.Advance(450 * time.Millisecond)
		tt.Frame()
	case "catalog-detail-evo":
		app.setPage(nativePageCatalog)
		app.catalogState.selected = "500258"
		app.catalogState.detailOpen.Set(true)
		app.invalidate()
		tt.Frame()
		tt.Advance(450 * time.Millisecond)
		tt.Frame()
	case "catalog-detail-capture":
		app.setPage(nativePageCatalog)
		app.catalogState.selected = "500132"
		app.catalogState.detailOpen.Set(true)
		tt.Frame()
		tt.MoveTo(ui.Point{X: 900, Y: 600})
		for i := 0; i < 6; i++ {
			tt.Wheel(ui.Point{X: 900, Y: 600}, 0, 120, false, 0)
			tt.Advance(120 * time.Millisecond)
		}
		tt.Frame()
	case "catalog-detail-capture-top":
		app.setPage(nativePageCatalog)
		app.catalogState.selected = "500132"
		app.catalogState.detailOpen.Set(true)
		tt.Frame()
		tt.MoveTo(ui.Point{X: 900, Y: 600})
		tt.Wheel(ui.Point{X: 900, Y: 600}, 0, 120, false, 0)
		tt.Advance(120 * time.Millisecond)
		tt.Wheel(ui.Point{X: 900, Y: 600}, 0, 120, false, 0)
		tt.Advance(120 * time.Millisecond)
		tt.Frame()
	case "catalog-detail-capture-big":
		app.ensureCaptureData()
		app.setPage(nativePageCatalog)
		app.catalogState.selected = "500399"
		app.catalogState.detailOpen.Set(true)
		if groups := app.capturePoints["500399"]; len(groups) > 0 {
			app.catalogState.captureExpanded = map[string]bool{"500399|" + groups[0].Name: true}
		}
		tt.Frame()
		tt.MoveTo(ui.Point{X: 900, Y: 600})
		for i := 0; i < 3; i++ {
			tt.Wheel(ui.Point{X: 900, Y: 600}, 0, 400, false, 0)
			tt.Advance(160 * time.Millisecond)
		}
		tt.Frame()
	case "catalog-detail-capture-big2":
		app.setPage(nativePageCatalog)
		app.catalogState.selected = "500399"
		app.catalogState.detailOpen.Set(true)
		tt.Frame()
		tt.MoveTo(ui.Point{X: 900, Y: 600})
		for i := 0; i < 12; i++ {
			tt.Wheel(ui.Point{X: 900, Y: 600}, 0, 400, false, 0)
			tt.Advance(160 * time.Millisecond)
		}
		tt.Frame()
	case "catalog-map":
		app.ensureCaptureData()
		app.setPage(nativePageCatalog)
		app.catalogState.selected = "500132"
		app.catalogState.detailOpen.Set(true)
		if groups := app.capturePoints["500132"]; len(groups) > 0 {
			if refs := capturePointRefs(groups[0].Points); len(refs) > 0 {
				clusters := captureClusters(refs)
				app.catalogState.mapPreview = app.captureCropFor(groups[0].MapID, clusters[0])
				app.catalogState.mapTitle = "嘟噜 · " + groups[0].Name
				app.catalogState.mapMeta = fmt.Sprintf("%d 个点位", len(app.catalogState.mapPreview.points))
				app.catalogState.mapOpen.Set(true)
			}
		}
		tt.Frame()
	case "catalog-detail-team":
		app.setPage(nativePageCatalog)
		app.catalogState.selected = "500371"
		app.catalogState.detailOpen.Set(true)
		tt.Frame()
	case "catalog-detail-rating":
		app.setPage(nativePageCatalog)
		app.catalogState.selected = "500399"
		app.catalogState.detailOpen.Set(true)
		app.invalidate()
		tt.Frame()
		tt.Advance(450 * time.Millisecond)
		tt.Frame()
	case "catalog-list":
		app.setPage(nativePageCatalog)
		app.catalogState.view = 1
		tt.Frame()
	case "catalog-filter":
		app.setPage(nativePageCatalog)
		tt.Frame()
		app.catalogOpenFilter("元素")
		tt.Frame()
	case "catalog-config":
		app.setPage(nativePageCatalog)
		tt.Frame()
		app.catalogState.configOpen.Set(true)
		tt.Frame()
	case "catalog-more":
		app.setPage(nativePageCatalog)
		app.catalogState.showMore = true
		app.catalogOpenFilter("元素")
		app.catalogState.filterDraft = map[string]bool{"木": true, "火": true}
		app.catalogState.filterOpen.Set(false)
		app.catalogState.selection = map[string]map[string]bool{"元素": {"木": true, "火": true}}
		tt.Frame()
	case "catalog-guide":
		app.setPage(nativePageCatalog)
		app.catalogState.subview = 2
		app.invalidate()
		tt.Frame()
		tt.Advance(450 * time.Millisecond)
		tt.Frame()
	case "catalog-guide-ranch":
		app.setPage(nativePageCatalog)
		app.catalogState.subview = 2
		app.catalogState.guideTab = 1
		app.invalidate()
		tt.Frame()
		tt.Advance(450 * time.Millisecond)
		tt.Frame()
	case "catalog-guide-ranch2":
		app.setPage(nativePageCatalog)
		app.catalogState.subview = 2
		app.catalogState.guideTab = 1
		tt.Frame()
		tt.MoveTo(ui.Point{X: 600, Y: 500})
		for i := 0; i < 5; i++ {
			tt.Wheel(ui.Point{X: 600, Y: 500}, 0, 200, false, 0)
			tt.Advance(120 * time.Millisecond)
		}
		tt.Frame()
	case "catalog-guide-jump":
		if app.pets != nil && len(app.pets.Pets) > 0 {
			app.jumpToPetGUID(app.pets.Pets[0].GUID)
		}
		tt.Frame()
	case "catalog-guide-scrolled":
		app.setPage(nativePageCatalog)
		app.catalogState.subview = 2
		app.invalidate()
		tt.Frame()
		tt.Advance(450 * time.Millisecond)
		tt.MoveTo(ui.Point{X: 600, Y: 500})
		for i := 0; i < 6; i++ {
			tt.Wheel(ui.Point{X: 600, Y: 500}, 0, 200, false, 0)
			tt.Advance(120 * time.Millisecond)
		}
		tt.Frame()
	case "catalog-guide-ref":
		app.setPage(nativePageCatalog)
		app.catalogState.subview = 2
		app.catalogState.guideOpen = map[string]bool{"燃火|reference": true}
		tt.Frame()
	case "storage":
		app.setPage(nativePageStorage)
		tt.Frame()
	case "storage-list":
		app.setPage(nativePageStorage)
		app.storage.mode = 1
		tt.Frame()
	case "storage-group":
		app.setPage(nativePageStorage)
		app.storage.group = "初级农产品"
		tt.Frame()
	case "storage-detail":
		app.setPage(nativePageStorage)
		for i := range app.storageRows {
			row := &app.storageRows[i]
			if app.craftByName[row.Item.Name] != nil && app.craftMaterialUses[row.Item.Name] > 0 {
				app.storage.selected = row.Item.Name
				app.storage.detailOpen.Set(true)
				break
			}
		}
		tt.Frame()
	case "storage-detail-scrolled":
		app.setPage(nativePageStorage)
		for i := range app.storageRows {
			row := &app.storageRows[i]
			if app.craftByName[row.Item.Name] != nil && app.craftMaterialUses[row.Item.Name] > 0 {
				app.storage.selected = row.Item.Name
				app.storage.detailOpen.Set(true)
				break
			}
		}
		tt.Frame()
		tt.MoveTo(ui.Point{X: 400, Y: 600})
		for i := 0; i < 5; i++ {
			tt.Wheel(ui.Point{X: 400, Y: 600}, 0, 200, false, 0)
			tt.Advance(120 * time.Millisecond)
		}
		tt.Frame()
	case "storage-detail-up":
		app.setPage(nativePageStorage)
		for i := range app.storageRows {
			row := &app.storageRows[i]
			if recipe := app.craftByName[row.Item.Name]; recipe != nil && len(recipe.Materials) > 0 {
				app.storage.selected = row.Item.Name
				app.storage.detailOpen.Set(true)
				break
			}
		}
		tt.Frame()
	case "storage-detail-food":
		app.setPage(nativePageStorage)
		for i := range app.storageRows {
			row := &app.storageRows[i]
			if app.foodByName(row.Item.Name) != nil {
				app.storage.selected = row.Item.Name
				app.storage.detailOpen.Set(true)
				break
			}
		}
		tt.Frame()
	case "storage-detail-end":
		app.setPage(nativePageStorage)
		for i := range app.storageRows {
			row := &app.storageRows[i]
			if app.craftByName[row.Item.Name] != nil && app.craftMaterialUses[row.Item.Name] > 0 {
				app.storage.selected = row.Item.Name
				app.storage.detailOpen.Set(true)
				break
			}
		}
		tt.Frame()
		for i := 0; i < 4; i++ {
			tt.Wheel(ui.Point{X: 400, Y: 600}, 0, 200, false, 0)
			tt.Advance(120 * time.Millisecond)
		}
		for i := 0; i < 20; i++ {
			tt.Wheel(ui.Point{X: 1050, Y: 500}, 0, 200, false, 0)
			tt.Advance(120 * time.Millisecond)
		}
		tt.Advance(800 * time.Millisecond)
		tt.Frame()
	case "storage-detail-short":
		app.setPage(nativePageStorage)
		app.storage.selected = "普通水灵瓜种子"
		app.storage.detailOpen.Set(true)
		tt.Frame()
	case "storage-jump":
		app.setPage(nativePageStorage)
		for _, item := range app.craftUses("木炭") {
			app.jumpToCraftItem(item.ID)
			break
		}
		tt.Frame()
	case "storage-scrolled":
		app.setPage(nativePageStorage)
		tt.Frame()
		tt.MoveTo(ui.Point{X: 400, Y: 500})
		for i := 0; i < 5; i++ {
			tt.Wheel(ui.Point{X: 400, Y: 500}, 0, 220, false, 0)
			tt.Advance(120 * time.Millisecond)
		}
		tt.Frame()
	case "storage-chip-click":
		app.setPage(nativePageStorage)
		tt.Frame()
		label := "种子 " + app.fmtCount(app.storageGroups["种子"])
		if err := tt.Click(label); err != nil {
			t.Fatalf("click %s: %v", label, err)
		}
		tt.Frame()
		if app.storage.group != "种子" {
			t.Fatalf("点种子后 group = %q, want 种子", app.storage.group)
		}
		rows := app.filteredStorageRows()
		if len(rows) == 0 {
			t.Fatal("种子分组没有物品")
		}
		for _, row := range rows {
			if row.Group != "种子" {
				t.Fatalf("种子分组混入 %q: %s", row.Group, row.Item.Name)
			}
		}
	case "home":
		app.setPage(nativePageHome)
		tt.Frame()
	case "home-tier":
		app.setPage(nativePageHome)
		tt.Frame()
		if err := tt.Click("全部"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	case "home-row-click":
		app.setPage(nativePageHome)
		tt.Frame()
		before := app.homeState.selected
		if err := tt.Click("完美暖洋洋炖菜"); err != nil {
			t.Fatalf("click 完美暖洋洋炖菜: %v", err)
		}
		tt.Frame()
		if app.homeState.selected == before {
			t.Fatalf("点料理行后选中没有变化，仍是 %q", before)
		}
	case "home-tier-open":
		app.setPage(nativePageHome)
		tt.Frame()
		if err := tt.Click("全部"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(300 * time.Millisecond)
		tt.Frame()
	case "home-tier-picked":
		app.setPage(nativePageHome)
		tt.Frame()
		if err := tt.Click("全部"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if err := tt.Click("优质 · 2星"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		if err := tt.Click("优质 · 2星"); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
		rows := app.filteredCookingFoods()
		if len(rows) == 0 {
			t.Fatal("选优质 · 2星后没有料理")
		}
		for _, row := range rows {
			if row.Food.TierLevel != 2 {
				t.Fatalf("筛选后仍混入 %d 星料理: %s", row.Food.TierLevel, row.Food.Name)
			}
		}
	case "home-detail":
		app.setPage(nativePageHome)
		app.homeState.selected = "9000101"
		tt.Frame()
	case "home-detail-scrolled":
		app.setPage(nativePageHome)
		app.homeState.selected = "9000101"
		tt.Frame()
		tt.MoveTo(ui.Point{X: 1000, Y: 600})
		for i := 0; i < 6; i++ {
			tt.Wheel(ui.Point{X: 1000, Y: 600}, 0, 200, false, 0)
			tt.Advance(120 * time.Millisecond)
		}
		tt.Frame()
	case "home-detail-long":
		app.setPage(nativePageHome)
		app.homeState.selected = "9002605"
		tt.Frame()
	case "home-detail-long-scrolled":
		app.setPage(nativePageHome)
		app.homeState.selected = "9002605"
		tt.Frame()
		for i := 0; i < 4; i++ {
			tt.Wheel(ui.Point{X: 500, Y: 600}, 0, 200, false, 0)
			tt.Advance(120 * time.Millisecond)
		}
		for i := 0; i < 10; i++ {
			tt.Wheel(ui.Point{X: 1000, Y: 500}, 0, 200, false, 0)
			tt.Advance(120 * time.Millisecond)
		}
		tt.Advance(800 * time.Millisecond)
		tt.Frame()
	case "home-crops":
		app.setPage(nativePageHome)
		app.homeState.tab = 2
		tt.Frame()
	case "home-trees":
		app.setPage(nativePageHome)
		tt.Frame()
		if err := tt.Click("果树"); err != nil {
			t.Fatalf("click 果树: %v", err)
		}
		tt.Advance(500 * time.Millisecond)
		tt.Frame()
	case "home-plan":
		app.setPage(nativePageHome)
		app.homeState.tab = 4
		tt.Frame()
	case "home-plan-stockless":
		app.setPage(nativePageHome)
		app.homeState.tab = 4
		app.homeState.planUseStock = false
		app.homeState.planShopSeeds = false
		tt.Frame()
	case "home-plan-aux":
		app.setPage(nativePageHome)
		app.homeState.tab = 4
		app.homeState.planAllowAux = true
		tt.Frame()
	case "home-market":
		app.homeState.tab = 4
		app.setPage(nativePageHome)
		tt.Frame()
	case "home-production":
		app.setPage(nativePageHome)
		app.openProduction()
		tt.Frame()
	case "topbar-pinned":
		t.Setenv("LOCALAPPDATA", t.TempDir())
		if err := tt.Click("窗口置顶"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(200 * time.Millisecond)
		tt.Frame()
	case "update-downloading":
		app.updateStatus = UpdateStatus{
			State: "downloading", CurrentDisplay: "0.4.21", LatestLabel: "0.4.22",
			Downloaded: 12_400_000, Total: 20_000_000,
			Notes: "修复详情卡滚动与顶栏置顶状态。\n补齐检查更新弹窗的进度、更新说明和错误提示。",
		}
		app.updateHint = app.updateHintFor(app.updateStatus)
		app.updateOpen.Set(true)
		app.invalidate()
		tt.Frame()
	case "update-ready":
		app.updateStatus = UpdateStatus{
			State: "ready", CurrentDisplay: "0.4.21", LatestLabel: "0.4.22",
			Downloaded: 20_000_000, Total: 20_000_000,
			Notes: "修复详情卡滚动与顶栏置顶状态。\n补齐检查更新弹窗的进度、更新说明和错误提示。",
		}
		app.updateHint = app.updateHintFor(app.updateStatus)
		app.updateOpen.Set(true)
		app.invalidate()
		tt.Frame()
	case "desktop-widget", "desktop-widget-dark", "desktop-widget-empty", "settings-desktop-widget":
		app, now := widgetFixture()
		app.settings.DesktopWidgetEnabled = true
		app.settings.DataSyncNoticeShown = true
		app.settings.DesktopWidgetShowCurrencies = boolPtr(true)
		if name == "settings-desktop-widget" {
			tt = ui.NewTester(app.view, float32(previewWidth()), float32(previewHeight()))
			tt.Frame()
			app.openSettings()
			app.selectSettingsPage(settingsPageDesktopWidget, "", "")
			tt.Frame()
			tt.Advance(500 * time.Millisecond)
			tt.Frame()
			break
		}
		if name == "desktop-widget-dark" {
			app.dark = true
			app.settings.DesktopWidgetWeeklyItems = []string{"nebula", "velvet", "weekly_boss", "abyss"}
			app.settings.DesktopWidgetCurrencyItems = []string{"rainbow_crystal", "star_rainbow", "yuni", "home_coin"}
		}
		if name == "desktop-widget-empty" {
			app.inventory = nil
		}
		m := widgetModelAt(app, now)
		app.desktopWidget = &desktopWidgetWindow{model: ui.NewSignalFunc(m, sameDesktopWidget)}
		tt = ui.NewTester(app.desktopWidgetView, desktopWidgetW, float32(m.height()))
		tt.Frame()
		if app.dark {
			tt.Hover("切换显示层级")
			tt.Frame()
		}
	case "settings-data":
		app.openSettings()
		tt.Frame()
	case "settings-appearance":
		app.openSettings()
		app.settingsTab = settingsPageAppearance
		app.invalidate()
		tt.Frame()
	case "settings-icon":
		app.openSettings()
		app.selectSettingsPage(settingsPageAppearance, "", "程序图标")
		app.invalidate()
		tt.Frame()
	case "settings-about":
		app.openSettings()
		app.settingsTab = settingsPageAbout
		app.invalidate()
		tt.Frame()
	case "settings-search":
		app.openSettings()
		app.settingsQuery = "主题"
		app.invalidate()
		tt.Frame()
	case "settings-click-appearance":
		app.openSettings()
		tt.Frame()
		tt.Advance(400 * time.Millisecond)
		if err := tt.Click("外观"); err != nil {
			t.Fatalf("click 外观: %v", err)
		}
		tt.Frame()
		tt.Advance(400 * time.Millisecond)
		tt.Frame()
		if app.settingsTab != settingsPageAppearance {
			t.Fatalf("点外观后 tab = %q, want %q", app.settingsTab, settingsPageAppearance)
		}
	case "settings-theme-dark":
		app.openSettings()
		app.settingsTab = settingsPageAppearance
		app.invalidate()
		tt.Frame()
		if err := tt.Click("深色"); err != nil {
			t.Fatalf("click 深色: %v", err)
		}
		tt.Frame()
		if app.settings.Theme != "dark" {
			t.Fatalf("点深色后 theme = %q, want dark", app.settings.Theme)
		}
		// 预览跑的是真实配置目录，验完把主题改回去，别把开发机的偏好留在深色。
		app.settings.Theme = "light"
		_ = (SettingsService{}).Save(app.settings)
		app.applyThemeSetting()
		app.invalidate()
		tt.Frame()
	case "craft":
		app.setPage(nativePageCraft)
		tt.Frame()
	case "craft-list":
		app.setPage(nativePageCraft)
		app.craft.mode = 1
		tt.Frame()
	case "craft-filter":
		app.setPage(nativePageCraft)
		app.craft.facility = "熔炼铺"
		tt.Frame()
	case "craft-chip-click":
		app.setPage(nativePageCraft)
		tt.Frame()
		tt.Advance(400 * time.Millisecond)
		tt.Frame()
		chip, ok := tt.Find("工作室 30")
		if !ok {
			t.Fatal("工作室 30 not found")
		}
		from := chip.Center()
		tt.PressButton(from, 0, 1)
		tt.MoveTo(ui.Point{X: from.X - 30, Y: from.Y})
		tt.MoveTo(ui.Point{X: from.X - 60, Y: from.Y})
		tt.Advance(600 * time.Millisecond)
		tt.ReleaseButton(ui.Point{X: from.X - 60, Y: from.Y}, 0)
		tt.Advance(400 * time.Millisecond)
		tt.Frame()
		if err := tt.Click("熔炉 4"); err != nil {
			t.Fatalf("click 熔炉: %v", err)
		}
		tt.Frame()
		if app.craft.facility != "熔炉" {
			t.Fatalf("点熔炉后 facility = %q, want 熔炉", app.craft.facility)
		}
		if got := len(app.filteredCraftItems()); got != 4 {
			t.Fatalf("熔炉筛选后产物 = %d, want 4", got)
		}
	case "craft-card-click":
		app.setPage(nativePageCraft)
		tt.Frame()
		if err := tt.Click("彩窗装饰"); err != nil {
			t.Fatalf("click 彩窗装饰: %v", err)
		}
		tt.Frame()
		first := app.craft.selected
		if first == "" || !app.craft.detailOpen.Get() {
			t.Fatalf("点第一张卡没打开详情: selected=%q open=%v", first, app.craft.detailOpen.Get())
		}
		before := cloneRGBA(tt.Image())
		if err := tt.Click("旋转小马音乐盒"); err != nil {
			t.Fatalf("click 旋转小马音乐盒: %v", err)
		}
		tt.Frame()
		if app.craft.selected == first {
			t.Fatalf("点第二张卡后仍选中 %q", first)
		}
		if sameImage(before, tt.Image()) {
			t.Fatal("点第二张卡后界面没有重建")
		}
	case "craft-tier-open":
		// 先建好加工首帧再起 Tester，避免带着切页转场的位移量截弹层。
		app.page.Set(nativePageCraft)
		tt = ui.NewTester(app.view, float32(previewWidth()), float32(previewHeight()))
		tt.Frame()
		if err := tt.Click("craft-tier-trigger"); err != nil {
			t.Fatal(err)
		}
		tt.Advance(300 * time.Millisecond)
		tt.Frame()
	case "craft-tier":
		app.setPage(nativePageCraft)
		app.craft.tier = "3星"
		tt.Frame()
	case "craft-detail":
		app.setPage(nativePageCraft)
		app.craft.selected = "product-302002"
		app.craft.detailOpen.Set(true)
		tt.Frame()
	case "craft-detail-scrolled":
		app.setPage(nativePageCraft)
		app.craft.selected = "product-302002"
		app.craft.detailOpen.Set(true)
		tt.Frame()
		tt.MoveTo(ui.Point{X: 400, Y: 600})
		for i := 0; i < 5; i++ {
			tt.Wheel(ui.Point{X: 400, Y: 600}, 0, 200, false, 0)
			tt.Advance(120 * time.Millisecond)
		}
		tt.Frame()
	case "craft-detail-end":
		app.setPage(nativePageCraft)
		app.craft.selected = "product-302002"
		app.craft.detailOpen.Set(true)
		tt.Frame()
		for i := 0; i < 4; i++ {
			tt.Wheel(ui.Point{X: 400, Y: 600}, 0, 200, false, 0)
			tt.Advance(120 * time.Millisecond)
		}
		for i := 0; i < 20; i++ {
			tt.Wheel(ui.Point{X: 1050, Y: 500}, 0, 200, false, 0)
			tt.Advance(120 * time.Millisecond)
		}
		tt.Advance(800 * time.Millisecond)
		tt.Frame()
	case "craft-detail-short":
		app.setPage(nativePageCraft)
		app.craft.selected = "product-800017"
		app.craft.detailOpen.Set(true)
		tt.Frame()
	case "craft-detail-uses":
		app.setPage(nativePageCraft)
		app.craft.selected = "product-301002"
		app.craft.detailOpen.Set(true)
		tt.Frame()
	case "craft-detail-food":
		app.setPage(nativePageCraft)
		app.craft.selected = "product-400101"
		app.craft.detailOpen.Set(true)
		tt.Frame()
	case "catalog-counter":
		app.setPage(nativePageCatalog)
		app.catalogState.subview = 1
		tt.Frame()
	case "catalog-scope-click":
		app.setPage(nativePageCatalog)
		tt.Frame()
		if err := tt.Click("已开"); err != nil {
			t.Fatalf("click 已开: %v", err)
		}
		tt.Frame()
		if app.catalogState.scope != "已开" {
			t.Fatalf("点已开后 scope = %q, want 已开", app.catalogState.scope)
		}
	case "catalog-more-click":
		app.setPage(nativePageCatalog)
		tt.Frame()
		if err := tt.Click("更多筛选"); err != nil {
			t.Fatalf("click 更多筛选: %v", err)
		}
		tt.Frame()
		if !app.catalogState.showMore {
			t.Fatal("点更多筛选后没有展开")
		}
	case "catalog-reset-click":
		app.setPage(nativePageCatalog)
		app.catalogState.query = "不存在"
		app.catalogState.scope = "未开"
		app.catalogState.descending = true
		tt.Frame()
		if err := tt.Click("重置"); err != nil {
			t.Fatalf("click 重置: %v", err)
		}
		tt.Frame()
		if app.catalogState.query != "" || app.catalogState.scope != "全部" || app.catalogState.descending {
			t.Fatalf("重置后状态没清: query=%q scope=%q desc=%v", app.catalogState.query, app.catalogState.scope, app.catalogState.descending)
		}
	case "catalog-filter-pick":
		app.setPage(nativePageCatalog)
		app.catalogOpenFilter("元素")
		tt.Frame()
		if err := tt.Click("水"); err != nil {
			t.Fatalf("click 水: %v", err)
		}
		tt.Frame()
		if !app.catalogState.filterDraft["水"] {
			t.Fatalf("点水后草稿没有选中: %#v", app.catalogState.filterDraft)
		}
		if err := tt.Click("应用筛选"); err != nil {
			t.Fatalf("click 应用筛选: %v", err)
		}
		tt.Frame()
		if !app.catalogState.selection["元素"]["水"] {
			t.Fatalf("应用后筛选没有生效: %#v", app.catalogState.selection["元素"])
		}
	case "catalog-counter-hover":
		app.setPage(nativePageCatalog)
		app.catalogState.subview = 1
		tt.Frame()
		tt.MoveTo(ui.Point{X: 400, Y: 320})
		tt.Frame()
	case "catalog-locked":
		app.setPage(nativePageCatalog)
		app.catalogState.scope = "未开"
		tt.Frame()
	case "catalog-sorted":
		app.setPage(nativePageCatalog)
		app.catalogState.sortKey = "工种评分上限"
		app.catalogState.descending = true
		app.catalogState.view = 1
		tt.Frame()
	case "filter":
		openFilter("")
	case "filter-bottom":
		openFilter("")
		tt.MoveTo(ui.Point{X: 600, Y: 500})
		for i := 0; i < 8; i++ {
			tt.Wheel(ui.Point{X: 600, Y: 500}, 0, 160, false, 0)
			tt.Advance(400 * time.Millisecond)
		}
		tt.Frame()
	case "grade":
		openFilter("six:生命")
	case "grade-scrolled":
		openFilter("six:生命")
		before := cloneRGBA(tt.Image())
		if r, ok := tt.Find("SSS"); ok {
			tt.MoveTo(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2})
			for i := 0; i < 3; i++ {
				tt.Wheel(ui.Point{X: r.X + r.W/2, Y: r.Y + r.H/2}, 0, 120, false, 0)
				tt.Advance(400 * time.Millisecond)
			}
		}
		tt.Frame()
		if sameImage(before, tt.Image()) {
			t.Fatal("弹层列表没有滚动：滚轮被外层弹窗接走了")
		}
	case "labor":
		openFilter("labor")
	case "labor-picked":
		openFilter("")
		if err := tt.Click("全部工种"); err != nil {
			t.Fatalf("click 全部工种: %v", err)
		}
		tt.Frame()
		if err := tt.Click("伐木"); err != nil {
			t.Fatalf("click 伐木: %v", err)
		}
		tt.Frame()
		if !app.petsState.filterDraft.Values["工种"]["伐木"] {
			t.Fatalf("点伐木后草稿没有记下工种: %#v", app.petsState.filterDraft.Values["工种"])
		}
	case "options":
		app.settingsTab = settingsPagePets
		app.openSettings()
		tt.Frame()
	case "options-click-protection":
		app.settingsTab = settingsPagePets
		app.openSettings()
		tt.Frame()
		if err := tt.Click("放生助手"); err != nil {
			t.Fatalf("click 放生助手: %v", err)
		}
		tt.Frame()
		if app.settingsTab != settingsPageRelease {
			t.Fatalf("tab=%q, want release", app.settingsTab)
		}
	case "settings-release-draft":
		app.settingsTab = settingsPagePets
		app.openSettings()
		app.selectSettingsPage(settingsPageRelease, "protection", "")
		app.petsOptions.gradeText = "8"
		app.invalidate()
		tt.Advance(450 * time.Millisecond)
		tt.Frame()
	case "options-protection":
		app.settingsTab = settingsPagePets
		app.openSettings()
		app.selectSettingsPage(settingsPageRelease, "protection", "")
		tt.Frame()
	case "options-boxes":
		app.settingsTab = settingsPagePets
		app.openSettings()
		app.selectSettingsPage(settingsPageRelease, "boxes", "")
		tt.Frame()
	case "options-whitelist":
		app.settingsTab = settingsPagePets
		app.openSettings()
		app.selectSettingsPage(settingsPageRelease, "whitelist", "")
		app.petsOptions.speciesQuery = "狐"
		tt.Frame()
	case "options-search":
		app.settingsTab = settingsPagePets
		app.openSettings()
		app.settingsQuery = "坐骑"
		app.invalidate()
		tt.Frame()
	default:
		t.Fatalf("unknown scene %q", name)
	}

	out := filepath.Join("..", "..", "build", "preview")
	if err := os.MkdirAll(out, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	path := filepath.Join(out, name+".png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatalf("encode: %v", err)
	}
	fmt.Printf("preview: %s\n", path)
}

func cloneRGBA(src *image.RGBA) *image.RGBA {
	dst := image.NewRGBA(src.Bounds())
	copy(dst.Pix, src.Pix)
	return dst
}

func sameImage(a, b *image.RGBA) bool {
	if a.Bounds() != b.Bounds() {
		return false
	}
	for i := range a.Pix {
		if a.Pix[i] != b.Pix[i] {
			return false
		}
	}
	return true
}
