package main

import "strings"

// Local drawings for when the player's Eco installation is not available.
// Coordinates are percentages of a square; all colors are independent of Eco.
var minerals = map[string][6]shade{"IronOre": {0xbec5c9, 0x727f8c, 0x455365, 0x2a3848, 0xef945c, 0xaa4b31},
	"CopperOre": {0x94b9b1, 0x467b78, 0x375961, 0x243f4b, 0xffad62, 0xce642a},
	"GoldOre":   {0xa6a7b3, 0x64687d, 0x4b4c60, 0x343645, 0xffdf61, 0xdb9021},
	"Coal":      {0x737d90, 0x414858, 0x303744, 0x19202a, 0x707b8b, 0x424f5a},
	"Sulfur":    {0xfff692, 0xf1cd3a, 0xd79727, 0xac641e, 0xfff594, 0xefc447},
	"Sandstone": {0xffe4b2, 0xe1b273, 0xbd8449, 0x9d623c, 0xffe1a3, 0xcd894f},
	"Shale":     {0xa4b4bb, 0x687986, 0x465569, 0x354152, 0x8497a7, 0x5c7080},
	"Limestone": {0xf6efd9, 0xd5cfbf, 0xa69c88, 0x837760, 0xfff6da, 0xd5c7a0},
	"Granite":   {0xdeb3ab, 0xad8383, 0x815e65, 0x634249, 0xeac3b2, 0xc29588},
	"Gneiss":    {0xd4cacc, 0x948a98, 0x625c72, 0x49455a, 0xf7e6d9, 0xbaada6},
	"Basalt":    {0xa0a6bc, 0x717489, 0x4c5267, 0x33384b, 0x777d96, 0x545a70},
	"Clay":      {0xf2b693, 0xcd7953, 0xa95439, 0x883d2c, 0xfca278, 0xbd5735},
	"Sand":      {0xfff1c6, 0xe8c684, 0xca9b56, 0xa77639, 0xffeba6, 0xdda753},
	"Dirt":      {0xca9d75, 0x9d704a, 0x745039, 0x523725, 0xd5a07c, 0x996c49},
	"Peat":      {0x947861, 0x71513d, 0x573e34, 0x372c24, 0xb4865e, 0x77573b}}
var facets = []struct {
	index  int
	points []int
}{{3, []int{6, 64, 18, 33, 33, 28, 39, 15, 64, 8, 82, 22, 86, 41, 96, 53, 89, 73, 59, 89, 30, 85, 11, 76}},
	{0, []int{18, 33, 33, 28, 39, 15, 64, 8, 82, 22, 61, 39, 36, 42}},
	{1, []int{39, 15, 52, 24, 36, 42, 33, 28}},
	{4, []int{52, 24, 64, 8, 82, 22}},
	{5, []int{52, 24, 82, 22, 61, 39, 36, 42}},
	{4, []int{52, 24, 68, 23, 48, 32, 36, 42}},
	{1, []int{18, 33, 36, 42, 30, 69, 11, 76, 6, 64}},
	{0, []int{18, 33, 16, 55, 6, 64}},
	{2, []int{36, 42, 61, 39, 52, 66, 30, 69}},
	{1, []int{61, 39, 82, 22, 86, 41, 66, 61, 52, 66}},
	{2, []int{82, 22, 86, 41, 77, 50}},
	{2, []int{11, 76, 30, 69, 52, 66, 59, 89, 30, 85}},
	{3, []int{30, 69, 52, 66, 59, 89}},
	{4, []int{16, 55, 30, 49, 23, 62, 12, 66}},
	{5, []int{12, 66, 23, 62, 21, 69, 11, 71}},
	{5, []int{44, 47, 53, 43, 48, 56, 39, 60}},
	{4, []int{44, 47, 53, 43, 46, 48, 39, 60}},
	{4, []int{67, 47, 79, 42, 86, 48, 74, 58, 61, 56}},
	{5, []int{61, 56, 74, 58, 86, 48, 81, 63, 65, 67}},
	{1, []int{55, 68, 71, 59, 88, 64, 79, 77, 65, 80}},
	{0, []int{55, 68, 63, 74, 65, 80}},
	{2, []int{88, 64, 79, 77, 65, 80, 59, 89, 89, 73}},
	{4, []int{26, 73, 38, 71, 42, 77, 31, 79}},
	{5, []int{31, 79, 42, 77, 39, 83, 32, 83}},
	{0, []int{63, 13, 72, 19, 63, 20, 57, 17}},
	{2, []int{18, 78, 13, 86, 3, 82, 5, 76, 11, 73}},
	{0, []int{5, 76, 11, 73, 18, 78, 9, 80}},
	{3, []int{90, 74, 99, 79, 95, 85, 83, 85, 82, 79}},
	{1, []int{82, 79, 90, 74, 99, 79, 89, 81}},
	{5, []int{36, 89, 46, 86, 51, 90, 43, 94}},
	{4, []int{36, 89, 46, 86, 51, 90, 43, 91}}}
