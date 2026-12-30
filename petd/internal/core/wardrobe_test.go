package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"mnemo-pet/internal/proto"
	"mnemo-pet/internal/state"
)

func writeSkin(t *testing.T, root, name string, extra map[string]any) {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	m := map[string]any{
		"name": name, "size": []int{8, 8},
		"anims": map[string]any{
			"idle":  map[string]any{"frames": []string{"idle.png"}, "fps": 1, "loop": true},
			"blink": map[string]any{"frames": []string{"idle.png"}, "fps": 1},
		},
	}
	for k, v := range extra {
		m[k] = v
	}
	b, _ := json.Marshal(m)
	os.WriteFile(filepath.Join(dir, "pet.json"), b, 0o644)
	os.WriteFile(filepath.Join(dir, "idle.png"), []byte("x"), 0o644)
}

func wardrobeCore(t *testing.T, wardrobeJSON string) (*Core, *fakeSink, *clock, string) {
	t.Helper()
	root := t.TempDir()
	writeSkin(t, root, "default", nil)
	writeSkin(t, root, "night", map[string]any{"label": "夜晚", "when": map[string]any{"from": "22:00", "to": "07:00"}})
	writeSkin(t, root, "christmas", map[string]any{"priority": 30, "when": map[string]any{"holidays": []string{"christmas"}}})
	wp := filepath.Join(t.TempDir(), "wardrobe.json")
	if wardrobeJSON != "" {
		os.WriteFile(wp, []byte(wardrobeJSON), 0o644)
	}
	c, s, clk := newTestCore(t, `[]`)
	c.cfg.Skin = "default"
	c.curSkin = "default"
	c.configure(Options{Store: state.Memory(), SkinDirs: []string{root}, WardrobePath: wp})
	return c, s, clk, wp
}

func skinMsgs(s *fakeSink) (out []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, m := range s.render {
		if m["t"] == "skin" {
			out = append(out, m["skin"].(string))
		}
	}
	return
}

func TestAutoSkinFollowsSchedule(t *testing.T) {
	c, s, clk, _ := wardrobeCore(t, "")
	c.handle(proto.Event{Name: "connected"})
	if c.curSkin != "default" {
		t.Fatalf("noon → default, got %s", c.curSkin)
	}
	clk.t = time.Date(2026, 1, 1, 23, 0, 0, 0, time.UTC)
	c.tick()
	if c.curSkin != "night" {
		t.Fatalf("23:00 → night (from the skin's own pet.json), got %s", c.curSkin)
	}
	if got := skinMsgs(s); len(got) != 1 || got[0] != "night" {
		t.Fatalf("expected exactly one skin message, got %v", got)
	}
	clk.t = time.Date(2026, 12, 25, 23, 0, 0, 0, time.UTC) // Christmas night: priority 30 > night's 10
	c.rescan(true)
	c.evalSkin(false)
	if c.curSkin != "christmas" {
		t.Fatalf("holiday should win over night, got %s", c.curSkin)
	}
	clk.t = time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)
	c.evalSkin(false)
	if c.curSkin != "default" {
		t.Fatalf("back to base skin, got %s", c.curSkin)
	}
}

func TestManualPinOverridesAndAutoReturns(t *testing.T) {
	c, _, clk, _ := wardrobeCore(t, "")
	c.handle(proto.Event{Name: "connected"})
	c.handle(proto.Event{Name: "menu.click", Data: map[string]any{"id": "skin:night"}})
	if c.curSkin != "night" || c.store.Get().SkinMode != state.ModeManual {
		t.Fatalf("pin failed: %s %+v", c.curSkin, c.store.Get())
	}
	clk.t = time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC) // schedule wants christmas
	c.rescan(true)
	c.tick()
	if c.curSkin != "night" {
		t.Fatalf("pinned skin must not change, got %s", c.curSkin)
	}
	c.handle(proto.Event{Name: "menu.click", Data: map[string]any{"id": "skin:auto"}})
	if c.curSkin != "christmas" || c.store.Get().SkinMode != state.ModeAuto {
		t.Fatalf("auto should resume: %s %+v", c.curSkin, c.store.Get())
	}
}

