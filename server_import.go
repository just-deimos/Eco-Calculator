package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
)

type serverOption struct {
	key, title, help string
	choices          []choice
}

var costs = []choice{{"Normal", "Обычный"}, {"Expensive", "Дорогой"}}
var serverOptions = []serverOption{
	{"CraftResourceMultiplier", "Расход материалов", "Количество ингредиентов на один цикл.", nil},
	{"CraftTimeMultiplier", "Время крафта", "Меняет длительность работы и расход энергии.", nil},
	{"FuelEfficiencyMultiplier", "Эффективность топлива", "При ×2 печь расходует вдвое меньше топлива.", nil},
	{"SkillbookCraftCost", "Рецепты книг навыков", "Состав 28 книг навыков.", costs},
	{"EndgameCraftCost", "Финальные рецепты", "Лазер и компьютерная лаборатория.", costs},
	{"CollaborationLevel", "Уровень сотрудничества", "Профиль мира. Множители задаются отдельно.", []choice{{"SinglePlayer", "Одиночная игра"}, {"NoCollaboration", "Без сотрудничества"}, {"LowCollaboration", "Низкий"}, {"MediumCollaboration", "Средний"}, {"HighCollaboration", "Высокий"}}},
	{"StackSizeMultiplier", "Размер стопки", "Для предметов с заданным размером стопки.", nil},
	{"WeightMultiplier", "Масса предметов", "Масса одной единицы в карточке.", nil},
	{"GrowthRateMultiplier", "Скорость роста", "Время созревания при обычных условиях.", nil},
	{"ShelfLifeMultiplier", "Срок хранения", "Без бонусов от мест хранения.", nil},
	{"ToolRepairPenalty", "Штраф за ремонт", "Изменение прочности инструмента при ремонте.", nil},
	{"CraftGarbageRatio", "Доля отходов", "Коэффициент для расчётных отходов. Фиксированный выход сохраняется.", nil},
}

func (o serverOption) percent() bool {
	return o.key == "ToolRepairPenalty" || o.key == "CraftGarbageRatio"
}

// Import only the recognized fields, preserving other settings. Never apply
// part of an import if either of the selected files is invalid.
func importServer(base ServerSettings, paths []string) (ServerSettings, int, error) {
	values := map[string]json.RawMessage{}
	for _, path := range paths {
		if err := readServer(path, values); err != nil {
			return base, 0, err
		}
	}
	next := base
	b, err := json.Marshal(values)
	if err != nil {
		return base, 0, err
	}
	if err = json.Unmarshal(b, &next); err != nil {
		return base, 0, fmt.Errorf("проверьте типы полей конфигурации")
	}
	if err = next.validate(); err != nil {
		return base, 0, err
	}
	return next, len(values), nil
}
func readServer(path string, values map[string]json.RawMessage) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	const limit = 2 << 20
	raw, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return err
	}
	if len(raw) > limit {
		return fmt.Errorf("размер файла превышает 2 МБ")
	}
	var root, game, advanced map[string]json.RawMessage
	if json.Unmarshal(bytes.TrimPrefix(raw, []byte{0xef, 0xbb, 0xbf}), &root) != nil {
		return fmt.Errorf("не удалось прочитать JSON в %s", path)
	}
	if data, ok := root["GameSettings"]; ok {
		if json.Unmarshal(data, &game) != nil {
			return fmt.Errorf("неверный раздел GameSettings")
		}
		if data, ok = game["AdvancedGameSettings"]; ok && json.Unmarshal(data, &advanced) != nil {
			return fmt.Errorf("неверный раздел AdvancedGameSettings")
		}
	}
	before := len(values)
	for _, opt := range serverOptions {
		obj := root
		if opt.key == "CollaborationLevel" {
			obj = game
		} else if strings.HasSuffix(opt.key, "Multiplier") {
			obj = advanced
		}
		value, ok := obj[opt.key]
		if !ok {
			continue
		}
		if _, duplicate := values[opt.key]; duplicate {
			return fmt.Errorf("поле «%s» повторяется", opt.title)
		}
		if string(value) == "null" {
			return fmt.Errorf("поле «%s» пустое", opt.title)
		}
		values[opt.key] = value
	}
	if len(values) == before {
		return fmt.Errorf("выберите Difficulty.eco или Balance.eco для Eco 0.14.3.3")
	}
	return nil
}
