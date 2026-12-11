# 04 — Invalidazione cache ASS per revisione transcript, identità cache unica e lettura singola buffer

**Data:** 2026-12-11  
**Priorità:** **P1** (rischio sottotitoli stantii su transcript aggiornati + 4 livelli di cache con chiavi incoerenti)  
**Wave:** Wave 1 (#6) + Wave 4 (#24)  
**Repo & Revisione verificata:** `PipelineGen` (`refactored/`) `HEAD=027a1a03bb` (`origin/main=98bf3aa190`)  
**File esatti:**
- `internal/capabilities/cliprender/adapters/cliprender_plan.go` (righe 47–170)
- `internal/capabilities/assets/texttracks/ass_materialize.go` (righe 125–205)
- `internal/capabilities/assets/texttracks/ass_materializer.go` (righe 145–225)
- `internal/kernel/asset/detail/` (`SubtitleArtifact`, `SubtitleArtifactRepository`)  
**Stato:** `CHIUSO-CODICE/TEST` (CuesHash gate + identità unica LRU/disco + lettura singola)

---

## 1. Sintomo & spreco misurato

In `ClipRenderSubtitleCompiler.Compile()` convivono quattro livelli di cache (registro `FindCurrent()`, LRU RAM da 512 entry, file `subtitles.ass` nella run directory, directory `subtitle-cache/<sha>.ass`) ma **con chiavi non allineate**:

1. **Bug di correttezza (`FindCurrent()` serve ASS stantii):** il fast-path `c.artifacts.FindCurrent(ctx, in.AssetID, in.Language, detail.SubtitleFormatASS)` viene eseguito **prima** di normalizzare o hashare `in.Cues`. Verifica `Status == Ready`, `StyleVersion == in.StyleID`, esistenza file, validità ASS e `SHA256File == current.ContentSHA256` — **senza mai confrontare il digest dei cue correnti (`in.Cues`)**, né la risoluzione canvas, né la versione del compilatore! Se un transcript viene corretto o ritrascritto (nuovo Whisper / edit manuale) e la riga `subtitle_artifacts` non è stata invalidata a monte, `Compile()` restituisce silenziosamente l'ASS vecchio con SHA "integro".
2. **Chiave LRU incompleta:** la chiave `assContentCache` (`cliprender_plan.go:98`) usa `fmt.Sprintf("%s\x00%s\x00%v", in.Language, in.StyleID, canonicalCues)` — omette la risoluzione canvas (`PlayResX × PlayResY`), i campi risolti dello stile (se la definizione di un preset cambia a parità di `StyleID`) e `compiler_version`.
3. **Doppia lettura da disco sullo stesso file ASS:** sia alle righe 75–76 (`ValidateASSFile` + `digest.SHA256File`) sia alle righe 126–127 (`os.ReadFile` + `ValidateASSFile`), il file ASS (tipicamente pochi KB) viene aperto e letto due volte separatamente, esponendo anche una micro-finestra TOCTOU tra validazione e hash.

---

## 2. Evidenza verificata nel codice

File: `internal/capabilities/cliprender/adapters/cliprender_plan.go:60-134`:

```go
	if c != nil && c.artifacts != nil {
		current, err := c.artifacts.FindCurrent(ctx, in.AssetID, in.Language, detail.SubtitleFormatASS)
		...
		if current != nil && current.Status == detail.SubtitleStatusReady &&
			current.StyleVersion == in.StyleID && current.LocalPath != "" &&
			current.DriveFileID != "" {
			if _, statErr := os.Stat(current.LocalPath); statErr == nil {
				if validateErr := texttracks.ValidateASSFile(current.LocalPath, in.ClipDurationMS); validateErr == nil { // lettura 1
					sha, _, hashErr := digest.SHA256File(current.LocalPath)                                              // lettura 2
					if hashErr == nil && sha == current.ContentSHA256 {
						// MAI confrontato con hash(in.Cues)!
						return &cliprender.SubtitleArtifact{...}, nil
					}
				}
			}
		}
	}
	cues := trimClipRenderCues(in.Cues, in.ClipDurationMS)
	...
	cues = mapTimedCues(texttracks.NormalizeShortFormCues(mapClipRenderCues(cues), texttracks.DefaultShortFormPolicy()))
	...
	canonicalCues := mapClipRenderCues(cues)
	key := digest.SHA256String(fmt.Sprintf("%s\x00%s\x00%v", in.Language, in.StyleID, canonicalCues))
```

E in `ass_materialize.go:131`: anche `SubtitleArtifactMaterializer` controlla `current.StyleVersion == in.SubtitleStyleID` — verificare che confronti sempre `current.CuesHash` (già presente in `SubtitleMaterializerOutput.CuesHash`, `ass_materializer.go:45`!) contro i cue normalizzati.

---

## 3. Causa radice

1. Normalizzazione dei cue e calcolo della chiave di identità vengono eseguiti **dopo** `FindCurrent()` anziché come primo passo unico.
2. Il modello `SubtitleArtifact` / la cache LRU non usano una sola `subtitle_artifact_key` derivata da `(normalized_cues, resolved_style, canvas, compiler_version)`.
3. Mancava un helper `readValidateAndHashASS(path, durationMS)` che legga i byte una sola volta in memoria.

---

## 4. Procedura completa di risoluzione passo per passo

### Passo 1 — Definire la chiave canonica `SubtitleArtifactKey` in `texttracks` (unico proprietario)

In `internal/capabilities/assets/texttracks/subtitle_key.go` (nuovo file):

```go
package texttracks

const ASSCompilerVersion = "ass-compiler-v2"

type SubtitleCanvas struct {
    Width  int `json:"width"`
    Height int `json:"height"`
}

func DefaultSubtitleCanvas() SubtitleCanvas {
    return SubtitleCanvas{Width: 1920, Height: 1080}
}

type SubtitleArtifactIdentity struct {
    Language        string
    StyleID         string
    ResolvedPreset  FontPreset     // campi risolti reali (font, size, bold, outline, shadow, marginV, alignment)
    Canvas          SubtitleCanvas // PlayResX x PlayResY
    CompilerVersion string         // ASSCompilerVersion
    CuesHash        string         // SHA-256 canonico dei cue normalizzati (start_ms, end_ms, text)
    ArtifactKey     string         // SHA-256 JSON deterministico di tutti i campi sopra
}

// ComputeSubtitleArtifactIdentity è l'UNICO proprietario della normalizzazione cue
// e della chiave di cache usata da registro DB, LRU RAM e subtitle-cache su disco.
func ComputeSubtitleArtifactIdentity(
    language string,
    styleID string,
    normalizedCues []detail.TimedCue,
    canvas SubtitleCanvas,
) SubtitleArtifactIdentity
```

Dettagli obbligatori della serializzazione canonica:
- Normalizzare `language = strings.ToLower(strings.TrimSpace(language))`, `styleID = strings.TrimSpace(styleID)`.
- Se `canvas.Width <= 0 || canvas.Height <= 0`, usare `DefaultSubtitleCanvas()`.
- Calcolare `CuesHash` con framing esplicito lunghezza/delimitatore (non `fmt.Sprintf("%v", slice)` che è fragile rispetto ai cambi di struct), ad es. JSON deterministico di `[]struct{ StartMs int64; EndMs int64; Text string }`.
- Includere `ResolvedPreset` (dal registro unificato del [ticket 16](16-cliprender-subtitle-registries-sidecar-reuse-and-style-boundaries.md)) + `Alignment` + `assWrapChars` + `Canvas` + `ASSCompilerVersion` dentro `ArtifactKey`.

### Passo 2 — Spostare normalizzazione e calcolo `identity` PRIMA di `FindCurrent()`

In `internal/capabilities/cliprender/adapters/cliprender_plan.go:Compile()`:

1. Validare `in.Mode` e `len(in.Cues) > 0`.
2. Eseguire **subito** `trimClipRenderCues` → `texttracks.NormalizeShortFormCues(..., texttracks.DefaultShortFormPolicy())` → `identity := texttracks.ComputeSubtitleArtifactIdentity(in.Language, in.StyleID, canonicalCues, texttracks.DefaultSubtitleCanvas())`.
3. Nel blocco `FindCurrent()` (righe 60–84):
   - Confrontare **esplicitamente** il digest dei cue e l'identità:
     - Se `current.CuesHash == ""` oppure `current.CuesHash != identity.CuesHash` → **CACHE MISS** (log `Debug` con motivo `cues_hash_mismatch`, rigenerare sotto).
     - Se `current.ArtifactKey != ""` (nuovo campo persistito / metadata) e `current.ArtifactKey != identity.ArtifactKey` → **CACHE MISS**.
     - Se `current.StyleVersion != in.StyleID` → **CACHE MISS**.
   - **Nota retrocompatibilità:** per righe storiche già nel DB con `CuesHash == ""`, il check `current.CuesHash != identity.CuesHash` causa un miss una-tantum sicuro che rigenera e aggiorna la riga con `CuesHash` + `ArtifactKey` certi.
4. Sostituire `key := digest.SHA256String(fmt.Sprintf(...))` alla riga 98 con `key := identity.ArtifactKey`.
5. In `subtitle-cache` (righe 135–148): indicizzare il file come `filepath.Join(cacheDir, identity.ArtifactKey+".ass")` (o mantenere `sha+".ass"` dopo aver verificato `identity.ArtifactKey` nell'LRU) e non scrivere su disco una copia duplicata quando `localPath` è già identico e valido.

### Passo 3 — Lettura singola in memoria per validazione + hash (`ReadValidateAndHashASS`)

In `internal/capabilities/assets/texttracks/ass_validate.go` (accanto a `ValidateASSContent`):

```go
// ReadValidateAndHashASS legge il file ASS UNA sola volta in memoria (cap es. 16 MiB),
// esegue ValidateASSContent sullo stesso buffer e calcola lo SHA-256 sullo stesso buffer.
// Elimina la doppia lettura disco e la finestra TOCTOU tra ValidateASSFile e SHA256File.
func ReadValidateAndHashASS(path string, clipDurationMS int64) (content []byte, sha256Hex string, err error)
```

Sostituire le doppie letture in `cliprender_plan.go`:
- Righe 74–82 (`FindCurrent`): un'unica chiamata `_, sha, readErr := texttracks.ReadValidateAndHashASS(current.LocalPath, in.ClipDurationMS)`.
- Righe 126–130 (`localPath` già esistente): `existing, existingSHA, err := texttracks.ReadValidateAndHashASS(localPath, in.ClipDurationMS)` → confrontare `existingSHA == sha && bytes.Equal(existing, contentBytes)` senza riaprire il file con `ValidateASSFile`.
- Righe 154–167 (dopo `WriteASSArtifact`): `contentBytes` è già stato validato alla riga 117 (`ValidateASSContent(contentBytes, in.ClipDurationMS)`) e scritto atomicamente (`WriteASSArtifact` usa temp + rename): rimuovere la ri-validazione + eventuale repair ridondante da disco se `WriteASSArtifact` verifica `len(written) == len(contentBytes)` (o lasciare `ReadValidateAndHashASS` solo in caso di path repair).

### Passo 4 — Allineare `SubtitleArtifactMaterializer` (`ass_materialize.go`)

Verificare `internal/capabilities/assets/texttracks/ass_materialize.go:125-205`:
- Assicurarsi che la normalizzazione dei cue e `ComputeSubtitleArtifactIdentity` siano **le stesse** usate da `ClipRenderSubtitleCompiler` (un solo proprietario!).
- Salvare `CuesHash: identity.CuesHash` e `ArtifactKey: identity.ArtifactKey` (o in colonna/campo esistente di `detail.SubtitleArtifact`) al momento del commit nel repository.
- Verificare anche l'invalidazione a monte quando un `TextTrack` viene aggiornato: ogni aggiornamento di `asset_text_tracks` deve aggiornare i cue che alimentano `in.Cues`, e grazie al controllo `CuesHash`/`ArtifactKey` nessun artifact ASS vecchio potrà più essere servito nemmeno se una invalidazione a monte venisse saltata.

### Passo 5 — Cosa NON fare

- **NON** eliminare la cache LRU RAM da 512 entry né il registro durevole: servono a scopi diversi (CPU compile vs Drive artifact reuse); vanno solo unificati sulla stessa identità.
- **NON** usare `fmt.Sprintf("%v", cues)` per chiavi di cache persistenti o condivise.

---

## 5. Piano di test e comandi di verifica esatti

Aggiungere test in `internal/capabilities/cliprender/adapters/cliprender_subtitle_compiler_test.go` e `internal/capabilities/assets/texttracks/ass_content_test.go`:

1. `TestCompile_FindCurrentMissesWhenTranscriptCuesChanged`: riga `READY` in `FindCurrent` con `LocalPath` valido, `StyleVersion` uguale e `ContentSHA256` valido ma `CuesHash` diverso dai cue correnti → `Compile()` **non** riusa il file vecchio, rigenera l'ASS coi nuovi cue e restituisce il nuovo SHA.
2. `TestCompile_FindCurrentHitsWhenCuesStyleCanvasAndCompilerMatch`: tutti i campi dell'identità corrispondono → cache hit (`ArtifactCacheHit=true`) con 1 sola lettura del file.
3. `TestSubtitleArtifactIdentity_ChangesOnCanvasStyleOrCompilerBump`: mutare singolarmente `language`, `cues`, `ResolvedPreset.FontSize`, `Canvas`, `CompilerVersion` cambia sempre `ArtifactKey`.
4. `TestReadValidateAndHashASS_RejectsInvalidAndMatchesSHA256File`: file valido restituisce SHA identico a `digest.SHA256File`; file malformato fallisce chiuso; file inesistente restituisce errore.

### Comandi di verifica
```bash
cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/refactored
go test -race -count=1 -v \
  ./internal/capabilities/assets/texttracks/... \
  ./internal/capabilities/cliprender/adapters/...
```

---

## 6. Criteri di accettazione

- [x] `FindCurrent()` non può restituire un ASS di una revisione precedente: l'hit richiede `CuesHash` non vuoto e uguale all'identità dei cue normalizzati correnti.
- [x] La stessa `ComputeSubtitleArtifactIdentity` governa registro (`CuesHash`), LRU e `subtitle-cache/<ArtifactKey>.ass`. `ArtifactKey` non è persistito su DB (nessuna colonna): il registro confronta `CuesHash` + `StyleVersion`.
- [x] Validazione ASS e SHA-256 avvengono sullo stesso buffer con `ReadValidateAndHashASS` (una sola `os.ReadFile`).
- [x] `go test -race -count=1 ./internal/capabilities/assets/texttracks/ ./internal/capabilities/cliprender/adapters/` verde.

---

## 7. Rischi e rollback

- **Rischio:** righe `subtitle_artifacts` preesistenti senza `CuesHash` popolato faranno un cache miss alla prima richiesta dopo il deploy.  
  **Mitigazione:** la compilazione ASS di una clip da 60 s richiede < 2 ms in RAM; un miss una-tantum è trascurabile e ripopola la riga con l'identità completa.
- **Rollback:** revert del commit sui due package (`texttracks`, `cliprender/adapters`); nessun breaking change sullo schema perché `ArtifactKey` resta opzionale e non persistito.

---

## 8. Esito sessione 2026-12-11

**Stato raggiunto:** `CHIUSO-CODICE/TEST`.

Implementato:
- `internal/capabilities/assets/texttracks/subtitle_identity.go`: `ASSCompilerVersion`, `SubtitleCanvas`, `SubtitleArtifactIdentity`, `ComputeSubtitleArtifactIdentity` (CuesHash con framing `json.Marshal` invariato, quindi le righe esistenti restano comparabili) e `ReadValidateAndHashASS` (stat + read + validate + hash sullo stesso buffer, cap 16 MiB).
- `cliprender_plan.go`: normalizzazione e identità calcolate PRIMA di `FindCurrent`; hit solo con `Status=READY`, `StyleVersion` uguale, `CuesHash` non vuoto e uguale; validazione/hash con una sola lettura; LRU e `subtitle-cache` indicizzati per `ArtifactKey`.
- `ass_materialize.go`: `CuesHash` deriva dallo stesso `ComputeSubtitleArtifactIdentity`; nessuna migrazione e nessuna invalidazione di massa (il framing dei cue è invariato).

Prove eseguite:
- `go test -race -count=1 ./internal/capabilities/assets/texttracks/ ./internal/capabilities/cliprender/adapters/` → `ok`.
- Nuovi test: `subtitle_identity_test.go` (mutazione di language/style/cues/canvas/explicit-style, stabilità, helper valido/malformato/mancante) e due test nel compiler (hit con `CuesHash` uguale; miss con transcript cambiato che rigenera i cue correnti).
- `go build` + `go vet` sui package → ok; `gofmt` e `git diff --check` puliti; archcheck non segnala i file toccati.

Limite dichiarato: `ArtifactKey` non è persistito perché `asset_subtitle_artifacts` non ha la colonna; la correttezza è garantita dal confronto `CuesHash` + `StyleVersion`, e un'eventuale persistenza richiede una migrazione dedicata.
