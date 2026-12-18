# quintaedizione.online

D&D 5e content website (Quinta Edizione online) - Italian translation of SRD content.

## Build & Run

```bash
# Setup and run (generates templ templates, formats code, runs app)
make run

# Generate templ templates only
make templ-generate

# Format code
make format

# Run tests
make test

# Clean build artifacts
make clean
```

## Prerequisites

- Go 1.25.7
- templ CLI: `go install github.com/a-h/templ/cmd/templ@v0.3.1001`

## Environment

Copy `.env.example` to `.env` and configure:
- `PORT` - Server port (default: 8000)

## Architecture

The dashboard and encounter calculator read one gRPC catalog per edition.
Set `CATALOG_API_5E_ADDR` and `CATALOG_API_55E_ADDR`. See
[the catalog guide](docs/catalogo.md) for running both services, importing
the dataset and checking old links.

```
cmd/app/                         HTTP routes and middleware
internal/
  srd/infrastructure/persistence/catalog/   gRPC clients and search snapshots
  srd/legacy/                    Redirects for existing SRD links
  srd/web/                       Dashboard search, previews and articles
  content/                       Release and permanent route registry
  combattimenti/                 Encounter calculator
  mappe/                         Map gallery
  generatori/                    Random tables
  infrastructure/                Server configuration
pkg/                              Shared Go helpers
web/templates/                    Shared templ components
web/static/                       CSS and JavaScript
```

Keep full-page and fragment rendering in `CatalogArticle`. The client uses
the native dialog and browser history in `web/static/js/dashboard-reader.js`.
Only maps and generators use embedded data from `quintaedizione-data-ita`.

## Testing

```bash
# Run all tests
make test

# Run with race detector
go test -race ./...

# Run specific package tests
go test -v ./internal/srd/...
```

## CI Workflows

- **Test**: Runs on push/PR to main/develop - templ generate, format check, tests
- **Build and Push**: Builds Docker image on push to main
- **Check Rebase**: Ensures PR branches are rebased on main
