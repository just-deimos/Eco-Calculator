package main

import (
	"eco-calculator/internal/recipe"
	"fmt"
	"math"
	"sort"
	"strings"
)

type Price struct{ Min, Rec float64 }
type Line struct {
	ID, Name, Tag        string
	Qty, Cost, UnitPrice float64
}
type Batch struct {
	ID, Station, Energy                                           string
	Profession, Skill                                             string
	Level                                                         int
	Yield, Minutes, Calories, Share, Materials, Work, Power, Cost float64
	Price
	Inputs, Outputs []Line
	Garbage         []recipe.Part
	Expensive       bool
}
type Result struct {
	Price
	Known, Custom bool
	Choices       []Batch
	Lines         []Line
	Explanation   string
}
type Calculation struct {
	*Catalog
	Config
	Results  map[string]*Result
	visiting map[string]bool
}

func round(v float64) float64 {
	// At this magnitude float64 already has a spacing greater than one cent.
	if v >= 1<<46 {
		return v
	}
	return math.Round(v*100+1e-8) / 100
}
func up(v float64) float64 {
	if v >= 1<<46 {
		return v
	}
	if v > 0 && v < .01 {
		return .01
	}
	return math.Ceil(math.Round(v*1e8)/1e6) / 100
}

// Keep the usual calculation for ordinary values. When an intermediate
// multiplication or division overflows or underflows, combine the binary
// exponents separately so only the final result needs to fit in float64.
func scaledValue(ordinary float64, factors, divisors []float64) float64 {
	if ordinary > 0 && ordinary <= math.MaxFloat64 {
		return ordinary
	}
	for _, v := range factors {
		if v == 0 {
			return 0
		}
	}
	mantissa, exponent := 1.0, 0
	for _, v := range factors {
		if math.IsInf(v, 1) {
			return math.Inf(1)
		}
		f, e := math.Frexp(v)
		mantissa *= f
		exponent += e
	}
	for _, v := range divisors {
		f, e := math.Frexp(v)
		mantissa /= f
		exponent -= e
	}
	return math.Ldexp(mantissa, exponent)
}

func (a *Calculation) toolCost(actions, output float64) float64 {
	repair := 1 + a.Rates["repair"]/100
	return scaledValue(a.action()*actions/output, []float64{20, a.Rates["labor"], repair, actions}, []float64{a.LaborKcal, output})
}
func (c *Catalog) calculate(x Config) (*Calculation, error) {
	if err := c.validate(x); err != nil {
		return nil, err
	}
	calc := &Calculation{c, x, make(map[string]*Result), make(map[string]bool)}
	for _, id := range c.Order {
		if _, err := calc.solve(id); err != nil {
			return nil, err
		}
	}
	return calc, nil
}
func (a *Calculation) laborCost(kcal float64) float64 {
	return scaledValue(kcal/a.LaborKcal*a.Rates["labor"], []float64{kcal, a.Rates["labor"]}, []float64{a.LaborKcal})
}
func (a *Calculation) action() float64 { return a.laborCost(20) * (1 + a.Rates["repair"]/100) }
func (a *Calculation) markup() float64 { return 1 + a.Rates["markup"]/100 }
func (a *Calculation) raw(i Item, r *Result) error {
	p := a.Rates
	add := func(name string, v float64) { r.Lines = append(r.Lines, Line{Name: name, Cost: v}); r.Min += v }
	f := func(v float64) string { return strings.ReplaceAll(fmt.Sprintf("%.6g", v), ".", ",") }
	switch i.Mode {
	case "mine":
		add("Разрушение блока", a.toolCost(i.Factor, p["yield"]))
		add("Докол обломков", a.toolCost(p["split"], p["yield"]))
		r.Explanation = fmt.Sprintf("Твёрдость %s, ещё %s уд. на обломки. Выход %s шт. с блока.", f(i.Factor), f(p["split"]), f(p["yield"]))
	case "wood":
		add("Валка и разделка", a.toolCost(i.Factor, i.Yield))
		add("Уборка ветвей", a.toolCost(p["cleanup"], i.Yield))
		r.Explanation = fmt.Sprintf("%s действий на ствол и %s на уборку. Выход %s шт.", f(i.Factor), f(p["cleanup"]), f(i.Yield))
	case "tool":
		add("Работа инструментом", a.toolCost(1, i.Factor))
	case "pick":
		add("Сбор урожая", p["manual"]/i.Factor)
	case "hunt":
		birch, err := a.solve("BirchLog")
		if err != nil {
			return err
		}
		add("Выстрелы", a.toolCost(i.Factor, 1))
		add("Изготовление стрел", (a.laborCost(20)+birch.Min/2)*i.Factor)
	case "fish":
		add("Улов по выходу филе", p["fish"]*i.Factor)
	case "side":
	case "manual":
		return nil
	default:
		return fmt.Errorf("неизвестная модель %s", i.Mode)
	}
	if i.Mode != "fish" {
		add("Сбор и перенос", p["carry"])
	}
	r.Known = true
	if i.Base {
		r.Min = up(r.Min)
	}
	extra := p[i.ID]
	if extra > 0 {
		r.Lines = append(r.Lines, Line{Name: "Доступ к залежи", Tag: "access", Cost: extra})
	}
	r.Rec = (r.Min + extra) * a.markup()
	if i.Base {
		r.Rec = round(r.Rec)
	}
	return nil
}

