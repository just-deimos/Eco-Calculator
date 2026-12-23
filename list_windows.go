package main

import (
	"fmt"
	"strconv"
	"strings"
)

var tabTitles = []string{"Ресурсы", "Предметы", "Параметры игры", "Настройки приложения"}

func (d *desktop) draw() {
	d.hits = d.hits[:0]
	d.scrolls = d.scrolls[:0]
	d.inputs = d.inputs[:0]
	d.fill(d.clip, d.p.bg)
	if d.updates.page != nil {
		d.drawUpdatePage()
		d.drawUpdateToast()
		return
	}
	margin := max(16, (d.W-1920)/2)
	if d.W >= 1340 {
		margin = max(margin, 24)
	}
	w := d.W - 2*margin
	h := 70
	if d.H < 760 {
		h = 58
	}
	d.fill(box{0, 0, d.W, h}, d.p.card)
	d.line(0, h-1, d.W)
	u("DrawIconEx", d.dc, uintptr(d.scale(margin)), uintptr(d.scale(h/2-18)), d.icon, uintptr(d.scale(36)), uintptr(d.scale(36)), 0, 0, 3)
	d.write(box{margin + 45, 0, 170, h}, "Eco Calculator", 20, 700, d.p.ink, alignL)
	labels := tabTitles
	widths := []int{118, 123, 173, 215}
	if d.W < 960 {
		labels = []string{"Ресурсы", "Предметы", "Параметры", "Приложение"}
		widths = []int{106, 110, 124, 142}
	}
	x := max(margin+202, (d.W-widths[0]-widths[1]-widths[2]-widths[3]-18)/2)
	if x+widths[0]+widths[1]+widths[2]+widths[3]+18 > d.W-margin {
		x = margin
		d.fill(box{0, 0, margin + 215, h - 1}, d.p.card)
	}
	for i, name := range labels {
		b := box{x, (h - 40) / 2, widths[i], 40}
		fg := d.p.muted
		if i == d.tab {
			fg = white
			d.shape(b, 10, brand, brand)
		} else if d.hot(b) {
			d.shape(b, 9, d.p.hover, d.p.hover)
			fg = d.p.green
		}
		d.buttonText(b, []string{icoBox, icoList, icoTune, icoSettings}[i], name, fg)
		d.hit(b, "", func() { d.navigate(i) })
		x += widths[i] + 6
	}
	if margin+w-x > 193 {
		s := "Сохранено локально"
		ic := icoSave
		if d.dirty() {
			s = "Есть изменения"
			ic = icoEdit
		}
		d.buttonText(box{margin + w - 193, 0, 193, h}, ic, s, d.p.green)
	}
	titleH := 80
	if d.H < 760 {
		titleH = 64
	}
	title := box{margin, h, w, titleH}
	body := box{margin, h + titleH, w, d.H - h - titleH - 16}
	if d.picker != nil {
		d.ingredientPage(title, body)
	} else if d.tab < 2 {
		d.catalog(title, body)
	} else {
		d.settings(title, body)
	}
	if d.menu != nil {
		d.drawMenu()
	}
	if d.toast != "" {
		width := min(d.W-44, d.measure(d.toast, 14, 500)+40)
		b := box{(d.W - width) / 2, d.H - 68, width, 45}
		col := shade(0x125847)
		if d.failure {
			col = 0x9c4337
		}
		d.shape(b, 11, col, col)
		d.write(b.dx(12), d.toast, 14, 500, white, alignC)
	} else if t := d.target(d.mx, d.my); t != nil && d.showTip && t.tip != "" && d.menu == nil && d.drag == nil {
		w := min(d.W-28, d.measure(t.tip, 13, 400)+24)
		b := box{min(d.mx+12, d.W-w-12), min(d.H-38, d.my+22), w, 32}
		d.shape(b, 7, 0x263e42, 0x58726d)
		d.write(b.dx(8), t.tip, 13, 400, white, alignC)
	}
	d.drawUpdateToast()
	if d.request != "" {
		for _, f := range d.inputs {
			if d.request == f.key {
				d.focus(f)
				break
			}
		}
		d.request = ""
	}
}
func (d *desktop) catalog(title, body box) {
	v := d.v()
	heading := "Базовые ресурсы"
	if d.tab == 1 {
		heading = "Предметы"
	}
	tw := d.measure(heading, 26, 700)
	d.write(box{title.x, title.y, tw + 3, title.h}, heading, 26, 700, d.p.ink, alignL)
	badge := box{title.x + tw + 13, title.y + title.h/2 - 12, 54, 24}
	d.shape(badge, 12, d.p.soft, d.p.soft)
	d.write(badge, strconv.Itoa(d.total), 13, 600, d.p.green, alignC)
	end, y := title.right(), title.y+title.h/2-20
	d.button(box{end - 139, y, 139, 40}, icoExport, "Экспорт CSV", false, "Сохранить отфильтрованный список рядом с EXE", d.export)
	ew := 155
	editLabel := "Редактор цен"
	if d.W < 850 {
		ew = 40
		editLabel = ""
	}
	end -= 149 + ew
	d.button(box{end, y, ew, 40}, icoEdit, editLabel, d.editing, "Включить или выключить редактор цен", func() {
		d.editing = !d.editing
		v.detailOffset = 0
		if d.editing {
			d.request = "price"
		}
	})
	if d.tab == 1 {
		d.toggle(box{end - 211, y, 201, 40}, "Дробление на станке", d.st.Config.Crush, func() {
			x := copyConfig(d.st.Config)
			x.Crush = !x.Crush
			d.commit(x)
		})
	}
	gap := 14
	side := max(310, min(470, body.w*28/100))
	if body.w < 930 {
		side = max(250, body.w/3)
	}
	right := box{body.right() - side, body.y, side, body.h}
	main := box{body.x, body.y, body.w - side - gap, body.h}
	wide := d.W >= 1340
	if wide {
		left := box{main.x, main.y, min(285, max(232, d.W*17/100)), main.h}
		main.x = left.right() + gap
		main.w -= left.w + gap
		d.filterPanel(left)
	} else if d.tab == 1 {
		top := box{main.x, main.y, main.w, 56}
		d.card(top)
		fw := (top.w - 74) / 2
		d.professionPicker(box{top.x + 12, top.y + 10, fw, 36})
		opts := []choice{{"", "Все верстаки"}}
		for _, c := range d.stationOptions {
			opts = append(opts, choice{c.key, fmt.Sprintf("%s · %d", c.label, d.stations[c.key])})
		}
		d.dropdown(box{top.x + 22 + fw, top.y + 10, fw, 36}, opts, v.Station, func(s string) { v.Station = s; d.resetList() })
		d.iconButton(box{top.right() - 46, top.y + 10, 36, 36}, icoReset, "Сбросить профессию и верстак", false, d.clearProduction)
		main.y += 66
		main.h -= 66
	}
	d.list(main, wide)
	d.details(right)
}
func (d *desktop) clearProduction() {
	v := d.v()
	v.Profession, v.Station = "", ""
	v.stationQuery = ""
	v.filterOffset = 0
	d.resetList()
}
func (d *desktop) professionPicker(b box) {
	opts := []choice{{"", "Все профессии"}, {"none", "Без специальности"}}
	opts = append(opts, options(professions)...)
	for _, c := range options(specialties) {
		opts = append(opts, choice{c.key, "↳  " + c.label})
	}
	v := d.v()
	d.dropdown(b, opts, v.Profession, func(s string) {
		v.Profession = s
		v.stationQuery = ""
		v.filterOffset = 0
		d.resetList()
	})
}
func (d *desktop) filterPanel(b box) {
	d.card(b)
	v := d.v()
	x, w, y := b.x+14, b.w-28, b.y+12
	head := "Категории"
	clear := func() { v.query = ""; v.category = ""; v.favorites = false; v.filterOffset = 0; d.resetList() }
	if d.tab == 1 {
		head = "Производство"
		clear = d.clearProduction
	}
	d.glyph(box{x, y, 20, 30}, icoFilter, 16, d.p.green)
	d.write(box{x + 27, y, w - 56, 30}, head, 16, 600, d.p.ink, alignL)
	tip := "Сбросить фильтры"
	if d.tab == 1 {
		tip = "Сбросить профессию и верстак"
	}
	d.iconButton(box{x + w - 28, y, 30, 30}, icoReset, tip, false, clear)
	y += 42
	d.line(b.x+1, y, b.w-2)
	y += 10
	if d.tab == 1 {
		d.small(box{x, y, w, 20}, "Профессия или специальность")
		y += 25
		d.professionPicker(box{x, y, w, 37})
		y += 48
		d.small(box{x, y, w, 20}, "Верстаки и станки")
		y += 25
		d.searchBox(box{x, y, w, 36}, "station", v.stationQuery, "Найти верстак", func(s string) { v.stationQuery = s; v.filterOffset = 0 })
		y += 46
	}
	names := d.categories
	all := "Все ресурсы"
	current := v.category
	if d.tab == 1 {
		names = d.stationOptions
		all = "Все верстаки"
		current = v.Station
	}
	pick := func(id string) {
		if d.tab == 1 {
			v.Station = id
		} else {
			v.category = id
		}
		d.resetList()
	}
	draw := func(r box, text, id, art string, n int) {
		if !d.visible(r) {
			return
		}
		fg := d.p.ink
		if current == id {
			d.shape(r, 8, d.p.soft, d.p.soft)
			fg = d.p.green
		} else if d.hot(r) {
			d.shape(r, 8, d.p.hover, d.p.hover)
		}
		if art != "" {
			d.art(box{r.x + 7, r.y + (r.h-26)/2, 26, 26}, art)
		} else {
			d.glyph(box{r.x + 8, r.y, 24, r.h}, icoList, 16, fg)
		}
		line := box{r.x + 39, r.y, r.w - 75, r.h}
		if d.measure(text, 13, 500) > line.w {
			for k, c := range text {
				if c == ' ' && d.measure(text[:k], 13, 500) <= line.w && d.measure(text[k+1:], 13, 500) <= line.w {
					d.write(box{line.x, r.y + 2, line.w, 19}, text[:k], 13, 500, fg, alignL)
					d.write(box{line.x, r.y + 20, line.w, 19}, text[k+1:], 13, 500, fg, alignL)
					text = ""
					break
				}
			}
		}
		d.write(line, text, 13, 500, fg, alignL)
		if n > 0 {
			d.write(box{r.right() - 38, r.y, 31, r.h}, strconv.Itoa(n), 12, 400, d.p.muted, alignR)
		}
		tip := ""
		if d.measure(text, 13, 500) > r.w-75 {
			tip = text
		}
		d.hit(r, tip, func() { pick(id) })
	}
	count := 0
	if d.tab == 0 {
		count = d.total
	}
	draw(box{b.x + 8, y, b.w - 16, 40}, all, "", "", count)
	y += 44
	list := box{b.x + 3, y, b.w - 6, b.bottom() - y - 10}
	end := d.crop(list)
	n := 0
	for _, c := range names {
		id := c.key
		icon := id
		count := d.stations[id]
		if d.tab == 1 {
			q := fold(v.stationQuery)
			if q != "" && !strings.Contains(d.matches[id]+"|"+fold(c.label), q) {
				continue
			}
		} else {
			count = d.counts[id]
			icon = ""
			for _, i := range d.st.Rows {
				if i.Base && i.Category == id {
					icon = i.ID
					break
				}
			}
		}
		draw(box{b.x + 8, y + n*43 - v.filterOffset, b.w - 20, 42}, c.label, id, icon, count)
		n++
	}
	if n == 0 {
		d.small(box{x, y, w, 44}, "Верстаки не найдены")
	}
	end()
	d.scroll(list, &v.filterOffset, n*43, 114)
}
func (d *desktop) searchBox(b box, key, value, hint string, live func(string)) {
	r := b
	if value != "" {
		r.w -= 34
	}
	d.field(r, key, value, hint, icoSearch, nil, live)
	if value != "" {
		d.iconButton(box{b.right() - 32, b.y, 32, b.h}, icoClose, "Очистить поиск", false, func() { live(""); d.request = key })
	}
}
func (d *desktop) star(b box, id string) {
	marked := d.st.Config.Stars[id]
	ic, col := icoStar, d.p.bar
	if marked || d.hot(b) {
		ic = icoFav
		col = d.p.gold
	}
	d.glyph(b, ic, 16, col)
	tip := "Добавить в избранное"
	if marked {
		tip = "Убрать из избранного"
	}
	d.hit(b, tip, func() {
		x := copyConfig(d.st.Config)
		if marked {
			delete(x.Stars, id)
		} else {
			x.Stars[id] = true
		}
		d.commit(x)
	})
}
func (d *desktop) list(b box, wide bool) {
	v := d.v()
	d.card(b)
	y := b.y + 13
	right := b.right() - 14
	icon := icoStar
	if v.favorites {
		icon = icoFav
	}
	d.button(box{right - 38, y, 38, 38}, icon, "", v.favorites, "Только избранное", func() { v.favorites = !v.favorites; d.resetList() })
	right -= 48
	if d.tab == 1 || !wide {
		cw := min(220, b.w*31/100)
		if d.tab == 1 {
			cw = min(200, max(122, b.w/4))
		}
		d.dropdown(box{right - cw, y, cw, 38}, append([]choice{{"", "Все категории"}}, d.categories...), v.category, func(s string) { v.category = s; d.resetList() })
		right -= cw + 10
	}
	if d.tab == 1 {
		w, icon := 142, icoFilter
		if b.w < 560 {
			w, icon = 112, ""
		}
		d.button(box{right - w, y, w, 38}, icon, "Ингредиенты", len(v.Ingredients) > 0, "Выбрать ингредиенты · Ctrl+I", d.openIngredients)
		right -= w + 10
	}
	search := box{b.x + 14, y, right - b.x - 14, 38}
	hint := "Поиск по названию или ID  ·  Ctrl+K"
	if search.w < 287 {
		hint = "Предмет или ID"
		if search.w < 155 {
			hint = "Поиск"
		}
	}
	d.searchBox(search, "query", v.query, hint, func(s string) { v.query = s; d.resetList() })
	y += 51
	if len(v.Ingredients) > 0 {
		d.ingredientSummary(box{b.x + 14, y - 2, b.w - 28, 30})
		y += 40
	}
	d.fill(box{b.x + 1, y, b.w - 2, 41}, d.p.tint)
	d.line(b.x+1, y, b.w-2)
	d.line(b.x+1, y+40, b.w-2)
	priceW := min(138, max(95, b.w/7))
	if b.w < 540 {
		priceW = 78
	}
	rec := b.right() - priceW - 24
	low := rec - priceW
	cat := low
	if b.w >= 705 {
		cat -= min(168, b.w*21/100)
	}
	name := b.x + 84
	header := func(x, w int, label, key string, align int) {
		if w <= 0 {
			return
		}
		r := box{x, y, w, 41}
		fg := d.p.muted
		if key == "rec" || d.hot(r) {
			fg = d.p.green
		}
		if v.sortKey == key {
			if v.reverse {
				label += " ↓"
			} else {
				label += " ↑"
			}
		}
		d.write(r, label, 13, 600, fg, align)
		d.hit(r, "Сортировать", func() { v.reverse = v.sortKey == key && !v.reverse; v.sortKey = key; d.resetList() })
	}
	header(b.x+42, cat-b.x-44, tabTitles[d.tab], "name", alignL)
	header(cat, low-cat, "Категория", "category", alignL)
	header(low, priceW-6, "Минимум", "min", alignR)
	header(rec, priceW-5, "Рекоменд.", "rec", alignR)
	y += 41
	pane := box{b.x + 1, y, b.w - 2, b.bottom() - y - 38}
	d.rowH = 66
	if d.H < 775 {
		d.rowH = 57
	}
	d.pageH = pane.h
	end := d.crop(pane)
	if len(d.rows) == 0 {
		d.write(box{pane.x, y + 48, pane.w, 34}, "Ничего не найдено", 18, 600, d.p.ink, alignC)
		d.button(box{pane.x + pane.w/2 - 99, y + 101, 198, 38}, icoReset, "Сбросить фильтры", false, "", func() { *v = catalogView{qty: 1}; d.filter() })
	}
	for j := v.offset / d.rowH; j < len(d.rows); j++ {
		row := d.rows[j]
		top := y + j*d.rowH - v.offset
		if top >= pane.bottom() {
			break
		}
		r := box{pane.x, top, pane.w - 8, d.rowH}
		if row.ID == v.id {
			d.fill(r, d.p.soft)
			d.fill(box{r.x, r.y, 4, r.h}, d.p.green)
		} else if d.hot(r) {
			d.fill(r, d.p.hover)
		}
		d.line(r.x+10, r.bottom()-1, r.w-10)
		tip := ""
		if d.measure(row.Name, 15, 600) > cat-name-10 {
			tip = row.Name + " · " + row.English
		}
		d.hit(r, tip, func() {
			d.selectID(row.ID)
			d.reveal()
			if d.editing {
				v.detailOffset = 0
				d.request = "price"
			}
		})
		d.star(box{b.x + 7, top + 7, 32, r.h - 14}, row.ID)
		mid := top + r.h/2
		d.art(box{b.x + 40, mid - 17, 35, 35}, row.ID)
		d.write(box{name, mid - 23, cat - name - 10, 23}, row.Name, 15, 600, d.p.ink, alignL)
		d.small(box{name, mid + 1, cat - name - 10, 20}, row.English)
		if cat != low {
			badge := box{cat, mid - 12, min(low-cat-4, d.measure(row.Category, 12, 500)+18), 24}
			bg, fg := d.p.sky, d.p.blue
			if len(row.Category)%3 == 0 {
				bg, fg = d.p.cream, d.p.gold
			} else if len(row.Category)%3 == 1 {
				bg, fg = d.p.soft, d.p.green
			}
			d.shape(badge, 7, bg, bg)
			d.write(badge.dx(6), row.Category, 12, 500, fg, alignC)
		}
		amounts := []string{"—", "—"}
		if row.Known {
			amounts = []string{money(row.Min), money(row.Rec)}
		}
		if row.Custom {
			d.glyph(box{rec, mid - 12, 17, 24}, icoEdit, 12, d.p.green)
		}
		d.write(box{low, top, priceW - 6, r.h}, amounts[0], 14, 500, d.p.ink, alignR)
		d.write(box{rec, top, priceW - 5, r.h}, amounts[1], 15, 600, d.p.green, alignR)
		if row.ID == v.id {
			d.glyph(box{b.right() - 25, top, 17, r.h}, icoRight, 11, d.p.green)
		}
	}
	end()
	d.scroll(pane, &v.offset, len(d.rows)*d.rowH, d.rowH*2)
	d.line(b.x+1, pane.bottom(), b.w-2)
	d.small(box{b.x + 18, pane.bottom(), b.w - 140, 37}, fmt.Sprintf("Показано %d из %d", len(d.rows), d.total))
	d.write(box{b.right() - 135, pane.bottom(), 116, 37}, "Цена за 1 шт.", 12, 400, d.p.muted, alignR)
}
