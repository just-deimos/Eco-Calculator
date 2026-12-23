package main

import (
	"fmt"
	"maps"
	"math"
	"sort"
	"strconv"
	"strings"
)

var professions = map[string]string{"Carpenter": "Плотник",
	"Chef":        "Повар",
	"Engineer":    "Инженер",
	"Farmer":      "Фермер",
	"Hunter":      "Охотник",
	"Mason":       "Каменщик",
	"Scientist":   "Учёный",
	"Smith":       "Кузнец",
	"Survivalist": "Выживальщик"}
var specialties = map[string]string{"AdvancedBaking": "Продвинутая выпечка",
	"AdvancedCooking":    "Продвинутая кулинария",
	"AdvancedMasonry":    "Продвинутая каменная кладка",
	"AdvancedSmelting":   "Продвинутая выплавка",
	"Baking":             "Выпечка",
	"BasicEngineering":   "Основы инженерного дела",
	"Blacksmith":         "Ковка",
	"Butchery":           "Разделка животных",
	"CampfireCooking":    "Готовка на костре",
	"Carpentry":          "Плотницкое дело",
	"Composites":         "Композиты",
	"Cooking":            "Кулинария",
	"CuttingEdgeCooking": "Передовая кулинария",
	"Electronics":        "Электроника",
	"Farming":            "Фермерство",
	"Fertilizers":        "Удобрения",
	"Gathering":          "Собирательство",
	"Glassworking":       "Обработка стекла",
	"Hunting":            "Охота",
	"Industry":           "Промышленность",
	"Logging":            "Заготовка леса",
	"Masonry":            "Каменная кладка",
	"Mechanics":          "Механика",
	"Milling":            "Мельничное дело",
	"Mining":             "Горное дело",
	"OilDrilling":        "Добыча нефти",
	"Painting":           "Малярное дело",
	"PaperMilling":       "Производство бумаги",
	"Pottery":            "Гончарное дело",
	"Recycling":          "Переработка отходов",
	"SelfImprovement":    "Самосовершенствование",
	"Shipwright":         "Кораблестроение",
	"Smelting":           "Выплавка",
	"Tailoring":          "Портняжное дело"}
var firstIDs = [][]string{
	{"IronOre", "CopperOre", "GoldOre", "Coal", "Sulfur", "Granite", "Limestone", "Sandstone", "Shale", "Gneiss", "Basalt"},
	{"IronBar", "CopperBar", "GoldBar", "SteelBar", "IronConcentrate", "HewnLog", "Board", "Brick", "Mortar", "StonePickaxe"},
}

type choice struct{ key, label string }
type catalogView struct {
	ProductionFilter
	query, stationQuery, category, id, route string
	favorites, minimum, reverse              bool
	sortKey                                  string
	qty                                      uint32
	offset, filterOffset, detailOffset       int
}
type step struct {
	tab   int
	views [2]catalogView
}
type model struct {
	app              *App
	st               State
	index            map[string]Listing
	matches          map[string]string
	tab              int
	views            [2]catalogView
	history          []step
	rows             []Listing
	editing          bool
	total            int
	categories       []choice
	counts, stations map[string]int
	stationOptions   []choice
	ingredients      []choice
	draft            Config
	preview          map[string]Price
	optionsY, infoY  int
}

