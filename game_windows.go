package main

import (
	"eco-calculator/internal/icons"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

type IconStatus struct {
	Path, Error string
	Found       int
}

func gameRoot(path string) string {
	path = strings.Trim(strings.TrimSpace(path), "\"")
	if path == "" {
		return ""
	}
	path = filepath.Clean(path)
	if strings.EqualFold(filepath.Base(path), "Eco.exe") || strings.EqualFold(filepath.Base(path), "Eco_Data") {
		path = filepath.Dir(path)
	}
	return path
}

func localPath(path string) bool {
	return filepath.IsAbs(path) && len(filepath.VolumeName(path)) == 2
}

func isGame(path string) bool {
	if !localPath(path) {
		return false
	}
	info, err := os.Stat(filepath.Join(path, "Eco.exe"))
	return err == nil && info.Mode().IsRegular()
}

func regPath(key registry.Key, path, name string) string {
	k, err := registry.OpenKey(key, path, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer k.Close()
	value, _, _ := k.GetStringValue(name)
	return filepath.FromSlash(value)
}

var libraryPath = regexp.MustCompile(`(?i)"path"\s+"([^"]+)"`)

func libraries(root string) []string {
	paths := []string{root}
	if localPath(root) {
		if b, err := os.ReadFile(filepath.Join(root, "steamapps", "libraryfolders.vdf")); err == nil {
			for _, m := range libraryPath.FindAllStringSubmatch(string(b), -1) {
				paths = append(paths, strings.ReplaceAll(m[1], `\\`, `\`))
			}
		}
	}
	return paths
}

// Probe registry entries, Steam library manifests and a small set of common
// installation folders. Never walk the user's drives or start the game.
func detectGame() string {
	const uninstall = `SOFTWARE\Microsoft\Windows\CurrentVersion\Uninstall\Steam App 382310`
	if path := gameRoot(regPath(registry.LOCAL_MACHINE, uninstall, "InstallLocation")); isGame(path) {
		return path
	}
	roots := []string{
		regPath(registry.CURRENT_USER, `Software\Valve\Steam`, "SteamPath"),
		regPath(registry.LOCAL_MACHINE, `SOFTWARE\WOW6432Node\Valve\Steam`, "InstallPath"),
		filepath.Join(os.Getenv("ProgramFiles(x86)"), "Steam"),
	}
	seen := map[string]bool{}
	check := func(root string) string {
		if !localPath(root) || seen[root] {
			return ""
		}
		seen[root] = true
		for _, lib := range libraries(root) {
			path := filepath.Join(lib, "steamapps", "common", "Eco")
			if isGame(path) {
				return path
			}
		}
		return ""
	}
	for _, root := range roots {
		if path := check(root); path != "" {
			return path
		}
	}
	for drive := 'A'; drive <= 'Z'; drive++ {
		root := string(drive) + `:\`
		ptr, _ := windows.UTF16PtrFromString(root)
		if windows.GetDriveType(ptr) != windows.DRIVE_FIXED {
			continue
		}
		for _, name := range []string{"SteamLibrary", "Steam", `Games\SteamLibrary`, `Games\Steam`, `Program Files (x86)\Steam`} {
			if path := check(filepath.Join(root, name)); path != "" {
				return path
			}
		}
	}
	return ""
}
func loadGame(path string, c *Catalog) (*icons.Pack, IconStatus) {
	if path == "" {
		path = detectGame()
	}
	s := IconStatus{Path: path}
	if path == "" {
		s.Error = "Eco не найдена автоматически"
		return nil, s
	}
	if !isGame(path) {
		s.Error = "Укажите локальную папку с файлом Eco.exe"
		return nil, s
	}
	p, err := icons.Load(path)
	if err != nil {
		s.Error = err.Error()
		return nil, s
	}
	for _, id := range c.Order {
		if p.Has(id) {
			s.Found++
		}
	}
	if s.Found == 0 {
		s.Error = "Нет подходящих иконок Eco"
		return nil, s
	}
	return p, s
}

// Show the folder picker on the owning UI thread.
func pickGameFolder(hwnd uintptr) string {
	type browseInfo struct {
		owner, root     uintptr
		display, title  *uint16
		flags           uint32
		callback, param uintptr
		image           int32
	}
	shell := syscall.NewLazyDLL("shell32.dll")
	title, _ := syscall.UTF16PtrFromString("Выберите папку Eco с файлом Eco.exe")
	var buf [260]uint16
	bi := browseInfo{owner: hwnd, display: &buf[0], title: title, flags: 0x01 | 0x10 | 0x40 | 0x200}
	pidl, _, _ := shell.NewProc("SHBrowseForFolderW").Call(uintptr(unsafe.Pointer(&bi)))
	if pidl == 0 {
		return ""
	}
	defer syscall.NewLazyDLL("ole32.dll").NewProc("CoTaskMemFree").Call(pidl)
	ok, _, _ := shell.NewProc("SHGetPathFromIDListW").Call(pidl, uintptr(unsafe.Pointer(&buf[0])))
	if ok == 0 {
		return ""
	}
	return syscall.UTF16ToString(buf[:])
}
