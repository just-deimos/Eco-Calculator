// Package recipe describes the nominal batches shipped in Eco's AutoGen files.
package recipe

type Part struct {
	ID  string
	Qty float64
}

// Method is the requirement for one particular variant, not the entire family.
type Method struct {
	ID, Station, Profession, Skill string
	Level                          int
}

type Recipe struct {
	Method
	Inputs, Outputs   []Part
	Expensive         []Part `json:",omitempty"`
	Garbage           []Part `json:",omitempty"`
	Calories, Minutes float64
	Energy            string // electric, mechanical, fuel or liquid
	Power             float64
}

type Stats struct {
	Grams, Stack, ShelfHours, GrowthDays, Durability float64
}

type Data struct {
	Stats   map[string]Stats
	Recipes []Recipe
	Groups  map[string][]string
	English map[string]string
}
