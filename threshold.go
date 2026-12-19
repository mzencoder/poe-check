package main

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

const (
	defaultThreshold = 900
	maxThreshold     = 99999
)

func thresholdPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "DivineDPS", "threshold.txt"), nil
}

func loadThreshold() int {
	path, err := thresholdPath()
	if err != nil {
		return defaultThreshold
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return defaultThreshold
	}
	v, ok := parseThreshold(strings.TrimSpace(string(data)))
	if !ok {
		return defaultThreshold
	}
	return v
}

func saveThreshold(v int) error {
	if v < 1 || v > maxThreshold {
		return errors.New("порог DPS должен быть от 1 до 99999")
	}
	path, err := thresholdPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	return os.WriteFile(path, []byte(strconv.Itoa(v)), 0600)
}

func parseThreshold(text string) (int, bool) {
	v, err := strconv.ParseUint(text, 10, 32)
	if err != nil || v < 1 || v > maxThreshold {
		return 0, false
	}
	return int(v), true
}

type thresholdEdit struct {
	text     string
	selected bool
}

func editThreshold(v int) thresholdEdit {
	return thresholdEdit{text: strconv.Itoa(v), selected: true}
}

func (e thresholdEdit) value() (int, bool) {
	return parseThreshold(e.text)
}

func (e *thresholdEdit) input(ch rune) {
	switch {
	case ch == '\x01': // Ctrl+A
		e.selected = true
		return
	case ch == '\b':
		if e.selected {
			e.text = ""
		} else if len(e.text) > 0 {
			e.text = e.text[:len(e.text)-1]
		}
	case ch >= '0' && ch <= '9':
		if e.selected {
			e.text = ""
		}
		if len(e.text) < 5 {
			e.text += string(ch)
		}
	default:
		return
	}
	e.selected = false
}

func (e *thresholdEdit) step(delta int) {
	v, _ := e.value()
	if e.text == "" {
		v = defaultThreshold
	}
	delta = max(1-v, min(delta, maxThreshold-v))
	e.text = strconv.Itoa(v + delta)
	e.selected = false
}