func copyConfig(x Config) Config {
	x.Rates = maps.Clone(x.Rates)
	x.Stars = maps.Clone(x.Stars)
	x.Prices = maps.Clone(x.Prices)
	return x
}
func newModel(a *App) *model {
	m := &model{app: a, views: [2]catalogView{{id: "IronOre", qty: 1}, {id: "IronBar", qty: 1}}, matches: map[string]string{}}
	m.install(a.state())
	return m
}
func (m *model) install(st State) {
	m.st = st
	m.index = make(map[string]Listing, len(st.Rows))
	for _, i := range st.Rows {
		m.index[i.ID] = i
		if _, ok := m.matches[i.ID]; !ok {
			m.matches[i.ID] = fold(strings.Join([]string{i.Name, i.English, i.ID, i.Category}, "|"))
		}
	}
	m.ingredients = m.ingredientOptions()
	if m.tab < 2 {
		m.filter()
	}
}
func (m *model) v() *catalogView { return &m.views[m.tab] }
func fold(s string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case 'ё':
			return 'е'
		case ' ', '\t', '\n', '_', '’', '\'', '"', '.', '-', '(', ')':
			return -1
		}
		return r
	}, strings.ToLower(s))
}
func rank(ids []string, id string) int {
	for i, k := range ids {
		if k == id {
			return i
		}
	}
	return len(ids)
}
func sortChoices(cs []choice) {
	sort.Slice(cs, func(i, j int) bool { return strings.ToLower(cs[i].label) < strings.ToLower(cs[j].label) })
}
func options(names map[string]string) []choice {
	var cs []choice
	for k, n := range names {
		cs = append(cs, choice{k, n})
	}
	sortChoices(cs)
	return cs
}
func (m *model) stationName(id string) string {
	if id == "Workbench" {
		return "Верстак (рабочий стол)"
	}
	if id == "" {
		return "Все верстаки"
	}
	return m.index[id].Name
}
func (m *model) production() {
	v := m.v()
	f := ProductionFilter{Profession: v.Profession}
	m.stations = map[string]int{}
	stationValid := false
	for _, i := range m.st.Rows {
		if len(i.Methods) == 0 {
			continue
		}
		seen := map[string]bool{}
		for _, method := range i.Methods {
			if seen[method.Station] || !f.matches(method) {
				continue
			}
			if method.Station == v.Station {
				stationValid = true
			}
			if v.matchesIngredients(method) {
				m.stations[method.Station]++
				seen[method.Station] = true
			}
		}
	}
	// Keep a chosen station visible even when the new ingredients give
	// zero results there. Only changing profession may invalidate it.
	if !stationValid {
		v.Station = ""
	} else if m.stations[v.Station] == 0 {
		m.stations[v.Station] = 0
	}
	m.stationOptions = nil
	for id := range m.stations {
		m.stationOptions = append(m.stationOptions, choice{id, m.stationName(id)})
	}
	sortChoices(m.stationOptions)
	priority := []string{"Workbench", "CarpentryTable"}
	sort.SliceStable(m.stationOptions, func(a, b int) bool {
		return rank(priority, m.stationOptions[a].key) < rank(priority, m.stationOptions[b].key)
	})
}
func (m *model) visibleInList(i Listing, q string) bool {
	v := m.v()
	return (v.category == "" || i.Category == v.category) &&
		(!v.favorites || m.st.Config.Stars[i.ID]) && strings.Contains(m.matches[i.ID], q)
}

