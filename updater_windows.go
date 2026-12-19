package main

import (
	"context"
	"crypto/ed25519"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/mzencoder/poe-check/internal/release"
)

const (
	wmUpdateResult = 0x8002
	updateTimer    = 4
)

type updateResult struct {
	update *release.Update
	err    error
}

// All mutable state belongs to the window thread. The worker sends a
// completed, verified package through the channel before waking that thread.
var updater struct {
	dir     string
	pending *release.Update
	cancel  context.CancelFunc
	done    chan updateResult
}

func startUpdater() {
	base, err := os.UserCacheDir()
	app, appErr := os.Executable()
	if os.Getenv("DIVINEDPS_NO_UPDATE") == "1" || err != nil || appErr != nil ||
		!strings.EqualFold(app, filepath.Join(base, "Programs", appTitle, "DivineDPS.exe")) {
		screen.updateStatus = "Автообновления отключены"
		return
	}
	updater.dir = filepath.Join(base, "DivineDPS", "Updates")
	// Clean only the installer files left by previous runs of our updater.
	if files, err := os.ReadDir(updater.dir); err == nil {
		for _, f := range files {
			if f.Type().IsRegular() && strings.HasPrefix(f.Name(), "DivineDPS-Setup-") && strings.HasSuffix(f.Name(), ".exe") {
				os.Remove(filepath.Join(updater.dir, f.Name()))
			}
		}
	}
	checkUpdate()
	setTimer.Call(mainWindow, updateTimer, uintptr(4*time.Hour/time.Millisecond), 0)
}

func checkUpdate() {
	if updater.dir == "" || updater.cancel != nil || updater.pending != nil {
		return
	}
	screen.updateStatus = "Проверяю обновления…"
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	updater.cancel = cancel
	done := make(chan updateResult, 1)
	updater.done = done
	go func(hwnd uintptr) {
		u, err := release.Latest(ctx, release.Version)
		done <- updateResult{u, err}
		postMessage.Call(hwnd, wmUpdateResult, 0, 0)
	}(mainWindow)
}

func receiveUpdate() {
	select {
	case r := <-updater.done:
		updater.cancel()
		updater.cancel = nil
		updater.done = nil
		switch {
		case r.err != nil:
			screen.updateStatus = "Не удалось проверить версию"
		case r.update == nil:
			screen.updateStatus = "Установлена последняя версия"
		default:
			updater.pending = r.update
			screen.updateStatus = "При выходе установится " + r.update.Manifest.Version
		}
		if screen.settings {
			redrawMain()
		}
	default:
	}
}

// Run Setup on a normal application exit, never on a game click, when
// minimizing or after a mere download. The bytes are kept in memory until then.
func finishUpdates() {
	receiveUpdate()
	if updater.cancel != nil {
		updater.cancel()
	}
	if updater.pending != nil {
		proc, err := runInstaller(updater.dir, updater.pending, release.PublicKey(), release.Version)
		if err == nil {
			proc.Release()
		} else {
			messageBox.Call(0, uintptr(unsafe.Pointer(wide("Не удалось запустить обновление. При следующем запуске Divine DPS повторит попытку."))), uintptr(unsafe.Pointer(wide(appTitle))), 0x30)
		}
	}
}

func runInstaller(dir string, u *release.Update, key ed25519.PublicKey, current string) (*os.Process, error) {
	m := u.Manifest
	if m.Verify(key) != nil || !release.Newer(m.Version, current) || !m.Matches(u.Data) {
		return nil, errors.New("unverified update")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	file, err := os.CreateTemp(dir, "DivineDPS-Setup-*.exe")
	if err != nil {
		return nil, err
	}
	path := file.Name()
	started := false
	defer func() {
		if !started {
			os.Remove(path)
		}
	}()
	_, err = file.Write(u.Data)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return nil, err
	}

	// Hold a read-only sharing lock across verification and CreateProcess.
	handle, err := syscall.CreateFile(wide(path), syscall.GENERIC_READ, syscall.FILE_SHARE_READ, nil, syscall.OPEN_EXISTING, 0, 0)
	if err != nil {
		return nil, err
	}
	defer syscall.CloseHandle(handle)
	data, err := os.ReadFile(path)
	if err != nil || !m.Matches(data) {
		return nil, errors.New("corrupt update file")
	}
	cmd := exec.Command(path, "/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART", "/NOCLOSEAPPLICATIONS", "/DIVINEUPDATE=1")
	cmd.Dir = dir
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	started = true
	return cmd.Process, nil
}
