package main

import (
	"math"
	"os"
	"strconv"
	"strings"
	"testing"
)

func check(t *testing.T, c *Catalog, x Config) *Calculation {
	t.Helper()
	a, err := c.calculate(x)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestLaborRate(t *testing.T) {
	c, err := readCatalog()
	if err != nil {
		t.Fatal(err)
	}
	x := defaults()
	if x.LaborKcal != 100 || x.Rates["labor"] != 1 {
		t.Fatal("unexpected default labor rate", x)
	}
	x.LaborKcal = 200
	a := check(t, c, x)
	if got := a.shown("IronOre"); got != (Price{.05, .05}) {
		t.Fatal("mining", got)
	}
	if b := a.Results["Brick"].Choices[0]; b.Calories != 15 || b.Work != .075 {
		t.Fatal("crafting", b.Calories, b.Work)
	}

	// Equivalent rates must agree across the entire catalogue, including
	// tool repair, hunting supplies and recipes with multiple stages.
	x.Rates["repair"] = 5
	x.Rates["markup"] = 12
	x.Prices["CopperOre"] = 2
	a = check(t, c, x)
	y := copyConfig(x)
	y.LaborKcal, y.Rates["labor"] = 100, .5
	b := check(t, c, y)
	for id, result := range a.Results {
		if got := b.Results[id].Price; result.Price != got {
			t.Errorf("%s: 200 kcal for 1 coin gave %v, 100 kcal for half a coin gave %v", id, result.Price, got)
		}
	}
	x.Rates["labor"] = 0
	free := check(t, c, x)
	if free.shown("IronOre").Min != 0 || free.Results["Brick"].Choices[0].Work != 0 || free.shown("CopperOre").Min != 2 {
		t.Fatal("zero labor rate or manual price ignored")
	}
	for _, invalid := range []float64{-1, 0, math.NaN(), math.Inf(1), maxInputValue + 1} {
		x.LaborKcal = invalid
		if _, err := c.calculate(x); err == nil {
			t.Errorf("accepted %g kcal", invalid)
		}
	}
}

func TestNumericLimits(t *testing.T) {
	for _, v := range []float64{0, math.SmallestNonzeroFloat64, 1e9, maxInputValue - .25, maxInputValue} {
		got, err := inputNumber(editNumber(v), 0, maxInputValue)
		if err != nil || got != v {
			t.Fatalf("round trip %g: %g, %v", v, got, err)
		}
	}
	for _, text := range []string{"-1", "4294967296", "4294967295.25", "1e309", "1e-500", "NaN", "Inf", "0x1p0", "1_000"} {
		if _, err := inputNumber(text, 0, maxInputValue); err == nil {
			t.Errorf("accepted %q", text)
		}
	}
	if n, err := inputQuantity("4294967295"); err != nil || n != maxInputValue {
		t.Fatal("maximum quantity rejected", n, err)
	}
	for _, text := range []string{"0", "-1", "4294967296", "1.5"} {
		if _, err := inputQuantity(text); err == nil {
			t.Errorf("accepted quantity %s", text)
		}
	}
	if up(math.MaxFloat64) != math.MaxFloat64 || round(math.MaxFloat64) != math.MaxFloat64 {
		t.Fatal("rounding overflow")
	}
	c, err := readCatalog()
	if err != nil {
		t.Fatal(err)
	}
	x := defaults()
	x.LaborKcal = maxInputValue
	x.Rates["labor"] = maxInputValue
	a := check(t, c, x)
	if p := a.shown("IronOre"); p != (Price{10, 10}) {
		t.Fatal("equal large labor parameters", p)
	}
	x.LaborKcal = math.SmallestNonzeroFloat64
	x.Rates["repair"] = maxInputValue
	x.Rates["markup"] = maxInputValue
	x.Rates["yield"] = maxInputValue
	x.Rates["share"] = 100
	x.Prices["CopperOre"] = maxInputValue
	x.Server.CraftResourceMultiplier = maxInputValue
	x.Server.CraftTimeMultiplier = maxInputValue
	x.Server.FuelEfficiencyMultiplier = maxInputValue
	a = check(t, c, x)
	if !math.IsInf(a.shown("IronOre").Min, 1) || a.shown("CopperOre").Min != maxInputValue {
		t.Fatal("overflow or manual price lost", a.shown("IronOre"), a.shown("CopperOre"))
	}
	for id, result := range a.Results {
		if math.IsNaN(result.Min) || math.IsNaN(result.Rec) || result.Min < 0 || result.Rec < 0 {
			t.Errorf("%s invalid price %v", id, result.Price)
		}
		for _, batch := range result.Choices {
			for _, value := range []float64{batch.Min, batch.Rec, batch.Work, batch.Power, batch.Materials, batch.Cost} {
				if math.IsNaN(value) || value < 0 {
					t.Errorf("%s invalid recipe value %g", id, value)
				}
			}
		}
	}
	x.Rates["labor"] = 0
	x.Server.CraftResourceMultiplier = math.SmallestNonzeroFloat64
	x.Server.FuelEfficiencyMultiplier = math.SmallestNonzeroFloat64
	a = check(t, c, x)
	if a.shown("IronOre").Min != 0 || a.Results["Brick"].Choices[0].Work != 0 {
		t.Fatal("zero costs must stay zero with extreme parameters")
	}
}

// Keep checking all original prices against the offline regression fixture.
func legacyConfig() Config {
	x := defaults()
	x.Rates = map[string]float64{
		"labor": 1, "repair": 5, "carry": .05, "manual": .1, "fish": .4, "markup": 0, "share": 80,
		"electric": 0, "mechanical": 0, "cleanup": 16, "yield": 4, "split": 1,
		"Coal": .09, "Sulfur": .14, "IronOre": .14, "CopperOre": .24, "GoldOre": .49,
	}
	return x
}
func TestCatalogRegression(t *testing.T) {
	c, err := readCatalog()
	if err != nil {
		t.Fatal(err)
	}
	a := check(t, c, legacyConfig())
	data, err := os.ReadFile("testdata/prices.tsv")
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		cols := strings.Split(strings.TrimSpace(line), "\t")
		id := cols[0]
		if len(cols) != 4 || seen[id] || a.Results[id] == nil {
			t.Fatal(line)
		}
		seen[id] = true
		r := a.Results[id]
		v := a.shown(id)
		if cols[1] == "-" {
			if r.Known {
				t.Error(id, "missing manual price")
			}
			continue
		}
		min, _ := strconv.ParseFloat(cols[1], 64)
		rec, _ := strconv.ParseFloat(cols[2], 64)
		if !r.Known || math.Abs(v.Min-min) > 0.00001 || math.Abs(v.Rec-rec) > 0.00001 {
			t.Errorf("%s got %v expected %v", id, v, cols)
		}
		if cols[3] != "-" && (len(r.Choices) == 0 || r.Choices[0].ID != cols[3]) {
			t.Errorf("%s: wrong recipe, expected %s", id, cols[3])
		}
	}
	if len(seen) != 1535 || len(seen) != len(c.Items) {
		t.Fatal(len(seen))
	}
}
func TestChanges(t *testing.T) {
	c, err := readCatalog()
	if err != nil {
		t.Fatal(err)
	}
	x := legacyConfig()
	x.Crush = true
	a := check(t, c, x)
	for i, want := range map[string]Price{"IronBar": {.8, 1.08}, "GoldBar": {3.12, 7.04}, "CopperBar": {1.2, 1.87}} {
		if p := a.shown(i); p != want {
			t.Errorf("%s got %v expected %v", i, p, want)
		}
	}
	x.Prices["IronOre"] = 2
	x.Rates["markup"] = 20
	a = check(t, c, x)
	if a.shown("IronBar").Min <= .8 || a.shown("IronOre").Rec != 2.4 {
		t.Fatal("price override")
	}
	x.Rates["yield"] = 0
	if _, err := c.calculate(x); err == nil {
		t.Fatal("invalid yield")
	}
}
