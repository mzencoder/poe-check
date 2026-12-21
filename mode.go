package main

import (
	_ "embed"
	"os"
	"path/filepath"
	"strings"
)

//go:embed testdata/three-elements-en.txt
var eleDemo string

func (p panelState) kind() damageType {
	if p.ele {
		return elemental
	}
	return physical
}
func (p panelState) label(phys, ele string) string {
	if p.ele {
		return ele
	}
	return phys
}
func (p panelState) dpsLabel() string { return p.label("физ. DPS", "стих. DPS") }
func (p panelState) selectedOdds(r report) divineOdds {
	if p.ele {
		return r.eleOdds
	}
	return r.odds
}

func loadMode() bool {
	path, err := thresholdPath()
	if err != nil {
		return false
	}
	data, err := os.ReadFile(filepath.Join(filepath.Dir(path), "damage-mode.txt"))
	return err == nil && strings.TrimSpace(string(data)) == "elemental"
}
func saveMode(ele bool) error {
	path, err := thresholdPath()
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	v := "physical"
	if ele {
		v = "elemental"
	}
	return os.WriteFile(filepath.Join(dir, "damage-mode.txt"), []byte(v), 0600)
}

func (c *canvas) modeSwitch(hover string) {
	c.box(142, 9, 104, 32, 8, raised)
	for j, b := range controls[6:8] {
		ink := light
		if screen.ele == (j == 1) {
			tint := gold
			if j == 1 {
				tint = 0x8bcfff
			}
			c.box(b.x, b.y, b.w, b.h, 6, tint)
			ink = bg
		} else if hover == b.id {
			c.box(b.x, b.y, b.w, b.h, 6, rule)
		}
		c.text(b.x, 25, b.w, 14, true, ink, center, []string{"Физ", "Эле"}[j])
	}
}
