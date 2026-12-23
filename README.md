**English** · [Русский](README.ru.md)

# Eco Calculator

Eco Calculator is a portable Windows x64 app for estimating gathering and crafting costs in **Eco**. Select an item to see how materials, labor, and energy contribute to its unit price. Follow an ingredient to its own recipe or set a custom price to recalculate every item that uses it.

The app works offline without an installed copy of Eco. The interface is in Russian. Search accepts Russian and English names and in-game item IDs.

| Eco version | Base resources | Other items | Recipes | Workstations |
| --- | ---: | ---: | ---: | ---: |
| 0.14.3.3 | 98 | 1,437 | 1,500 | 68 |

## Features

- Compare minimum and recommended prices for any quantity, including full crafting batches and by-products.
- Filter by profession, specialty, or workstation. Save favorites and export filtered prices to CSV.
- Find recipes using one or more ingredients, including crafted items and fuel.
- Adjust labor rates, yields, energy costs, and markup. Import server settings from `Difficulty.eco` and `Balance.eco`.
- Use the Windows theme or choose light or dark mode. Display game icons from a local Eco installation when available.

The embedded catalogue uses the base game recipes. Personal skill bonuses, workstation upgrades, and modded recipes are outside the cost model.

## Getting started

Run the EXE from a writable folder. Open **Предметы** (Items), press `Ctrl+K`, and search for `Brick`. Select **Сырой кирпич** (Wet Brick) in the ingredient list to inspect its cost, then press `Esc` to return.

### Find recipes by ingredient

In **Предметы**, open **Ингредиенты** (`Ctrl+I`). Search by Russian or English name or item ID and check the ingredients you want. The preview counts items matching the current search and other filters.

- **Все сразу** requires all selected ingredients in a single recipe. For example, Wet Brick and Mortar together find Brick.
- **Хотя бы один** matches recipes that use any of the selected ingredients.

Choose **Применить** (`Ctrl+Enter`) to apply or `Esc` to cancel. Remove individual ingredients under the search box or use **Сбросить** to clear them. For a single ingredient, select **Где используется** in a resource or item card.

The filter checks direct inputs and fuel. It accepts alternatives in ingredient groups such as wood. The recipe card highlights matching inputs and shows eligible alternatives. Catalogue prices stay the same.

### Settings and data

Under **Параметры игры → Экономика** (Game parameters → Economy), the default labor rate is one coin per 100 kcal. Gathering and fishing can cost zero until you set a rate or enter a price with **Редактор цен** (Price editor).

The app saves preferences, favorites, and custom prices in `settings.json` beside the EXE. CSV files are saved in `Exports\`. Copy the EXE and `settings.json` together to move your configuration to another computer.

## Build from source

Use Windows x64, [Go](https://go.dev/dl/) 1.27.3 or later, PowerShell, and MinGW-w64 with `windres` on `PATH`. Run these commands from the repository root.

```powershell
$env:CGO_ENABLED = "0"
$env:GOOS = "windows"
$env:GOARCH = "amd64"
& .\assets\make-icon.ps1
windres -F pe-x86-64 -i assets/app.rc -o resources_windows_amd64.syso -O coff
go build -trimpath -ldflags "-H=windowsgui -s -w" -o "Eco Calculator.exe" .
```

## Tests

```powershell
go test ./...
go vet ./...
```

The standard tests run without Eco. Set `ECO_DIR` to the root of a discoverable Eco 0.14.3.3 installation to also test game detection, icon decoding, and server configuration templates.

Eco Calculator is an independent community project. See [NOTICE.txt](NOTICE.txt) for third-party licenses.