// Keep full precision inside the production chain. Only gathered base
// resources enter the next recipe at their listed (cent-rounded) price.
func (a *Calculation) solve(id string) (*Result, error) {
	if r, ok := a.Results[id]; ok {
		return r, nil
	}
	if a.visiting[id] {
		return nil, fmt.Errorf("цикл рецептов для %s", id)
	}
	a.visiting[id] = true
	defer delete(a.visiting, id)
	i := a.Items[id]
	r := &Result{}
	if price, ok := a.Prices[id]; ok {
		r.Price = Price{price, max(price, round(price*a.markup()))}
		r.Known = true
		r.Custom = true
	} else if i.Mode == "craft" || (i.Base && a.Crush && len(a.Routes[id]) > 0) {
		for _, route := range a.Routes[id] {
			b, err := a.batch(id, route, false)
			if err != nil {
				return nil, err
			}
			r.Choices = append(r.Choices, b)
			if !r.Known || b.Min < r.Min {
				r.Min = b.Min
			}
			if !r.Known || b.Rec < r.Rec {
				r.Rec = b.Rec
			}
			r.Known = true
		}
		sort.SliceStable(r.Choices, func(i, j int) bool { return r.Choices[i].Rec < r.Choices[j].Rec })
	} else if err := a.raw(i, r); err != nil {
		return nil, err
	}
	a.Results[id] = r
	return r, nil
}

func (c *Catalog) alternatives(key string) []string {
	if strings.HasPrefix(key, "#") {
		return c.Groups[key]
	}
	return []string{key}
}

// Minimum and recommended prices may select different members of one tag.
func (a *Calculation) choose(key string, minimum bool) (Price, string, error) {
	best := Price{math.Inf(1), math.Inf(1)}
	var selected string
	for _, id := range a.alternatives(key) {
		x, err := a.solve(id)
		if err != nil {
			return Price{}, "", err
		}
		if !x.Known {
			continue
		}
		if selected == "" {
			best = x.Price
			selected = id
			continue
		}
		if x.Min < best.Min {
			best.Min = x.Min
			if minimum {
				selected = id
			}
		}
		if x.Rec < best.Rec {
			best.Rec = x.Rec
			if !minimum {
				selected = id
			}
		}
	}
	if selected == "" {
		return Price{}, "", fmt.Errorf("нет цены для %s", key)
	}
	return best, selected, nil
}

// The ingredient index and price calculation must use the same server variant
// and the same fuel, including for recipes outside the default price routes.
func (s ServerSettings) recipeInputs(r *recipe.Recipe) (parts []recipe.Part, fuel string, expensive bool) {
	parts = r.Inputs
	expensive = s.expensive(r)
	if expensive {
		parts = r.Expensive
	}
	switch r.Energy {
	case "fuel":
		fuel = "Peat"
	case "liquid":
		fuel = "Gasoline"
	}
	return
}

