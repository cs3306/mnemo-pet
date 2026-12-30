package core

import (
	"fmt"
	"sort"
	"strings"

	"mnemo-pet/internal/proto"
	"mnemo-pet/internal/state"
)

// The right-click menu has a handful of top-level entries, each opening a
// submenu, so it never turns into one long list:
//
//	聊天…        (only with a brain plugin)
//	外观 ▸       auto/manual, themes, the variants of each theme
//	提醒 ▸       one submenu per group (互动, 生活, 健康, …) of on/off switches
//	系统 ▸       sysmon reports and alerts
//	工具 ▸       actions added by plugins (pomodoro, …)
//
// A channel's Group is "分类/子分类"; a group without "/" goes under "提醒".

const defaultCategory = "提醒"

// categoryOrder fixes the order of the well-known categories; others follow by first appearance.
var categoryOrder = []string{"提醒", "系统"}

func (c *Core) mainMenu() []proto.MenuItem {
	var out []proto.MenuItem
	if m, ok := c.appearanceMenu(); ok {
		out = append(out, m)
	}
	out = append(out, c.channelMenus()...)
	if len(c.menu) > 0 {
		kids := make([]proto.MenuItem, len(c.menu))
		copy(kids, c.menu)
		out = append(out, proto.MenuItem{Label: "工具", Children: kids})
	}
	return out
}

func mark(on bool, label string) string {
	if on {
		return "● " + label
	}
	return label
}

// appearanceMenu: "外观" with auto/manual, the themes and, per theme, its variants.
func (c *Core) appearanceMenu() (proto.MenuItem, bool) {
	if c.wd == nil || len(c.wd.lib.Skins) < 2 {
		return proto.MenuItem{}, false
	}
	auto := c.store.Get().SkinMode == state.ModeAuto
	themes := c.wd.lib.Themes()
	cur := c.curTheme()

	kids := []proto.MenuItem{{ID: "skin:auto", Label: mark(auto, "自动换装（按时间/节日）")}}
	if len(themes) > 1 {
		var ts []proto.MenuItem
		for _, t := range themes {
			ts = append(ts, proto.MenuItem{ID: "theme:" + t.ID, Label: mark(t.ID == cur, t.Label)})
		}
		kids = append(kids, proto.MenuItem{Label: "主题", Children: ts})
	}
	var pick []proto.MenuItem
	for _, t := range themes {
		var vs []proto.MenuItem
		for _, n := range t.Skins {
			vs = append(vs, proto.MenuItem{ID: "skin:" + n, Label: mark(!auto && n == c.curSkin, c.wd.lib.Skins[n].Label)})
		}
		pick = append(pick, proto.MenuItem{Label: t.Label, Children: vs})
	}
	if len(pick) == 1 {
		kids = append(kids, proto.MenuItem{Label: "手动选款式", Children: pick[0].Children})
	} else {
		kids = append(kids, proto.MenuItem{Label: "手动选款式", Children: pick})
	}
	kids = append(kids, proto.MenuItem{Label: "从图片生成…", Local: "skin-from-image"})
	return proto.MenuItem{Label: "外观", Children: kids}, true
}

func splitGroup(g string) (cat, sub string) {
	if i := strings.Index(g, "/"); i > 0 {
		return strings.TrimSpace(g[:i]), strings.TrimSpace(g[i+1:])
	}
	return defaultCategory, g
}

type menuGroup struct {
	name string
	kids []proto.MenuItem
	on   int
}

type menuCategory struct {
	name   string
	groups []*menuGroup
	byName map[string]*menuGroup
}

func categoryRank(n string) int {
	for i, x := range categoryOrder {
		if x == n {
			return i
		}
	}
	if n == otherGroup {
		return len(categoryOrder) + 1000
	}
	return len(categoryOrder)
}

// channelMenus builds one top-level submenu per category, each holding one
// submenu per group with its switches.
func (c *Core) channelMenus() []proto.MenuItem {
	var cats []*menuCategory
	byCat := map[string]*menuCategory{}
	for _, ch := range c.channelList() {
		cn, gn := splitGroup(ch.Group)
		cat := byCat[cn]
		if cat == nil {
			cat = &menuCategory{name: cn, byName: map[string]*menuGroup{}}
			byCat[cn] = cat
			cats = append(cats, cat)
		}
		g := cat.byName[gn]
		if g == nil {
			g = &menuGroup{name: gn}
			cat.byName[gn] = g
			cat.groups = append(cat.groups, g)
		}
		g.kids = append(g.kids, proto.MenuItem{ID: "channel:" + ch.ID, Type: "switch", Label: ch.Label, Checked: ch.Enabled})
		if ch.Enabled {
			g.on++
		}
	}
	sort.SliceStable(cats, func(i, j int) bool { return categoryRank(cats[i].name) < categoryRank(cats[j].name) })

	var out []proto.MenuItem
	for _, cat := range cats {
		var kids []proto.MenuItem
		for _, g := range cat.groups {
			if g.name == "" || g.name == cat.name { // switches directly under the category
				kids = append(kids, g.kids...)
				continue
			}
			kids = append(kids, proto.MenuItem{
				Label:    fmt.Sprintf("%s（%d/%d）", g.name, g.on, len(g.kids)),
				Children: g.kids,
			})
		}
		out = append(out, proto.MenuItem{Label: cat.name, Children: kids})
	}
	return out
}
