package main

import (
	"reflect"
	"syscall"
	"unsafe"
)

const (
	icoBox      = "\uE7B8"
	icoList     = "\uE8FD"
	icoSettings = "\uE713"
	icoTune     = "\uE9E9"
	icoSave     = "\uE73E"
	icoSearch   = "\uE721"
	icoEdit     = "\uE70F"
	icoStar     = "\uE734"
	icoFav      = "\uE735"
	icoDown     = "\uE70D"
	icoUp       = "\uE70E"
	icoRight    = "\uE76C"
	icoCopy     = "\uE8C8"
	icoFolder   = "\uE8B7"
	icoReset    = "\uE72C"
	icoExport   = "\uE898"
	icoBack     = "\uE72B"
	icoClose    = "\uE711"
	icoFilter   = "\uE71C"
	icoAdd      = "\uE710"
	icoMinus    = "\uE738"
	icoCheck    = "\uE73E"
	icoTime     = "\uE823"
	icoInfo     = "\uE946"
)

type hit struct {
	b   box
	tip string
	run func()
}
type scrollArea struct {
	b, thumb     box
	offset       *int
	limit, speed int
}
type popup struct {
	b             box
	options       []choice
	selected      string
	index, offset int
	choose        func(string)
}
type textField struct {
	key, text, original string
	b                   box
	change              func(string) error
	live                func(string)
}
type desktop struct {
	*model
	painter
	hwnd, edit, icon, arrow, hand, minW, minH uintptr
	hits                                      []hit
	scrolls                                   []scrollArea
	drag                                      *scrollArea
	dragStart, dragValue                      int
	mx, my                                    int
	toast                                     string
	failure, showTip, tracking                bool
	menu                                      *popup
	picker                                    *ingredientPicker
	active                                    *textField
	inputs                                    []textField
	request                                   string
	busy                                      bool
	rowH, pageH                               int
	economyY                                  int
	licenses                                  bool
	licenseY                                  int
	updates                                   updateController
}

