package main

import (
	"fmt"
	"slices"
	"strconv"
)

func (d *desktop) openIngredients() {
	if !d.finish(true) {
		return
	}
	d.picker = d.newIngredientPicker()
	d.request = "ingredient"
	d.toast = ""
	d.invalidate()
}

func (d *desktop) closeIngredients(apply bool) {
	d.finish(true)
	p := d.picker
	d.picker = nil
	d.request = ""
	if apply {
		d.setIngredients(p.Ingredients, p.Any)
	}
	d.invalidate()
}

func (d *desktop) ingredientSummary(b box) {
	v := d.v()
	x := b.x
	if len(v.Ingredients) > 1 {
		mode := "Все"
		if v.Any {
			mode = "Любой"
		}
		d.button(box{x, b.y, 74, b.h}, "", mode, false, "Переключить между всеми и любым из выбранных", func() {
			d.setIngredients(v.Ingredients, !v.Any)
		})
		x += 82
	}
	end := b.right() - 112
	for n, id := range v.Ingredients {
		name := d.index[id].Name
		free := end - x
		if n+1 < len(v.Ingredients) {
			free -= 60
		}
		w := min(225, d.measure(name, 13, 600)+60)
		if n > 0 && w > free {
			d.button(box{x, b.y, 52, b.h}, "", "+"+strconv.Itoa(len(v.Ingredients)-n), false, "Показать все ингредиенты", d.openIngredients)
			break
		}
		r := box{x, b.y, min(w, free), b.h}
		d.shape(r, 8, d.p.soft, d.p.soft)
		d.art(box{x + 6, b.y + 4, 22, 22}, id)
		d.write(box{x + 32, b.y, r.w - 58, r.h}, name, 13, 600, d.p.green, alignL)
		d.hit(r, name, d.openIngredients)
		d.iconButton(box{r.right() - 27, b.y + 2, 26, 26}, icoClose, "Убрать · "+name, true, func() {
			d.setIngredients(slices.Delete(slices.Clone(v.Ingredients), n, n+1), v.Any)
		})
		x = r.right() + 8
	}
	d.button(box{b.right() - 104, b.y, 104, b.h}, icoReset, "Сбросить", false, "Сбросить ингредиенты", func() {
		d.setIngredients(nil, false)
	})
}

func (d *desktop) ingredientPage(title, body box) {
	d.write(title, "Ингредиенты рецепта", 26, 700, d.p.ink, alignL)
	d.write(title, "Учитываются прямые ингредиенты и топливо", 14, 400, d.p.muted, alignR)
	w := min(420, max(315, body.w*29/100))
	d.ingredientGrid(box{body.x, body.y, body.w - w - 14, body.h})
	d.ingredientSelection(box{body.right() - w, body.y, w, body.h})
}

func (d *desktop) ingredientGrid(b box) {
	d.card(b)
	p := d.picker
	x, y := b.x+14, b.y+14
	searchW := b.w - 311
	if b.w < 510 {
		searchW = b.w - 28
	}
	d.searchBox(box{x, y, searchW, 38}, "ingredient", p.query, "Название или ID ингредиента", func(s string) {
		p.query = s
		p.search(d.model)
	})
	x += searchW + 14
	if b.w < 510 {
		x, y = b.x+14, y+46
	}
	for n, label := range []string{"Все", "Ресурсы", "Предметы"} {
		w := []int{56, 90, 103}[n]
		d.button(box{x, y, w, 38}, "", label, p.kind == n, "Показать · "+label, func() {
			p.kind = n
			p.search(d.model)
			d.request = "ingredient"
		})
		x += w + 10
	}
	y += 52
	d.line(b.x+1, y, b.w-2)
	pane := box{b.x + 7, y + 6, b.w - 10, b.bottom() - y - 46}
	p.columns = max(1, (pane.w-10)/300)
	p.pageH = pane.h
	w := (pane.w - 10) / p.columns
	end := d.crop(pane)
	if len(p.rows) == 0 {
		d.write(pane, "Ингредиенты не найдены", 17, 600, d.p.muted, alignC)
	}
	for n := p.offset / ingredientRowH * p.columns; n < len(p.rows); n++ {
		top := pane.y + n/p.columns*ingredientRowH - p.offset
		if top >= pane.bottom() {
			break
		}
		r := box{pane.x + n%p.columns*w + 2, top + 2, w - 4, ingredientRowH - 4}
		i := d.index[p.rows[n]]
		selected := slices.Contains(p.Ingredients, i.ID)
		bg, edge, fg := d.p.card, d.p.card, d.p.ink
		if selected {
			bg, edge, fg = d.p.soft, d.p.soft, d.p.green
		} else if d.hot(r) || n == p.cursor {
			bg, edge = d.p.hover, d.p.hover
		}
		if n == p.cursor || d.hot(r) {
			edge = d.p.green
		}
		d.shape(r, 8, bg, edge)
		check := box{r.x + 11, r.y + 19, 18, 18}
		if selected {
			d.shape(check, 4, brand, brand)
			d.glyph(check, icoCheck, 12, white)
		} else {
			d.shape(check, 4, d.p.card, d.p.bar)
		}
		d.art(box{r.x + 40, r.y + 11, 34, 34}, i.ID)
		d.write(box{r.x + 84, r.y + 6, r.w - 94, 23}, i.Name, 14, 600, fg, alignL)
		d.small(box{r.x + 84, r.y + 29, r.w - 94, 20}, i.English)
		d.hit(r, i.Name+" · "+i.ID+" · "+i.Category, func() {
			p.cursor = -1
			p.toggle(d.model, i.ID)
			d.request = "ingredient"
		})
	}
	end()
	d.scroll(pane, &p.offset, (len(p.rows)+p.columns-1)/p.columns*ingredientRowH, ingredientRowH*2)
	d.line(b.x+1, pane.bottom(), b.w-2)
	footer := box{b.x + 16, pane.bottom(), b.w - 32, 38}
	d.small(footer, fmt.Sprintf("Показано %d из %d", len(p.rows), len(d.ingredients)))
	if b.w >= 540 {
		d.write(footer, "Ctrl+K   Поиск      ↑ ↓ ← →   Выбор      Enter   Отметить", 12, 400, d.p.muted, alignR)
	}
}

