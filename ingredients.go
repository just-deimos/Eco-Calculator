package main

import (
	"eco-calculator/internal/recipe"
	"slices"
	"strings"
)

type productionMethod struct {
	recipe.Method
	// Each position accepts exactly one item, possibly from a group.
	inputs [][]string
}

const (
	ingredientRowH = 60
	selectedRowH   = 44
)

func (a *Calculation) method(r *recipe.Recipe) productionMethod {
	parts, fuel, _ := a.Server.recipeInputs(r)
	m := productionMethod{Method: r.Method, inputs: make([][]string, 0, len(parts)+1)}
	for _, part := range parts {
		m.inputs = append(m.inputs, a.alternatives(part.ID))
	}
	if fuel != "" {
		m.inputs = append(m.inputs, []string{fuel})
	}
	return m
}

type ProductionFilter struct {
	Profession, Station string
	Ingredients         []string
	Any                 bool
}

func (f ProductionFilter) active() bool {
	return f.Station != "" || f.Profession != "" || len(f.Ingredients) != 0
}

func (f ProductionFilter) matches(m productionMethod) bool {
	if f.Station != "" && f.Station != m.Station {
		return false
	}
	if f.Profession == "none" {
		if m.Skill != "" {
			return false
		}
	} else if f.Profession != "" && f.Profession != m.Profession && f.Profession != m.Skill {
		return false
	}
	return f.matchesIngredients(m)
}

func (f ProductionFilter) matchesIngredients(m productionMethod) bool {
	if len(f.Ingredients) == 0 {
		return true
	}
	if f.Any || len(f.Ingredients) == 1 {
		for _, options := range m.inputs {
			for _, id := range f.Ingredients {
				if slices.Contains(options, id) {
					return true
				}
			}
		}
		return false
	}
	return fitsInputs(f.Ingredients, m.inputs)
}

// Two kinds of logs cannot fill a single #Wood position. Try another
// assignment if an item can fill both a specific position and a group.
func fitsInputs(ids []string, inputs [][]string) bool {
	if len(ids) > len(inputs) {
		return false
	}
	used := make([]bool, len(inputs))
	var assign func(int) bool
	assign = func(n int) bool {
		if n == len(ids) {
			return true
		}
		for i, options := range inputs {
			if used[i] || !slices.Contains(options, ids[n]) {
				continue
			}
			used[i] = true
			if assign(n + 1) {
				return true
			}
			used[i] = false
		}
		return false
	}
	return assign(0)
}

func (f ProductionFilter) accepts(i Listing) bool {
	if !f.active() {
		return !i.Base
	}
	return slices.ContainsFunc(i.Methods, f.matches)
}

func (m *model) ingredientOptions() []choice {
	names := map[string]string{}
	for _, i := range m.st.Rows {
		for _, method := range i.Methods {
			for _, input := range method.inputs {
				for _, id := range input {
					names[id] = m.index[id].Name
				}
			}
		}
	}
	return options(names)
}

func (m *model) showUses(id string) {
	m.history = append(m.history, step{m.tab, m.views})
	minimum := m.v().minimum
	m.tab = 1
	*m.v() = catalogView{qty: 1, minimum: minimum, ProductionFilter: ProductionFilter{Ingredients: []string{id}}}
	m.filter()
}

// Edits are isolated from the catalogue and its navigation history until Apply.
type ingredientPicker struct {
	ProductionFilter
	query                  string
	kind                   int
	rows                   []string
	offset, selectedOffset int
	preview                int
	cursor, columns, pageH int
	selectionH             int
}

func (m *model) newIngredientPicker() *ingredientPicker {
	p := &ingredientPicker{ProductionFilter: m.v().ProductionFilter}
	p.Ingredients = slices.Clone(p.Ingredients)
	p.search(m)
	p.count(m)
	return p
}

func (p *ingredientPicker) search(m *model) {
	p.cursor = -1
	p.offset = 0
	p.rows = p.rows[:0]
	q := fold(p.query)
	for _, c := range m.ingredients {
		i := m.index[c.key]
		if p.kind == 1 && !i.Base || p.kind == 2 && i.Base {
			continue
		}
		if strings.Contains(m.matches[i.ID], q) {
			p.rows = append(p.rows, i.ID)
		}
	}
}

func (p *ingredientPicker) count(m *model) {
	p.preview = 0
	q := fold(m.v().query)
	for _, i := range m.st.Rows {
		if m.visibleInList(i, q) && p.accepts(i) {
			p.preview++
		}
	}
}

func (p *ingredientPicker) toggle(m *model, id string) {
	if n := slices.Index(p.Ingredients, id); n >= 0 {
		p.Ingredients = slices.Delete(p.Ingredients, n, n+1)
	} else {
		p.Ingredients = append(p.Ingredients, id)
		p.selectedOffset = max(0, len(p.Ingredients)*selectedRowH-p.selectionH)
	}
	p.count(m)
}

func (m *model) setIngredients(ids []string, anyMatch bool) {
	v := m.v()
	v.Ingredients = ids
	v.Any = anyMatch && len(ids) > 0
	v.filterOffset = 0
	m.resetList()
}
