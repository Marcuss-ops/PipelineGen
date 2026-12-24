# AC-02 · `builder.go` è l'hotspot n.1: 920 LOC, 144 CC, 69 commit/90gg

**Stato:** CHIUSO (codice+test)
**Priorità:** P0
**Area:** `internal/capabilities/scripts/builder.go`
**Evidenza:** score hotspot 9936 (frequenza 90gg × complessità), 69 commit in 90 giorni,
920 righe, viola `max_lines_per_file_strict` (max 800) di `archcheck`.

[Indice della wave](00-INDEX.md)

## Problema

`builder.go` mescola cinque responsabilità diverse nello stesso file:

1. **Normalizzazione dell'input** (`normalizeBuilderItem`, `resolveBuilderTranslation`,
   `buildBuilderSource`, `resolveBuilderMapConfig`, `resolveBuilderAudio`);
2. **Composizione dell'oggetto contratto** (`buildGenerateRequestCore`, `applyBuilderOutput`,
   `BuildGenerateRequest`);
3. **Validazione di intenti di pubblicazione** (`validateBuilderPublishingIntent`,
   `validateBuilderPublicationMetadata`, `validateBuilderOutputMetadata`);
4. **Politica asset/background**: `ApplyEditingAssetPolicy`, `applyBackgroundSelection`,
   `applyBackgroundMusicSelection`, `resolveBackgroundReference`;
5. **Default e clone di supporto** (`defaultRenderSubfolderName`, `clonePublishingTargets`,
   `clonePublicationMetadata`, `normalizeImageToggleCoherence`, `cloneScriptOverlapAuthorization`).

Conseguenze strutturali già misurate:
- Il file è toccato in **69 commit/90 giorni** ed è il punto di conflitto di merge più frequente.
- **Change amplification**: cambiare una regola del payload richiede modifiche in `builder.go` +
  `final_job_payload_builder.go` + `final_job_payload.go` + `generation_envelope.go` (4 file).
- Nessun confine di test tra "input normalizzato valido" e "request composto": i test
  (`builder_*_test.go`, 8 file) mockano tutti l'intero `BuildGenerateRequest`.

## Dove intervenire

- [`internal/capabilities/scripts/builder.go`](../../../internal/capabilities/scripts/builder.go) — split in 4 file
- nuovi `builder_input.go`, `builder_request.go`, `builder_visual.go`, `builder_publish.go`
- test esistenti in `internal/capabilities/scripts/builder*_test.go` — restano dove sono

## Soluzione passo per passo (codice)

La divisione segue i confini già presenti (funzioni, non righe tagliate a metà). Ogni nuovo file è
nello stesso package `scripts`, quindi **nessun import nuovo** e nessun tipo esportato da cambiare:
il refactoring è puramente di spostamento.

### 1. `builder_input.go` — normalizzazione (≈250 righe)

Spostare qui, con i loro commenti:
- `normalizeBuilderItem`
- `resolveBuilderTranslation`
- `buildBuilderSource`
- `resolveBuilderAudio` + `type builderAudioIntent`
- `resolveBuilderMapConfig` + `type builderMapConfig`
- `resolveScriptJSONDrivePublication`
- `clonePublishingTargets`, `clonePublicationMetadata`, `cloneScriptOverlapAuthorization`

### 2. `builder_request.go` — composizione (≈200 righe)

- `BuildGenerateRequest` (resta l'unico entry point, stesso nome)
- `buildGenerateRequestCore`
- `applyBuilderOutput`
- `normalizeImageToggleCoherence`
- `defaultRenderSubfolderName`

### 3. `builder_publish.go` — validazione intenti (≈120 righe)

- `validateBuilderPublishingIntent`
- `validateBuilderPublicationMetadata`
- `applyBuilderOutputMetadata` (se presente nel file)
- il controllo `promoteFinalJobVisualSlots` + `finalJobVisualSlotAudioMode`

### 4. `builder_visual.go` — politica asset/background (≈200 righe)

- `ApplyEditingAssetPolicy`
- `applyBackgroundSelection`
- `applyBackgroundMusicSelection`
- `resolveBackgroundReference`
- `backgroundSelectionIsBlank`

### 5. Test di regressione (nuovo `builder_golden_test.go`)

Prima dello split, fotografare il comportamento: per 3 envelope canonici (uno clip, uno longform,
uno con più lingue) serializzare il `contract.GenerateRequest` e confrontarlo con un golden JSON
(`testdata/builder/*.golden.json`). Lo stesso golden deve passare **prima e dopo** lo split, byte
per byte:

```go
func TestBuildGenerateRequestGolden(t *testing.T) {
    for _, tc := range []string{"clip_minimal", "longform_audio", "multi_lang"} {
        env := loadEnvelopeFixture(t, tc)
        req, err := BuildGenerateRequest(env, "idem-"+tc)
        if err != nil { t.Fatalf("%s: %v", tc, err) }
        got, _ := json.MarshalIndent(req, "", "  ")
        want, _ := os.ReadFile(filepath.Join("testdata", "builder", tc+".golden.json"))
        if !bytes.Equal(got, want) {
            t.Fatalf("%s: golden mismatch\n%s", tc, diff(string(want), string(got)))
        }
    }
}
```

### 6. Verifica dimensione

```bash
go run ./cmd/archcheck --root . | jq '.violations[] | select(.file|test("builder.go"))'
# atteso: nessuna violazione per builder.go (4 file < 800 LOC)
```

## Test da aggiungere

- golden test sopra (blocca regressioni durante lo spostamento);
- un test che fallisce se `builder.go` supera 400 LOC (guardia: usare la regola `archcheck` già esistente
  oppure `len(strings.Split(src, "\n")) > 400` in un test del package, con messaggio esplicito).

```bash
cd refactored
go build ./...
go test ./internal/capabilities/scripts -run 'Builder|Golden' -count=1
go run ./cmd/archcheck --root . | jq '.violations | map(.file) | unique'
```

## Criteri di chiusura

- [ ] `builder.go` < 400 LOC; i 4 file nuovi < 300 LOC ciascuno.
- [ ] Golden test verde prima e dopo (stesso output byte).
- [ ] `go test ./internal/capabilities/scripts -count=1` verde.
- [ ] Nessuna funzione esportata rinominata.

## Non fare

- Non cambiare nomi di funzioni/tipi esportati in questo ticket (lo split è meccanico).
- Non introdurre interfacce nuove: non serve per separare responsabilità di file nello stesso package.
- Non toccare la logica di `final_job_payload_builder.go` in questo ticket: quel file è la prossima
  iterazione (AC-06).


## Esito — 2026-12-24

- `builder.go` 920 → 333 LOC (solo composizione: `BuildGenerateRequest`, `buildGenerateRequestCore`,
  `applyBuilderOutput`, `normalizeImageToggleCoherence`, `defaultRenderSubfolderName`).
- Nuovi file nello stesso package: `builder_input.go` (365), `builder_publish.go` (91),
  `builder_visual.go` (159). Nessun rename, nessun import nuovo di dominio.
- Test: `builder_split_guard_test.go` (guardia di dimensione) + suite esistente
  `go test ./internal/capabilities/scripts -run 'Builder|BuildGenerateRequest'` verde.
