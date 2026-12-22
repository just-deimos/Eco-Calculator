// Command catalog reads the shipped C# descriptions without loading or running the game.
// Run from the module root with the path to Server/Mods/__core__ as the first argument.
package main

import (
	"eco-calculator/internal/recipe"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

var (
	declaration   = regexp.MustCompile(`((?:\[[^\r\n]*\]\s*)*)(?:public |abstract |partial |sealed )+class (\w+)\b`)
	display       = regexp.MustCompile(`LocDisplayName\("([^"]+)"\)`)
	required      = regexp.MustCompile(`RequiresSkill\(typeof\((\w+)Skill\),\s*(\d+)\)`)
	recipeDecl    = regexp.MustCompile(`((?:\[[^\r\n]*\]\s*)*)public partial class \w+Recipe : Recipe(?:Family)?\b`)
	recipeDisplay = regexp.MustCompile(`displayName:\s*Localizer.DoStr\("([^"]+)"\)`)
	re            = regexp.MustCompile
	comment       = re("(?m)//.*$")
	family        = re("class (\\w+Recipe) : RecipeFamily")
	alt           = re("AddTagProduct\\(typeof\\((\\w+)Object\\), typeof\\((\\w+)\\)")
	station       = re("AddRecipe\\(tableType: typeof\\((\\w+)Object\\)")
	labor         = re("CreateLaborInCaloriesValue\\(([\\d.]+)")
	duration      = re("CreateCraftTimeValue\\((?:beneficiary: typeof\\(\\w+\\), start: )?([\\d.]+)")
	name          = re("\\.Init\\(\\s*name:\\s*\"([^\"]+)\"")
	input         = re("new IngredientElement\\((?:typeof\\((\\w+)\\)|\"([^\"]+)\"),\\s*([\\d.]+)")
	output        = re("new CraftingElement<(\\w+)>\\((?:typeof\\(\\w+\\),\\s*)?([\\d.]*)")
	tagged        = re("((?:\\[[^\\r\\n]*\\]\\s*)+)public (?:partial )?class (\\w+Item)\\s*:")
	tag           = re("\\bTag\\(\"([^\"]+)\"\\)")
	expensive     = re(`(?s)RecipeVariant\.Register<(\w+)Recipe>\(DifficultySettingsConfig\.(?:Endgame|Skillbook)RecipesExpensive,\s*new\[\]\s*\{(.*?)\}\s*\);`)
	garbage       = re(`new GarbageOutput\(typeof\((\w+)\),\s*([\d.]+)`)
	weight        = re(`\bWeight\((\d+)\)`)
	stack         = re(`\bMaxStackSize\((\d+)\)`)
	shelf         = re(`BaseShelfLife\s*=>\s*\(float\)TimeUtil.HoursToSeconds\(([\d.]+)`)
	durability    = re(`OriginalMaxDurability\s*=>\s*([\d.]+)`)
	maturity      = re(`this.MaturityAgeDays\s*=\s*([\d.]+)`)
	species       = re(`new SpeciesResource\(typeof\((\w+)Item\)`)
	power         = re("(Power|Fuel)ConsumptionComponent>\\(\\).Initialize\\(([0-9.]+)")
)

func num(s string) float64 {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		panic(err)
	}
	return v
}
func first(r *regexp.Regexp, s string) string {
	m := r.FindStringSubmatch(s)
	if m == nil {
		panic("Missing field: " + r.String())
	}
	return m[1]
}
func trim(s string) string { return strings.TrimSuffix(s, "Item") }

type details struct {
	recipe.Method
	cal, minutes float64
}

func ingredients(s string) (parts []recipe.Part) {
	for _, m := range input.FindAllStringSubmatch(s, -1) {
		id := trim(m[1])
		if m[2] != "" {
			id = "#" + m[2]
		}
		parts = append(parts, recipe.Part{ID: id, Qty: num(m[3])})
	}
	return
}

