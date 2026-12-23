package main

import (
	"slices"
	"strings"
	"testing"
)

func TestRecipeIngredientFilters(t *testing.T) {
	c, err := readCatalog()
	if err != nil {
		t.Fatal(err)
	}
	x := defaults()
	x.Prices["IronBar"] = 17
	a := &App{current: check(t, c, x)}
	m := newModel(a)
	m.tab = 1
	for _, tc := range []struct {
		item, station, profession string
		ingredients               []string
		any                       bool
		want                      []string
	}{
		{"Brick", "", "", []string{"WetBrick", "Mortar", "Peat"}, false, []string{"Brick"}},
		{"Brick", "", "", []string{"Clay"}, false, nil}, // only used upstream
		{"IronBar", "", "", []string{"IronConcentrate", "IronScrap"}, false, nil},
		{"IronBar", "Bloomery", "", []string{"IronScrap"}, false, nil},
		{"IronBar", "BlastFurnace", "Smith", []string{"IronScrap"}, false, nil},
		{"IronBar", "BlastFurnace", "Recycling", []string{"IronScrap"}, false, []string{"RecycledIronBar"}},
		{"IronBar", "", "", []string{"IronConcentrate", "IronScrap"}, true, []string{"IronBar", "RecycledIronBar", "SmeltIron"}},
		{"Board", "Sawmill", "", []string{"WoodPulp", "WoodScrap"}, false, nil},
		{"Board", "Sawmill", "", []string{"WoodPulp", "WoodScrap"}, true, []string{"ParticleBoards", "RecycledBoards"}},
		{"StoneAxe", "", "none", []string{"OakLog", "Granite"}, false, []string{"StoneAxe"}},
		{"StoneAxe", "", "", []string{"OakLog", "BirchLog"}, false, nil},
		{"StoneAxe", "", "", []string{"OakLog", "BirchLog"}, true, []string{"StoneAxe"}},
		{"Flour", "", "", []string{"Gasoline"}, false, []string{"ProcessedFlour"}},
		{"CrushedIronOre", "Arrastra", "", []string{"IronOre"}, false, []string{"CrushedIronOre"}},
		{"Laser", "", "", []string{"Fuse"}, false, []string{"Laser"}},
		{"ComputerLab", "", "", []string{"AdvancedMasonryUpgrade"}, false, nil},
	} {
		f := ProductionFilter{Station: tc.station, Profession: tc.profession, Ingredients: tc.ingredients, Any: tc.any}
		m.v().ProductionFilter = f
		m.resetList()
		if got := slices.ContainsFunc(m.rows, func(i Listing) bool { return i.ID == tc.item }); got != (len(tc.want) > 0) {
			t.Errorf("%s listed=%t for %+v", tc.item, got, f)
		}
		for _, minimum := range []bool{false, true} {
			r, err := a.detail(tc.item, minimum, f)
			if err != nil {
				t.Fatal(err)
			}
			var ids []string
			for _, b := range r.Choices {
				ids = append(ids, b.ID)
			}
			slices.Sort(ids)
			if !slices.Equal(ids, tc.want) {
				t.Errorf("%s %+v got %v, want %v", tc.item, f, ids, tc.want)
			}
			if tc.item == "IronBar" && (!r.Custom || r.Min != 17) {
				t.Error("filter changed custom price")
			}
		}
	}
	data, err := a.export([]string{"IronBar"}, ProductionFilter{Ingredients: []string{"IronScrap"}})
	if err != nil || !strings.Contains(data, ";RecycledIronBar;") || !strings.Contains(data, ";17,00;") {
		t.Fatal("wrong recipe or price exported", data, err)
	}
	x.Server.EndgameCraftCost = "Expensive"
	a.current = check(t, c, x)
	m.v().ProductionFilter = ProductionFilter{Ingredients: []string{"AdvancedMasonryUpgrade"}}
	m.install(a.state())
	if !slices.ContainsFunc(m.rows, func(i Listing) bool { return i.ID == "ComputerLab" }) ||
		!slices.Contains(m.newIngredientPicker().rows, "AdvancedMasonryUpgrade") {
		t.Fatal("catalogue did not follow the expensive server variant")
	}
	r, err := a.detail("Laser", false, ProductionFilter{Ingredients: []string{"Fuse"}})
	if err != nil || len(r.Choices) != 0 {
		t.Error("normal recipe leaked into expensive variant", err)
	}
}

