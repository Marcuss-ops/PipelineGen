
> **ARCHIVIATO 2026-12-12** — chiuso con prova; registro: [CHIUSURA-20261210.md](../../CHIUSURA-20261210.md).
# 08 — Il report dell'adapter Go perde identità, alias e confini di scena

**Stato:** CHIUSO
**Priorità:** P1 (blocca la misura: senza identità nel report non si certifica il linking)
**Componente:** `cmd/semantic-extract/report.go`, `cmd/semantic-extract/types.go`, `internal/platform/media/rustexec/semantic_engine_contract*.go`
**Riferimento:** `refactored` @ `059cb69aa`

## 1. Sintomo

Il confronto Fase B (Rust diretto vs adapter Go) non è eseguibile oggi. Il report del CLI
non contiene il linking e usa un nome di campo diverso dal manifest.

```bash
cd refactored
go run ./cmd/semantic-extract --engine ./bin/semantic-engine --language it \
  --input docs/tickets/semantic-benchmark-20261212/corpus/texts/01-totti-it.txt \
  --output /tmp/totti-extraction.json
```

```bash
jq -r '.scenes[0].entities[0]' /tmp/totti-extraction.json
# { "id": "person_01", "text": "Francesco Totti", "kind": "PERSON", ... }
#                                        ^^^^ il manifest usa "type"

jq -r '.scenes[0] | keys' /tmp/totti-extraction.json
# ["composed_image_queries","contextual_image_queries","entities","production_units","scene_id","status","text"]
# nessuna chiave "identities"

jq -r '[.scenes[].entities[] | .text] | length' /tmp/totti-extraction.json   # 16
jq -r '[.scenes[].entities[] | select(.text=="Roma")] | length' ...          # 4 (nessuna deduplica)
```

Altri due problemi dello stesso strumento:

1. Il testo di 4 scene viene analizzato come **una** scena (`--scene-words` 320), quindi
   non si può confrontare scena per scena con le richieste native.
2. `inventory.unique_identities = 32` con 16 menzioni: il contatore non descrive ciò che
   il report mostra.

## 2. Causa

1. `report.go:76` proietta un `entityReport` ridotto:
   `{ID, Text, Kind, Score, Evidence, Start, End}`. Il `Kind` è serializzato come `kind`
   (`types.go:91`), mentre il manifest usa `type`.
2. Il bundle adapter espone le entità per scena, ma il report non legge né emette
   `identities` (né per scena né top-level), quindi `canonical_id` e le menzioni risolte
   non sono osservabili.
3. `splitIntoScenes` in `cmd/semantic-extract/text.go` è l'unico modo per definire i
   confini: non esiste un input che passi i confini espliciti.

## 3. Soluzione, per filo e per segno

### Passo A — allineare il campo tipo

1. In `entityReport` aggiungere `Type string` con tag `json:"type"` e mantenere `Kind`
   con `json:"kind"` per compatibilità (stesso valore). Deprecare `kind` in una nota, non
   rimuoverlo ora.
2. Aggiornare `report.go:76` perché valorizzi entrambi.
3. Test golden: `cmd/semantic-extract/testdata` deve contenere un caso con `.type`
   leggibile da `jq`.

### Passo B — esporre le identità

1. In `sceneReport` aggiungere `Identities []identityReport` con:
   `canonical_id`, `canonical_surface`, `type`, `mentions[]{scene_id, surface,
   start_byte, end_byte, resolution_basis, confidence}`.
2. Copiare i dati dal bundle già disponibile (`semantic_engine_identity.go` /
   contratti `semantic_engine_contract.go`). Nessun nuovo calcolo nel CLI.
3. Aggiungere un blocco top-level `identities[]` accumulato, con lo stesso contenuto, per
   i consumatori che analizzano l'intero script.
4. Test: per il caso 01, `identities` contiene `person:francesco-totti` con 2+ menzioni e
   `person:ilary-blasi` con 2+ menzioni (dopo il ticket 04).

### Passo C — confini di scena espliciti

1. Aggiungere `--request FILE` a `cmd/semantic-extract`: legge un JSON
   `{operation, language, scenes[]}`, valida che `operation == "analyze_script"`, e passa
   le scene all'adapter così come sono (stessi `scene_id`, stessi byte).
2. `--scene-words` resta per il testo libero; i due flag sono mutuamente esclusivi.
3. Il report deve dichiarare `input.mode: "request" | "text"` e `input.scene_count`.
4. Test: `--request corpus/requests/01-totti-it.json` produce 4 scene con id
   `s01..s04` e byte identici al file.

### Passo D — contatori coerenti

1. `unique_identities` deve contare le identità distinte nel documento, non le
   combinazioni intermedie. Se il valore resta 32 con 5 identità, il contatore è rotto:
   correggerlo o rinominarlo (`identity_mentions`).
2. Aggiungere `entities_per_scene` e `dedup_removed` per leggere il rumore (ticket 07).

### Passo E — parità con il manifest

Nuovo test `cmd/semantic-extract/parity_test.go`:

1. esegue l'engine su una richiesta;
2. esegue il CLI con `--request` sulla stessa richiesta;
3. confronta, per ogni scena: numero entità, coppie `(text,type)`, numero identità,
   coppie `(canonical_id, type)` e menzioni per scena.

Il test fallisce se l'adapter perde una sola entità o identità. È il cancello della Fase B:
se Rust trova 10 identità e Go ne riporta 0, il test deve indicare il campo mancante, non
solo il conteggio.

## 4. Criteri di accettazione

1. `--request` produce lo stesso numero di scene della richiesta e gli stessi `scene_id`.
2. `identities` presente e popolato per ogni scena.
3. Parità CLI/manifest verde sul caso 01 e sul caso 10.
4. `jq -r '.scenes[].entities[].type'` funziona (nessun `null`).

## 5. Non obiettivi

- Non cambiare il contratto v3 del manifest: il report è una vista, non una seconda
  verità.
- Non duplicare la logica di linking nel Go: se manca un campo, va esposto dal bundle.

## 6. Dipendenze

- Ticket 04 per avere menzioni risolte da mostrare.
- Ticket 09 per usare questo report come input dello scorer.

## Stato di avanzamento

- `entityReport.Type` (`json:"type"`), `identityReport` top-level e per scena (`identities[]` con `type`, `canonical_name`, `mentions[]`), `input.mode`.
- `cmd/semantic-extract --request FILE` replica le scene esatte del job invece di ritagliare il testo.
- Test: `go test ./cmd/semantic-extract` (nuovo `report_test.go`, tipi e menzioni per scena).