func extraRecipes(root string) map[string][]recipe.Part {
	b, err := os.ReadFile(filepath.Join(root, "Systems", "DifficultyBasedRecipeVariants.cs"))
	if err != nil {
		panic(err)
	}
	variants := map[string][]recipe.Part{}
	for _, m := range expensive.FindAllStringSubmatch(comment.ReplaceAllString(string(b), ""), -1) {
		parts := ingredients(m[2])
		if len(parts) == 0 || len(parts) != strings.Count(m[2], "new IngredientElement(") {
			panic(m[1])
		}
		variants[m[1]] = parts
	}
	if len(variants) != 30 {
		panic("unexpected number of expensive recipes")
	}
	return variants
}

func attribute(r *regexp.Regexp, s string, dst *float64) {
	if m := r.FindStringSubmatch(s); m != nil {
		*dst = num(m[1])
	}
}

func labels(root string, stats map[string]recipe.Stats) (map[string]string, map[string]string) {
	b, err := os.ReadFile("data/catalog.tsv")
	if err != nil {
		panic(err)
	}
	names := map[string]string{}
	for _, row := range strings.Split(string(b), "\n")[1:] {
		if id, _, ok := strings.Cut(row, "\t"); ok {
			names[id] = ""
		}
	}
	professions := map[string]string{}
	// A resource can have several sources. Omit the maturity time when
	// different species produce the same item on different schedules.
	growth := map[string]float64{}
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".cs") {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		s := comment.ReplaceAllString(string(b), "")
		if filepath.Base(filepath.Dir(path)) == "Plant" && maturity.MatchString(s) {
			days := num(first(maturity, s))
			for _, plant := range species.FindAllStringSubmatch(s, -1) {
				id := plant[1]
				if _, ok := names[id]; !ok {
					continue
				}
				if prev, seen := growth[id]; seen && prev != days {
					growth[id] = 0
				} else {
					growth[id] = days
				}
			}
		}
		decls := declaration.FindAllStringSubmatchIndex(s, -1)
		for j, locs := range decls {
			attrs, class := s[locs[2]:locs[3]], s[locs[4]:locs[5]]
			end := len(s)
			if j+1 < len(decls) {
				end = decls[j+1][0]
			}
			body := s[locs[1]:end]
			if strings.HasSuffix(class, "Skill") && strings.Contains(attrs, " Specialty") {
				professions[strings.TrimSuffix(class, "Skill")] = first(required, attrs)
			}
			id := trim(class)
			if _, ok := names[id]; ok {
				a := stats[id]
				attribute(weight, attrs, &a.Grams)
				attribute(stack, attrs, &a.Stack)
				attribute(shelf, body, &a.ShelfHours)
				attribute(durability, body, &a.Durability)
				if a != (recipe.Stats{}) {
					stats[id] = a
				}
				if loc := display.FindStringSubmatch(attrs); loc != nil {
					names[id] = loc[1]
				}
			}
		}
		return nil
	})
	if err != nil {
		panic(err)
	}
	for id, days := range growth {
		if days > 0 {
			a := stats[id]
			a.GrowthDays = days
			stats[id] = a
		}
	}
	return names, professions
}

