package main

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"unsafe"
)

func TestNativeCatalog(t *testing.T) {
	c, err := readCatalog()
	if err != nil {
		t.Fatal(err)
	}
	a := &App{current: check(t, c, defaults())}
	m := newModel(a)
	if len(m.rows) != 98 || len(m.categories) != 15 {
		t.Fatal(len(m.rows), len(m.categories))
	}
	v := m.v()
	v.category = "Древесина"
	m.resetList()
	if len(m.rows) != 10 {
		t.Fatal(len(m.rows))
	}
	m.tab = 1
	m.filter()
	if len(m.rows) != 1437 || len(m.stationOptions) != 68 {
		t.Fatal(len(m.rows), len(m.stationOptions))
	}
	v = m.v()
	v.Profession = "Carpenter"
	v.Station = "CarpentryTable"
	m.resetList()
	if v.Station == "" || len(m.rows) == 0 {
		t.Fatal(v)
	}
	for _, i := range m.rows {
		found := false
		for _, p := range i.Methods {
			if v.matches(p) {
				found = true
			}
		}
		if !found {
			t.Fatal(i.ID)
		}
	}
	v.ProductionFilter = ProductionFilter{}
	for _, q := range []string{"Chemical Neutralizer", "ChemicalDecontaminant", "химический НЕЙТРАЛИЗАТОР"} {
		v.query = q
		m.resetList()
		if len(m.rows) != 1 || m.rows[0].ID != "ChemicalDecontaminant" {
			t.Fatal(q)
		}
	}
	v.query = "brick"
	m.resetList()
	m.selectID("Brick")
	v.offset = 16
	v.detailOffset = 32
	v.qty = 9
	m.drill("WetBrick")
	m.drill("Clay")
	if m.tab != 0 || m.v().id != "Clay" {
		t.Fatal("cross-tab navigation")
	}
	m.back()
	m.back()
	if m.tab != 1 || v.id != "Brick" || v.qty != 9 || v.query != "brick" || v.detailOffset != 32 || v.offset != 16 {
		t.Fatal(v)
	}
}
func TestNativeImport(t *testing.T) {
	dir := t.TempDir()
	write := func(name, json string) string {
		f := filepath.Join(dir, name)
		if e := os.WriteFile(f, []byte(json), 0600); e != nil {
			t.Fatal(e)
		}
		return f
	}
	diff := write("Difficulty.eco", "\ufeff"+`{"GameSettings":{"CollaborationLevel":"SinglePlayer","AdvancedGameSettings":{"CraftResourceMultiplier":0.5}},"EndgameCraftCost":"Expensive"}`)
	bal := write("Balance.eco", `{"ToolRepairPenalty":0.15,"CraftGarbageRatio":0.03}`)
	bad := write("bad.eco", `{"CraftGarbageRatio":2}`)
	initial := defaultServer()
	s, n, e := importServer(initial, []string{diff, bal})
	if e != nil || n != 5 || s.CraftResourceMultiplier != .5 || s.EndgameCraftCost != "Expensive" || s.ToolRepairPenalty != .15 || s.FuelEfficiencyMultiplier != 1 {
		t.Fatal(s, n, e)
	}
	for _, files := range [][]string{{diff, bad}, {diff, diff}, {write("empty.eco", "{}")}} {
		if s, _, e := importServer(initial, files); e == nil || s != initial {
			t.Fatal("invalid import accepted", files)
		}
	}
	if root := os.Getenv("ECO_DIR"); root != "" {
		p := filepath.Join(root, "Eco_Data", "Server", "Configs")
		v, count, e := importServer(initial, []string{filepath.Join(p, "Difficulty.eco.template"), filepath.Join(p, "Balance.eco.template")})
		if v != initial || count != 12 || e != nil {
			t.Fatal(v, count, e)
		}
	}
}
func TestNativeLayout(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	dir := os.Getenv("ECO_PREVIEW_DIR")
	c, err := readCatalog()
	if err != nil {
		t.Fatal(err)
	}
	app := &App{current: check(t, c, defaults()), file: filepath.Join(t.TempDir(), "settings.json")}
	if root := os.Getenv("ECO_DIR"); root != "" {
		app.pack, app.status = loadGame(root, c)
	}
	d := &desktop{model: newModel(app)}
	instance, _, _ := kernel.NewProc("GetModuleHandleW").Call(0)
	d.icon = u("LoadImageW", instance, 101, 1, 0, 0, 0x8040)
	d.dpi = 96
	d.fonts = map[[2]int]uintptr{}
	d.images = map[string]bitmap{}
	defer d.releaseImages()
	defer d.releaseFonts()
	screen := u("GetDC", 0)
	defer u("ReleaseDC", 0, screen)
	capture := func(name string, w, h int) {
		dc := g("CreateCompatibleDC", screen)
		defer g("DeleteDC", dc)
		info := bitmapHeader{Size: 40, Width: int32(w), Height: -int32(h), Planes: 1, Bits: 32}
		var data *byte
		bm := g("CreateDIBSection", dc, uintptr(unsafe.Pointer(&info)), 0, uintptr(unsafe.Pointer(&data)), 0, 0)
		if bm == 0 {
			t.Fatal("DIB")
		}
		defer g("DeleteObject", bm)
		old := g("SelectObject", dc, bm)
		defer g("SelectObject", dc, old)
		d.paint(dc, w, h)
		g("GdiFlush")
		if len(d.hits) < 6 && d.updates.page == nil {
			t.Fatal(name, len(d.hits))
		}
		pixels := unsafe.Slice(data, w*h*4)
		if pixels[0] == 0 && pixels[1] == 0 && pixels[2] == 0 {
			t.Fatal("blank", name)
		}
		if dir == "" {
			return
		}
		im := image.NewRGBA(image.Rect(0, 0, w, h))
		for j := 0; j < len(pixels); j += 4 {
			im.Pix[j] = pixels[j+2]
			im.Pix[j+1] = pixels[j+1]
			im.Pix[j+2] = pixels[j]
			im.Pix[j+3] = 255
		}
		file, e := os.Create(filepath.Join(dir, name+".png"))
		if e != nil {
			t.Fatal(e)
		}
		if e = png.Encode(file, im); e != nil {
			t.Fatal(e)
		}
		file.Close()
	}
	d.p = light
	capture("resources", 1464, 911)
	d.navigate(1)
	d.selectID("Brick")
	capture("items", 1464, 911)
	// Follow a real ingredient hit target and return with the current quantity.
	link := d.target(1152, 618)
	if link == nil || link.run == nil || !strings.Contains(link.tip, "Сырой кирпич") {
		t.Fatal("missing craft link", link)
	}
	link.run()
	if d.v().id != "WetBrick" {
		t.Fatal(d.v().id)
	}
	d.back()
	if d.v().id != "Brick" {
		t.Fatal("navigation")
	}
	table := d.target(120, 464)
	if table == nil || table.run == nil {
		t.Fatal("station")
	}
	table.run()
	if d.v().Station != "CarpentryTable" || len(d.rows) != 138 {
		t.Fatal("workstation filter", d.v().Station, len(d.rows))
	}
	d.clearProduction()
	d.selectID("Brick")
	clickTip := func(prefix string) {
		t.Helper()
		for _, h := range d.hits {
			if strings.HasPrefix(h.tip, prefix) && h.run != nil {
				d.click(h.b.x+h.b.w/2, h.b.y+h.b.h/2)
				return
			}
		}
		t.Fatal("no control for", prefix)
	}
	capture("ingredient-button", 1340, 770)
	clickTip("Где используется · Кирпич")
	if len(d.v().Ingredients) != 1 || d.v().Ingredients[0] != "Brick" || len(d.rows) == 0 {
		t.Fatal("ingredient shortcut")
	}
	d.key(27)
	capture("ingredient-back", 1024, 641)
	clickTip("Выбрать ингредиенты")
	capture("ingredients", 1464, 911)
	if d.active == nil || d.active.key != "ingredient" || d.picker == nil {
		t.Fatal("ingredient search did not get focus")
	}
	d.active.live("Wet Brick")
	capture("ingredient-search", 1024, 641)
	clickTip("Сырой кирпич · WetBrick")
	capture("ingredient-checked", 1024, 641)
	d.active.live("раствор")
	capture("ingredient-mortar", 1024, 641)
	clickTip("Строительный раствор · Mortar")
	d.finish(true)
	d.request = ""
	d.picker.query = ""
	d.picker.search(d.model)
	capture("ingredient-pair", 1464, 911)
	if d.picker.preview != 1 || len(d.rows) != 1437 {
		t.Fatal("preview or premature apply", d.picker.preview, len(d.rows))
	}
	clickTip("Применить · Ctrl+Enter")
	if d.picker != nil || len(d.rows) != 1 || d.v().id != "Brick" {
		t.Fatal("ingredients not applied")
	}
	capture("ingredient-results", 1464, 911)
	clickTip("Выбрать ингредиенты")
	d.p = night
	capture("ingredient-compact", 1024, 641)
	clickTip("Хотя бы один")
	if !d.picker.Any || d.picker.preview <= 1 {
		t.Fatal("any ingredient preview")
	}
	capture("ingredient-any", 1024, 641)
	clickTip("Снять все отметки")
	d.key(27)
	if d.picker != nil || len(d.v().Ingredients) != 2 {
		t.Fatal("cancel changed active filter")
	}
	capture("ingredient-dark", 1024, 641)
	clickTip("Убрать · Сырой кирпич")
	if len(d.v().Ingredients) != 1 || d.v().Ingredients[0] != "Mortar" {
		t.Fatal("could not remove one ingredient")
	}
	capture("ingredient-one", 960, 610)
	clickTip("Сбросить ингредиенты")
	if d.v().ProductionFilter.active() || len(d.rows) != 1437 {
		t.Fatal("ingredient reset")
	}
	d.setIngredients([]string{"OakLog", "Granite"}, false)
	d.selectID("StoneAxe")
	capture("ingredient-groups", 1464, 911)
	d.setIngredients([]string{"WetBrick", "Mortar", "WoodPulp", "ClayMold", "Barrel", "Peat"}, true)
	capture("ingredient-overflow", 800, 510)
	clickTip("Показать все ингредиенты")
	capture("ingredient-narrow", 800, 510)
	d.key(27)
	d.setIngredients(nil, false)
	d.selectID("Brick")
	d.editing = true
	capture("compact", 1024, 641)
	d.navigate(2)
	capture("params", 1240, 765)
	d.optionsY = d.economyY
	capture("economy", 1024, 641)
	var kcal, price textField
	for _, field := range d.inputs {
		switch field.key {
		case "laborKcal":
			kcal = field
		case "labor":
			price = field
		}
	}
	if kcal.text != "100" || price.text != "1" || kcal.b.y != price.b.y || kcal.b.right() >= price.b.x {
		t.Fatal("expected adjacent calorie and price fields", kcal, price)
	}
	if err := kcal.change("0"); err == nil || d.dirty() {
		t.Fatal("zero calories must be rejected")
	}
	kcal.live("200")
	if d.preview["IronOre"].Min != .05 || app.state().Config.LaborKcal != 100 {
		t.Fatal("incorrect labor preview or premature save")
	}
	price.live("1,5")
	if d.preview["IronOre"].Min != .08 {
		t.Fatal("the labor price must apply to the selected calories")
	}
	kcal.live(kcal.original)
	price.live(price.original)
	if d.dirty() || d.preview["IronOre"].Min != .1 {
		t.Fatal("restoring labor inputs did not restore the preview")
	}
	price.live("250000")
	if d.draft.Rates["labor"] != 250000 {
		t.Fatal("large labor rate rejected")
	}
	price.text = "invalid"
	d.active = &price
	if !d.canClose() || d.active != nil || d.dirty() {
		t.Fatal("invalid field blocked window close or was saved")
	}
	d.navigate(3)
	capture("app", 1040, 680)
	foundUpdateToggle := false
	for _, hit := range d.hits {
		if hit.tip == "Включено" && hit.run != nil {
			foundUpdateToggle = true
			hit.run()
			break
		}
	}
	if !foundUpdateToggle || app.state().Config.AutoUpdate {
		t.Fatal("automatic update toggle not saved")
	}
	d.updates.results = make(chan updateResult, 1)
	d.updates.cancel = func() {}
	d.updates.manual = true
	d.updates.results <- updateResult{stage: &stagedUpdate{updateInfo: updateInfo{Version: "v0.1.1"}}}
	d.pollUpdate()
	if !d.updates.toast || d.updates.page != nil {
		t.Fatal("download should show a nonmodal notification")
	}
	capture("update-toast", 1040, 680)
	closeToast := d.target(984, 562)
	restartToast := d.target(920, 638)
	if closeToast == nil || closeToast.tip != updateDismissTip || restartToast == nil || restartToast.tip != updateRestartTip {
		t.Fatal("notification actions unavailable", closeToast, restartToast)
	}
	closeToast.run()
	if d.updates.toast || d.updates.pending == nil {
		t.Fatal("dismissal cancelled the downloaded update")
	}
	d.showUpdateToast()
	d.proc(0, 0x113, updateToastTimer, 0)
	if d.updates.toast || d.updates.pending == nil || updateToastDuration != 5000 {
		t.Fatal("notification did not expire after five seconds")
	}
	d.updates.pending = nil
	d.updates.page = &updateInfo{Version: "v0.1.1", Notes: "- Улучшено оформление.\n- Исправлены расчёты."}
	d.updates.installed = true
	capture("whats-new", 1024, 641)
	if len(d.hits) < 1 {
		t.Fatal("missing continue button")
	}
	d.updates.page = nil
	d.updates.installed = false
	d.navigate(1)
	d.releaseImages()
	app.pack = nil
	d.dpi = 144
	capture("scaled", 1536, 962)
	d.openIngredients()
	capture("ingredient-scaled", 1536, 962)
	d.active.live("IronScrap")
	d.key(40)
	d.key(32)
	d.ingredientKey(13, true)
	if d.picker != nil || len(d.v().Ingredients) != 1 || d.v().Ingredients[0] != "IronScrap" {
		t.Fatal("keyboard ingredient selection")
	}
	capture("ingredient-scaled-results", 1536, 962)
	if strings.Contains(strings.ToLower(notices), "webview") {
		t.Fatal("unexpected browser dependency")
	}
}