func (d *desktop) notify(s string, bad bool) {
	d.toast = s
	d.failure = bad
	ms := uintptr(2600)
	if bad {
		ms = 5600
	}
	u("SetTimer", d.hwnd, 1, ms, 0)
	d.invalidate()
}
func (d *desktop) commit(x Config) bool {
	st, err := d.app.change(x)
	if err != nil {
		d.notify(err.Error(), true)
		return false
	}
	if st.Config.GamePath != d.st.Config.GamePath {
		d.releaseImages()
	}
	d.install(st)
	return true
}
func (d *desktop) dirty() bool { return d.tab >= 2 && !reflect.DeepEqual(d.st.Config, d.draft) }
func (d *desktop) canLeave() bool {
	if !d.finish(true) {
		return false
	}
	return d.confirmDraft()
}
func (d *desktop) canClose() bool {
	d.finishInput(true, true)
	return d.confirmDraft()
}
func (d *desktop) confirmDraft() bool {
	if !d.dirty() {
		return true
	}
	switch d.ask("Сохранить изменённые параметры?", 0x23) {
	case 6:
		return d.applyDraft()
	case 7:
		return true
	default:
		return false
	}
}
func (d *desktop) navigate(tab int) {
	if d.picker != nil {
		d.closeIngredients(false)
	}
	if tab == d.tab || !d.canLeave() {
		return
	}
	d.tab = tab
	d.history = nil
	d.optionsY = 0
	d.infoY = 0
	d.licenses = false
	d.toast = ""
	if tab < 2 {
		d.filter()
	} else {
		d.draft = copyConfig(d.st.Config)
		if tab == 2 {
			d.updatePreview()
		}
	}
}
func (d *desktop) hot(b box) bool { return d.menu == nil && b.in(d.mx, d.my) && d.clip.in(d.mx, d.my) }
func (d *desktop) hit(b box, tip string, run func()) {
	if d.visible(b) {
		d.hits = append(d.hits, hit{b.cut(d.clip), tip, run})
	}
}
func (d *desktop) target(x, y int) *hit {
	for i := len(d.hits) - 1; i >= 0; i-- {
		if d.hits[i].b.in(x, y) {
			return &d.hits[i]
		}
	}
	return nil
}
func (d *desktop) cursor() uintptr {
	t := d.target(d.mx, d.my)
	if t != nil && t.run != nil {
		return d.hand
	}
	return d.arrow
}
func (d *desktop) mouse(x, y int) {
	if d.drag != nil {
		s := d.drag
		*s.offset = max(0, min(s.limit, d.dragValue+(y-d.dragStart)*s.limit/max(1, s.b.h-s.thumb.h)))
		d.invalidate()
		return
	}
	if m := d.menu; m != nil {
		d.mx, d.my = x, y
		idx := (y - m.b.y - 5 + m.offset) / 34
		if m.b.in(x, y) && idx >= 0 && idx < len(m.options) && idx != m.index {
			m.index = idx
			d.invalidate()
		}
		return
	}
	old := d.target(d.mx, d.my)
	d.mx = x
	d.my = y
	next := d.target(x, y)
	if old != next {
		d.showTip = false
		u("KillTimer", d.hwnd, 2)
		if next != nil && next.tip != "" {
			u("SetTimer", d.hwnd, 2, 620, 0)
		}
		d.invalidate()
	}
}
func (d *desktop) wheel(x, y, delta int) {
	d.showTip = false
	u("KillTimer", d.hwnd, 2)
	if d.menu != nil {
		m := d.menu
		m.offset = max(0, min(max(0, len(m.options)*34-m.b.h+10), m.offset-delta*102/120))
		d.invalidate()
		return
	}
	if !d.finish(true) {
		return
	}
	for _, s := range d.scrolls {
		if s.b.in(x, y) {
			*s.offset = max(0, min(s.limit, *s.offset-delta*s.speed/120))
			break
		}
	}
	d.invalidate()
}
func (d *desktop) click(x, y int) {
	d.mx = x
	d.my = y
	d.showTip = false
	u("KillTimer", d.hwnd, 2)
	if d.updates.toast {
		if target := d.target(x, y); target != nil && (target.tip == updateRestartTip || target.tip == updateDismissTip) && target.run != nil {
			target.run()
			return
		}
	}
	if d.menu != nil {
		m := d.menu
		d.menu = nil
		idx := (y - m.b.y - 5 + m.offset) / 34
		if m.b.pad(4).in(x, y) && idx >= 0 && idx < len(m.options) {
			m.choose(m.options[idx].key)
		}
		return
	}
	for n := range d.scrolls {
		s := &d.scrolls[n]
		if s.limit > 0 && s.b.in(x, y) && x >= s.b.right()-10 {
			if !d.finish(true) {
				return
			}
			if s.thumb.in(x, y) {
				copy := *s
				d.drag = &copy
				d.dragValue = *s.offset
				d.dragStart = y
				u("SetCapture", d.hwnd)
			} else if y < s.thumb.y {
				*s.offset = max(0, *s.offset-s.b.h)
			} else {
				*s.offset = min(s.limit, *s.offset+s.b.h)
			}
			return
		}
	}
	target := d.target(x, y)
	if d.active != nil && d.active.key == "price" && target != nil && target.tip == "Вернуть расчётную цену" {
		d.finish(false)
	}
	if !d.finish(true) {
		return
	}
	if target != nil && target.run != nil {
		target.run()
	}
}
func (d *desktop) scroll(b box, offset *int, height, speed int) {
	s := scrollArea{b: b, offset: offset, limit: max(0, height-b.h), speed: speed}
	if *offset > s.limit {
		*offset = s.limit
		d.invalidate()
	}
	if s.limit > 0 {
		h := max(28, b.h*b.h/height)
		y := b.y + *offset*(b.h-h)/s.limit
		s.thumb = box{b.right() - 10, y, 10, h}
		color := d.p.bar
		if d.hot(s.thumb) {
			color = d.p.green
		}
		d.shape(box{b.right() - 7, y, 5, h}, 3, color, color)
	}
	d.scrolls = append(d.scrolls, s)
}
func (d *desktop) button(b box, glyph, text string, active bool, tip string, fn func()) {
	bg, border, fg := d.p.card, d.p.edge, d.p.ink
	if d.hot(b) && fn != nil {
		bg = d.p.hover
		fg = d.p.green
		border = d.p.green
	}
	if active {
		bg = brand
		border = brand
		fg = white
	}
	if fn == nil {
		fg = d.p.muted
		bg = d.p.tint
		border = d.p.line
	}
	d.shape(b, 9, bg, border)
	d.buttonText(b, glyph, text, fg)
	d.hit(b, tip, fn)
}
func (d *desktop) buttonText(b box, glyph, text string, fg shade) {
	if glyph == "" {
		d.write(b.dx(4), text, 14, 600, fg, alignC)
		return
	}
	if text == "" {
		d.glyph(b, glyph, 16, fg)
		return
	}
	w := min(b.w-12, d.measure(text, 14, 600)+25)
	x := b.x + (b.w-w)/2
	d.glyph(box{x, b.y, 18, b.h}, glyph, 16, fg)
	d.write(box{x + 25, b.y, w - 23, b.h}, text, 14, 600, fg, alignL)
}
func (d *desktop) iconButton(b box, ico, tip string, active bool, fn func()) {
	fg := d.p.muted
	if active {
		fg = d.p.green
	}
	if d.hot(b) {
		d.shape(b, 8, d.p.soft, d.p.soft)
		fg = d.p.green
	}
	d.glyph(b, ico, 16, fg)
	d.hit(b, tip, fn)
}
func (d *desktop) toggle(b box, label string, on bool, fn func()) {
	col := d.p.bar
	dx := 3
	if on {
		col = brand
		dx = 19
	}
	d.shape(box{b.x, b.y + b.h/2 - 10, 36, 20}, 10, col, col)
	d.shape(box{b.x + dx, b.y + b.h/2 - 7, 14, 14}, 7, white, white)
	d.write(box{b.x + 44, b.y, b.w - 44, b.h}, label, 13, 600, d.p.ink, alignL)
	d.hit(b, label, fn)
}
func (d *desktop) dropdown(b box, opts []choice, current string, fn func(string)) {
	idx := 0
	for j, c := range opts {
		if c.key == current {
			idx = j
		}
	}
	if len(opts) == 0 {
		return
	}
	edge := d.p.edge
	if d.hot(b) {
		edge = d.p.green
	}
	d.shape(b, 9, d.p.card, edge)
	d.write(box{b.x + 10, b.y, b.w - 38, b.h}, opts[idx].label, 13, 500, d.p.ink, alignL)
	d.glyph(box{b.right() - 29, b.y, 24, b.h}, icoDown, 12, d.p.muted)
	d.hit(b, opts[idx].label, func() {
		w := min(d.W-24, max(b.w, 270))
		h := min(min(382, d.H-40), len(opts)*34+10)
		y := b.bottom() + 4
		if y+h > d.H-10 {
			y = max(8, b.y-h-4)
		}
		x := min(d.W-w-12, b.x)
		d.menu = &popup{box{x, y, w, h}, opts, current, idx, max(0, idx*34-h+44), fn}
	})
}
func (d *desktop) drawMenu() {
	m := d.menu
	b := m.b
	d.shape(box{b.x + 2, b.y + 4, b.w, b.h}, 11, d.p.bar, d.p.bar)
	d.shape(b, 11, d.p.card, d.p.edge)
	done := d.crop(b.pad(5))
	defer done()
	for n, c := range m.options {
		row := box{b.x + 6, b.y + 5 + n*34 - m.offset, b.w - 15, 34}
		if !d.visible(row) {
			continue
		}
		if m.index == n {
			d.shape(row, 6, d.p.hover, d.p.hover)
		}
		fg := d.p.ink
		if m.selected == c.key {
			fg = d.p.green
			d.glyph(box{row.right() - 24, row.y, 22, 34}, icoCheck, 13, fg)
		}
		d.write(box{row.x + 8, row.y, row.w - 35, 34}, c.label, 13, 500, fg, alignL)
	}
	if all := len(m.options) * 34; all > b.h-10 {
		h := (b.h - 10) * (b.h - 10) / all
		d.fill(box{b.right() - 8, b.y + 5 + m.offset*(b.h-10)/all, 3, h}, d.p.bar)
	}
}
func (d *desktop) field(b box, key, value, hint, glyph string, change func(string) error, live func(string)) {
	if !d.visible(b) {
		return
	}
	edge := d.p.edge
	editing := d.active != nil && d.active.key == key
	if editing || d.hot(b) {
		edge = d.p.green
	}
	d.shape(b, 8, d.p.card, edge)
	inner := b.dx(10)
	if glyph != "" {
		d.glyph(box{inner.x, b.y, 18, b.h}, glyph, 15, d.p.muted)
		inner.x += 26
		inner.w -= 26
	}
	f := textField{key, value, value, inner, change, live}
	d.inputs = append(d.inputs, f)
	if editing {
		d.positionEdit(inner)
	} else {
		color := d.p.ink
		if value == "" {
			value = hint
			color = d.p.muted
		}
		d.write(inner, value, 14, 400, color, alignL)
	}
	d.hit(b, hint, func() { d.focus(f) })
}
func (d *desktop) positionEdit(b box) {
	if d.active.b == b {
		return
	}
	d.active.b = b
	r := d.rc(box{b.x, b.y + (b.h-20)/2, b.w, 20})
	u("SetWindowPos", d.edit, 0, uintptr(r.left), uintptr(r.top), uintptr(r.right-r.left), uintptr(r.bottom-r.top), 0x14)
}
func (d *desktop) focus(f textField) {
	d.active = &f
	d.busy = true
	b := f.b
	f.b = box{}
	d.positionEdit(b)
	u("SendMessageW", d.edit, 0x30, d.font(14, 400), 0)
	u("SendMessageW", d.edit, 0xc5, 1024, 0)
	u("SetWindowTextW", d.edit, uintptr(unsafe.Pointer(wide(f.text))))
	u("ShowWindow", d.edit, 5)
	u("SetFocus", d.edit)
	u("SendMessageW", d.edit, 0xb1, 0, ^uintptr(0))
	d.busy = false
	d.invalidate()
}
func (d *desktop) readEdit() string {
	var buf [1025]uint16
	u("GetWindowTextW", d.edit, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
	return syscall.UTF16ToString(buf[:])
}
func (d *desktop) finish(save bool) bool {
	return d.finishInput(save, false)
}
func (d *desktop) finishInput(save, discardInvalid bool) bool {
	f := d.active
	if f == nil {
		return true
	}
	if save && f.change != nil && f.text != f.original {
		if err := f.change(f.text); err != nil {
			if !discardInvalid {
				d.notify(err.Error()+"  ·  Esc отменяет ввод", true)
				u("SetFocus", d.edit)
				return false
			}
			save = false
		}
	}
	if !save && f.live != nil {
		f.live(f.original)
	}
	d.active = nil
	u("ShowWindow", d.edit, 0)
	u("SetFocus", d.hwnd)
	d.invalidate()
	return true
}
func (d *desktop) reveal() {
	v := d.v()
	n := d.selected()
	if n < 0 {
		return
	}
	if n*d.rowH < v.offset {
		v.offset = n * d.rowH
	}
	if (n+1)*d.rowH > v.offset+d.pageH {
		v.offset = max(0, (n+1)*d.rowH-d.pageH)
	}
}
func (d *desktop) key(k uintptr) bool {
	if d.updates.page != nil {
		switch k {
		case 27:
			d.dismissUpdatePage()
		case 13:
			if d.updates.installed {
				d.dismissUpdatePage()
			} else {
				d.closeWithUpdate(true)
			}
		case 38, 40, 33, 34:
			if len(d.scrolls) > 0 {
				s := d.scrolls[0]
				amount := s.speed
				if k == 33 || k == 34 {
					amount = s.b.h
				}
				if k == 38 || k == 33 {
					amount = -amount
				}
				*s.offset = max(0, min(s.limit, *s.offset+amount))
			}
		}
		d.invalidate()
		return true
	}
	if m := d.menu; m != nil {
		switch k {
		case 0x1b:
			d.menu = nil
		case 13:
			d.menu = nil
			m.choose(m.options[m.index].key)
		case 38, 40:
			if k == 38 {
				m.index = max(0, m.index-1)
			} else {
				m.index = min(len(m.options)-1, m.index+1)
			}
			m.offset = max(0, min(m.index*34, max(m.offset, (m.index+1)*34-m.b.h+10)))
		}
		d.invalidate()
		return true
	}
	ctrl := u("GetKeyState", 17)&0x8000 != 0
	if d.picker != nil {
		return d.ingredientKey(k, ctrl)
	}
	if k == 'I' && ctrl && d.tab == 1 {
		d.openIngredients()
		return true
	}
	if k == 'K' && ctrl && d.tab < 2 {
		if d.finish(true) {
			d.request = "query"
			d.invalidate()
		}
		return true
	}
	if d.active != nil {
		f := d.active
		if k == 'A' && ctrl {
			u("SendMessageW", d.edit, 0xb1, 0, ^uintptr(0))
			return true
		}
		if k == 27 {
			d.finish(false)
			return true
		}
		if k == 9 {
			for j, field := range d.inputs {
				if field.key == f.key {
					step := 1
					if u("GetKeyState", 16)&0x8000 != 0 {
						step = -1
					}
					next := d.inputs[(j+len(d.inputs)+step)%len(d.inputs)]
					if d.finish(true) {
						d.focus(next)
					}
					break
				}
			}
			return true
		}
		if k == 13 {
			if d.finish(true) {
				if d.tab >= 2 {
					d.applyDraft()
				} else if f.key == "price" {
					d.request = "price"
				}
			}
			return true
		}
		if d.tab >= 2 || k != 38 && k != 40 || f.key != "price" && f.key != "query" {
			return false
		}
		if !d.finish(true) {
			return true
		}
	}
	if k == 27 {
		if d.licenses {
			d.licenses = false
		} else if d.tab < 2 {
			if len(d.history) > 0 {
				d.back()
			} else {
				d.v().query = ""
				d.resetList()
			}
		}
		d.invalidate()
		return true
	}
	if d.tab < 2 && len(d.rows) > 0 {
		n := d.selected()
		switch k {
		case 38:
			n--
		case 40:
			n++
		case 33:
			n -= max(1, d.pageH/d.rowH)
		case 34:
			n += max(1, d.pageH/d.rowH)
		case 36:
			n = 0
		case 35:
			n = len(d.rows) - 1
		default:
			return false
		}
		d.selectID(d.rows[max(0, min(n, len(d.rows)-1))].ID)
		d.reveal()
		if d.editing {
			d.v().detailOffset = 0
			d.request = "price"
		}
		d.invalidate()
		return true
	}
	return false
}
