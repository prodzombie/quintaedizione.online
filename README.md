# quintaedizione.online

Il compendio italiano di D&D 5e usa due istanze gRPC di [quintaedizione.api](https://github.com/prodzombie/quintaedizione.api), una per ciascuna edizione. Il sito Go serve la dashboard, il calcolatore di incontri, le mappe e i generatori.

## Avvio

Servono Go 1.25.7 o successivo e le due API con i cataloghi italiano e inglese già importati. Il Makefile usa templ v0.3.1001.

```bash
cp .env.example .env
make run
```

Apri [la dashboard locale](http://127.0.0.1:8000/). La [guida al catalogo](docs/catalogo.md) spiega come avviare entrambe le edizioni da sorgente, controllare i vecchi link e provare il lettore nel browser.

In `.env` imposta `CATALOG_API_5E_ADDR` per il 2014 e `CATALOG_API_55E_ADDR` per il 2024. Il sito invia `accept-language: it` e, se presente, la chiave `CATALOG_API_*_API_KEY` come metadato `x-api-key`. Per endpoint gRPC con TLS imposta `CATALOG_API_*_TLS=true`. La verifica usa i certificati di sistema. In locale TLS è disattivato per impostazione predefinita.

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
di ricerca e dei combattimenti. Per il ripristino, fermare i servizi, recuperare il volume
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

Il sito conserva in memoria i dati di ricerca dell'API per edizione. Il browser cerca subito nei nomi, poi integra i passaggi nel testo restituiti dal server. Un titolo apre il dettaglio sopra la dashboard. Anche l'accesso diretto a `/catalog/…` usa lo stesso articolo. Le schede fissate restano nel browser.

Gli incontri leggono i mostri dall'API. Solo le mappe e i generatori usano i dati incorporati di `quintaedizione-data-ita`.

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
  srd/               Client del catalogo, ricerca, lettore e vecchi link
pkg/                 Helper condivisi per template, web e datastore
web/
  static/            Asset statici
  templates/         Template templ (.templ)
```

## Licenza

- **Codice**: [BSD 3-Clause](LICENSE)
- **Contenuto SRD**: [Creative Commons Attribution 4.0 (CC-BY-4.0)](https://creativecommons.org/licenses/by/4.0/) di Wizards of the Coast
