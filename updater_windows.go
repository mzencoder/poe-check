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
	applyTimer     = 7
)

type updateResult struct {
	update *release.Update
	err    error
}

// All mutable state belongs to the window thread. The worker sends a
// completed, verified package through the channel before waking that thread.
var updater struct {
	dir                 string
	pending             *release.Update
	cancel              context.CancelFunc
	done                chan updateResult
	restart             string
	installing, exiting bool
}

func startUpdater() {
	base, err := os.UserCacheDir()
	app, appErr := os.Executable()
	if os.Getenv("DIVINEDPS_NO_UPDATE") == "1" || err != nil || appErr != nil || base == "" {
		screen.updateStatus = "Автообновления отключены"
		return
	}
	screen.portable = !strings.EqualFold(filepath.Clean(app), filepath.Join(base, "Programs", appTitle, "DivineDPS.exe"))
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
}

func manualUpdate() {
	if updater.dir == "" || updater.cancel != nil {
		return
	}
	if screen.portable && updater.pending == nil {
		answer, _, _ := messageBox.Call(mainWindow, uintptr(unsafe.Pointer(wide(tr("Установить Divine DPS в профиль Windows и создать ярлык? Для автообновлений запускай программу через ярлык. Отдельный EXE останется на месте.")))), uintptr(unsafe.Pointer(wide(appTitle))), 0x24)
		if answer != 6 {
			return
		}
		updater.installing = true
		checkUpdate()
		return
	}
	if updater.pending != nil {
		updater.restart = "open"
		postMessage.Call(mainWindow, wmExit, 0, 0)
		return
	}
	checkUpdate()
}

func checkUpdate() {
	if updater.dir == "" || updater.cancel != nil || updater.pending != nil {
		return
	}
	killTimer.Call(mainWindow, updateTimer)
	screen.updateStatus = "Проверяю обновления…"
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	updater.cancel = cancel
	done := make(chan updateResult, 1)
	updater.done = done
	current := release.Version
	// A portable copy can explicitly request installation of the SAME
	// signed release. Never allow a downgrade, even with a valid signature.
	if updater.installing {
		current = "0.0.0"
	}
	if screen.settings {
		redrawMain()
	}
	go func(hwnd uintptr) {
		u, err := release.Latest(ctx, current)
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
		install := updater.installing
		updater.installing = false
		retry := 4 * time.Hour
		switch {
		case r.err != nil:
			screen.updateStatus = "Сбой загрузки · повтор через 10 мин"
			retry = 10 * time.Minute
		case r.update == nil:
			screen.updateStatus = "Установлена последняя версия"
			if screen.portable {
				screen.updateStatus = "Отдельный EXE · доступна установка"
			}
		case !release.Newer(r.update.Manifest.Version, release.Version) && !(install && r.update.Manifest.Version == release.Version):
			screen.updateStatus = "Проверь версию на GitHub"
		default:
			updater.pending = r.update
			screen.updateReady = true
			screen.updateStatus = "Обновление " + r.update.Manifest.Version
			if screen.portable {
				screen.updateStatus = "Установка в Windows · " + r.update.Manifest.Version
			}
			if install {
				updater.restart = "open"
				postMessage.Call(mainWindow, wmExit, 0, 0)
			}
		}
		if !updater.exiting {
			if updater.pending != nil && !screen.portable {
				setTimer.Call(mainWindow, applyTimer, 30000, 0)
			}
			if updater.pending == nil {
				setTimer.Call(mainWindow, updateTimer, uintptr(retry/time.Millisecond), 0)
			}
			ensureTray()
			if screen.settings || screen.updateReady {
				redrawMain()
			}
		}
	default:
	}
}

// A hidden, idle installation can restart silently. Keep the listener alive
// during crafting, while editing a form or while a game result is open.
func applyWhenHidden() {
	if !canApplyHidden(updater.pending != nil, screen, tray.hidden, tray.menu, overlayWindow != 0, updater.restart) {
		return
	}
	updater.restart = "tray"
	postMessage.Call(mainWindow, wmExit, 0, 0)
}

func finishUpdates() {
	updater.exiting = true
	receiveUpdate()
	if updater.cancel != nil {
		updater.cancel()
	}
	if updater.pending == nil || screen.portable && updater.restart == "" {
		return
	}
	proc, err := launchInstaller(updater.dir, updater.pending, release.PublicKey(), release.Version, updater.restart, screen.portable)
	if err == nil {
		proc.Release()
		return
	}
	messageBox.Call(0, uintptr(unsafe.Pointer(wide(tr("Не удалось запустить обновление. При следующем запуске Divine DPS повторит попытку.")))), uintptr(unsafe.Pointer(wide(appTitle))), 0x30)
}

func runInstaller(dir string, u *release.Update, key ed25519.PublicKey, current string) (*os.Process, error) {
	return launchInstaller(dir, u, key, current, "", false)
}

func launchInstaller(dir string, u *release.Update, key ed25519.PublicKey, current, restart string, portable bool) (*os.Process, error) {
	if restart != "" && restart != "tray" && restart != "open" {
		return nil, errors.New("invalid restart mode")
	}
	m := u.Manifest
	if m.Verify(key) != nil || (!release.Newer(m.Version, current) && !(portable && restart == "open" && m.Version == current)) || !m.Matches(u.Data) {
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
	if restart != "" {
		cmd.Args = append(cmd.Args, "/DIVINERESTART="+restart)
	}
	cmd.Dir = dir
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	started = true
	return cmd.Process, nil
}

func canApplyHidden(ready bool, p panelState, hidden, menu, overlay bool, restart string) bool {
	if !ready || p.portable || !hidden || menu || overlay || restart != "" || (p.settings && p.edit.text != editThreshold(p.threshold).text) {
		return false
	}
	t := p.tracker
	return t == nil || (!t.enabled && !t.editing() && t.choice == nil)
}