func main() {
	if len(os.Args) != 2 {
		panic("usage: go run ./cmd/catalog <__core__>")
	}
	var data recipe.Data
	data.Stats = map[string]recipe.Stats{}
	english, professions := labels(os.Args[1], data.Stats)
	variants := extraRecipes(os.Args[1])
	data.English = english
	data.Groups = map[string][]string{}
	families := map[string]details{}
	aliases := map[string]string{}
	machine := map[string]struct {
		energy string
		power  float64
	}{}
	err := filepath.WalkDir(filepath.Join(os.Args[1], "AutoGen"), func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".cs") {
			return nil
		}
		bytes, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		s := comment.ReplaceAllString(string(bytes), "")
		for _, m := range tagged.FindAllStringSubmatch(s, -1) {
			for _, t := range tag.FindAllStringSubmatch(m[1], -1) {
				k := "#" + t[1]
				data.Groups[k] = append(data.Groups[k], trim(m[2]))
			}
		}
		if filepath.Base(filepath.Dir(path)) == "WorldObject" {
			if m := power.FindStringSubmatch(s); m != nil {
				kind := "mechanical"
				if m[1] == "Fuel" {
					kind = "fuel"
					if strings.Contains(s, "\"Liquid Fuel\"") {
						kind = "liquid"
					}
				} else if strings.Contains(s, "new ElectricPower(") {
					kind = "electric"
				}
				machine[strings.TrimSuffix(d.Name(), ".cs")] = struct {
					energy string
					power  float64
				}{kind, num(m[2])}
			}
		}
		if !name.MatchString(s) {
			return nil
		}
		r := recipe.Recipe{}
		r.ID = first(name, s)
		if r.ID == "HomesteadClaimStake" {
			english[r.ID] = first(recipeDisplay, s)
		}
		if req := required.FindStringSubmatch(first(recipeDecl, s)); req != nil {
			r.Skill = req[1]
			r.Level, _ = strconv.Atoi(req[2])
		}
		if m := family.FindStringSubmatch(s); m != nil {
			r.Station = first(station, s)
			families[m[1]] = details{r.Method, num(first(labor, s)), num(first(duration, s))}
			aliases[r.ID] = m[1]
		} else if m := alt.FindStringSubmatch(s); m != nil {
			r.Station = m[1]
			aliases[r.ID] = m[2]
		} else {
			return fmt.Errorf("unsupported recipe in %s", path)
		}
		r.Inputs = ingredients(s)
		key := strings.TrimSuffix(aliases[r.ID], "Recipe")
		if family.MatchString(s) {
			r.Expensive = variants[key]
			delete(variants, key)
		}
		for _, m := range garbage.FindAllStringSubmatch(s, -1) {
			r.Garbage = append(r.Garbage, recipe.Part{ID: trim(m[1]), Qty: num(m[2])})
		}
		for _, m := range output.FindAllStringSubmatch(s, -1) {
			q := 1.0
			if m[2] != "" {
				q = num(m[2])
			}
			r.Outputs = append(r.Outputs, recipe.Part{ID: trim(m[1]), Qty: q})
		}
		if len(r.Inputs) == 0 || len(r.Outputs) == 0 {
			return fmt.Errorf("empty recipe in %s", path)
		}
		data.Recipes = append(data.Recipes, r)
		return nil
	})
	if err != nil {
		panic(err)
	}
	if len(variants) != 0 {
		panic(fmt.Sprint(variants))
	}
	for i := range data.Recipes {
		r := &data.Recipes[i]
		p, ok := families[aliases[r.ID]]
		if !ok {
			panic(r.ID)
		}
		if r.Skill == "" {
			r.Skill, r.Level = p.Skill, p.Level
		}
		if r.Skill != "" {
			r.Profession = professions[r.Skill]
			if r.Profession == "" {
				panic("missing profession for " + r.Skill)
			}
		}
		r.Calories = p.cal
		r.Minutes = p.minutes
		u := machine[r.Station]
		r.Energy = u.energy
		r.Power = u.power
	}
	for id, en := range english {
		if en == "" {
			panic("missing English name for " + id)
		}
	}
	fmt.Println("English names:", len(english), "Specialties:", len(professions))
	if len(data.Recipes) != 1500 || len(families) != 1125 || len(english) != 1535 {
		panic("unexpected game version or incomplete dataset")
	}
	b, err := json.Marshal(data)
	if err != nil {
		panic(err)
	}
	if err = os.WriteFile("data/recipes.json", b, 0644); err != nil {
		panic(err)
	}
	fmt.Println("Recipes:", len(data.Recipes))
}