var symbols = map[string]string{"Camera": "📷",
	"TownExclaveStake":       "🚩",
	"CountryExclaveStake":    "🚩",
	"FederationExclaveStake": "🚩",
	"Wheat":                  "🌾",
	"Corn":                   "🌽",
	"Pumpkin":                "🎃",
	"Tomato":                 "🍅",
	"Beans":                  "🫘",
	"Rice":                   "🌾",
	"Pineapple":              "🍍",
	"Huckleberries":          "🫐",
	"Papaya":                 "🥭",
	"PlantFibers":            "🌿",
	"CottonBoll":             "☁️",
	"FlaxStem":               "🌱",
	"WoodPulp":               "🪵",
	"Rose":                   "🌹",
	"Tulip":                  "🌷",
	"Daisy":                  "🌼",
	"Sunflower":              "🌻",
	"Tuna":                   "🐟",
	"BlueShark":              "🦈",
	"CrabCarcass":            "🦀",
	"ElkCarcass":             "🦌",
	"BisonCarcass":           "🦬",
	"WolfCarcass":            "🐺",
	"HareCarcass":            "🐇",
	"FoxCarcass":             "🦊",
	"DeerCarcass":            "🦌",
	"TurkeyCarcass":          "🦃",
	"Arrow":                  "🏹",
	"Campfire":               "🔥",
	"Glass":                  "🪟",
	"Brick":                  "🧱",
	"Barrel":                 "🛢️",
	"Dowel":                  "🥢"}
var categorySymbols = map[string]string{"Инструменты": "🛠️",
	"Книги навыков":          "📕",
	"Одежда":                 "👕",
	"Побочные продукты леса": "🌰",
	"Трубы":                  "🔩",
	"Станки":                 "⚙️",
	"Рыбалка":                "🐟",
	"Зерновые":               "🌾",
	"Овощи":                  "🥕",
	"Зелень":                 "🌱",
	"Грибы":                  "🍄",
	"Охота":                  "🐾",
	"Цветы":                  "🌸",
	"Стройматериалы":         "🧱",
	"Фрукты и ягоды":         "🍎",
	"Волокна":                "🌿",
	"Ванная":                 "🛁",
	"Транспорт":              "🚛",
	"Энергетика":             "⚡",
	"Выпечка":                "🥐",
	"Обжарка":                "🍖",
	"Кулинария":              "🍲",
	"Освещение":              "💡",
	"Блюда на костре":        "🍲",
	"Ингредиенты":            "🥣",
	"Декор":                  "🪴",
	"Хранение":               "🗃️",
	"Улучшения":              "⚙️",
	"Дороги":                 "🛣️",
	"Исследования":           "📜",
	"Жидкости":               "🧪",
	"Семена":                 "🌱",
	"Исследования и книги":   "📘",
	"Сиденья":                "🪑",
	"Изделия":                "📦",
	"Двери":                  "🚪",
	"Спальня":                "🛏️",
	"Удобрения":              "🪴",
	"Сырое мясо":             "🥩"}

func (d *desktop) fallback(b box, id string) {
	base := strings.TrimPrefix(id, "Crushed")
	path := func(area box, fill shade, coords ...int) {
		points := make([]int, len(coords))
		for j := 0; j < len(coords); j += 2 {
			points[j] = area.x + coords[j]*area.w/100
			points[j+1] = area.y + coords[j+1]*area.h/100
		}
		d.polygon(fill, points...)
	}
	if p, ok := minerals[base]; ok {
		rock := func(r box) {
			for _, f := range facets {
				path(r, p[f.index], f.points...)
			}
		}
		if id == base {
			rock(b)
		} else {
			size := b.w * 55 / 100
			rock(box{b.x, b.y + b.h - size, size, size})
			rock(box{b.right() - size, b.bottom() - size, size, size})
			rock(box{b.x + b.w/4, b.y, size, size})
		}
		return
	}
	if strings.HasSuffix(id, "Log") || id == "SaguaroRib" || strings.HasSuffix(id, "Lumber") || strings.HasSuffix(id, "Board") {
		for _, off := range [][2]int{{0, 0}, {34, 10}, {14, -22}} {
			area := b
			area.x += off[0] * b.w / 100
			area.y += off[1] * b.h / 100
			path(area, 0x895539, 7, 59, 42, 31, 54, 30, 61, 47, 26, 79)
			path(area, 0xd19357, 7, 59, 42, 31, 54, 30, 18, 65)
			r := box{area.x + b.w*5/100, area.y + b.h*55/100, b.w * 26 / 100, b.h * 28 / 100}
			d.shape(r, r.w/2, 0xf3bf79, 0x7f5034)
		}
		return
	}
	if strings.HasSuffix(id, "Bar") || strings.HasSuffix(id, "Plate") {
		name := strings.TrimSuffix(strings.TrimSuffix(base, "Plate"), "Bar") + "Ore"
		p, ok := minerals[name]
		if !ok {
			p = minerals["Shale"]
		}
		if name == "CopperOre" || name == "GoldOre" {
			p[0], p[1] = p[4], p[5]
		}
		for _, dy := range []int{24, 4, -16} {
			r := b
			r.y += dy * b.h / 100
			path(r, p[1], 5, 54, 11, 37, 62, 21, 89, 31, 95, 46, 42, 66)
			path(r, p[0], 11, 37, 62, 21, 89, 31, 39, 49)
			path(r, p[2], 42, 66, 39, 49, 89, 31, 95, 46)
		}
		return
	}
	s := symbols[id]
	if s == "" {
		switch {
		case strings.HasSuffix(id, "SkillScroll"):
			s = "📜"
		case strings.Contains(id, "Pickaxe"):
			s = "⛏"
		case strings.Contains(id, "Axe"):
			s = "🪓"
		case strings.Contains(id, "Seed") || strings.Contains(id, "Spore"):
			s = "🌱"
		default:
			s = categorySymbols[d.index[id].Category]
		}
	}
	if s == "" {
		s = "📦"
	}
	d.write(b, s, b.h*67/100, 2, d.p.green, alignC)
}
