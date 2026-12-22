package main

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPortableSettings(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	app, err := openApp(dir, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if app.state().SettingsFile != path {
		t.Fatal("wrong settings path")
	}
	var current Config
	data, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(data, &current) != nil || current.Theme != "system" || current.LaborKcal != 100 {
		t.Fatal("first launch must create settings in system mode", err)
	}
	current.Theme = "invalid"
	if _, err := app.change(current); err == nil || app.state().Config.Theme != "system" {
		t.Fatal("invalid theme accepted")
	}
}

func TestLargeSettingsPersist(t *testing.T) {
	dir := t.TempDir()
	a, err := openApp(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	x := a.state().Config
	x.LaborKcal = maxInputValue
	x.Rates["labor"] = maxInputValue
	x.Rates["carry"] = maxInputValue - .25
	x.Prices["IronOre"] = maxInputValue
	x.Server.CraftResourceMultiplier = maxInputValue
	if _, err := a.change(x); err != nil {
		t.Fatal(err)
	}
	a, err = openApp(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	y := a.state().Config
	if y.LaborKcal != x.LaborKcal || y.Rates["labor"] != x.Rates["labor"] || y.Rates["carry"] != x.Rates["carry"] || y.Prices["IronOre"] != x.Prices["IronOre"] || y.Server.CraftResourceMultiplier != x.Server.CraftResourceMultiplier {
		t.Fatal("large values did not survive restart")
	}
	// Older configurations may contain values beyond the new upper bound.
	y.Rates["labor"] = 1e100
	y.Prices["IronOre"] = 1e10
	y.Server.CraftResourceMultiplier = 1e100
	if _, err := a.change(y); err == nil {
		t.Fatal("new edits beyond the limit accepted")
	}
	if err := save(filepath.Join(dir, "settings.json"), y); err != nil {
		t.Fatal(err)
	}
	a, err = openApp(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	z := a.state().Config
	if !a.limitedOnLoad || z.Rates["labor"] != maxInputValue || z.Prices["IronOre"] != maxInputValue || z.Server.CraftResourceMultiplier != maxInputValue || z.Rates["carry"] != x.Rates["carry"] {
		t.Fatal("old numeric settings were not migrated", z)
	}
}

func TestMigrationAndTheme(t *testing.T) {
	dir, legacy := t.TempDir(), t.TempDir()
	old := filepath.Join(legacy, "settings.json")
	original := []byte(`{"Rates":{"labor":2.5},"GamePath":"missing","Stars":{"IronBar":true},"Prices":{"IronOre":1.85},"Crush":true}`)
	if err := os.WriteFile(old, original, 0600); err != nil {
		t.Fatal(err)
	}
	load := func() *App {
		t.Helper()
		app, err := openApp(dir, legacy)
		if err != nil {
			t.Fatal(err)
		}
		x := app.state().Config
		if !x.Crush || x.LaborKcal != 100 || x.Rates["labor"] != 2.5 || !x.Stars["IronBar"] || x.Prices["IronOre"] != 1.85 || x.GamePath != "missing" {
			t.Fatal(x)
		}
		return app
	}
	app := load()
	if app.state().Config.Theme != "system" {
		t.Fatal("old settings need the system default")
	}
	for _, theme := range []string{"dark", "light", "system"} {
		x := app.state().Config
		x.Theme = theme
		if _, err := app.change(x); err != nil {
			t.Fatal(err)
		}
		app = load()
		if app.state().Config.Theme != theme {
			t.Fatalf("did not persist %s", theme)
		}
	}
	if data, err := os.ReadFile(old); err != nil || string(data) != string(original) {
		t.Fatal("original settings modified")
	}
}

func TestRecipeDetails(t *testing.T) {
	c, err := readCatalog()
	if err != nil {
		t.Fatal(err)
	}
	x := defaults()
	x.Crush = true
	x.Rates["markup"] = 12.5
	x.Rates["electric"] = 2
	x.Rates["mechanical"] = 0.5
	x.Prices["IronOre"] = 2.5
	a := check(t, c, x)
	closeEnough := func(u, v float64) bool { return math.Abs(u-v) < 1e-8*math.Max(1, u) }
	for _, minimum := range []bool{false, true} {
		for id, ref := range a.Results {
			r, err := a.trace(id, minimum)
			if err != nil {
				t.Fatal(id, err)
			}
			refPrice := ref.Rec
			if minimum {
				refPrice = ref.Min
			}
			for j, b := range r.Choices {
				if j == 0 && !closeEnough(refPrice, b.Rec) {
					t.Fatalf("%s wrong best recipe %g != %g", id, refPrice, b.Rec)
				}
				if b.Yield <= 0 || b.Station == "" {
					t.Errorf("%s missing output or station", id)
				}
				sum := b.Work + b.Power
				for _, l := range b.Inputs {
					if l.Qty <= 0 || l.Name == "" {
						t.Fatalf("%s invalid input %+v", id, l)
					}
					src := a.Results[l.ID]
					price := src.Rec
					if minimum {
						price = src.Min
					}
					if !closeEnough(l.Cost, price*l.Qty) {
						t.Fatalf("%s input cost mismatch %s", id, l.ID)
					}
					sum += l.Cost
				}
				if !closeEnough(sum, b.Cost) || !closeEnough(sum*b.Share/b.Yield, b.Rec) {
					t.Fatal(id, b.ID)
				}
			}
		}
	}
	x.Prices["IronBar"] = 10
	a = check(t, c, x)
	d, err := a.trace("IronBar", false)
	if err != nil || !d.Custom || d.Min != 10 || len(d.Choices) == 0 {
		t.Fatal("manual price must not hide recipe", err)
	}
}

func TestSettings(t *testing.T) {
	dir := t.TempDir()
	x := defaults()
	x.GamePath = filepath.Join(dir, "MissingGame")
	x.Prices["IronOre"] = 4.2
	x.Rates["labor"] = 1.5
	x.Stars["IronBar"] = true
	if err := save(filepath.Join(dir, "settings.json"), x); err != nil {
		t.Fatal(err)
	}
	a, err := openApp(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if a.pack != nil || a.status.Error == "" {
		t.Fatal("no fallback")
	}
	x.Crush = true
	x.LaborKcal = 250.5
	if _, err := a.change(x); err != nil {
		t.Fatal(err)
	}
	other, err := openApp(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	c := other.state().Config
	if !c.Crush || !c.Stars["IronBar"] || c.LaborKcal != 250.5 || c.Rates["labor"] != 1.5 || c.Prices["IronOre"] != 4.2 {
		t.Fatal(c)
	}
	x.GamePath = filepath.Join(dir, "invalid")
	if _, err := other.change(x); err == nil {
		t.Fatal("invalid folder should be rejected")
	}
	csv, err := other.export([]string{"IronOre", "IronBar"}, ProductionFilter{})
	if err != nil || !strings.Contains(csv, ";4,20;") {
		t.Fatal(csv, err)
	}
}
func TestMissingGameExecutable(t *testing.T) {
	dir := t.TempDir()
	x := defaults()
	x.GamePath = filepath.Join(dir, "Old installation", "Eco.exe")
	if err := save(filepath.Join(dir, "settings.json"), x); err != nil {
		t.Fatal(err)
	}
	a, err := openApp(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	state := a.state()
	if a.pack != nil || len(state.Rows) != 1535 || state.Icons.Found != 0 {
		t.Fatal("expected the embedded catalogue without game icons")
	}
	detail, err := a.detail("Brick", false, ProductionFilter{})
	if err != nil || len(detail.Choices) == 0 || len(detail.Choices[0].Inputs) == 0 {
		t.Fatal("missing embedded recipe", err)
	}
	next := copyConfig(state.Config)
	next.Prices["Brick"] = 2.45
	next.Server.CraftTimeMultiplier = 1.5
	if _, err := a.change(next); err != nil {
		t.Fatal("saving prices must not require Eco", err)
	}
	reopened, err := openApp(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	s := reopened.state()
	if s.Config.Prices["Brick"] != 2.45 || s.Config.Server.CraftTimeMultiplier != 1.5 {
		t.Fatal("settings lost after restart")
	}
}

func TestAuto(t *testing.T) {
	if os.Getenv("ECO_DIR") == "" {
		t.Skip("set ECO_DIR to test Steam discovery")
	}
	a, err := openApp(t.TempDir(), "")
	if err != nil {
		t.Fatal(err)
	}
	if a.status.Found < 1500 || a.status.Error != "" {
		t.Fatal("autodetection")
	}
	x := defaults()
	x.GamePath = filepath.Join(os.Getenv("ECO_DIR"), "Eco.exe")
	s, err := a.change(x)
	if err != nil || s.Icons.Found < 1500 {
		t.Fatal(err, s.Icons)
	}
	if s.Config.GamePath != os.Getenv("ECO_DIR") {
		t.Fatal(s.Config.GamePath)
	}
	if a.pack.Image("IronBar") == nil || a.pack.Image("IronOre") == nil || a.pack.Image("notAnItem") != nil {
		t.Fatal("icon retrieval")
	}
}
