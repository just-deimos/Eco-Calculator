package main

import (
	"bytes"
	"eco-calculator/internal/icons"
	"eco-calculator/internal/recipe"
	_ "embed"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed NOTICE.txt
var notices string

type Listing struct {
	ID, Name, English, Category, Mode string
	Methods                           []productionMethod
	Base, Known, Custom               bool
	Price
	Count int
}
type State struct {
	SettingsFile   string
	Icons          IconStatus
	Config         Config
	Fields         []Field
	ServerDefaults ServerSettings
	Rows           []Listing
	Groups         map[string][]string
}
type Detail struct {
	Stats recipe.Stats
	Item
	Result
}
type App struct {
	sync.Mutex
	current       *Calculation
	file          string
	pack          *icons.Pack
	status        IconStatus
	limitedOnLoad bool
}

func openApp(dir, legacyDir string) (*App, error) {
	c, err := readCatalog()
	if err != nil {
		return nil, err
	}
	x := defaults()
	file := filepath.Join(dir, "settings.json")
	source := file
	b, err := os.ReadFile(source)
	create := os.IsNotExist(err)
	// Import the previous per-user settings only on the first portable launch.
	if create && legacyDir != "" {
		source = filepath.Join(legacyDir, "settings.json")
		b, err = os.ReadFile(source)
	}
	if err == nil {
		var schema struct{ Server json.RawMessage }
		if err = json.Unmarshal(b, &schema); err != nil {
			return nil, fmt.Errorf("ошибка в %s: %w", source, err)
		}
		if err = json.Unmarshal(b, &x); err != nil {
			return nil, fmt.Errorf("ошибка в %s: %w", source, err)
		}
		if schema.Server == nil {
			if hasLegacyDefaults(x) {
				x.Rates = defaults().Rates
			}
			create = true
		}
	} else if !os.IsNotExist(err) {
		return nil, err
	}
	limited := x.limitSavedInputs()
	create = create || limited
	// Use the same folder representation on load and on save. A stored path
	// to Eco.exe must not look like a new folder when editing an unrelated price.
	x.GamePath = gameRoot(x.GamePath)
	a, err := c.calculate(x)
	if err != nil {
		return nil, fmt.Errorf("ошибка в %s: %w", source, err)
	}
	if create {
		if err := save(file, x); err != nil {
			return nil, fmt.Errorf("не удалось создать %s. Поместите программу в папку с правом записи. %w", file, err)
		}
	}
	p, status := loadGame(x.GamePath, c)
	return &App{current: a, file: file, pack: p, status: status, limitedOnLoad: limited}, nil
}

func (a *App) state() State {
	a.Lock()
	defer a.Unlock()
	return a.snapshot()
}
func (a *App) snapshot() State {
	x := a.current
	s := State{SettingsFile: a.file, Icons: a.status, Config: x.Config, ServerDefaults: defaultServer(), Fields: fields, Rows: make([]Listing, 0, len(x.Order))}
	s.Groups = x.Groups
	for _, id := range x.Order {
		item := x.Items[id]
		res := x.Results[id]
		row := Listing{ID: id, Name: item.Name, English: x.English[id], Category: item.Category, Mode: item.Mode, Base: item.Base, Known: res.Known, Custom: res.Custom, Price: x.shown(id), Count: len(res.Choices)}
		for _, route := range x.Production[id] {
			row.Methods = append(row.Methods, x.method(route))
		}
		s.Rows = append(s.Rows, row)
	}
	return s
}
func (a *App) detail(id string, minimum bool, f ProductionFilter) (Detail, error) {
	a.Lock()
	defer a.Unlock()
	x := a.current
	if x.Results[id] == nil {
		return Detail{}, fmt.Errorf("предмет не найден")
	}
	r, err := x.filteredTrace(id, minimum, f)
	return Detail{x.Server.adjusted(x.Stats[id]), x.Items[id], r}, err
}

// Keep the preview independent of manual prices, using the same calculation
// as the catalogue and export without saving the draft or loading icons.
func (a *App) previewPrices(x Config) (map[string]Price, error) {
	a.Lock()
	c := a.current.Catalog
	a.Unlock()
	x.Prices = map[string]float64{}
	next, err := c.calculate(x)
	if err != nil {
		return nil, err
	}
	return map[string]Price{"IronOre": next.shown("IronOre"), "IronBar": next.shown("IronBar")}, nil
}

func (a *App) change(x Config) (State, error) {
	a.Lock()
	defer a.Unlock()
	x.GamePath = gameRoot(x.GamePath)
	next, err := a.current.Catalog.calculate(x)
	if err != nil {
		return State{}, err
	}
	p, status := a.pack, a.status
	if x.GamePath != a.current.GamePath {
		p, status = loadGame(x.GamePath, a.current.Catalog)
		if x.GamePath != "" && status.Error != "" {
			return State{}, fmt.Errorf("%s", status.Error)
		}
	}
	if err = save(a.file, x); err != nil {
		return State{}, err
	}
	a.current = next
	a.pack, a.status = p, status
	return a.snapshot(), nil
}
func save(file string, x Config) error {
	data, err := json.MarshalIndent(x, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(file), "settings-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), file)
}

func (a *App) saveCSV(ids []string, filter ProductionFilter) (string, error) {
	data, err := a.export(ids, filter)
	if err != nil {
		return "", err
	}
	dir := filepath.Join(filepath.Dir(a.file), "Exports")
	if err = os.MkdirAll(dir, 0700); err != nil {
		return "", err
	}
	f, err := os.CreateTemp(dir, "Eco-"+time.Now().Format("2006-01-02_15-04-05")+"-*.csv")
	if err != nil {
		return "", err
	}
	_, err = f.WriteString(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

func (a *App) export(ids []string, filter ProductionFilter) (string, error) {
	a.Lock()
	defer a.Unlock()
	if len(ids) > len(a.current.Items) {
		return "", fmt.Errorf("слишком много строк")
	}
	var buf bytes.Buffer
	buf.WriteString("\ufeff")
	w := csv.NewWriter(&buf)
	w.Comma = ';'
	w.UseCRLF = true
	w.Write([]string{"Категория", "Предмет", "ID", "Минимальная цена", "Рекомендуемая цена", "Рецепт", "Станок", "Выход", "Ккал", "Минуты", "Примечание", "English", "Профессия", "Специальность", "Уровень", "Рекомендуемая по рецепту за 1 шт."})
	decimal := func(v float64, d int) string {
		if math.IsInf(v, 1) {
			return "∞"
		}
		if math.IsNaN(v) {
			return "—"
		}
		if math.Abs(v) >= 1e12 {
			return editNumber(v)
		}
		return strings.ReplaceAll(strconv.FormatFloat(v, 'f', d, 64), ".", ",")
	}
	for _, id := range ids {
		x := a.current.Items[id]
		if a.current.Results[id] == nil {
			return "", fmt.Errorf("предмет не найден")
		}
		r, err := a.current.filteredTrace(id, false, filter)
		if err != nil {
			return "", err
		}
		row := []string{x.Category, x.Name, id, "", "", "", "", "", "", "", x.Note, a.current.English[id], "", "", "", ""}
		if r.Known {
			p := a.current.shown(id)
			row[3] = decimal(p.Min, 2)
			row[4] = decimal(p.Rec, 2)
		}
		if len(r.Choices) > 0 {
			b := r.Choices[0]
			row[5] = b.ID
			row[6] = b.Station
			row[7] = decimal(b.Yield, -1)
			row[8] = decimal(b.Calories, -1)
			row[9] = decimal(b.Minutes, -1)
			row[10] = ""
			row[15] = decimal(up(b.Rec), 2)
			if b.Skill != "" {
				row[12] = b.Profession
				row[13] = b.Skill
				row[14] = strconv.Itoa(b.Level)
			}
		}
		if r.Custom {
			row[10] = "Своя цена"
		}
		w.Write(row)
	}
	w.Flush()
	return buf.String(), w.Error()
}
