package main

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unsafe"
)

func (d *desktop) polygon(col shade, points ...int) {
	pts := make([]point, len(points)/2)
	for i := range pts {
		pts[i] = point{int32(d.scale(points[i*2])), int32(d.scale(points[i*2+1]))}
	}
	g("SetDCBrushColor", d.dc, col.rgb())
	g("SetDCPenColor", d.dc, col.rgb())
	g("Polygon", d.dc, uintptr(unsafe.Pointer(&pts[0])), uintptr(len(pts)))
}
func (d *desktop) hero(b box, id string) {
	if !d.visible(b) {
		return
	}
	end := d.crop(b)
	defer end()
	sky, far, near, trees := shade(0xd0ebe5), shade(0xacd5c9), shade(0x7db5a8), shade(0x498c7c)
	if d.p == night {
		sky, far, near, trees = 0x203e49, 0x325861, 0x28505a, 0x12353b
	}
	x, r, y, h := b.x, b.right(), b.bottom(), b.h
	d.shape(box{x, b.y, b.w, b.h + 20}, 13, sky, sky)
	sun := min(34, h*34/100)
	d.shape(box{x + b.w*3/4, b.y + 11, sun, sun}, sun/2, 0xffedb0, 0xffedb0)
	d.polygon(far, x, y, x, y-h/2, x+b.w/6, y-h*84/100, x+b.w/2, y-h/3, r-b.w/4, y-h*81/100, r, y-h/3, r, y)
	d.polygon(near, x, y, x, y-h*65/100, x+b.w/4, y-h/3, x+b.w/2, y-h*57/100, r-b.w/3, y-h/3, r, y-h*61/100, r, y)
	for i := 0; i < 27; i++ {
		px := x + b.w*i/26
		ht := h*(16+(i*19)%23)/100 + absInt(13-i)*h/62
		d.polygon(trees, px-ht/4, y, px-ht/9, y-ht/2, px-ht/6, y-ht/2, px, y-ht, px+ht/6, y-ht/2, px+ht/9, y-ht/2, px+ht/4, y)
	}
	d.polygon(trees, x, y, x, y-h/5, x+b.w/2, y-3, r, y-h/6, r, y)
	n := h * 78 / 100
	d.art(box{x + (b.w-n)/2, b.y + (h-n)/2, n, n}, id)
}
func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
func (d *desktop) priceField(b box, i Listing) {
	d.shape(b, 10, d.p.soft, d.p.soft)
	d.write(box{b.x + 10, b.y, b.w - 169, b.h}, "Цена за 1 шт.", 13, 600, d.p.ink, alignL)
	val := ""
	if i.Custom {
		val = editNumber(d.st.Config.Prices[i.ID])
	} else if i.Known && !math.IsInf(i.Min, 0) {
		val = editNumber(i.Min)
	}
	d.field(box{b.right() - 152, b.y + 9, 106, 35}, "price", val, "Минимум", "", func(s string) error {
		n, err := inputNumber(s, 0, maxInputValue)
		if err != nil {
			return err
		}
		if i.Custom && n == d.st.Config.Prices[i.ID] || !i.Custom && i.Known && n == i.Min {
			return nil
		}
		x := copyConfig(d.st.Config)
		x.Prices[i.ID] = n
		if !d.commit(x) {
			return fmt.Errorf("Не удалось сохранить цену")
		}
		d.reveal()
		return nil
	}, nil)
	d.iconButton(box{b.right() - 41, b.y + 9, 34, 35}, icoReset, "Вернуть расчётную цену", i.Custom, func() {
		if i.Custom {
			x := copyConfig(d.st.Config)
			delete(x.Prices, i.ID)
			if d.commit(x) {
				d.notify("Расчётная цена восстановлена", false)
			}
		}
		d.request = "price"
	})
}
func (d *desktop) pair(x, y, w int, k, s string, em bool) int {
	fg, weight := d.p.ink, 500
	if em {
		fg = d.p.green
		weight = 600
	}
	valW := min(w*5/9, d.measure(s, 13, weight)+5)
	d.write(box{x, y, w - valW - 4, 26}, k, 13, 400, d.p.muted, alignL)
	d.write(box{x + w - valW, y, valW, 26}, s, 13, weight, fg, alignR)
	return y + 26
}
func (d *desktop) details(b box) {
	d.card(b)
	v := d.v()
	i, ok := d.index[v.id]
	if !ok {
		d.write(b.dx(10), "Выберите позицию", 15, 500, d.p.muted, alignC)
		return
	}
	info, err := d.app.detail(i.ID, v.minimum, v.ProductionFilter)
	if err != nil {
		d.wrap(b.x+18, b.y+20, b.w-36, err.Error(), 14, d.p.red)
		return
	}
	pane := b.pad(1)
	end := d.crop(pane)
	x, y, w := b.x+17, pane.y-v.detailOffset, b.w-37
	heroH := 94
	if d.H < 800 || d.editing {
		heroH = 65
	}
	d.hero(box{pane.x, y, pane.w, heroH}, i.ID)
	if len(d.history) > 0 {
		d.button(box{x, y + 12, 87, 32}, icoBack, "Назад", false, "Назад · Esc", d.back)
	}
	pin := box{x + w - 32, y + 12, 33, 33}
	d.shape(pin, 9, d.p.card, d.p.card)
	d.star(pin, i.ID)
	y += heroH + 10
	if d.measure(i.Name, 20, 700) > w {
		y += d.wrap(x, y, w, i.Name, 18, d.p.ink)
	} else {
		d.write(box{x, y, w, 28}, i.Name, 20, 700, d.p.ink, alignL)
		y += 28
	}
	englishW := w - 40
	if slices.ContainsFunc(d.ingredients, func(c choice) bool { return c.key == i.ID }) {
		label := "Где используется"
		linkW := d.measure(label, 14, 600) + 40
		if d.measure(i.English, 12, 400) > englishW-linkW-5 {
			linkW, label = 28, ""
		}
		link := box{x + englishW - linkW, y - 3, linkW, 27}
		if d.hot(link) {
			d.shape(link, 6, d.p.soft, d.p.soft)
		}
		d.buttonText(link, icoFilter, label, d.p.green)
		d.hit(link, "Где используется · "+i.Name, func() { d.showUses(i.ID) })
		englishW -= linkW + 5
	}
	d.small(box{x, y, englishW, 21}, i.English)
	d.iconButton(box{x + w - 30, y - 4, 30, 27}, icoCopy, "Скопировать ID · "+i.ID, false, func() { d.copyText(i.ID) })
	y += 27
	if d.editing {
		d.priceField(box{x, y, w, 53}, i)
		y += 57
		s := "Минимум"
		if i.Custom {
			s = "Своя цена"
		}
		d.small(box{x + 3, y, w, 19}, s+"  ·  Enter сохранить, ↑ ↓ перейти")
		y += 25
	} else if i.Custom {
		d.write(box{x, y, w, 22}, "Своя цена за единицу", 13, 600, d.p.green, alignL)
		y += 24
	}
	qtyText := strconv.FormatUint(uint64(v.qty), 10)
	qtyWidth := min(max(64, d.measure(qtyText, 14, 400)+22), max(64, w-160))
	d.strong(box{x, y, w - qtyWidth - 60, 34}, "Количество, шт.")
	d.iconButton(box{x + w - qtyWidth - 62, y, 30, 34}, icoMinus, "Уменьшить", false, func() {
		if v.qty > 1 {
			v.qty--
		}
	})
	d.field(box{x + w - qtyWidth - 31, y, qtyWidth, 34}, "qty", qtyText, "Количество", "", func(s string) error {
		n, e := inputQuantity(s)
		if e != nil {
			return e
		}
		v.qty = n
		return nil
	}, func(s string) {
		if n, e := inputQuantity(s); e == nil {
			v.qty = n
		}
	})
	d.iconButton(box{x + w - 30, y, 30, 34}, icoAdd, "Увеличить", false, func() {
		if v.qty < maxInputValue {
			v.qty++
		}
	})
	y += 45
	craft := len(info.Choices) > 0
	for n, label := range []string{"Минимум", "Рекомендуемая"} {
		col, bg, price := d.p.gold, d.p.cream, i.Min
		if n == 1 {
			col, bg, price = d.p.green, d.p.soft, i.Rec
		}
		edge := bg
		if craft && v.minimum == (n == 0) {
			edge = col
		}
		r := box{x + n*((w+10)/2), y, (w - 10) / 2, 66}
		d.shape(r, 10, bg, edge)
		d.write(box{r.x + 11, y + 7, r.w - 15, 19}, label, 12, 600, col, alignL)
		s := "—"
		if i.Known {
			s = money(price * float64(v.qty))
		}
		size := 23
		if d.measure(s, size, 700) > r.w-20 {
			size = 16
		}
		d.write(box{r.x + 11, y + 24, r.w - 15, 36}, s, size, 700, col, alignL)
		if craft {
			d.hit(r, label+" · "+s+" · показать состав", func() { v.minimum = n == 0; v.route = "" })
		}
	}
	y += 80
	if craft {
		y = d.batchView(info, x, y, w)
	} else if !i.Known {
		y += d.wrap(x, y, w, "Задайте цену за единицу в редакторе цен.", 14, d.p.muted)
	} else if !i.Custom {
		d.line(x, y, w)
		y += 8
		d.strong(box{x, y, w, 28}, "Состав цены за 1 шт.")
		y += 30
		sum := 0.0
		for _, l := range info.Lines {
			if l.Tag != "access" && l.Cost != 0 {
				y = d.pair(x, y, w, l.Name, number(l.Cost), false)
				sum += l.Cost
			}
		}
		if i.Min-sum > 1e-8 {
			y = d.pair(x, y, w, "Округление вверх", "+"+number(i.Min-sum), false)
		}
		y = d.pair(x, y, w, "Минимум", money(i.Min), false)
		for _, l := range info.Lines {
			if l.Tag == "access" {
				y = d.pair(x, y, w, l.Name, "+"+number(l.Cost), false)
			}
		}
		if m := d.st.Config.Rates["markup"]; m > 0 {
			y = d.pair(x, y, w, "Наценка", number(m)+" %", false)
		}
		y = d.pair(x, y, w, "Рекомендуемая", money(i.Rec), true) + 9
		note := info.Explanation
		if note == "" {
			note = info.Note
		}
		if i.Min == 0 {
			reason := "Расходы равны нулю при текущих параметрах. Проверьте «Цену труда» и «Перенос единицы»."
			switch i.Mode {
			case "pick":
				reason = "По текущим ставкам сбор и перенос дают нулевую себестоимость. Укажите цену в полях «Сбор одного растения» и/или «Перенос единицы»."
			case "fish":
				reason = "Улов даёт нулевую себестоимость. Измените ставку «Единица рыбного филе»."
			case "side":
				reason = "Это попутный ресурс. Чтобы учесть дополнительные расходы на его сбор, измените ставку «Перенос единицы»."
			}
			note = reason + " Ставки находятся в «Параметры игры → Экономика». Можно также задать свою цену в редакторе цен. " + note
		} else if math.IsInf(i.Min, 1) || math.IsInf(i.Rec, 1) {
			note = "∞ означает, что сумма превышает диапазон расчёта. " + note
		}
		y += d.wrap(x, y, w, note, 13, d.p.muted) + 9
	}
	a := info.Stats
	if a.Grams+a.Stack+a.ShelfHours+a.GrowthDays+a.Durability > 0 {
		y += 8
		d.line(x, y, w)
		y += 9
		d.strong(box{x, y, w, 25}, "Свойства на сервере")
		y += 27
		if a.Grams > 0 {
			y = d.pair(x, y, w, "Масса за 1 шт.", number(a.Grams/1000)+" кг", false)
		}
		if a.Stack > 0 {
			y = d.pair(x, y, w, "Размер стопки", number(a.Stack)+" шт.", false)
		}
		if a.GrowthDays > 0 {
			y = d.pair(x, y, w, "Созревание", decimal(a.GrowthDays*24, 2)+" ч", false)
		}
		if a.ShelfHours > 0 {
			y = d.pair(x, y, w, "Срок хранения", decimal(a.ShelfHours, 2)+" ч", false)
		}
		if a.Durability > 0 {
			y = d.pair(x, y, w, "Исходная прочность", number(a.Durability), false)
			y = d.pair(x, y, w, "Штраф за ремонт", number(d.st.Config.Server.ToolRepairPenalty*100)+" %", false)
		}
	}
	y += 11
	d.button(box{x, y, w, 36}, icoTune, "Параметры игры", false, "", func() { d.navigate(2) })
	end()
	d.scroll(pane, &v.detailOffset, y+54-pane.y+v.detailOffset, 92)
}
func (d *desktop) batchView(info Detail, x, y, w int) int {
	v := d.v()
	kind := "Рекомендуемая"
	if v.minimum {
		kind = "Минимальная"
	}
	d.line(x, y, w)
	y += 6
	d.strong(box{x, y, 90, 30}, "Рецепт")
	d.write(box{x + 90, y, w - 90, 30}, kind+" цена", 12, 400, d.p.muted, alignR)
	y += 32
	b := info.Choices[0]
	if len(info.Choices) > 1 {
		var opts []choice
		for n, batch := range info.Choices {
			tag := ""
			if n == 0 {
				tag = "★ "
			}
			opts = append(opts, choice{batch.ID, tag + batch.Station + " · " + money(up(batch.Rec)) + " · " + batch.ID})
			if v.route == batch.ID {
				b = batch
			}
		}
		d.dropdown(box{x, y, w, 35}, opts, b.ID, func(id string) { v.route = id })
		y += 43
	}
	runs := math.Ceil(float64(v.qty) / b.Yield)
	produced := runs * b.Yield
	y = d.pair(x, y, w, b.Station, number(b.Yield)+" шт. за цикл", false)
	req := "Без специальности"
	if b.Skill != "" {
		req = professions[b.Profession] + " · " + specialties[b.Skill] + " · ур. " + strconv.Itoa(b.Level)
	}
	y += d.wrap(x, y+1, w, req, 13, d.p.muted) + 6
	if b.Expensive {
		d.write(box{x, y, w, 20}, "Дорогой вариант рецепта", 13, 600, d.p.green, alignL)
		y += 23
	}
	d.shape(box{x, y, w, 29}, 7, d.p.tint, d.p.tint)
	d.write(box{x + 7, y, w - 14, 29}, fmt.Sprintf("Циклов  %s    ·    %s ккал    ·    %s мин", number(runs), number(b.Calories*runs), number(b.Minutes*runs)), 12, 500, d.p.muted, alignL)
	y += 38
	d.strong(box{x, y, w - 105, 24}, "Ингредиенты")
	d.write(box{x + w - 116, y, 116, 24}, "на "+number(produced)+" шт.", 12, 400, d.p.muted, alignR)
	y += 28
	for _, l := range b.Inputs {
		matched := slices.Contains(v.Ingredients, l.ID)
		var alternatives []string
		if l.Tag != "" {
			for _, id := range v.Ingredients {
				if id != l.ID && slices.Contains(d.st.Groups[l.Tag], id) {
					alternatives = append(alternatives, d.index[id].Name)
				}
			}
		}
		r := box{x - 4, y, w + 8, 50}
		if len(alternatives) > 0 {
			r.h += 21
		}
		if d.hot(r) {
			d.shape(r, 7, d.p.hover, d.p.hover)
		} else if matched || len(alternatives) > 0 {
			d.shape(r, 7, d.p.soft, d.p.soft)
		}
		d.art(box{x, y + 10, 30, 30}, l.ID)
		sum := number(l.Cost * runs)
		costW := min(w/3, d.measure(sum, 13, 600)+8)
		d.write(box{x + 38, y + 3, w - costW - 56, 22}, l.Name, 13, 600, d.p.ink, alignL)
		tag := ""
		if l.Tag != "" {
			tag = l.Tag + " · "
		}
		mathLine := tag + number(l.Qty*runs) + " × " + number(l.UnitPrice) + " мон."
		d.small(box{x + 38, y + 24, w - costW - 56, 21}, mathLine)
		d.write(box{x + w - costW - 16, y, costW, 50}, sum, 13, 600, d.p.ink, alignR)
		d.glyph(box{x + w - 13, y, 16, 50}, icoRight, 11, d.p.green)
		tip := l.Name + "  ·  " + mathLine
		if len(alternatives) > 0 {
			note := "Варианты замены · " + strings.Join(alternatives, ", ")
			d.write(box{x + 38, y + 45, w - 38, 21}, note, 12, 600, d.p.green, alignL)
			tip += "  ·  " + note
		}
		d.line(x, r.bottom()-1, w)
		d.hit(r, tip, func() { d.drill(l.ID); d.reveal() })
		y += r.h
	}
	y += 8
	y = d.pair(x, y, w, "Материалы и топливо", number(b.Materials*runs), false)
	y = d.pair(x, y, w, "Работа", number(b.Work*runs), false)
	if b.Energy == "mechanical" || b.Energy == "electric" {
		name := "Электричество"
		if b.Energy == "mechanical" {
			name = "Механическая энергия"
		}
		y = d.pair(x, y, w, name, number(b.Power*runs), false)
	}
	y = d.pair(x, y, w, "Затраты на все циклы", number(b.Cost*runs), true) + 6
	if len(b.Outputs) > 1 {
		var out []string
		for _, l := range b.Outputs {
			out = append(out, l.Name+" × "+number(l.Qty*runs))
		}
		y += d.wrap(x, y, w, "Выход · "+strings.Join(out, ", "), 13, d.p.muted) + 5
	}
	waste := "Доля расчётных отходов · " + number(d.st.Config.Server.CraftGarbageRatio*100) + " %"
	if len(b.Garbage) > 0 {
		var out []string
		for _, l := range b.Garbage {
			name := d.index[l.ID].Name
			if name == "" {
				name = l.ID
			}
			out = append(out, name+" × "+number(l.Qty*runs))
		}
		waste = "Отходы · " + strings.Join(out, ", ")
	}
	y += d.wrap(x, y, w, waste, 13, d.p.muted) + 10
	bg, fg := d.p.soft, d.p.green
	if v.minimum {
		bg, fg = d.p.cream, d.p.gold
	}
	d.shape(box{x, y, w, 64}, 9, bg, bg)
	d.write(box{x + 10, y + 5, w - 103, 25}, kind+" за 1 шт.", 13, 600, fg, alignL)
	d.write(box{x + w - 108, y + 5, 98, 25}, money(up(b.Rec)), 15, 700, fg, alignR)
	formula := number(b.Cost*runs) + " × " + decimal(100*b.Share, 4) + "% ÷ " + number(produced) + " = " + number(b.Rec)
	d.write(box{x + 10, y + 29, w - 20, 25}, formula, 12, 400, fg, alignL)
	d.hit(box{x, y, w, 64}, formula, nil)
	y += 74
	note := "Учтены полные циклы. Цена за единицу округляется вверх до сотых."
	if info.Custom {
		note = "В каталоге действует своя цена. Здесь показан расчёт производства."
	} else if b.ID != info.Choices[0].ID || v.ProductionFilter.active() {
		note = "Показан выбранный способ производства. В каталоге остаётся цена по самому дешёвому доступному рецепту."
	}
	if !v.minimum && d.st.Config.Rates["markup"] > 0 {
		note += " Наценка на работу и энергию уже включена."
	}
	if b.Cost == 0 {
		note += " Расходы на ингредиенты, работу и энергию равны нулю. Проверьте цены ингредиентов, «Цену труда» и тарифы энергии в «Параметры игры → Экономика»."
	}
	if math.IsInf(b.Cost, 1) || math.IsInf(b.Rec, 1) {
		note += " ∞ означает, что сумма превышает диапазон расчёта."
	}
	return y + d.wrap(x, y, w, note, 13, d.p.muted) + 4
}
