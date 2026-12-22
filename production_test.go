package main

import (
	"encoding/csv"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProductionIndex(t *testing.T) {
	c, err := readCatalog()
	if err != nil {
		t.Fatal(err)
	}
	calc := check(t, c, defaults())
	stations := map[string]map[string]bool{}
	skills := map[string]string{}
	professions := map[string]bool{}
	recipesSeen := map[string]bool{}
	for _, id := range c.Order {
		if c.English[id] == "" {
			t.Errorf("%s has no English display name", id)
		}
		for _, r := range c.Production[id] {
			recipesSeen[r.ID] = true
			if stations[r.Station] == nil {
				stations[r.Station] = map[string]bool{}
			}
			stations[r.Station][id] = true
			if r.Skill != "" {
				if r.Profession == "" || skills[r.Skill] != "" && skills[r.Skill] != r.Profession {
					t.Errorf("inconsistent profession for %s", r.Skill)
				}
				skills[r.Skill] = r.Profession
				professions[r.Profession] = true
			}
			filter := ProductionFilter{Station: r.Station, Profession: r.Profession}
			if r.Skill == "" {
				filter.Profession = "none"
			}
			for _, minimum := range []bool{false, true} {
				result, err := calc.filteredTrace(id, minimum, filter)
				if err != nil {
					t.Fatal(err)
				}
				found := false
				for _, b := range result.Choices {
					if b.Station != c.Items[r.Station].Name || b.Station == "" || b.Profession != r.Profession || b.Yield <= 0 {
						t.Fatal(id, b.ID, filter)
					}
					found = found || b.ID == r.ID
				}
				if !found {
					t.Fatalf("missing recipe %s for %s", r.ID, id)
				}
			}
		}
	}
	if len(recipesSeen) != 1500 || len(professions) != 9 || len(skills) != 34 || len(stations) != 68 || len(stations["Workbench"]) != 36 || len(stations["CarpentryTable"]) != 138 {
		t.Fatal("unexpected recipe, profession, skill or station count", len(recipesSeen), len(professions), len(skills), len(stations))
	}
	for id, name := range map[string]string{"ChemicalDecontaminant": "Chemical Neutralizer", "Latrine": "Wooden Latrine", "IronOre": "Iron Ore", "PlanterPotRound": "Round Pot", "HomesteadClaimStake": "Homestead Claim Stake"} {
		if c.English[id] != name {
			t.Error(id, c.English[id])
		}
	}
}

func TestProductionFiltersAndExport(t *testing.T) {
	c, err := readCatalog()
	if err != nil {
		t.Fatal(err)
	}
	x := defaults()
	x.Prices["Board"] = 7
	calc := check(t, c, x)
	for _, tc := range []struct {
		station, profession string
		match               bool
	}{
		{"CarpentryTable", "Carpenter", true}, {"CarpentryTable", "Logging", true},
		{"Workbench", "Carpenter", false}, {"Workbench", "none", true},
		{"CarpentryTable", "none", false},
	} {
		r, err := calc.filteredTrace("Board", false, ProductionFilter{Station: tc.station, Profession: tc.profession})
		if err != nil || (len(r.Choices) > 0) != tc.match || r.Min != 7 {
			t.Fatalf("paired filters %+v, %v", tc, err)
		}
	}
	dir := t.TempDir()
	a := App{current: calc, file: filepath.Join(dir, "settings.json")}
	file, err := a.saveCSV([]string{"IronBar"}, ProductionFilter{Station: "Bloomery", Profession: "Smith"})
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(file) != filepath.Join(dir, "Exports") {
		t.Fatal(file)
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	rd := csv.NewReader(strings.NewReader(string(data)))
	rd.Comma = ';'
	rows, err := rd.ReadAll()
	if err != nil || len(rows) != 2 || rows[1][5] != "SmeltIron" || rows[1][11] != "Iron Bar" || rows[1][12] != "Smith" {
		t.Fatal(rows, err)
	}
}

func TestWindowSizes(t *testing.T) {
	for _, test := range []struct{ width, height, dpi, minW, minH uintptr }{
		{2560, 1380, 96, 1040, 680}, {1920, 1040, 144, 1560, 1020}, {1024, 650, 96, 1024, 650},
	} {
		w, h, mw, mh := windowSizes(test.width, test.height, test.dpi)
		if mw != test.minW || mh != test.minH || w < mw || h < mh || w > test.width || h > test.height {
			t.Fatal(w, h, mw, mh)
		}
	}
}