func TestMenuClickForSkinIsNotForwardedToPlugins(t *testing.T) {
	c, s, _, _ := wardrobeCore(t, "")
	c.handle(proto.Event{Name: "menu.click", Data: map[string]any{"id": "skin:night"}})
	if len(s.events) != 0 {
		t.Fatalf("plugins must not see core menu clicks: %v", s.events)
	}
	c.handle(proto.Event{Name: "menu.click", Data: map[string]any{"id": "other"}})
	if len(s.events) != 1 {
		t.Fatal("plugin menu clicks must still be forwarded")
	}
}

func TestUnknownPinnedSkinFallsBackToAuto(t *testing.T) {
	c, _, _, _ := wardrobeCore(t, "")
	if c.pinSkin("nope") {
		t.Fatal("unknown skin must be refused")
	}
	if c.store.Get().SkinMode != state.ModeAuto {
		t.Fatal("state must be untouched")
	}
}

func TestWardrobeFileEntriesAndHotReload(t *testing.T) {
	c, _, clk, wp := wardrobeCore(t, `{"entries":[{"skin":"christmas","priority":99,"when":{"months":[1]}}]}`)
	if c.curSkin != "christmas" {
		t.Fatalf("file entry should win in January, got %s", c.curSkin)
	}
	os.WriteFile(wp, []byte(`{"enabled":false,"entries":[]}`), 0o644)
	future := time.Now().Add(time.Hour)
	os.Chtimes(wp, future, future)
	clk.t = clk.t.Add(2 * time.Minute) // past the rescan interval
	c.tick()
	if c.curSkin != "night" && c.curSkin != "default" {
		t.Fatalf("edited file should be picked up, got %s", c.curSkin)
	}
	if c.curSkin == "christmas" {
		t.Fatal("hot reload did not happen")
	}
}

func TestSunScheduleNeedsLocation(t *testing.T) {
	c, _, clk, _ := wardrobeCore(t, `{"use_skin_schedules":false,"entries":[{"skin":"night","when":{"from":"sunset","to":"sunrise"}}]}`)
	clk.t = time.Date(2026, 6, 21, 23, 30, 0, 0, time.UTC)
	c.evalSkin(false)
	if c.curSkin != "default" {
		t.Fatalf("without location sun entries are skipped, got %s", c.curSkin)
	}
}

func menuByLabel(items []proto.MenuItem, label string) *proto.MenuItem {
	for i := range items {
		if items[i].Label == label {
			return &items[i]
		}
	}
	return nil
}

func TestAppearanceMenuShape(t *testing.T) {
	c, s, _, _ := wardrobeCore(t, "")
	c.handle(proto.Event{Name: "connected"})
	items := s.last("menu")["items"].([]proto.MenuItem)
	ap := menuByLabel(items, "外观")
	if ap == nil || len(ap.Children) != 3 { // auto + manual pick (one theme: no "主题" entry) + generate-from-image
		t.Fatalf("appearance submenu wrong: %+v", ap)
	}
	if ap.Children[0].ID != "skin:auto" || len(ap.Children[1].Children) != 3 {
		t.Fatalf("%+v", ap.Children)
	}
	if g := ap.Children[2]; g.Local != "skin-from-image" || g.ID != "" {
		t.Fatalf("last entry must be the renderer-local skin generator: %+v", g)
	}
}

// Two characters: "default" (base + night variant) and "whale" (base + christmas variant).
func themedCore(t *testing.T) (*Core, *fakeSink, *clock) {
	t.Helper()
	root := t.TempDir()
	writeSkin(t, root, "default", map[string]any{"theme": "default", "theme_label": "麻糬"})
	writeSkin(t, root, "night", map[string]any{"theme": "default", "when": map[string]any{"from": "22:00", "to": "07:00"}})
	writeSkin(t, root, "whale", map[string]any{"theme": "whale", "theme_label": "鲸鱼女仆"})
	writeSkin(t, root, "whale-night", map[string]any{"theme": "whale", "when": map[string]any{"from": "22:00", "to": "07:00"}, "priority": 20})
	writeSkin(t, root, "whale-xmas", map[string]any{"theme": "whale", "when": map[string]any{"holidays": []string{"christmas"}}, "priority": 40})
	c, s, clk := newTestCore(t, `[]`)
	c.cfg.Skin = "default"
	c.curSkin = "default"
	c.configure(Options{Store: state.Memory(), SkinDirs: []string{root}})
	return c, s, clk
}

