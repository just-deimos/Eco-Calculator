package main

import (
	"fmt"
	"math"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
)

func (d *desktop) updatePreview() {
	p, err := d.app.previewPrices(d.draft)
	if err != nil {
		d.notify(err.Error(), true)
		return
	}
	d.preview = p
}
func (d *desktop) applyDraft() bool {
	if !d.dirty() {
		return true
	}
	if !d.commit(d.draft) {
		return false
	}
	d.draft = copyConfig(d.st.Config)
	d.notify("Параметры сохранены", false)
	return true
}
func (d *desktop) settings(title, b box) {
	d.write(box{title.x, title.y, title.w - 393, title.h}, tabTitles[d.tab], 26, 700, d.p.ink, alignL)
	y := title.y + title.h/2 - 20
	if d.tab == 2 {
		d.button(box{title.right() - 358, y, 209, 40}, icoReset, "Сбросить экономику", false, "Вернуть исходные ставки и режим дробления", func() {
			base := defaults()
			d.draft.Rates = base.Rates
			d.draft.LaborKcal = base.LaborKcal
			d.draft.Crush = base.Crush
			d.updatePreview()
			d.notify("Ставки сброшены. Нажмите «Применить».", false)
		})
	}
	var apply func()
	if d.dirty() || d.active != nil {
		apply = func() { d.applyDraft() }
	}
	d.button(box{title.right() - 138, y, 138, 40}, icoCheck, "Применить", true, "Сохранить параметры в settings.json", apply)
	if d.tab == 3 {
		b.h -= 54
		y := b.bottom() + 9
		d.small(box{b.x, y, 118, 36}, "Файл настроек")
		d.small(box{b.x + 118, y, b.w - 211, 36}, d.st.SettingsFile)
		d.hit(box{b.x + 118, y, b.w - 211, 36}, d.st.SettingsFile, func() { d.copyText(d.st.SettingsFile) })
		d.iconButton(box{b.right() - 83, y, 36, 36}, icoCopy, "Скопировать путь к файлу настроек", false, func() { d.copyText(d.st.SettingsFile) })
		d.iconButton(box{b.right() - 40, y, 36, 36}, icoFolder, "Открыть папку настроек", false, func() {
			if e := openSettingsFolder(filepath.Dir(d.st.SettingsFile)); e != nil {
				d.notify(e.Error(), true)
			}
		})
	}
	side := min(436, max(304, b.w*29/100))
	left := box{b.x, b.y, b.w - side - 18, b.h}
	right := box{b.right() - side, b.y, side, b.h}
	d.card(left)
	d.card(right)
	if d.tab == 2 {
		d.parameters(left.pad(2))
		d.summary(right.pad(2))
	} else {
		d.appearance(left.pad(2))
		d.about(right.pad(2))
	}
}
func (d *desktop) section(b box, y int, title, ic string) int {
	d.fill(box{b.x + 2, y, b.w - 4, 56}, d.p.tint)
	d.glyph(box{b.x + 16, y, 23, 56}, ic, 18, d.p.green)
	d.write(box{b.x + 48, y, b.w - 66, 56}, title, 17, 600, d.p.ink, alignL)
	d.line(b.x+3, y+55, b.w-6)
	return y + 56
}
func (d *desktop) setting(b box, y int, title, help string, controlWidth int) (int, box) {
	x, w := b.x+19, b.w-controlWidth-68
	d.write(box{x, y + 9, w, 22}, title, 14, 600, d.p.ink, alignL)
	h := max(64, d.wrap(x, y+33, w, help, 13, d.p.muted)+47)
	d.line(x, y+h-1, b.w-40)
	return y + h, box{b.right() - controlWidth - 22, y + (h-36)/2, controlWidth, 36}
}
func (d *desktop) numberField(b box, key, label, unit string, val, lo, hi, factor float64, set func(float64)) {
	unitW := max(27, d.measure(unit, 12, 400)+12)
	r := b
	r.w -= unitW
	d.write(box{r.right() + 5, b.y, unitW - 5, b.h}, unit, 12, 500, d.p.muted, alignL)
	update := func(s string) error {
		n, e := inputNumber(s, lo, hi)
		if e != nil {
			return e
		}
		value := n / factor
		if n > 0 && value == 0 {
			return fmt.Errorf("Значение слишком мало для числового типа")
		}
		if value != val {
			set(value)
			val = value
			d.updatePreview()
		}
		return nil
	}
	d.field(r, key, editNumber(val*factor), label+"  ·  "+numberRange(lo, hi), "", update, func(s string) { _ = update(s) })
}
func (d *desktop) parameters(b box) {
	end := d.crop(b)
	y := b.y - d.optionsY
	top := y
	y = d.section(b, y, "Серверные настройки", icoTune)
	d.button(box{b.right() - 205, top + 11, 137, 34}, icoFolder, "Импорт .eco", false, "Прочитать Difficulty.eco и Balance.eco", func() {
		paths := d.pickConfigs()
		if len(paths) == 0 {
			return
		}
		settings, count, e := importServer(d.draft.Server, paths)
		if e != nil {
			d.notify(e.Error(), true)
			return
		}
		d.draft.Server = settings
		d.updatePreview()
		d.notify(fmt.Sprintf("Загружено полей · %d. Проверьте значения и нажмите «Применить».", count), false)
	})
	d.button(box{b.right() - 57, top + 11, 34, 34}, icoReset, "", false, "Восстановить стандартные настройки сервера", func() {
		d.draft.Server = d.st.ServerDefaults
		d.updatePreview()
		d.notify("Параметры сервера сброшены. Нажмите «Применить».", false)
	})
	var r box
	for j, opt := range serverOptions {
		if j == 0 || j == 5 {
			heading := "Производство и себестоимость"
			if j == 5 {
				heading = "Параметры мира и свойства предметов"
			}
			d.write(box{b.x + 19, y + 6, b.w - 38, 33}, heading, 14, 600, d.p.green, alignL)
			y += 39
			if j == 5 {
				y += d.wrap(b.x+19, y, b.w-38, "Справочные параметры не добавляют наценку.", 13, d.p.muted) + 3
			}
		}
		field := reflect.ValueOf(&d.draft.Server).Elem().FieldByName(opt.key)
		if len(opt.choices) > 0 {
			y, r = d.setting(b, y, opt.title, opt.help, 188)
			d.dropdown(r, opt.choices, field.String(), func(s string) { field.SetString(s); d.updatePreview() })
		} else {
			y, r = d.setting(b, y, opt.title, opt.help, 150)
			factor, unit, low, high := 1.0, "×", math.SmallestNonzeroFloat64, float64(maxInputValue)
			if opt.percent() {
				factor, unit, low, high = 100, "% ", 0, 100
			}
			d.numberField(r, opt.key, opt.title, unit, field.Float(), low, high, factor, func(n float64) { field.SetFloat(n) })
		}
	}
	d.economyY = y - top
	y = d.section(b, y, "Экономика и добыча", icoList)
	y += 15
	y += d.wrap(b.x+19, y, b.w-40, "По умолчанию 100 ккал стоят 1 монету, блок даёт 4 единицы сырья, а доплаты и наценка равны нулю. Для ручного сбора и рыбалки задайте ставку или свою цену.", 13, d.p.muted) + 10
	group := ""
	for _, f := range d.st.Fields {
		if f.Group != group {
			group = f.Group
			d.write(box{b.x + 19, y + 4, b.w - 38, 36}, group, 15, 600, d.p.green, alignL)
			y += 40
		}
		const priceWidth = 165
		if f.Key == "labor" {
			const kcalWidth, gap = 141, 24
			y, r = d.setting(b, y, f.Title, f.Help, kcalWidth+gap+priceWidth)
			kcal := box{r.x, r.y, kcalWidth, r.h}
			d.numberField(kcal, "laborKcal", "Количество ккал", "ккал", d.draft.LaborKcal, minLaborKcal, maxLaborKcal, 1, func(n float64) { d.draft.LaborKcal = n })
			d.write(box{kcal.right(), r.y, gap, r.h}, "=", 15, 600, d.p.muted, alignC)
			r = box{r.right() - priceWidth, r.y, priceWidth, r.h}
		} else {
			y, r = d.setting(b, y, f.Title, f.Help, priceWidth)
		}
		d.numberField(r, f.Key, f.Title, f.Unit, d.draft.Rates[f.Key], f.Min, f.Max, 1, func(n float64) { d.draft.Rates[f.Key] = n })
		if f.Key == "mechanical" {
			y, r = d.setting(b, y, "Источник дроблёного материала", "Без дробления используется цена природной залежи.", 200)
			d.toggle(r, "Дробление на станке", d.draft.Crush, func() { d.draft.Crush = !d.draft.Crush; d.updatePreview() })
		}
	}
	end()
	d.scroll(b, &d.optionsY, y-top+22, 108)
}
func (d *desktop) summary(b box) {
	end := d.crop(b)
	x, w := b.x+18, b.w-39
	top := b.y - d.infoY
	d.hero(box{b.x, top, b.w, 84}, "IronOre")
	y := top + 99
	d.write(box{x, y, w, 30}, "Проверка расчёта", 20, 700, d.p.ink, alignL)
	y += 36
	y += d.wrap(x, y, w, "Цена за 1 шт. без ручных цен. Расчёт обновляется при вводе.", 13, d.p.muted) + 9
	d.write(box{x + w - 158, y, 66, 23}, "Мин.", 12, 400, d.p.muted, alignR)
	d.write(box{x + w - 90, y, 90, 23}, "Рекоменд.", 12, 400, d.p.muted, alignR)
	y += 25
	for _, id := range []string{"IronOre", "IronBar"} {
		p := d.preview[id]
		d.write(box{x, y, w - 145, 33}, d.index[id].Name, 13, 600, d.p.ink, alignL)
		d.write(box{x + w - 158, y, 66, 33}, money(p.Min), 14, 600, d.p.gold, alignR)
		d.write(box{x + w - 90, y, 90, 33}, money(p.Rec), 14, 600, d.p.green, alignR)
		y += 33
	}
	y += 13
	bw := (w - 9) / 2
	d.button(box{x, y, bw, 37}, icoTune, "Сервер", false, "Перейти к настройкам сервера", func() { d.optionsY = 0 })
	d.button(box{x + bw + 9, y, bw, 37}, icoList, "Экономика", false, "Перейти к ставкам", func() { d.optionsY = d.economyY })
	y += 54
	d.line(x, y, w)
	y += 12
	d.strong(box{x, y, w, 26}, "Свои цены · "+strconv.Itoa(len(d.st.Config.Prices)))
	y += 34
	var remove func()
	if len(d.st.Config.Prices) > 0 {
		remove = func() {
			if d.ask("Удалить все ручные цены и вернуть расчётные значения?", 0x134) != 6 {
				return
			}
			x := copyConfig(d.st.Config)
			x.Prices = map[string]float64{}
			if d.commit(x) {
				d.draft.Prices = map[string]float64{}
				d.notify("Расчётные цены восстановлены", false)
			}
		}
	}
	d.button(box{x, y, w, 38}, icoReset, "Сбросить свои цены", false, "", remove)
	y += 55
	d.line(x, y, w)
	y += 14
	d.strong(box{x, y, w, 26}, "Правила расчёта")
	y += 31
	for _, p := range []string{
		"Для группы ингредиентов выбирается самый дешёвый доступный вариант. Резерв на ремонт применяется к работе инструментом.",
		"Для печей учитывается торф, для жидкого топлива — бензин. Наценка включается один раз на каждом новом этапе.",
		"Знак ∞ означает, что затраты превышают диапазон числового расчёта. Введённые ставки сохраняются.",
		"Встроенные рецепты Eco 0.14.3.3 не учитывают персональные скидки за навыки и улучшения.",
		"«Применить» сохраняет параметры в settings.json рядом с программой. Файлы игры остаются без изменений.",
	} {
		y += d.wrap(x, y, w, p, 13, d.p.muted) + 14
	}
	end()
	d.scroll(b, &d.infoY, y-top+10, 86)
}
func (d *desktop) appearance(b box) {
	end := d.crop(b)
	top := b.y - d.optionsY
	x, w := b.x+18, b.w-39
	y := d.section(b, top, "Тема оформления", icoSettings) + 20
	for n, c := range []choice{{"system", "Системная"}, {"light", "Светлая"}, {"dark", "Тёмная"}} {
		bw := (w - 24) / 3
		r := box{x + n*(bw+12), y, bw, 120}
		p := light
		if n == 2 {
			p = night
		} else if n == 0 {
			p = d.p
		}
		bg, line := d.p.card, d.p.edge
		active := d.st.Config.Theme == c.key
		if active || d.hot(r) {
			line = d.p.green
			bg = d.p.soft
		}
		d.shape(r, 11, bg, line)
		sample := box{r.x + 10, r.y + 10, r.w - 20, 69}
		d.shape(sample, 7, p.bg, p.edge)
		d.shape(box{sample.x + 7, sample.y + 8, sample.w - 14, 11}, 4, p.card, p.card)
		d.shape(box{sample.x + 10, sample.y + 11, sample.w / 5, 5}, 2, brand, brand)
		d.shape(box{sample.x + 7, sample.y + 24, sample.w*2/3 - 9, 38}, 4, p.card, p.card)
		d.shape(box{sample.right() - sample.w/3 + 3, sample.y + 24, sample.w/3 - 10, 38}, 4, p.soft, p.soft)
		for k := 0; k < 3; k++ {
			d.fill(box{sample.x + 13, sample.y + 30 + k*11, sample.w/2 - 3, 4}, p.edge)
		}
		text := c.label
		if active {
			text = "✓  " + text
		}
		d.write(box{r.x + 1, r.y + 80, r.w - 2, 36}, text, 14, 600, d.p.ink, alignC)
		d.hit(r, "", func() {
			cfg := copyConfig(d.st.Config)
			cfg.Theme = c.key
			if d.commit(cfg) {
				d.draft.Theme = c.key
				d.applyTheme()
			}
		})
	}
	y += 134
	hint := "Ручной выбор сохраняется автоматически."
	if d.st.Config.Theme == "system" {
		hint = "Оформление меняется вместе с темой приложений Windows."
	}
	y += d.wrap(x, y, w, hint, 13, d.p.muted) + 20
	y = d.section(b, y, "Обновление приложения", icoReset)
	var r box
	y, r = d.setting(b, y, "Автообновление", "Проверять и скачивать новые версии автоматически. Устанавливать при закрытии или перезапуске.", 150)
	label := "Выключено"
	if d.st.Config.AutoUpdate {
		label = "Включено"
	}
	d.toggle(r, label, d.st.Config.AutoUpdate, func() { d.setAutoUpdate(!d.st.Config.AutoUpdate) })
	y += 10
	y += d.wrap(x, y, w, d.updateStatus(), 13, d.p.muted) + 10
	var action func()
	button := "Проверить обновления"
	if d.updates.pending != nil {
		button = "Что нового и перезапуск"
		action = d.showPendingUpdate
	} else if updatesAvailable() && d.updates.results == nil {
		action = func() { d.beginUpdateCheck(true) }
	}
	d.button(box{x, y, min(w, 260), 38}, icoReset, button, false, "", action)
	y += 55
	y = d.section(b, y, "Иконки из Eco", icoBox) + 13
	d.strong(box{x, y, w - 130, 36}, "Папка игры")
	d.button(box{x + w - 132, y, 132, 34}, icoReset, "Автопоиск", false, "Восстановить поиск установленной игры", func() { d.draft.GamePath = "" })
	y += 46
	placeholder := d.st.Icons.Path
	if placeholder == "" || d.st.Config.GamePath != "" {
		placeholder = "Автопоиск при запуске"
	}
	d.field(box{x, y, w - 120, 39}, "gamePath", d.draft.GamePath, placeholder, "", nil, func(s string) { d.draft.GamePath = s })
	d.button(box{x + w - 108, y, 108, 39}, icoFolder, "Обзор…", false, "Выбрать папку с Eco.exe", func() {
		if s := pickGameFolder(d.hwnd); s != "" {
			d.draft.GamePath = s
		}
	})
	y += 52
	status := fmt.Sprintf("Иконки из игры · %d из %d", d.st.Icons.Found, len(d.st.Rows))
	color := d.p.green
	if d.draft.GamePath != d.st.Config.GamePath {
		status = "Нажмите «Применить» для проверки папки."
	} else if d.st.Icons.Error != "" {
		status = d.st.Icons.Error + ". Используются встроенные значки."
		color = d.p.muted
	}
	y += d.wrap(x, y, w, status, 13, color) + 13
	y += d.wrap(x, y, w, "Оставьте поле пустым для поиска Eco при запуске. Иконки загружаются в память. Файлы игры остаются без изменений.", 13, d.p.muted) + 18
	end()
	d.scroll(b, &d.optionsY, y-top, 102)
}
func (d *desktop) about(b box) {
	end := d.crop(b)
	x, w := b.x+18, b.w-39
	if d.licenses {
		d.button(box{x, b.y + 12, w, 36}, icoBack, "К приложению", false, "Назад · Esc", func() { d.licenses = false })
		area := box{x, b.y + 62, w + 5, b.h - 70}
		stop := d.crop(area)
		y := area.y - d.licenseY
		for _, s := range strings.Split(notices, "\n") {
			y += max(13, d.wrap(x, y, w-6, s, 12, d.p.muted))
		}
		stop()
		end()
		d.scroll(area, &d.licenseY, y-area.y+d.licenseY+10, 85)
		return
	}
	top := b.y - d.infoY
	d.hero(box{b.x, top, b.w, 110}, "Campfire")
	y := top + 128
	d.write(box{x, y, w, 30}, "Eco Calculator", 21, 700, d.p.ink, alignL)
	y += 36
	d.small(box{x, y, w, 24}, "Версия · "+displayVersion())
	y += 32
	y += d.wrap(x, y, w, "Встроенный каталог Eco 0.14.3.3. Калькулятор работает автономно, даже если игра не установлена.", 14, d.p.muted) + 14
	count := 0
	for _, i := range d.st.Rows {
		if i.Base {
			count++
		}
	}
	y = d.pair(x, y, w, "Базовые ресурсы", strconv.Itoa(count), false)
	y = d.pair(x, y, w, "Предметы", strconv.Itoa(len(d.st.Rows)-count), false)
	y = d.pair(x, y, w, "Рецепты", "1 500", false)
	y = d.pair(x, y, w, "Дорогие варианты", "30", false) + 10
	y += d.wrap(x, y, w, "Настройки сохраняются в settings.json рядом с EXE. Папка Exports появляется при экспорте CSV.", 13, d.p.muted) + 18
	d.button(box{x, y, w, 38}, icoInfo, "Лицензии библиотек", false, "", func() { d.licenses = true; d.licenseY = 0 })
	end()
	d.scroll(b, &d.infoY, y-top+58, 96)
}
