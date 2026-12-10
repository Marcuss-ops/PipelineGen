# 07 — Sidecar `.txt` e `write_summary`: upload seriale e flag morto

**Stato:** **RISOLTO (Parte A)** — `WriteSummary` rimosso dal DTO con test di
compatibilità sul payload storico; Parte B (sidecar seriale per clip) resta
invariata per scelta, perché le corsie outbox parallelizzano già clip diversi.

## Parte A — `write_summary` non è letto da nessuno

`internal/capabilities/youtube/dto/types.go:81` dichiara:

```go
WriteSummary *bool `json:"write_summary,omitempty"`
```

`grep -rn "WriteSummary" internal/capabilities/youtube` restituisce **solo la
dichiarazione**. Il flag non raggiunge il job, non spegne la trascrizione, non
cambia il sidecar. Un payload che lo imposta a `false` crede di risparmiare
tempo ma non risparmia nulla.

### Opzione 1 — Rimuoverlo (consigliata)

1. Eliminare il campo dal DTO.
2. Cercare nei payload/ops e nella documentazione; rimuovere le occorrenze.
3. `go test ./internal/capabilities/youtube/...`.
4. Nota di compatibilità: `encoding/json` ignora i campi sconosciuti, quindi un
   vecchio payload con `write_summary` continua a funzionare (viene ignorato)
   invece di fallire.

### Opzione 2 — Implementarlo davvero

1. Decidere cosa significa: saltare la generazione del `.txt`? saltare la
   trascrizione? saltare l'enrichment?
2. Se significa “niente sidecar”, il flag deve viaggiare fino a
   `ClipDriveDeliveryRequest.Subtitle` e il producer deve lasciarlo `nil`.
3. Se significa “niente trascrizione”, va passato al passo di acquisizione e
   deve comunque produrre un transcript vuoto esplicito, non un errore.
4. Test: payload con `false` → nessun sidecar; payload assente → sidecar come
   oggi.

Non lasciare il campo com'è: è una promessa falsa nell'API.

### Esito (2026-12-10)

- Campo eliminato da `internal/capabilities/youtube/dto/types.go`;
- test `TestExtractRequestIgnoresLegacyWriteSummary` in
  `internal/capabilities/youtube/dto/write_summary_removal_test.go`: un
  payload con `write_summary` decodifica, gli altri campi restano intatti e il
  campo non viene più serializzato;
- builder/template attivi ripuliti (`scripts/tclip.py`, job Sauce/Sauca);
- i JSON delle run storiche restano invariati (artefatti, non template).

## Parte B — Sidecar upload: perché resta seriale per clip

`internal/app/modules/clips/youtube_drive_outbox.go` carica prima il `.mp4`,
poi il `.txt` (`deliverSidecar`). Sono due `Publisher.Publish` sequenziali.

### Cosa è già stato fatto

Le corsie dell'outbox (ticket 02) parallelizzano **clip diversi**: mentre il
clip A carica il suo sidecar, il clip B carica il video. Su 28 clip questo dà
già il parallelismo che serve, senza rischiare upload orfani.

### Perché non parallelizzare i due file dello stesso clip

Se il `.mp4` fallisce e il `.txt` è già stato caricato, resta un transcript
senza video. Un retry carica il video e trova il sidecar già presente
(`ConflictSkip`), quindi il sistema converge, ma nel frattempo Drive contiene un
artefatto orfano. La semantica attuale “video prima, sidecar dopo” evita questo
stato.

### Se si vuole comunque il parallelismo per-clip

Procedura sicura:

1. Caricare i due file in parallelo solo quando `sidecar.FolderID == req.FolderID`
   (stessa cartella già risolta, nessuna `EnsureFolder` concorrente).
2. Se il video fallisce, cancellare il sidecar appena caricato tramite il
   publisher (serve un `Delete` o una compensating action; oggi non esiste).
3. In alternativa, rendere il sidecar un evento outbox separato con dipendenza
   dal completamento del video: più codice, stessa garanzia.
4. Test: video ok + sidecar ko → retry; video ko + sidecar ok → nessun orfano.

Guadagno stimato: ~1,4 s per clip. Su 28 clip sono ~39 s, ma le corsie outbox
già li recuperano distribuendoli. Priorità bassa rispetto a stock/NVENC.

## Criteri di accettazione

- `grep -rn "WriteSummary"` non trova campi morti (o trova un consumatore reale
  e un test).
- Nessun `.txt` orfano su Drive dopo un fallimento video.
- I job con sidecar continuano a produrre `.txt` con lo stesso nome e la stessa
  cartella.

## Rollback

Nessun dato da migrare: sono decisioni di API e ordine di upload.
