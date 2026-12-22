package main

import (
	"eco-calculator/internal/recipe"
	"fmt"
	"math"
)

// Same keys and units as in Difficulty.eco and Balance.eco.
// Collaboration is a label for a world. Its explicit multipliers take precedence.
type ServerSettings struct {
	CollaborationLevel                                                               string
	CraftResourceMultiplier, CraftTimeMultiplier, FuelEfficiencyMultiplier           float64
	GrowthRateMultiplier, StackSizeMultiplier, WeightMultiplier, ShelfLifeMultiplier float64
	SkillbookCraftCost, EndgameCraftCost                                             string
	ToolRepairPenalty, CraftGarbageRatio                                             float64
}

func defaultServer() ServerSettings {
	return ServerSettings{
		CollaborationLevel:      "MediumCollaboration",
		CraftResourceMultiplier: 1, CraftTimeMultiplier: 1, FuelEfficiencyMultiplier: 1,
		GrowthRateMultiplier: 1, StackSizeMultiplier: 1, WeightMultiplier: 1, ShelfLifeMultiplier: 1,
		SkillbookCraftCost: "Normal", EndgameCraftCost: "Normal",
		ToolRepairPenalty: .2, CraftGarbageRatio: .08,
	}
}

func (s *ServerSettings) multipliers() []*float64 {
	return []*float64{&s.CraftResourceMultiplier, &s.CraftTimeMultiplier, &s.FuelEfficiencyMultiplier, &s.GrowthRateMultiplier, &s.StackSizeMultiplier, &s.WeightMultiplier, &s.ShelfLifeMultiplier}
}

func (s ServerSettings) validate() error {
	switch s.CollaborationLevel {
	case "MediumCollaboration", "HighCollaboration", "LowCollaboration", "NoCollaboration", "SinglePlayer":
	default:
		return fmt.Errorf("неизвестный уровень сотрудничества")
	}
	for _, v := range []string{s.SkillbookCraftCost, s.EndgameCraftCost} {
		if v != "Normal" && v != "Expensive" {
			return fmt.Errorf("неизвестный вариант стоимости рецептов")
		}
	}
	for _, v := range s.multipliers() {
		if !(*v > 0 && *v <= maxInputValue) {
			return fmt.Errorf("Множители сервера: %s", numberRange(math.SmallestNonzeroFloat64, maxInputValue))
		}
	}
	for _, v := range []float64{s.ToolRepairPenalty, s.CraftGarbageRatio} {
		if !(v >= 0 && v <= 1) {
			return fmt.Errorf("допустимые проценты сервера от 0 до 100")
		}
	}
	return nil
}

func (s ServerSettings) expensive(r *recipe.Recipe) bool {
	if len(r.Expensive) == 0 {
		return false
	}
	if r.ID == "Laser" || r.ID == "ComputerLab" {
		return s.EndgameCraftCost == "Expensive"
	}
	return s.SkillbookCraftCost == "Expensive"
}

func (s ServerSettings) adjusted(a recipe.Stats) recipe.Stats {
	a.Grams = math.Ceil(a.Grams*s.WeightMultiplier - 1e-8)
	if a.Stack > 1 {
		a.Stack = math.Round(a.Stack * s.StackSizeMultiplier)
	}
	a.ShelfHours *= s.ShelfLifeMultiplier
	a.GrowthDays /= s.GrowthRateMultiplier
	return a
}
