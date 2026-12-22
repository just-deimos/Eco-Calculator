package main

import (
	"fmt"
	"golang.org/x/sys/windows/registry"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"unsafe"
)

var (
	gdi        = syscall.NewLazyDLL("gdi32.dll")
	kernel     = syscall.NewLazyDLL("kernel32.dll")
	ole        = syscall.NewLazyDLL("ole32.dll")
	copyMemory = kernel.NewProc("RtlMoveMemory")
	userProc   = map[string]*syscall.LazyProc{}
	gdiProc    = map[string]*syscall.LazyProc{}
)

func wide(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(strings.ReplaceAll(s, "\x00", ""))
	return p
}

// All window and drawing calls are made on the locked UI thread.
//
//go:uintptrescapes
func u(name string, args ...uintptr) uintptr {
	p := userProc[name]
	if p == nil {
		p = user32.NewProc(name)
		userProc[name] = p
	}
	r, _, _ := p.Call(args...)
	return r
}

//go:uintptrescapes
func g(name string, args ...uintptr) uintptr {
	p := gdiProc[name]
	if p == nil {
		p = gdi.NewProc(name)
		gdiProc[name] = p
	}
	r, _, _ := p.Call(args...)
	return r
}

type windowClass struct {
	size, style                        uint32
	proc                               uintptr
	classBytes, windowBytes            int32
	instance, icon, cursor, background uintptr
	menu, name                         *uint16
	smallIcon                          uintptr
}
type message struct {
	window  uintptr
	id      uint32
	wp, lp  uintptr
	time    uint32
	pt      point
	private uint32
}
type paintStruct struct {
	dc              uintptr
	erase           int32
	rect            rect
	restore, update int32
	reserved        [32]byte
}

