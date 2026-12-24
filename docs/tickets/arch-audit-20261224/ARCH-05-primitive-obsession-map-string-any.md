# ARCH-05 · Primitive obsession: 1.379 `map[string]any` nel codice di produzione

**Stato:** APERTO
**Priorità:** P1
**Area:** contratti tipizzati, payload, validazione
**Impatto stimato:** le validazioni diventano una volta sola, verificabili dal compilatore; spariscono le bag non tipizzate dalle pipeline di generazione

## Evidenza misurata

```bash
$ grep -rn 'map\[string\]any' internal cmd --include='*.go' | grep -v _test.go | wc -l
1379
```

Top file (prod):

| File | Occorrenze |
|---|---:|
| `internal/capabilities/overlays/style.go` | 43 |
| `internal/capabilities/jobs/delivery_visibility.go` | 41 |
| `internal/capabilities/scripts/overlayplan/overlay_plan_finalize.go` | 24 |
| `internal/capabilities/overlays/image_effect_decorations.go` | 24 |
| `cmd/goldensummary/summary.go` | 19 |
| `internal/capabilities/scripts/usecase/gencore/progress.go` | 17 |
| `internal/capabilities/scripts/renderqueue/render_queue_map_composition.go` | 16 |
| `internal/kernel/script/finaljob/contract.go` | 15 |
| `internal/capabilities/cliprender/worker_result.go` | 15 |
| `internal/kernel/job/activity.go` | 14 |
| `internal/capabilities/scripts/finaljob/final_job_plan_prepare.go` | 14 |
| `internal/capabilities/assets/artifacts/finalizer.go` | 14 |
| `internal/app/wiring/registry_adminconsole_api.go` | 14 |
| `internal/capabilities/clips/bulk_upload_worker.go` | 13 |
| `internal/platform/sqlite/jobs/lifecycle_progress.go` | 12 |

Nota di contesto: il repo ha già i pezzi giusti —
`internal/capabilities/scripts/contract` (ProcessInput, PostProcessResult…),
`internal/kernel/script` (generation envelope), la registry chiavi metadata con
gate `percheck_metadata_key_registry`, e il tool `cmd/payloadlint`. Il problema
è che il trasporto dei dati resta `map[string]any`.

## Causa radice

I payload (script.generate, overlay, delivery/visibility, progress) sono
costruiti come `map[string]any` e poi serializzati. Conseguenze:
- nessun tipo: i test confrontano stringhe magiche;
- validazione duplicata in preflight, runner e worker;
- `payloadlint` può controllare solo per convenzione, non per tipo;
- una rinomina campo non rompe la build, rompe il runtime.

## Soluzione file-per-file

### Regola generale

Un `map[string]any` è ammesso **solo** in tre punti:
1. confine di deserializzazione (una funzione `Decode` che converte subito in
   struct tipata);
2. metadati generici con chiave registrata (`metadata.Store`);
3. test/fixture.

Tutto il resto diventa struct con tag `json`.

### 1. `internal/capabilities/overlays/style.go` (43) — il caso più grande

Oggi le proprietà di stile (font, colore, posizione, effetto) viaggiano come
mappa. Creare un contratto tipizzato in `internal/kernel/overlayplan` (o in
`internal/capabilities/overlays/contract`):

```go
// internal/capabilities/overlays/contract/style.go
package contract

type Style struct {
    FontFamily   string  `json:"font_family,omitempty"`
    FontSize     int     `json:"font_size,omitempty"`
    Color        string  `json:"color,omitempty"`
    StrokeColor  string  `json:"stroke_color,omitempty"`
    StrokeWidth  int     `json:"stroke_width,omitempty"`
    Align        string  `json:"align,omitempty"`
    X            float64 `json:"x,omitempty"`
    Y            float64 `json:"y,omitempty"`
    Opacity      float64 `json:"opacity,omitempty"`
    Shadow       bool    `json:"shadow,omitempty"`
}

// DecodeStyle è l'UNICO confine mappa->struct.
func DecodeStyle(m map[string]any) (Style, error) {
    b, err := json.Marshal(m)
    if err != nil { return Style{}, err }
    var s Style
    if err := json.Unmarshal(b, &s); err != nil { return Style{}, err }
    return s, ValidateStyle(s)
}

func ValidateStyle(s Style) error {
    if s.FontSize < 0 || s.FontSize > 400 { return fmt.Errorf("font_size out of range: %d", s.FontSize) }
    if s.Opacity < 0 || s.Opacity > 1 { return fmt.Errorf("opacity out of range: %v", s.Opacity) }
    return nil
}
```

Sostituire nei call-site di `style.go`:
`style["font_size"]` → `s.FontSize`, `style["color"]` → `s.Color`, etc. I
default vanno in `DefaultStyle()`.

