package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestThresholdFile(t *testing.T) {
	root := t.TempDir()
	for _, key := range []string{"AppData", "HOME", "XDG_CONFIG_HOME"} {
		t.Setenv(key, root)
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	if rel, err := filepath.Rel(root, dir); err != nil || !filepath.IsLocal(rel) {
		t.Fatalf("unexpected config directory %q (%v)", dir, err)
	}
	path := filepath.Join(dir, "DivineDPS", "threshold.txt")
	if got := loadThreshold(); got != 900 {
		t.Fatalf("missing threshold returned %d", got)
	}
	for _, n := range []int{1, 99999, 740} {
		if err := saveThreshold(n); err != nil {
			t.Fatal(err)
		}
		if got := loadThreshold(); got != n {
			t.Fatalf("loaded %d, want %d", got, n)
		}
	}
	for _, n := range []int{-1, 0, 100000} {
		if saveThreshold(n) == nil {
			t.Fatalf("accepted %d", n)
		}
	}
	if b, err := os.ReadFile(path); err != nil || string(b) != "740" {
		t.Fatalf("expected unchanged numeric setting, got %q (%v)", b, err)
	}
	for _, s := range []string{"", "0", "-1", "12.5", "100000", "500 DPS"} {
		if err := os.WriteFile(path, []byte(s), 0600); err != nil {
			t.Fatal(err)
		}
		if got := loadThreshold(); got != 900 {
			t.Errorf("loaded %d for invalid %q", got, s)
		}
	}
}

func TestThresholdEdit(t *testing.T) {
	e := editThreshold(900)
	e.input('a')
	if !e.selected || e.text != "900" {
		t.Fatalf("expected selected number, got %+v", e)
	}
	for _, ch := range "12-3456" {
		e.input(ch)
	}
	if n, ok := e.value(); !ok || n != 12345 || e.selected {
		t.Fatalf("unexpected edited value %+v", e)
	}
	e.input('\b')
	if e.text != "1234" {
		t.Fatalf("backspace produced %q", e.text)
	}
	e.input('\x01')
	e.input('0')
	if _, ok := e.value(); ok || e.text != "0" {
		t.Fatal("expected invalid zero")
	}
	e.input('\x01')
	e.input('\b')
	e.input('\b')
	if _, ok := e.value(); ok || e.text != "" {
		t.Fatal("expected invalid empty field")
	}
	e.step(10)
	if e.text != "910" {
		t.Fatalf("empty field stepped to %q", e.text)
	}
	e.step(-1000)
	if e.text != "1" {
		t.Fatalf("lower limit missed, got %q", e.text)
	}
	e.step(100000)
	if e.text != "99999" {
		t.Fatalf("upper limit missed, got %q", e.text)
	}
}
