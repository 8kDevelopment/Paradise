package main

import (
	"testing"
	"time"
)

func TestLook(t *testing.T) {
	c := newCanvas("1")
	defer setLang("en")
	setLang("en")
	for _, l := range languages {
		c.language(l.ID)
		x := left + 37 + c.width("title", "Paradise")
		for i, b := range groupBox {
			if b.x < x || b.x+b.w > right {
				t.Errorf("%s: %s at %v", l.ID, groups[i].Name, b)
			}
			x = b.x + b.w
		}
		for i, g := range groups {
			x := left
			for _, p := range g.Pages {
				b := pageBox[p.ID]
				if b.x < x || i == 2 && b.x+b.w > right-4*106 || b.x+b.w > right {
					t.Errorf("%s: %s at %v", l.ID, p.Name, b)
				}
				x = b.x + b.w
			}
		}
		for _, n := range []string{"Settings", "Files", "Updates", "Quality preset"} {
			if l.ID != "en" && words[n] == "" {
				t.Errorf("%s has no %s", l.ID, n)
			}
		}
	}
	c.language("tr")
	if upper("SixM") != "SIXM" {
		t.Error(upper("SixM"))
	}
	c.language("en")
	// Every button is inside the window, clear of the others, and answers where it is drawn.
	for _, tab := range []int{0, 1, 2, 3, 4, 5, tabLang, tabSite, tabSix, tabOld, tabFiles} {
		for view := 0; view < 3; view++ {
			for _, web := range []string{"", siteMods} {
				a := &App{Tab: tab, SaveView: view, ModView: view % 2, Web: web, Installed: make([]Installed, 7), Shown: make([]Mod, 9), Older: make([]Release, 7), Backups: make([]Backup, 7), Sources: make([]Source, 2)}
				m := layout(a)
				for id, b := range m {
					if b.x < 0 || b.y < 0 || b.x+b.w > W || b.y+b.h > H {
						t.Errorf("tab %d: %d outside: %v", tab, id, b)
					}
					if hit := hitTest(a, b.x+b.w-1, b.y+b.h-1); hit != id && hit != hNone && (id < hModPage || id > hModPage+4) {
						if o := m[hit]; !(o.x >= b.x && o.w < b.w || b.x >= o.x && b.w < o.w) {
							t.Errorf("tab %d: %d and %d overlap", tab, id, hit)
						}
					}
				}
				if web == "" && (m[hPlay].w == 0 || m[hShaders].w == 0 || m[hVerChip].w == 0) {
					t.Fatal("no bar")
				}
			}
		}
	}
	a := &App{Opt: defaultOptions()}
	n := time.Now()
	for i := 0; i < 10; i++ {
		c.draw(a)
	}
	t.Log("one drawing takes", time.Since(n)/10)
}