func TestIngredientChoiceAndHistory(t *testing.T) {
	c, err := readCatalog()
	if err != nil {
		t.Fatal(err)
	}
	x := defaults()
	x.Stars["Brick"] = true
	m := newModel(&App{current: check(t, c, x)})
	m.showUses("IronOre")
	if m.tab != 1 || !slices.ContainsFunc(m.rows, func(i Listing) bool { return i.ID == "CrushedIronOre" }) {
		t.Fatal("missing resource production route")
	}
	m.back()
	if m.tab != 0 || m.v().id != "IronOre" {
		t.Fatal("back from ingredient search")
	}
	m.tab = 1
	v := m.v()
	v.query, v.category, v.Station, v.favorites = "кирпич", m.index["Brick"].Category, "Kiln", true
	m.resetList()
	p := m.newIngredientPicker()
	seen := map[string]bool{}
	for _, id := range p.rows {
		if seen[id] || m.index[id].Name == "" {
			t.Fatal("duplicate or unknown ingredient", id)
		}
		seen[id] = true
	}
	for _, id := range []string{"WetBrick", "WoodScrap", "Peat", "Gasoline", "OakLog", "Granite"} {
		if !seen[id] {
			t.Fatal("missing ingredient", id)
		}
	}
	for _, q := range []string{"Сырой кирпич", "wet brick", "WetBrick", "wet_brick"} {
		p.kind, p.query = 2, q
		p.search(m)
		if !slices.Equal(p.rows, []string{"WetBrick"}) {
			t.Fatal(q, p.rows)
		}
	}
	p.toggle(m, "WetBrick")
	p.kind, p.query = 1, "березовое бревно"
	p.search(m)
	if !slices.Equal(p.rows, []string{"BirchLog"}) {
		t.Fatal("resource search", p.rows)
	}
	p.toggle(m, "BirchLog")
	if p.preview != 0 || len(v.Ingredients) != 0 || len(m.rows) != 1 {
		t.Fatal("preview not isolated")
	}
	m.setIngredients(p.Ingredients, false)
	if len(m.rows) != p.preview || v.Station != "Kiln" {
		t.Fatal("conflicting station silently reset")
	}
	m.setIngredients(p.Ingredients, true)
	// Both Brick and Charcoal match the station. Only Brick passes the
	// additional text, category and favorites filters in the list.
	if len(m.rows) != 1 || v.id != "Brick" || m.stations["Kiln"] != 2 {
		t.Fatal("ingredient union or active filters ignored")
	}
	draft := m.newIngredientPicker()
	draft.toggle(m, "WetBrick")
	if draft.preview != 0 || !slices.Equal(v.Ingredients, []string{"WetBrick", "BirchLog"}) {
		t.Fatal("draft changed live selection")
	}
	m.drill("WetBrick")
	m.drill("Clay")
	m.back()
	m.back()
	if !v.Any || !slices.Equal(v.Ingredients, []string{"WetBrick", "BirchLog"}) || v.id != "Brick" {
		t.Fatal("filter lost after inspecting an ingredient")
	}
	m.setIngredients(nil, false)
	if v.Station != "Kiln" || v.query != "кирпич" || !v.favorites || v.category == "" || len(m.rows) != 1 {
		t.Fatal("ingredient reset changed other filters")
	}
}

func TestOverlappingIngredientGroups(t *testing.T) {
	slots := [][]string{{"A", "B"}, {"A"}}
	if !fitsInputs([]string{"A", "B"}, slots) || fitsInputs([]string{"B", "C"}, slots) {
		t.Fatal("expected assignment of A to the specific input and B to the group")
	}
}
