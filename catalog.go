package main

import (
	"bufio"
	"bytes"
	"eco-calculator/internal/recipe"
	_ "embed"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"strconv"
	"strings"
)

//go:embed data/catalog.tsv
var products []byte

//go:embed data/recipes.json
var recipes []byte

type Item struct {
	ID, Name, Category, Mode string
	Factor, Yield            float64
	Note                     string
	Base                     bool
}
type Catalog struct {
	Order   []string
	Items   map[string]Item
	English map[string]string
	Stats   map[string]recipe.Stats
	// All outputs are searchable, even when a gathering or recycling route
	// is not used to determine the default price.
	Production map[string][]*recipe.Recipe
	Groups     map[string][]string
	Routes     map[string][]*recipe.Recipe
}

func readCatalog() (*Catalog, error) {
	c := &Catalog{Items: map[string]Item{}, Routes: map[string][]*recipe.Recipe{}, Groups: map[string][]string{}}
	sc := bufio.NewScanner(bytes.NewReader(products))
	sc.Scan()
	for sc.Scan() {
		s := sc.Text()
		if strings.HasPrefix(s, "#") || s == "" {
			continue
		}
		f := strings.Split(s, "\t")
		if len(f) != 7 || c.Items[f[0]].ID != "" {
			return nil, fmt.Errorf("строка каталога %q", s)
		}
		a, err := strconv.ParseFloat(f[4], 64)
		if err != nil {
			return nil, err
		}
		b, err := strconv.ParseFloat(f[5], 64)
		if err != nil {
			return nil, err
		}
		i := Item{f[0], f[1], f[2], f[3], a, b, f[6], f[3] != "craft" && f[3] != "manual" && f[2] != "Попутный сбор"}
		c.Items[i.ID] = i
		c.Order = append(c.Order, i.ID)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	var raw recipe.Data
	if err := json.Unmarshal(recipes, &raw); err != nil {
		return nil, err
	}
	c.English = raw.English
	c.Stats = raw.Stats
	c.Production = map[string][]*recipe.Recipe{}
	// A tag denotes a choice, not a requirement to use every member.
	for key, members := range raw.Groups {
		for _, id := range members {
			i, ok := c.Items[id]
			if ok && (i.Base || i.Mode == "craft") {
				c.Groups[key] = append(c.Groups[key], id)
			}
		}
	}
	recycled := map[string][]*recipe.Recipe{}
	for k := range raw.Recipes {
		r := &raw.Recipes[k]
		reuse := false
		for _, in := range append(r.Inputs[:len(r.Inputs):len(r.Inputs)], r.Expensive...) {
			item, ok := c.Items[in.ID]
			if !ok && len(c.Groups[in.ID]) == 0 {
				return nil, fmt.Errorf("%s: неизвестный компонент %s", r.ID, in.ID)
			}
			if item.Category == "Попутный сбор" {
				reuse = true
			}
		}
		for index, out := range r.Outputs {
			c.Production[out.ID] = append(c.Production[out.ID], r)
			i := c.Items[out.ID]
			if i.Base && (index > 0 || !strings.HasPrefix(i.ID, "Crushed")) {
				continue
			}
			// ProcessedColoredPowder consumes its own product as a starter.
			self := false
			for _, p := range r.Inputs {
				if p.ID == out.ID {
					self = true
				}
			}
			if self {
				continue
			}
			if reuse {
				recycled[i.ID] = append(recycled[i.ID], r)
			} else {
				c.Routes[i.ID] = append(c.Routes[i.ID], r)
			}
		}
	}
	// Scrap is limited. Use it only when no regular production path exists.
	for id, list := range recycled {
		if len(c.Routes[id]) == 0 {
			c.Routes[id] = list
		}
	}
	for _, i := range c.Items {
		if i.Mode == "craft" && len(c.Routes[i.ID]) == 0 {
			return nil, fmt.Errorf("нет рецептов %s", i.ID)
		}
	}
	return c, nil
}

type Field struct {
	Key, Group, Title, Unit, Help string
	Default, Min, Max             float64
}

const maxInputValue = math.MaxUint32

var fields = []Field{
	{"labor", "Стоимость работы", "Цена труда", "мон.", "Ставка за указанное количество ккал при добыче и производстве.", 1, 0, maxInputValue},
	{"repair", "Стоимость работы", "Резерв на ремонт", "%", "Доля стоимости применения инструмента.", 0, 0, maxInputValue},
	{"carry", "Стоимость работы", "Перенос единицы", "мон.", "Сбор и перенос одной единицы сырья.", 0, 0, maxInputValue},
	{"manual", "Стоимость работы", "Сбор одного растения", "мон.", "Делится на выход урожая с растения.", 0, 0, maxInputValue},
	{"fish", "Стоимость работы", "Единица рыбного филе", "мон.", "Цена улова до разделки в пересчёте на филе.", 0, 0, maxInputValue},
	{"markup", "Производство и продажа", "Торговая наценка", "%", "На каждом этапе применяется только к новым затратам.", 0, 0, maxInputValue},
	{"share", "Производство и продажа", "Основной продукт", "%", "0 % распределяет затраты поровну на единицу выпуска. При заданной доле остаток делится между побочными продуктами.", 0, 0, 100},
	{"electric", "Производство и продажа", "Электричество", "мон./кВт·ч", "Нулевой тариф исключает эту статью расходов.", 0, 0, maxInputValue},
	{"mechanical", "Производство и продажа", "Механическая энергия", "мон./кВт·ч", "Мощность станка умножается на время работы.", 0, 0, maxInputValue},
	{"cleanup", "Условия добычи", "Уборка дерева", "действий", "Ветви и расчистка на целое дерево.", 0, 0, maxInputValue},
	{"yield", "Условия добычи", "Выход из блока", "шт.", "Средний выход камня или руды после дробления.", 4, math.SmallestNonzeroFloat64, maxInputValue},
	{"split", "Условия добычи", "Докол обломков", "ударов", "Число дополнительных ударов по обломкам.", 0, 0, maxInputValue},
	{"Coal", "Доступ к месторождениям", "Уголь", "мон./шт.", "Доступ к пласту.", 0, 0, maxInputValue},
	{"Sulfur", "Доступ к месторождениям", "Сера", "мон./шт.", "Поиск подходящей залежи.", 0, 0, maxInputValue},
	{"IronOre", "Доступ к месторождениям", "Железная руда", "мон./шт.", "Удаление пустой породы.", 0, 0, maxInputValue},
	{"CopperOre", "Доступ к месторождениям", "Медная руда", "мон./шт.", "Разведка и проходка до жилы.", 0, 0, maxInputValue},
	{"GoldOre", "Доступ к месторождениям", "Золотая руда", "мон./шт.", "Поиск редких залежей и проходка.", 0, 0, maxInputValue},
}

// Only for migrating untouched files predating the Server section.
func hasLegacyDefaults(x Config) bool {
	return !x.Crush && maps.Equal(x.Rates, map[string]float64{
		"labor": 1, "repair": 5, "carry": .05, "manual": .1, "fish": .4, "markup": 0, "share": 80,
		"electric": 0, "mechanical": 0, "cleanup": 16, "yield": 4, "split": 1,
		"Coal": .09, "Sulfur": .14, "IronOre": .14, "CopperOre": .24, "GoldOre": .49,
	})
}

const (
	minLaborKcal = math.SmallestNonzeroFloat64
	maxLaborKcal = maxInputValue
)

type Config struct {
	Theme      string
	AutoUpdate bool
	Server     ServerSettings
	GamePath   string
	LaborKcal  float64 // Amount of labor covered by Rates["labor"].
	Rates      map[string]float64
	Crush      bool
	Prices     map[string]float64
	Stars      map[string]bool
}

func defaults() Config {
	x := Config{Server: defaultServer(), Theme: "system", AutoUpdate: true, LaborKcal: 100, Rates: map[string]float64{}, Prices: map[string]float64{}, Stars: map[string]bool{}}
	for _, f := range fields {
		x.Rates[f.Key] = f.Default
	}
	return x
}
func (c *Catalog) validate(x Config) error {
	if err := x.Server.validate(); err != nil {
		return err
	}
	if x.Theme != "system" && x.Theme != "light" && x.Theme != "dark" {
		return fmt.Errorf("неизвестная тема оформления")
	}
	if !(x.LaborKcal >= minLaborKcal && x.LaborKcal <= maxLaborKcal) {
		return fmt.Errorf("Количество ккал: %s", numberRange(minLaborKcal, maxLaborKcal))
	}
	for _, f := range fields {
		v, ok := x.Rates[f.Key]
		if !ok || !(v >= f.Min && v <= f.Max) {
			return fmt.Errorf("%s — %s", f.Title, numberRange(f.Min, f.Max))
		}
	}
	if len(x.Rates) != len(fields) || x.Prices == nil || x.Stars == nil {
		return fmt.Errorf("неверный формат настроек")
	}
	for i, v := range x.Prices {
		if c.Items[i].ID == "" || !(v >= 0 && v <= maxInputValue) {
			return fmt.Errorf("некорректная цена для %s", i)
		}
	}
	for i := range x.Stars {
		if c.Items[i].ID == "" {
			return fmt.Errorf("неизвестный предмет %s", i)
		}
	}
	return nil
}

// Older versions permitted larger numeric settings. Bring those values into
// the current range when opening a configuration file.
func (x *Config) limitSavedInputs() bool {
	changed := false
	limit := func(value float64) float64 {
		if value > maxInputValue && !math.IsInf(value, 0) {
			changed = true
			return maxInputValue
		}
		return value
	}
	x.LaborKcal = limit(x.LaborKcal)
	for _, field := range fields {
		if field.Max == maxInputValue {
			if value, ok := x.Rates[field.Key]; ok {
				x.Rates[field.Key] = limit(value)
			}
		}
	}
	for id, value := range x.Prices {
		x.Prices[id] = limit(value)
	}
	for _, multiplier := range x.Server.multipliers() {
		*multiplier = limit(*multiplier)
	}
	return changed
}