Il `map[string]any` residuo serve solo per l'input JSON esterno, dentro
`DecodeStyle`.

### 2. `internal/capabilities/jobs/delivery_visibility.go` (41)

Il file serializza lo stato di consegna come mappa libera. Definire:

```go
// internal/capabilities/jobs/delivery_visibility.go
type DeliveryVisibility struct {
    JobID          string         `json:"job_id"`
    Status         string         `json:"status"`
    Stages         []StageState   `json:"stages,omitempty"`
    Artifacts      []ArtifactRef  `json:"artifacts,omitempty"`
    LastError      string         `json:"last_error,omitempty"`
    UpdatedAt      time.Time      `json:"updated_at"`
}

type StageState struct {
    Name      string    `json:"name"`
    Status    string    `json:"status"`
    StartedAt time.Time `json:"started_at,omitempty"`
    EndedAt   time.Time `json:"ended_at,omitempty"`
}

func (v DeliveryVisibility) Validate() error { /* ... */ }
```

Le funzioni che oggi scrivono `m["status"] = ...` diventano
`v.Status = ...`; la serializzazione avviene una sola volta con
`json.Marshal(v)`.

### 3. `internal/kernel/script/finaljob/contract.go` (15)

È il contratto del payload final-job: qui il guadagno è massimo perché è un
contratto condiviso fra capability e worker. Convertire in struct versionata:

```go
// internal/kernel/script/finaljob/contract.go
type PayloadV1 struct {
    SchemaVersion string         `json:"schema_version"`
    RunID         string         `json:"run_id"`
    Scenes        []ScenePayload `json:"scenes"`
    Audio         AudioPayload   `json:"audio"`
    // ...
}
```

e lasciare due sole funzioni confine:

```go
func DecodePayload(raw []byte) (PayloadV1, error)  // json.Unmarshal + Validate
func (p PayloadV1) Encode() ([]byte, error)
```

Tutti i `BuildPayload` che oggi restituiscono `map[string]any` restituiscono
`PayloadV1`; `cmd/payloadlint` può poi validare via `finaljob.Validate(p)` invece
che per chiavi testuali.

### 4. `internal/capabilities/scripts/usecase/gencore/progress.go` (17) e
`internal/platform/sqlite/jobs/lifecycle_progress.go` (12)

Stesso tema: progress come mappa. Tipizzare:

```go
type Progress struct {
    Stage          string  `json:"stage"`
    Completed      int     `json:"completed"`
    Total          int     `json:"total"`
    Fraction       float64 `json:"fraction"` // 0..1, sempre <= 1
    LastHeartbeat  time.Time `json:"last_heartbeat"`
}
```

Il clamp `completed <= total` (già oggetto di SG-41) diventa un invariante in
`Progress.Normalize()` con test dedicato.

### 5. Rimuovere le validazioni duplicate

Dopo la tipizzazione: cercare i file che fanno

```go
if v, ok := payload["..."].(string); !ok { return fmt.Errorf("missing ...") }
```

e sostituirli con il solo `Decode` + `Validate` del contratto. Ogni chiave
deve comparire una volta sola nel repo. Verifica:

```bash
grep -rn 'payload\["' internal --include='*.go' | grep -v _test.go
```

va a 0 (o ai soli punti di decoding dichiarati).

## Test di regressione

```go
func TestDecodeStyleRejectsOutOfRange(t *testing.T) {
    _, err := DecodeStyle(map[string]any{"font_size": 999})
    if err == nil { t.Fatal("expected range error") }
}

func TestPayloadV1RoundTrip(t *testing.T) {
    p := finaljob.PayloadV1{SchemaVersion: "v1", RunID: "r1"}
    raw, err := p.Encode(); if err != nil { t.Fatal(err) }
    got, err := finaljob.DecodePayload(raw); if err != nil { t.Fatal(err) }
    if got.RunID != p.RunID || got.SchemaVersion != p.SchemaVersion { t.Fatalf("%+v", got) }
}
```

Test di golden per i payload esistenti: prendere 3 payload reali dai test
attuali e verificare che `DecodePayload(raw).Encode()` sia equivalente a livello
di dominio (non byte-per-byte, per l'ordinamento delle chiavi).

## Criterio di chiusura

- `grep -rn 'map\[string\]any' internal cmd --include='*.go' | grep -v _test.go | wc -l`
  in riduzione monotona (ticket per wave: obiettivo ≤ 300 residui, tutti su
  metadati generici registrati).
- `cmd/payloadlint` valida i contratti tipizzati.
- `go test ./internal/capabilities/overlays/... ./internal/capabilities/jobs/... ./internal/kernel/script/... -count=1`.
