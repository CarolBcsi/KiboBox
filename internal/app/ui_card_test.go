package app

import (
	"testing"

	s "github.com/egoist/mygo/style"
)

func TestCatalogColumnsFollowAutoFill(t *testing.T) {
	cases := []struct {
		avail float32
		want  int
	}{
		{360, 1},
		{700, 3},
		{1188, 6},
		{1448, 7},
		{1758, 9},
	}
	for _, tc := range cases {
		if got := catalogColumns(tc.avail); got != tc.want {
			t.Errorf("catalogColumns(%v) = %d, want %d", tc.avail, got, tc.want)
		}
	}
}

func TestCardElementBadgeMixesTintWithWhite(t *testing.T) {
	got := tintOnWhite(s.Hex("#dfeaf1"))
	want := s.RGB(238, 244, 248)
	if got != want {
		t.Errorf("tintOnWhite(#dfeaf1) = %#v, want %#v", got, want)
	}
}

func TestCatalogGridReservesScrollbarGutter(t *testing.T) {
	tests := []struct {
		viewWidth, available float32
		columns              int
	}{
		{1010, 926, 4},
		{1019, 935, 5},
		{1260, 1176, 6},
	}
	for _, test := range tests {
		available := catalogGridWidth(test.viewWidth)
		if columns := catalogColumns(available); available != test.available || columns != test.columns {
			t.Errorf("window %g: content width %g, %d columns; want %g, %d", test.viewWidth, available, columns, test.available, test.columns)
		}
	}
}

func TestCatalogCardArtUsesPreference(t *testing.T) {
	tests := []struct {
		id, style, path string
		pixel           bool
	}{
		{"500399", "", "data/art-pixel/500399.webp", true},
		{"500399", "pixel", "data/art-pixel/500399.webp", true},
		{"500399", "hd", "data/art/500399.webp", false},
		{"500747", "pixel", "data/art/500747.webp", false},
	}
	app := newNativeApp(buildInfo{}, false)
	for _, test := range tests {
		app.settings.PetArtStyle = test.style
		model := app.catalogCardModel(&nativeCatalogItem{ID: test.id})
		if model.Art != test.path || model.PixelArt != test.pixel {
			t.Errorf("%s at %q = (%q, %v); want (%q, %v)", test.id, test.style, model.Art, model.PixelArt, test.path, test.pixel)
		}
	}
}

func TestCatalogMountScoreUsesIndividualMountTypes(t *testing.T) {
	app := newNativeApp(buildInfo{}, false)
	item := &nativeCatalogItem{
		Facets: map[string][]string{"骑乘类型": {"陆行", "游泳"}},
		Mount:  &nativeCatalogMount{Min: 460, Max: 550},
	}
	app.catalogState.sortKey = "骑乘速度上限"
	for _, scope := range []string{"陆行", "游泳"} {
		app.catalogState.sortScope = scope
		if got, ok := app.catalogScore(item); !ok || got != 550 {
			t.Errorf("maximum speed for %s = (%g, %v), want (550, true)", scope, got, ok)
		}
	}
	app.catalogState.sortScope = "飞行"
	if _, ok := app.catalogScore(item); ok {
		t.Error("award a mount speed to a type the creature does not have")
	}
	app.catalogState.sortKey = "骑乘速度下限"
	app.catalogState.sortScope = "自动"
	app.catalogState.selection = map[string]map[string]bool{"骑乘类型": {"游泳": true}}
	if got, ok := app.catalogScore(item); !ok || got != 460 {
		t.Errorf("minimum speed under the current filter = (%g, %v), want (460, true)", got, ok)
	}
}