func (a *Calculation) batch(id string, r *recipe.Recipe, minimum bool) (Batch, error) {
	parts, fuel, expensive := a.Server.recipeInputs(r)
	b := Batch{ID: r.ID, Station: a.Items[r.Station].Name, Calories: r.Calories, Minutes: r.Minutes * a.Server.CraftTimeMultiplier, Garbage: r.Garbage, Expensive: expensive, Energy: r.Energy, Profession: r.Profession, Skill: r.Skill, Level: r.Level}
	inputCount := len(parts)
	var fuelFactors, fuelDivisors []float64
	if fuel != "" {
		fuelFactors = []float64{r.Power, r.Minutes, a.Server.CraftTimeMultiplier, 60}
		fuelDivisors = []float64{80000, a.Server.FuelEfficiencyMultiplier}
		qty := scaledValue(r.Power*b.Minutes*60/(80000*a.Server.FuelEfficiencyMultiplier), fuelFactors, fuelDivisors)
		parts = append(parts[:len(parts):len(parts)], recipe.Part{ID: fuel, Qty: qty})
	} else {
		b.Power = scaledValue(r.Power*b.Minutes/60000*a.Rates[r.Energy], []float64{r.Power, r.Minutes, a.Server.CraftTimeMultiplier, a.Rates[r.Energy]}, []float64{60000})
	}
	for k, part := range parts {
		factors, divisors := fuelFactors, fuelDivisors
		if k < inputCount {
			factors = []float64{part.Qty, a.Server.CraftResourceMultiplier}
			divisors = nil
			part.Qty *= a.Server.CraftResourceMultiplier
		}
		p, chosen, err := a.choose(part.ID, minimum)
		if err != nil {
			return b, err
		}
		var costFactors [5]float64
		copy(costFactors[:], factors)
		cost := func(unit float64) float64 {
			costFactors[len(factors)] = unit
			return scaledValue(part.Qty*unit, costFactors[:len(factors)+1], divisors)
		}
		b.Min += cost(p.Min)
		unit := p.Rec
		if minimum {
			unit = p.Min
		}
		lineCost := cost(unit)
		b.Materials += lineCost
		tag := ""
		if chosen != part.ID {
			tag = part.ID
		}
		if k >= inputCount {
			tag = "Топливо"
		}
		b.Inputs = append(b.Inputs, Line{ID: chosen, Name: a.Items[chosen].Name, Tag: tag, Qty: part.Qty, Cost: lineCost, UnitPrice: unit})
	}
	b.Work = a.laborCost(r.Calories)
	b.Min += b.Work + b.Power
	if !minimum {
		b.Work *= a.markup()
		b.Power *= a.markup()
	}
	b.Cost = b.Materials + b.Work + b.Power
	secondary := 0.0
	for n, output := range r.Outputs {
		if n > 0 {
			secondary += output.Qty
		}
		if output.ID == id {
			b.Yield = output.Qty
		}
		b.Outputs = append(b.Outputs, Line{ID: output.ID, Name: a.Items[output.ID].Name, Qty: output.Qty})
	}
	b.Share = 1
	if secondary > 0 && a.Rates["share"] == 0 {
		b.Share = b.Yield / (r.Outputs[0].Qty + secondary)
	} else if secondary > 0 {
		b.Share = a.Rates["share"] / 100
		if id != r.Outputs[0].ID {
			b.Share = (1 - b.Share) * b.Yield / secondary
		}
	}
	b.Min = scaledValue(b.Min*(b.Share/b.Yield), []float64{b.Min, b.Share}, []float64{b.Yield})
	b.Rec = scaledValue(b.Cost*b.Share/b.Yield, []float64{b.Cost, b.Share}, []float64{b.Yield})
	if minimum {
		b.Rec = b.Min
	}
	return b, nil
}

func (a *Calculation) trace(id string, minimum bool) (Result, error) {
	return a.filteredTrace(id, minimum, ProductionFilter{})
}

// Inspect the chosen production methods at existing input prices. This must
// not change the default price or introduce recursion into the solver.
func (a *Calculation) filteredTrace(id string, minimum bool, f ProductionFilter) (Result, error) {
	r := *a.Results[id]
	routes := a.Routes[id]
	if f.active() {
		routes = a.Production[id]
	} else if (!minimum && !r.Custom) || (a.Items[id].Base && !a.Crush) {
		return r, nil
	}
	r.Choices = nil
	for _, route := range routes {
		if !f.matches(a.method(route)) {
			continue
		}
		b, err := a.batch(id, route, minimum)
		if err != nil {
			return Result{}, err
		}
		r.Choices = append(r.Choices, b)
	}
	sort.SliceStable(r.Choices, func(i, j int) bool { return r.Choices[i].Rec < r.Choices[j].Rec })
	return r, nil
}
func (a *Calculation) shown(id string) Price {
	r := a.Results[id]
	if !a.Items[id].Base && a.Items[id].Mode == "side" {
		return Price{r.Min, round(r.Rec)}
	}
	return Price{up(r.Min), up(r.Rec)}
}
