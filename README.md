# quintaedizione.online

Sito web italiano per contenuti SRD di D&D 5a Edizione, strumenti per combattimenti, mappe e generatori casuali. I dati sono forniti dal modulo `quintaedizione-data-ita`, caricati da JSON strutturato e serviti da un'applicazione Go con store in memoria.

## Prerequisiti

- Go 1.25.2
- [templ](https://templ.guide): `go install github.com/a-h/templ/cmd/templ@latest`

## Setup

```bash
cp .env.example .env  # configura PORT (default: 8000)
make run              # genera template, formatta, avvia il server
```

## Catalog API

The catalog search and detail pages use one gRPC API instance per edition. Set
`CATALOG_API_5E_ADDR` and `CATALOG_API_55E_ADDR` to the corresponding targets.
Each edition also accepts an optional `CATALOG_API_*_API_KEY` and a
`CATALOG_API_*_TLS` value (`true` or `false`). TLS uses the system trust store
and is disabled by default for local development; enable it for remote targets
that terminate TLS. The app sends configured keys as `x-api-key` metadata and
always sends `accept-language: it` for localized catalog calls. `docker compose`
passes these values through to the app container.

## Produzione su Dokploy

Creare un servizio **Docker Compose** dal repository del sito con percorso
`docker-compose.dokploy.yml`. Lasciare attiva l'applicazione Dockerfile
esistente fino alla verifica del nuovo servizio. Il Compose locale rimane
disponibile per lo sviluppo con `docker-compose.yml`.

Impostare queste variabili nella sezione [Environment di Dokploy](https://docs.dokploy.com/docs/core/docker-compose).

| Variabile | Valore |
| --- | --- |
| `DOCKER_USERNAME` | Namespace Docker Hub che ospita le due immagini |
| `API_SHA` | SHA completo della build pubblicata di `quintaedizione-api` |
| `SITE_SHA` | SHA completo della build pubblicata di `quintaedizione-viewer` |
| `CATALOG_API_5E_API_KEY` | Chiave casuale per la 5e |
| `CATALOG_API_55E_API_KEY` | Chiave casuale distinta per la 5.5e |

1. Verificare che entrambe le immagini siano pubblicate. Per immagini private
   configurare anche il registro in Dokploy. Generare le due chiavi con
   `openssl rand -hex 32` e conservarle nelle variabili del servizio.
2. Eseguire il deploy. `import-srd` carica i dati italiani e inglesi su MongoDB
   ed esce con codice 0. Entrambe le API devono essere sane prima che parta
   il sito. Il primo accesso alla ricerca costruisce l'indice della lingua.
3. Collegare un dominio temporaneo al solo servizio `app`, porta interna
   `8000`, nella sezione [Domains](https://docs.dokploy.com/docs/core/docker-compose/domains).
   Verificare `/health`, cercare “fuoco” in entrambe le edizioni, aprire Palla
   di fuoco, copiare JSON e Markdown e aggiungere un mostro a un incontro.
4. Spostare il dominio pubblico dal vecchio servizio ad `app:8000` e ripetere
   le verifiche. Per annullare il primo passaggio, riassegnare il dominio
   all'applicazione precedente.

Prima degli aggiornamenti salvare la coppia di SHA e un backup del volume
`mongo_data`. Aggiornare le revisioni in Dokploy ed eseguire il deploy.
Al cambio di `API_SHA` l'importatore e le due API usano la stessa nuova
immagine. Verificare che anche `app` sia ripartita per ricaricare il catalogo
dei combattimenti. Per il ripristino, fermare i servizi, recuperare il volume
dal backup se i dati sono cambiati e ridistribuire con gli SHA precedenti.

## Comandi

| Comando              | Descrizione                        |
|----------------------|------------------------------------|
| `make run`           | Genera template, formatta, avvia   |
| `make test`          | Esegue i test                      |
| `make templ-generate`| Genera solo i template templ       |
| `make format`        | Formatta il codice                 |
| `make clean`         | Pulisce gli artefatti di build     |

## Come funziona

```
quintaedizione-data-ita → JSON embed.FS → Loader Go → Store in memoria → net/http → templ
```

I file JSON vengono embeddati nel modulo dati a compile time. Nessun database esterno: le sezioni dell'app usano repository in memoria costruiti all'avvio.

**Contenuti**: incantesimi, mostri, classi, background, equipaggiamenti, oggetti magici, talenti, regole, glossario, specie, mappe, calcolatore combattimenti e generatori casuali.

## Stack

- `net/http` della standard library come router e server HTTP
- [a-h/templ](https://github.com/a-h/templ) per i template server-side
- [gomarkdown/markdown](https://github.com/gomarkdown/markdown) per il rendering markdown
- HTMX e JavaScript vanilla per interazioni progressive
- CSS locale in `web/static/css`

## Struttura del progetto

```
cmd/app/             Entrypoint HTTP
internal/
  combattimenti/     Calcolatore incontri
  generatori/        Tabelle casuali
  mappe/             Galleria mappe
  srd/               Lettura, ricerca e rendering contenuti SRD
pkg/                 Helper condivisi per template, web e datastore
web/
  static/            Asset statici
  templates/         Template templ (.templ)
```

## Licenza

- **Codice**: [BSD 3-Clause](LICENSE)
- **Contenuto SRD**: [Creative Commons Attribution 4.0 (CC-BY-4.0)](https://creativecommons.org/licenses/by/4.0/) di Wizards of the Coast
