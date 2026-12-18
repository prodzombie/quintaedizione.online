# Catalogo e lettore

Seleziona un risultato con le frecce e premi Invio per aprire il lettore
oppure Maiusc+Invio per fissare la scheda. Puoi anche fare clic sul titolo
o sul pulsante Fissa. Le schede mostrano i dati essenziali e, se la ricerca
ha trovato un passaggio, un breve estratto con le parole evidenziate.

Con il puntatore sulla scheda puoi scorrere in orizzontale tra le colonne
e in verticale tra le schede che hai disposto nella stessa colonna.
Seleziona il titolo della scheda per leggere il testo completo. Esc, ×
o un clic sullo sfondo chiudono il lettore.

I collegamenti interni cambiano l'indirizzo e il pulsante Indietro ripercorre
le voci aperte. Le schede e il cassetto restano in `desk.workspace` nel
browser. Il riferimento a un passaggio resta nella cronologia e nella scheda.
Il link condiviso identifica l'articolo, anche con JavaScript disattivato.

## Dal vecchio link al dato

Prima di ritirare il lettore precedente, il test `TestDashboardReferenceCoverage`
ha enumerato i link prodotti dai JSON incorporati per collezione, edizione e
identificatore. Ha poi interrogato il server locale senza seguire i reindirizzamenti.
Dei 2.099 link distinti, 1.719 portavano già al catalogo e 380 aprivano ancora
una pagina locale. Ora tutti restituiscono un reindirizzamento HTTP 301.

| Pagine locali | Esempio di vecchio link | Destinazione |
| --- | --- | --- |
| 171 con una voce già presente nell'API | `/srd/glossario/5.5e/accecato` | `/catalog/conditions/5.5e/blinded` |
| 209 con una voce da aggiungere all'API | `/srd/glossario/5.5e/concentrazione` | `/catalog/rules/5.5e/glossary-concentration` |

Per ottenere questi conteggi abbiamo confrontato le destinazioni dei 380 link
con gli identificatori presenti nei JSON dell'API prima della migrazione,
a parità di edizione e collezione. Le 209 nuove voci e le 4 categorie di
equipaggiamento che le completano portano il totale da 3.049 a 3.262 voci
distinte. Ogni lingua usa gli stessi identificatori per le 213 aggiunte.

Per seguire una voce fino alla fonte, cerca `glossary-concentration` nei
file `data/srd/5.5e/{it,en}/5e-SRD-Rules.json` del repository dell'API.
Il file `data/srd/README.md` descrive fonti, conversione dei PDF e controlli.

Il file [redirects.tsv](../internal/srd/legacy/redirects.tsv) conserva il
percorso precedente, quello di destinazione e, quando serve, il vecchio
titolo ricercabile. Per correggere una destinazione modifica la seconda
colonna. Il test in `internal/srd/legacy` controlla l'impronta SHA-256
dell'elenco originale e l'unicità delle destinazioni. Il browser scarica
la mappa da `/dashboard/redirects` solo se trova schede salvate con
indirizzi `/srd/`. Gli elenchi e la ricerca precedenti rimandano alla
dashboard conservando la query e l'edizione disponibili. I filtri dei
vecchi elenchi sono stati ritirati insieme all'indice.

## Avviare le due edizioni da sorgente

Usa un database locale di prova. I comandi assumono due worktree affiancati
e una configurazione di sviluppo con le porte libere. Dalla radice del sito,
se manca un workspace Go, collega il modulo dell'API per compilare il client
con le stesse definizioni protobuf del server.

```sh
go work init . ../quintaedizione.api-center-peek
go list -m -f '{{.Dir}}' github.com/prodzombie/quintaedizione.api
```

Dalla radice dell'API, avvia MongoDB e importa i dati italiani e inglesi.
Lo stesso comando aggiorna una precedente importazione.

```sh
make docker-up
export MONGODB_URI=mongodb://127.0.0.1:27017
export MONGODB_DATABASE=quintaedizione_catalog_test
go run ./cmd/import-srd
```

Avvia i due processi dalla directory dell'API in due terminali con le
stesse variabili MongoDB. Gli esempi usano le impostazioni di sviluppo
senza chiavi. Se hai impostato `API_KEY`, configura anche le chiavi del sito.

```sh
SRD_EDITION=5e API_PORT=8080 GRPC_ADDR=127.0.0.1:50051 go run ./cmd/api
```

```sh
SRD_EDITION=5.5e API_PORT=8081 GRPC_ADDR=127.0.0.1:50052 go run ./cmd/api
```

Dalla radice del sito, esegui `make run` con i due indirizzi di
`.env.example`. Dopo ogni nuova importazione riavvia le due API e il sito
per ricostruire gli indici in memoria.

## Verificare la migrazione

I test seguenti vanno eseguiti dalla radice del sito su un ambiente locale.
Il controllo completo richiede diverse migliaia di richieste. Confronta la
ricerca con i JSON del modulo API, verifica ogni reindirizzamento e confronta
l'articolo di `/dashboard/entry` con quello servito direttamente da `/catalog`.
Per salvare l'elenco dei reindirizzamenti aggiungi
`-coverage-report /tmp/catalog-links.json` dopo gli argomenti del test.

```sh
go test ./...
go test -tags e2e ./internal/srd/web -run '^TestDashboardReferenceCoverage$' \
  -count=1 -timeout 12m -v -args -dashboard-url http://127.0.0.1:8000
```

Per le prove del browser servono Python, Playwright e Chromium. Senza
`--base-url` lo script avvia il sito e salta i casi che richiedono dati reali.

```sh
python3 -m venv /tmp/quinta-browser
/tmp/quinta-browser/bin/python -m pip install playwright
/tmp/quinta-browser/bin/python -m playwright install chromium
/tmp/quinta-browser/bin/python -B scripts/test-dashboard.py --base-url http://127.0.0.1:8000
```

## Pubblicazione coordinata

Pubblica prima la revisione dell'API con i dati e i campi
`proficiency_bonus` e `spellcasting` di `ClassEvent`. Prima di costruire
l'immagine del sito, aggiorna il modulo con lo SHA pubblicato. Il file
locale `go.work` è escluso da Git. Una build con il vecchio client gRPC
ignora gli slot e i bonus aggiunti nella progressione di classe.

```sh
GOWORK=off go get "github.com/prodzombie/quintaedizione.api@${API_SHA:?}"
GOWORK=off go mod tidy
GOWORK=off go test ./...
```

Includi `go.mod` e `go.sum` nella revisione del sito. Segui poi la
[procedura di rilascio](../README.md#produzione-su-dokploy) per eseguire
l'importazione prima dell'avvio dei servizi. Il controllo `/health` del sito
verifica la configurazione delle due edizioni in produzione. Per verificare
anche i dati, cerca «Concentrazione», apri «Mago» e controlla la tabella
degli slot, poi prova una scheda salvata nella versione precedente.
