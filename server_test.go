package main

import (
	"encoding/json"
	"maps"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestNeutralEconomy(t *testing.T) {
	c, err := readCatalog()
	if err != nil {
		t.Fatal(err)
	}
	x := defaults()
	if len(x.Rates) != 17 || x.Crush || len(x.Prices) != 0 || x.Rates["labor"] != 1 || x.Rates["yield"] != 4 {
		t.Fatal(x)
	}
	for key, v := range x.Rates {
		if key != "labor" && key != "yield" && v != 0 {
			t.Errorf("%s unexpected rate %g", key, v)
		}
	}
	a := check(t, c, x)
	if a.shown("IronOre") != (Price{.1, .1}) || a.shown("IronBar") != (Price{.41, .41}) {
		t.Fatal("neutral prices", a.shown("IronOre"), a.shown("IronBar"))
	}
	for id, r := range a.Results {
		if r.Known && math.Abs(r.Min-r.Rec) > 1e-8 {
			t.Errorf("%s had an extra charge", id)
		}
		for _, b := range r.Choices {
			var units float64
			for _, o := range b.Outputs {
				units += o.Qty
			}
			if math.Abs(b.Cost/units-b.Min) > 1e-8 {
				t.Errorf("%s wrong neutral allocation", id)
			}
		}
	}
}

func TestServerRecipes(t *testing.T) {
	c, err := readCatalog()
	if err != nil {
		t.Fatal(err)
	}
	x := defaults()
	x.Server.CraftResourceMultiplier = .5
	x.Server.CraftTimeMultiplier = 2
	x.Server.FuelEfficiencyMultiplier = 4
	x.Server.SkillbookCraftCost = "Expensive"
	x.Rates["electric"] = 1
	a := check(t, c, x)
	for _, minimum := range []bool{false, true} {
		d, err := a.trace("Brick", minimum)
		if err != nil {
			t.Fatal(err)
		}
		b := d.Choices[0]
		if b.Minutes != .64 || b.Calories != 15 || b.Yield != 1 || len(b.Inputs) != 3 || b.Inputs[0].Qty != .5 || b.Inputs[1].Qty != 2 || b.Inputs[2].Qty != .006 || b.Inputs[2].Tag != "Топливо" {
			t.Fatal(b)
		}
	}
	b := a.Results["Laser"].Choices[0]
	if b.Expensive || b.Power != 20 || len(b.Inputs) != 7 {
		t.Fatal(b)
	}
	if !a.Results["BakingSkillBook"].Choices[0].Expensive {
		t.Fatal("skillbook not switched")
	}
	x.Server.EndgameCraftCost = "Expensive"
	a = check(t, c, x)
	count := 0
	for id, r := range a.Results {
		for _, b := range r.Choices {
			if !b.Expensive {
				continue
			}
			count++
			if b.Inputs[0].Qty <= 0 {
				t.Fatal(id)
			}
			if _, err := a.trace(id, true); err != nil {
				t.Fatal(err)
			}
		}
	}
	if count != 30 {
		t.Errorf("got %d alternate recipes", count)
	}
	b = a.Results["Laser"].Choices[0]
	if !b.Expensive || len(b.Inputs) != 6 || b.Inputs[0].Qty != 40 || b.Inputs[5].ID != "Radiator" {
		t.Fatal(b)
	}
	if check(t, c, defaults()).Results["Brick"].Choices[0].Inputs[0].Qty != 1 {
		t.Fatal("mutated catalogue")
	}
	x.Server.FuelEfficiencyMultiplier = 0
	if _, err := c.calculate(x); err == nil {
		t.Fatal("division by zero accepted")
	}
}

func TestServerProperties(t *testing.T) {
	c, err := readCatalog()
	if err != nil {
		t.Fatal(err)
	}
	x := defaults()
	before := check(t, c, x)
	s := &x.Server
	s.CollaborationLevel = "SinglePlayer"
	s.WeightMultiplier = .25
	s.StackSizeMultiplier = 1.5
	s.GrowthRateMultiplier = 2
	s.ShelfLifeMultiplier = 3
	s.CraftGarbageRatio = .18
	s.ToolRepairPenalty = .1
	after := check(t, c, x)
	for id := range before.Results {
		if before.shown(id) != after.shown(id) {
			t.Fatal(id, "unexpected surcharge")
		}
	}
	bar := s.adjusted(c.Stats["IronBar"])
	wheat := s.adjusted(c.Stats["Wheat"])
	if bar.Grams != 3750 || bar.Stack != 30 || wheat.GrowthDays != .4 || wheat.ShelfHours != 2160 {
		t.Fatal(bar, wheat)
	}
}

func TestPortableUpgrade(t *testing.T) {
	for _, custom := range []bool{false, true} {
		dir := t.TempDir()
		old := legacyConfig()
		if custom {
			old.Rates["manual"] = .9
		}
		file := filepath.Join(dir, "settings.json")
		data, err := json.Marshal(map[string]any{"Theme": "dark", "Rates": old.Rates, "GamePath": filepath.Join(dir, "missing"), "Stars": map[string]bool{"GoldOre": true}, "Prices": map[string]float64{"IronBar": 36.75}})
		if err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(file, data, 0600); err != nil {
			t.Fatal(err)
		}
		app, err := openApp(dir, "")
		if err != nil {
			t.Fatal(err)
		}
		x := app.state().Config
		want := defaults().Rates
		if custom {
			want = old.Rates
		}
		if !maps.Equal(x.Rates, want) || x.Theme != "dark" || x.Prices["IronBar"] != 36.75 || !x.Stars["GoldOre"] || x.Server != defaultServer() {
			t.Fatal(x)
		}
		x.Server.CraftTimeMultiplier = .5
		x.Server.CollaborationLevel = "LowCollaboration"
		x.Server.EndgameCraftCost = "Expensive"
		x.Rates["markup"] = 12.5
		prices, err := app.previewPrices(x)
		if err != nil || prices["IronBar"].Min == 36.75 || app.state().Config.Server.CraftTimeMultiplier != 1 {
			t.Fatal(err, prices)
		}
		if _, err = app.change(x); err != nil {
			t.Fatal(err)
		}
		app, err = openApp(dir, "")
		if err != nil {
			t.Fatal(err)
		}
		y := app.state().Config
		if y.Server != x.Server || y.Rates["markup"] != 12.5 || y.Prices["IronBar"] != 36.75 {
			t.Fatal(y)
		}
	}
}