func runDesktop(app *App, left, top int32, sw, sh, w, h, mw, mh, dpi uintptr) error {
	ole.NewProc("CoInitializeEx").Call(0, 2)
	defer ole.NewProc("CoUninitialize").Call()
	instance, _, _ := kernel.NewProc("GetModuleHandleW").Call(0)
	d := &desktop{model: newModel(app), minW: mw, minH: mh}
	d.dpi = int(dpi)
	d.fonts = map[[2]int]uintptr{}
	d.images = map[string]bitmap{}
	defer d.releaseImages()
	defer d.releaseFonts()
	d.arrow = u("LoadCursorW", 0, 32512)
	d.hand = u("LoadCursorW", 0, 32649)
	d.icon = u("LoadImageW", instance, 101, 1, 0, 0, 0x8040)
	wc := windowClass{proc: syscall.NewCallback(d.proc), instance: instance, icon: d.icon, name: wide("EcoCalculatorNative"), smallIcon: d.icon}
	wc.size = uint32(unsafe.Sizeof(wc))
	if u("RegisterClassExW", uintptr(unsafe.Pointer(&wc))) == 0 {
		return fmt.Errorf("не удалось зарегистрировать окно")
	}
	x, y := int(left)+int(sw-w)/2, int(top)+int(sh-h)/2
	hwnd, _, err := user32.NewProc("CreateWindowExW").Call(0, uintptr(unsafe.Pointer(wc.name)), uintptr(unsafe.Pointer(wide("Eco Calculator"))), 0x02cf0000, uintptr(x), uintptr(y), w, h, 0, 0, instance, 0)
	if hwnd == 0 {
		return fmt.Errorf("не удалось создать окно: %w", err)
	}
	d.hwnd = hwnd
	d.edit = u("CreateWindowExW", 0, uintptr(unsafe.Pointer(wide("EDIT"))), 0, 0x40000080, 0, 0, 0, 0, hwnd, 101, instance, 0)
	if d.edit == 0 {
		return fmt.Errorf("не удалось создать поле ввода")
	}
	d.applyTheme()
	d.updates.exe, _ = os.Executable()
	d.openInstalledUpdate()
	u("ShowWindow", hwnd, 10)
	u("UpdateWindow", hwnd)
	if app.limitedOnLoad {
		d.notify("Слишком большие сохранённые значения уменьшены до 4 294 967 295.", false)
	}
	d.beginUpdateCheck(false)
	if updatesAvailable() {
		u("SetTimer", hwnd, updateCheckTimer, updateCheckInterval, 0)
	}
	defer func() {
		d.stopUpdateCheck()
		d.updates.pending.discard()
	}()
	var msg message
	for {
		r := int32(u("GetMessageW", uintptr(unsafe.Pointer(&msg)), 0, 0, 0))
		if r <= 0 {
			break
		}
		if msg.id == 0x100 && (msg.window == d.edit || msg.window == d.hwnd) && d.key(msg.wp) {
			continue
		}
		u("TranslateMessage", uintptr(unsafe.Pointer(&msg)))
		u("DispatchMessageW", uintptr(unsafe.Pointer(&msg)))
	}
	return nil
}
func (d *desktop) applyTheme() {
	dark := d.st.Config.Theme == "dark"
	if d.st.Config.Theme == "system" {
		key, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
		if err == nil {
			v, _, e := key.GetIntegerValue("AppsUseLightTheme")
			key.Close()
			dark = e == nil && v == 0
		}
	}
	d.p = light
	var value int32
	if dark {
		d.p = night
		value = 1
	}
	attr := syscall.NewLazyDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
	if attr.Find() == nil {
		for _, id := range []uintptr{20, 19} {
			code, _, _ := attr.Call(d.hwnd, id, uintptr(unsafe.Pointer(&value)), 4)
			if code == 0 {
				break
			}
		}
	}
	d.invalidate()
}
func (d *desktop) invalidate() {
	if d.hwnd != 0 {
		u("InvalidateRect", d.hwnd, 0, 0)
	}
}
func (d *desktop) ask(q string, flags uintptr) uintptr {
	return u("MessageBoxW", d.hwnd, uintptr(unsafe.Pointer(wide(q))), uintptr(unsafe.Pointer(wide("Eco Calculator"))), flags)
}
func (d *desktop) proc(hwnd, msg, wp, lp uintptr) uintptr {
	switch msg {
	case 0x24: // WM_GETMINMAXINFO
		pt := point{int32(d.minW), int32(d.minH)}
		copyMemory.Call(lp+24, uintptr(unsafe.Pointer(&pt)), 8)
		return 0
	case 0x2e0: // WM_DPICHANGED
		var r rect
		copyMemory.Call(uintptr(unsafe.Pointer(&r)), lp, 16)
		d.dpi = int(wp & 0xffff)
		if d.active != nil {
			d.active.b = box{}
			u("SendMessageW", d.edit, 0x30, d.font(14, 400), 1)
		}
		d.releaseImages()
		var work rect
		if u("SystemParametersInfoW", 0x30, 0, uintptr(unsafe.Pointer(&work)), 0) != 0 {
			_, _, d.minW, d.minH = windowSizes(uintptr(work.right-work.left), uintptr(work.bottom-work.top), uintptr(d.dpi))
		}
		u("SetWindowPos", hwnd, 0, uintptr(r.left), uintptr(r.top), uintptr(r.right-r.left), uintptr(r.bottom-r.top), 0x14)
		d.invalidate()
		return 0
	case 0x1a, 0x31a: // Windows theme or settings changed
		if d.hwnd != 0 && d.st.Config.Theme == "system" {
			d.applyTheme()
		}
	case 0x14:
		return 1
	case 0x317, 0x318: // WM_PRINT, WM_PRINTCLIENT
		var r rect
		u("GetClientRect", hwnd, uintptr(unsafe.Pointer(&r)))
		if d.hwnd != 0 && wp != 0 {
			d.paint(wp, int(r.right), int(r.bottom))
		}
		return 0
	case 0xf:
		var ps paintStruct
		dc := u("BeginPaint", hwnd, uintptr(unsafe.Pointer(&ps)))
		var r rect
		u("GetClientRect", hwnd, uintptr(unsafe.Pointer(&r)))
		if d.hwnd != 0 {
			d.paint(dc, int(r.right), int(r.bottom))
		}
		u("EndPaint", hwnd, uintptr(unsafe.Pointer(&ps)))
		return 0
	case 5:
		if d.hwnd != 0 {
			d.menu = nil
			d.invalidate()
		}
		return 0
	case 0x20:
		if wp == hwnd && lp&0xffff == 1 {
			u("SetCursor", d.cursor())
			return 1
		}
	case 0x2a3: // WM_MOUSELEAVE
		d.tracking = false
		d.showTip = false
		d.mx = -1
		d.my = -1
		u("KillTimer", hwnd, 2)
		d.invalidate()
		return 0
	case 0x200:
		if !d.tracking {
			var tracking struct {
				size, flags uint32
				window      uintptr
				hover       uint32
			}
			tracking.size = uint32(unsafe.Sizeof(tracking))
			tracking.flags = 2
			tracking.window = hwnd
			d.tracking = u("TrackMouseEvent", uintptr(unsafe.Pointer(&tracking))) != 0
		}
		d.mouse(d.logical(int(int16(lp))), d.logical(int(int16(lp>>16))))
		return 0
	case 0x201:
		x, y := d.logical(int(int16(lp))), d.logical(int(int16(lp>>16)))
		d.click(x, y)
		d.invalidate()
		u("UpdateWindow", hwnd)
		return 0
	case 0x202, 0x215:
		if d.drag != nil {
			d.drag = nil
			u("ReleaseCapture")
		}
		return 0
	case 0x20a:
		pt := point{int32(int16(lp)), int32(int16(lp >> 16))}
		u("ScreenToClient", hwnd, uintptr(unsafe.Pointer(&pt)))
		d.wheel(d.logical(int(pt.x)), d.logical(int(pt.y)), int(int16(wp>>16)))
		return 0
	case 0x113:
		if wp == updatePollTimer {
			d.pollUpdate()
			return 0
		}
		if wp == updateCheckTimer {
			d.beginUpdateCheck(false)
			return 0
		}
		if wp == updateToastTimer {
			d.hideUpdateToast()
			return 0
		}
		u("KillTimer", hwnd, wp)
		if wp == 1 {
			d.toast = ""
		} else if wp == 2 {
			d.showTip = true
		}
		d.invalidate()
		return 0
	case 0x111:
		if lp == d.edit && wp>>16 == 0x300 && d.active != nil && !d.busy {
			d.showTip = false
			u("KillTimer", hwnd, 2)
			d.active.text = d.readEdit()
			if d.active.live != nil {
				d.active.live(d.active.text)
			}
			d.invalidate()
		}
		return 0
	case 0x133:
		g("SetTextColor", wp, d.p.ink.rgb())
		g("SetBkColor", wp, d.p.card.rgb())
		g("SetDCBrushColor", wp, d.p.card.rgb())
		return g("GetStockObject", 18)
	case 0x10:
		d.closeWithUpdate(false)
		return 0
	case 2:
		u("PostQuitMessage", 0)
		return 0
	}
	return u("DefWindowProcW", hwnd, msg, wp, lp)
}
func (d *desktop) copyText(text string) {
	b, err := syscall.UTF16FromString(text)
	if err != nil || u("OpenClipboard", d.hwnd) == 0 {
		d.notify("Не удалось открыть буфер обмена", true)
		return
	}
	defer u("CloseClipboard")
	n := uintptr(len(b) * 2)
	h, _, _ := kernel.NewProc("GlobalAlloc").Call(2, n)
	dst, _, _ := kernel.NewProc("GlobalLock").Call(h)
	if dst != 0 {
		copyMemory.Call(dst, uintptr(unsafe.Pointer(&b[0])), n)
		kernel.NewProc("GlobalUnlock").Call(h)
		u("EmptyClipboard")
		if u("SetClipboardData", 13, h) != 0 {
			d.notify("Скопировано в буфер обмена", false)
			return
		}
	}
	kernel.NewProc("GlobalFree").Call(h)
	d.notify("Не удалось скопировать", true)
}