func (m *model) filter() {
	v := m.v()
	if m.tab == 1 {
		m.production()
	}
	m.rows = nil
	m.total = 0
	m.categories = nil
	m.counts = map[string]int{}
	q := fold(v.query)
	for _, i := range m.st.Rows {
		if m.tab == 0 && !i.Base || m.tab == 1 && i.Base && len(i.Methods) == 0 {
			continue
		}
		if m.counts[i.Category] == 0 {
			m.categories = append(m.categories, choice{i.Category, i.Category})
		}
		m.counts[i.Category]++
		if m.tab == 1 && !v.accepts(i) {
			continue
		}
		m.total++
		if !m.visibleInList(i, q) {
			continue
		}
		m.rows = append(m.rows, i)
	}
	if m.tab == 1 {
		sortChoices(m.categories)
	}
	sort.SliceStable(m.rows, func(a, b int) bool {
		x, y := m.rows[a], m.rows[b]
		if (v.sortKey == "min" || v.sortKey == "rec") && x.Known != y.Known {
			return x.Known
		}
		if v.reverse {
			x, y = y, x
		}
		switch v.sortKey {
		case "name":
			return strings.ToLower(x.Name) < strings.ToLower(y.Name)
		case "category":
			return x.Category < y.Category
		case "min":
			return x.Min < y.Min
		case "rec":
			return x.Rec < y.Rec
		}
		return rank(firstIDs[m.tab], x.ID) < rank(firstIDs[m.tab], y.ID)
	})
	if m.selected() < 0 {
		v.id = ""
		if len(m.rows) > 0 {
			v.id = m.rows[0].ID
		}
		v.qty = 1
		v.route = ""
		v.detailOffset = 0
	}
}
func (m *model) selected() int {
	for n, r := range m.rows {
		if r.ID == m.v().id {
			return n
		}
	}
	return -1
}
func (m *model) resetList() { m.v().offset = 0; m.v().detailOffset = 0; m.v().route = ""; m.filter() }
func (m *model) selectID(id string) {
	v := m.v()
	if v.id != id {
		v.id = id
		v.qty = 1
		v.route = ""
		v.detailOffset = 0
		m.history = nil
	}
}
func (m *model) drill(id string) {
	i, ok := m.index[id]
	if !ok {
		return
	}
	m.history = append(m.history, step{m.tab, m.views})
	minimum := m.v().minimum
	m.tab = 1
	if i.Base {
		m.tab = 0
	}
	*m.v() = catalogView{id: id, qty: 1, minimum: minimum}
	m.filter()
}
func (m *model) back() {
	if len(m.history) == 0 {
		return
	}
	n := len(m.history) - 1
	b := m.history[n]
	m.history = m.history[:n]
	m.views = b.views
	m.tab = b.tab
	m.filter()
}
func decimal(n float64, d int) string {
	if math.IsInf(n, 1) {
		return "∞"
	}
	if math.IsNaN(n) {
		return "—"
	}
	if math.Abs(n) >= 1e12 || (n != 0 && math.Abs(n) < math.Pow10(-d)) {
		return strings.ReplaceAll(strconv.FormatFloat(n, 'g', max(3, d), 64), ".", ",")
	}
	s := strconv.FormatFloat(n, 'f', d, 64)
	if d > 0 {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return strings.ReplaceAll(s, ".", ",")
}
func number(n float64) string { return decimal(n, 6) }
func money(n float64) string {
	if math.IsInf(n, 1) || math.IsNaN(n) || math.Abs(n) >= 1e12 {
		return decimal(n, 6)
	}
	return strings.ReplaceAll(strconv.FormatFloat(n, 'f', 2, 64), ".", ",")
}
func editNumber(n float64) string {
	format := byte('g')
	if n == 0 || (math.Abs(n) >= 1e-6 && math.Abs(n) < 1e12) {
		format = 'f'
	}
	return strings.ReplaceAll(strconv.FormatFloat(n, format, -1, 64), ".", ",")
}
func numberRange(lo, hi float64) string {
	if hi == maxInputValue {
		if lo == 0 {
			return "Введите неотрицательное число до " + editNumber(hi)
		}
		if lo == math.SmallestNonzeroFloat64 {
			return "Введите положительное число до " + editNumber(hi)
		}
	}
	return "Введите число от " + editNumber(lo) + " до " + editNumber(hi)
}
func inputNumber(s string, lo, hi float64) (float64, error) {
	s = strings.ReplaceAll(strings.TrimSpace(s), ",", ".")
	n, err := strconv.ParseFloat(s, 64)
	mantissa, _, _ := strings.Cut(strings.ToLower(s), "e")
	underflow := n == 0 && strings.ContainsAny(mantissa, "123456789")
	if err != nil || !(n >= lo && n <= hi) || underflow || strings.ContainsAny(s, "xXpP_") {
		return 0, fmt.Errorf("%s", numberRange(lo, hi))
	}
	return n, nil
}

func inputQuantity(s string) (uint32, error) {
	n, err := strconv.ParseUint(strings.TrimPrefix(strings.TrimSpace(s), "+"), 10, 32)
	if err != nil || n == 0 {
		return 0, fmt.Errorf("Введите целое число от 1 до %d", maxInputValue)
	}
	return uint32(n), nil
}
