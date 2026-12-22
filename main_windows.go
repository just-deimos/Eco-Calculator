package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"
)

var user32 = syscall.NewLazyDLL("user32.dll")

func main() {
	runtime.LockOSThread()
	if len(os.Args) > 1 && os.Args[1] == "--apply-update" {
		if err := applyDownloadedUpdate(os.Args[1:]); err != nil {
			showInstallerError(err)
		}
		return
	}
	if err := run(); err != nil {
		msg, _ := syscall.UTF16PtrFromString(err.Error())
		title, _ := syscall.UTF16PtrFromString("Eco Calculator")
		user32.NewProc("MessageBoxW").Call(0, uintptr(unsafe.Pointer(msg)), uintptr(unsafe.Pointer(title)), 16)
	}
}
func openSettingsFolder(dir string) error {
	target, err := syscall.UTF16PtrFromString(dir)
	if err != nil {
		return err
	}
	verb, _ := syscall.UTF16PtrFromString("open")
	code, _, _ := syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteW").Call(0, uintptr(unsafe.Pointer(verb)), uintptr(unsafe.Pointer(target)), 0, 0, 1)
	if code <= 32 {
		return fmt.Errorf("не удалось открыть папку %s (код %d)", dir, code)
	}
	return nil
}

func windowSizes(screenW, screenH, dpi uintptr) (w, h, minW, minH uintptr) {
	// Window sizes include the title bar and borders. Respect a smaller
	// work area on laptops and monitors with large Windows display scaling.
	minW = min(1040*dpi/96, screenW)
	minH = min(680*dpi/96, screenH)
	w = max(minW, min(1480*dpi/96, screenW*96/100))
	h = max(minH, min(950*dpi/96, screenH*95/100))
	return
}
func run() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	dir := filepath.Dir(exe)
	// The old location is a read-only import source on the first launch.
	legacy := ""
	if previous, err := os.UserCacheDir(); err == nil {
		legacy = filepath.Join(previous, "Eco Calculator")
	}
	app, err := openApp(dir, legacy)
	if err != nil {
		return err
	}
	metrics := user32.NewProc("GetSystemMetrics")
	screenW, _, _ := metrics.Call(0)
	screenH, _, _ := metrics.Call(1)
	dpi := uintptr(96)
	fn := user32.NewProc("GetDpiForSystem")
	if fn.Find() == nil {
		dpi, _, _ = fn.Call()
	}
	var area struct{ Left, Top, Right, Bottom int32 }
	if ok, _, _ := user32.NewProc("SystemParametersInfoW").Call(0x0030, 0, uintptr(unsafe.Pointer(&area)), 0); ok != 0 {
		screenW = uintptr(area.Right - area.Left)
		screenH = uintptr(area.Bottom - area.Top)
	}
	w, h, minW, minH := windowSizes(screenW, screenH, dpi)
	return runDesktop(app, area.Left, area.Top, screenW, screenH, w, h, minW, minH, dpi)
}