// Standard multi-file picker, with OFN_DONTADDTORECENT and OFN_NOCHANGEDIR.
func (d *desktop) pickConfigs() []string {
	type openFile struct {
		size                           uint32
		owner, instance                uintptr
		filter, custom                 *uint16
		maxCustom, index               uint32
		file                           *uint16
		maxFile                        uint32
		fileTitle                      *uint16
		maxTitle                       uint32
		dir, title                     *uint16
		flags                          uint32
		offset, ext                    uint16
		defaultExt                     *uint16
		data, hook, template, reserved uintptr
		res, flagsEx                   uint32
	}
	desc := syscall.StringToUTF16("Настройки Eco (*.eco, *.template, *.json)|*.eco;*.template;*.json|Все файлы|*.*|")
	for j, v := range desc {
		if v == '|' {
			desc[j] = 0
		}
	}
	var buf [32768]uint16
	of := openFile{owner: d.hwnd, filter: &desc[0], index: 1, file: &buf[0], maxFile: uint32(len(buf)), title: wide("Выберите Difficulty.eco и/или Balance.eco"), flags: 0x02081a08}
	if d.st.Icons.Path != "" {
		of.dir = wide(filepath.Join(d.st.Icons.Path, "Eco_Data", "Server", "Configs"))
	}
	of.size = uint32(unsafe.Sizeof(of))
	ok, _, _ := syscall.NewLazyDLL("comdlg32.dll").NewProc("GetOpenFileNameW").Call(uintptr(unsafe.Pointer(&of)))
	if ok == 0 {
		return nil
	}
	var parts []string
	start := 0
	for n, v := range buf {
		if v != 0 {
			continue
		}
		if start == n {
			break
		}
		parts = append(parts, syscall.UTF16ToString(buf[start:n]))
		start = n + 1
	}
	if len(parts) < 2 {
		return parts
	}
	for n := 1; n < len(parts); n++ {
		parts[n] = filepath.Join(parts[0], parts[n])
	}
	return parts[1:]
}
func (d *desktop) export() {
	if len(d.rows) == 0 {
		d.notify("Нет строк для экспорта", true)
		return
	}
	ids := make([]string, len(d.rows))
	for n, i := range d.rows {
		ids[n] = i.ID
	}
	file, err := d.app.saveCSV(ids, d.v().ProductionFilter)
	if err != nil {
		d.notify(err.Error(), true)
		return
	}
	d.notify("CSV сохранён в Exports  ·  "+filepath.Base(file), false)
}