func TestThemeRestrictsScheduleToItsOwnVariants(t *testing.T) {
	c, _, clk := themedCore(t)
	c.handle(proto.Event{Name: "connected"})
	clk.t = time.Date(2026, 3, 1, 23, 0, 0, 0, time.UTC)
	c.evalSkin(false)
	if c.curSkin != "night" {
		t.Fatalf("night variant of the default theme, got %s", c.curSkin)
	}
	c.handle(proto.Event{Name: "menu.click", Data: map[string]any{"id": "theme:whale"}})
	if c.curSkin != "whale-night" || c.store.Get().SkinMode != state.ModeAuto {
		t.Fatalf("whale theme at night → whale-night (auto), got %s %+v", c.curSkin, c.store.Get())
	}
	clk.t = time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	c.evalSkin(false)
	if c.curSkin != "whale-xmas" {
		t.Fatalf("holiday variant of the chosen theme, got %s", c.curSkin)
	}
	clk.t = time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	c.evalSkin(false)
	if c.curSkin != "whale" {
		t.Fatalf("no variant applies → theme base, got %s", c.curSkin)
	}
}

func TestPinningASkinRemembersItsTheme(t *testing.T) {
	c, _, clk := themedCore(t)
	c.handle(proto.Event{Name: "menu.click", Data: map[string]any{"id": "skin:whale-night"}})
	if c.curSkin != "whale-night" || c.store.Get().Theme != "whale" {
		t.Fatalf("%s %+v", c.curSkin, c.store.Get())
	}
	clk.t = time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	c.handle(proto.Event{Name: "menu.click", Data: map[string]any{"id": "skin:auto"}})
	if c.curSkin != "whale" {
		t.Fatalf("auto must continue inside the theme of the pinned skin, got %s", c.curSkin)
	}
	if c.SetTheme("nope") {
		t.Fatal("unknown theme must be refused")
	}
}

func TestMenuHasFewTopLevelEntries(t *testing.T) {
	c, s, _ := themedCore(t)
	c.registerChannel(proto.Channel{ID: "a", Label: "A", Group: "提醒/生活", Default: true})
	c.registerChannel(proto.Channel{ID: "b", Label: "B", Group: "提醒/生活"})
	c.registerChannel(proto.Channel{ID: "c", Label: "C", Group: "系统/告警", Default: true})
	c.registerChannel(proto.Channel{ID: "d", Label: "D", Group: "旧分组"}) // no "/": goes under 提醒
	c.setMenu("x", true, proto.MenuItem{ID: "m1", Label: "M1"})
	c.setMenu("x", true, proto.MenuItem{ID: "m2", Label: "M2"})
	c.sendMenu()
	items := s.last("menu")["items"].([]proto.MenuItem)
	var labels []string
	for _, it := range items {
		labels = append(labels, it.Label)
	}
	want := []string{"外观", "提醒", "系统", "工具"}
	if len(labels) != len(want) {
		t.Fatalf("top level %v, want %v", labels, want)
	}
	for i := range want {
		if labels[i] != want[i] {
			t.Fatalf("top level %v, want %v", labels, want)
		}
	}
	rem := menuByLabel(items, "提醒")
	life := menuByLabel(rem.Children, "生活（1/2）")
	if life == nil || len(life.Children) != 2 || menuByLabel(rem.Children, "旧分组（0/1）") == nil {
		t.Fatalf("reminder groups wrong: %+v", rem.Children)
	}
	if tools := menuByLabel(items, "工具"); len(tools.Children) != 2 {
		t.Fatalf("%+v", tools)
	}
}
