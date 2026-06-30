# Problém s Go Workspace (go.work)

## Popis problému

Pri pokuse o build projektu `dwhrep` sa objavila chyba:

```
db.go:8:2: github.com/elastic/go-elasticsearch@v0.0.0: reading github.com/elastic/go-elasticsearch/go.mod at revision v0.0.0: unknown revision v0.0.0
excel.go:11:2: github.com/elastic/go-elasticsearch@v0.0.0: reading github.com/elastic/go-elasticsearch/go.mod at revision v0.0.0: unknown revision v0.0.0
```

## Príčina

V nadradenom adresári `/home/marian/Devel/` existuje súbor `go.work`, ktorý definuje Go workspace zahŕňajúci desiatky modulov vrátane `dwhrep-master`. Jeden z týchto modulov (`ek2index`) závisí od `github.com/elastic/go-elasticsearch@v0.0.0` — verzie, ktorá v skutočnosti neexistuje na GitHub.

Keďže Go workspace zdieľa dependency graph naprieč všetkými modulmi, táto neplatná závislosť blokuje build akéhokoľvek projektu vo workspace.

Overenie:
```bash
go mod graph 2>&1 | grep "go-elasticsearch[^/]"
# výstup: ek2index github.com/elastic/go-elasticsearch@v0.0.0
```

## Riešenie

### Dočasné — vypnutie workspace pre jeden build

Nastaviť premennú `GOWORK=off` pred každým buildom/spustením:

```bash
GOWORK=off go build ./...
GOWORK=off go run .
```

### Trvalé — vylúčiť modul zo workspace

Upraviť `/home/marian/Devel/go.work` a odstrániť riadok s `ek2index` (alebo iný modul obsahujúci neplatnú závislosť):

```
use (
    ...
    # odstraniť alebo zakomentovať:
    # ./cesta/k/ek2index
    ...
)
```

### Alternatívne — lokálny go.work pre dwhrep

Vytvoriť vlastný `go.work` priamo v `/home/marian/Devel/test/dwhrep-master/`:

```bash
cd /home/marian/Devel/test/dwhrep-master
GOWORK=off go work init .
```

Týmto sa pre tento adresár použije lokálny workspace namiesto nadriadeného.

## Poznámka k buildu

Správny postup buildu projektu:

```bash
cd /home/marian/Devel/test/dwhrep-master
GOWORK=off go build ./...
```

Výsledný binárny súbor `dwhrep` sa vytvorí v aktuálnom adresári.