func (d *desktop) ingredientSelection(b box) {
	p := d.picker
	d.card(b)
	x, w, y := b.x+16, b.w-32, b.y+14
	d.write(box{x, y, w - 114, 34}, fmt.Sprintf("Выбрано  ·  %d", len(p.Ingredients)), 17, 600, d.p.ink, alignL)
	if len(p.Ingredients) > 0 {
		d.button(box{x + w - 108, y, 108, 34}, icoReset, "Сбросить", false, "Снять все отметки", func() {
			p.Ingredients = nil
			p.Any = false
			p.selectedOffset = 0
			p.count(d.model)
		})
	}
	y += 46
	d.line(b.x+1, y, b.w-2)
	pane := box{b.x + 7, y + 6, b.w - 10, b.bottom() - y - 226}
	p.selectionH = pane.h
	p.selectedOffset = min(p.selectedOffset, max(0, len(p.Ingredients)*selectedRowH-pane.h))
	end := d.crop(pane)
	if len(p.Ingredients) == 0 {
		d.write(pane, "Отметьте ингредиенты слева", 14, 400, d.p.muted, alignC)
	}
	for n, id := range p.Ingredients {
		r := box{pane.x, pane.y + n*selectedRowH - p.selectedOffset, pane.w - 10, selectedRowH}
		if !d.visible(r) {
			continue
		}
		if d.hot(r) {
			d.shape(r, 8, d.p.hover, d.p.hover)
		}
		d.art(box{r.x + 9, r.y + 8, 28, 28}, id)
		d.strong(box{r.x + 46, r.y, r.w - 82, r.h}, d.index[id].Name)
		d.glyph(box{r.right() - 31, r.y, 28, r.h}, icoClose, 14, d.p.muted)
		d.hit(r, "Убрать · "+d.index[id].Name, func() { p.toggle(d.model, id) })
	}
	end()
	d.scroll(pane, &p.selectedOffset, len(p.Ingredients)*selectedRowH, 2*selectedRowH)
	y = pane.bottom() + 6
	d.line(b.x+1, y, b.w-2)
	y += 14
	for n, label := range []string{"Все сразу", "Хотя бы один"} {
		anyMatch := n == 1
		d.button(box{x + n*(w+8)/2, y, (w - 8) / 2, 36}, "", label, p.Any == anyMatch, label, func() {
			p.Any = anyMatch
			p.count(d.model)
		})
	}
	note := "В одном рецепте нужны все выбранные ингредиенты."
	if p.Any {
		note = "Достаточно одного из выбранных ингредиентов."
	}
	d.wrap(x, y+45, w, note, 13, d.p.muted)
	y += 91
	fg := d.p.green
	if p.preview == 0 {
		fg = d.p.red
	}
	d.write(box{x, y, w, 25}, "Найдено предметов", 14, 600, fg, alignL)
	d.write(box{x, y, w, 25}, strconv.Itoa(p.preview), 17, 700, fg, alignR)
	d.small(box{x, y + 25, w, 18}, "С учётом поиска и других фильтров")
	y = b.bottom() - 56
	d.button(box{x, y, 98, 40}, "", "Отмена", false, "Отменить выбор · Esc", func() { d.closeIngredients(false) })
	d.button(box{x + 108, y, w - 108, 40}, icoCheck, "Применить", true, "Применить · Ctrl+Enter", func() { d.closeIngredients(true) })
}

func (d *desktop) ingredientKey(k uintptr, ctrl bool) bool {
	p := d.picker
	switch {
	case k == 27:
		d.closeIngredients(false)
	case k == 13 && (ctrl || d.active == nil && p.cursor < 0):
		d.closeIngredients(true)
	case ctrl && k == 'K':
		d.finish(true)
		d.request = "ingredient"
	case ctrl && k == 'A' && d.active != nil:
		u("SendMessageW", d.edit, 0xb1, 0, ^uintptr(0))
	case k == 13 || k == 32 && d.active == nil && p.cursor >= 0:
		if len(p.rows) > 0 {
			p.toggle(d.model, p.rows[max(0, p.cursor)])
			if d.active != nil {
				u("SendMessageW", d.edit, 0xb1, 0, ^uintptr(0))
			}
		}
	case k == 9 && d.active == nil:
		d.request = "ingredient"
	case k == 9 || k == 38 || k == 40 || k == 33 || k == 34 || d.active == nil && k >= 35 && k <= 39:
		d.finish(true)
		if len(p.rows) == 0 {
			return true
		}
		cols := max(1, p.columns)
		page := max(1, p.pageH/ingredientRowH) * cols
		if k == 35 {
			p.cursor = len(p.rows) - 1
		} else if k == 36 {
			p.cursor = 0
		} else if p.cursor < 0 {
			p.cursor = min(len(p.rows)-1, (p.offset+ingredientRowH-1)/ingredientRowH*cols)
		} else {
			p.cursor += map[uintptr]int{33: -page, 34: page, 37: -1, 38: -cols, 39: 1, 40: cols}[k]
			p.cursor = max(0, min(p.cursor, len(p.rows)-1))
		}
		top := p.cursor / cols * ingredientRowH
		p.offset = min(top, max(p.offset, top+ingredientRowH-p.pageH))
	default:
		return false
	}
	d.invalidate()
	return true
}
