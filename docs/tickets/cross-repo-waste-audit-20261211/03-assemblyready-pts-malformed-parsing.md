# 03 — Correggere parsing fail-open dei metadata PTS e B-frames in `assemblyready/facts.go`

**Data:** 2026-12-11  
**Priorità:** **P0** (metadata vuoti o corrotti promossi silenziosamente a "certificati")  
**Wave:** Wave 1 — Correttezza e lavoro buttato (Master Checklist #3)  
**Repo & Revisione verificata:** `PipelineGen` (`refactored/`) `HEAD=027a1a03bb` (`origin/main=98bf3aa190`)  
**File esatti:**
- `internal/platform/media/assemblyready/facts.go` (righe 86, 122–124, 174–176, 241–245, 303–341, 380–386)
- `internal/platform/media/assemblyready/facts_test.go` (o test esistenti nel package)  
**Stato:** **RISOLTO** il 2026-12-11 nel commit `b6eff183c` (test `-race` verdi).

---

## 1. Sintomo & spreco misurato

Il commit `ec003941c` ha introdotto `MetaVideoFirstPacketPTSKnown` (`video_first_packet_pts_known`) per evitare che un PTS non misurato venisse confuso con `0.000000`. Tuttavia, nella deserializzazione `FromMetadata()`, quando `video_first_packet_pts_known == "true"` ma `video_first_packet_pts_time` è vuoto (`""`), malformato (`"N/A"`, `"abc"`) o non finito (`"NaN"`, `"Inf"`), il parser degrada silenziosamente a `0` — che è **esattamente il valore richiesto dal contratto** (`f.FirstPacketPTSTime == 0`).

La stessa classe di bug fail-open esiste su `MetaVideoBFrames` (`video_has_b_frames`) alla riga 307: `atoiOrZero("")` e `atoiOrZero("N/A")` restituiscono `0`, che soddisfa `f.HasBFrames == 0` in `Deficiencies()`.

Conseguenza: asset mai davvero certificati superano il preflight locale e vengono rifiutati solo a fine produzione dal Worker 57 (`SOURCE_CERTIFICATION_INCOMPATIBLE`).

---

## 2. Evidenza verificata nel codice

File: `internal/platform/media/assemblyready/facts.go:303-341, 380-386`:

```go
	facts := VideoFacts{
		...
		HasBFrames:         atoiOrZero(get(MetaVideoBFrames)), // <-- riga 307: "" o "abc" -> 0 == valido!
		...
	}
	facts.FirstPacketPTSKnown = parseBool(get(MetaVideoFirstPacketPTSKnown))
	if facts.FirstPacketPTSKnown {
		facts.FirstPacketPTSTime = parseFloatOrZero(get(MetaVideoFirstPacketPTS)) // <-- riga 330
	}
	return facts, true
}

func parseFloatOrZero(raw string) float64 {
	value, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil {
		return 0 // <-- trasforma errore/vuoto nel valore valido 0!
	}
	return value // <-- non rifiuta NaN / +Inf / -Inf!
}
```

In `Deficiencies()` (righe 174–176 e 241–245):
- `if f.HasBFrames != 0` → `0` passa come "zero B-frame" anche se il campo era assente o corrotto.
- `if !f.FirstPacketPTSKnown { ... } else if f.FirstPacketPTSTime != 0 { ... }` → con `Known=true` e `parseFloatOrZero("") == 0`, la riga passa `AssemblyReady() == true`!

---

## 3. Causa radice

Uso di helper di parsing permissivi (`parseFloatOrZero`, `atoiOrZero`) per campi il cui valore **zero** (`0` / `0.0`) coincide con il valore **valido** del contratto di packet copy. Per campi dove `0` significa "invalido" (es. `Width`, `Height`, `FPSNum`, `Level`), `atoiOrZero` fallisce chiuso; per `FirstPacketPTSTime` e `HasBFrames`, invece, `0` significa "valido" e quindi il fallback a `0` è fail-open.

---

## 4. Procedura completa di risoluzione passo per passo

### Passo 1 — Sostituire `parseFloatOrZero` con `parseFiniteFloat(raw string) (float64, bool)`

In `internal/platform/media/assemblyready/facts.go`:

1. Importare `"math"`.
2. Sostituire `parseFloatOrZero` (righe 335–341) con:
   ```go
   func parseFiniteFloat(raw string) (float64, bool) {
       trimmed := strings.TrimSpace(raw)
       if trimmed == "" {
           return 0, false
       }
       value, err := strconv.ParseFloat(trimmed, 64)
       if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
           return 0, false
       }
       return value, true
   }
   ```
3. In `FromMetadata` (righe 328–332):
   ```go
   if parseBool(get(MetaVideoFirstPacketPTSKnown)) {
       if pts, ok := parseFiniteFloat(get(MetaVideoFirstPacketPTS)); ok {
           facts.FirstPacketPTSTime = pts
           facts.FirstPacketPTSKnown = true
       }
   }
   ```
   Se `video_first_packet_pts_known == "true"` ma il valore è `""`, `"N/A"`, `"abc"`, `"NaN"`, `"+Inf"` o `"-Inf"`, `facts.FirstPacketPTSKnown` resta **`false`**, quindi `Deficiencies()` segnala `"timestamp iniziale video non misurato (atteso 0); re-indicizza il file"`.
4. Difesa in profondità anche in `Deficiencies()` (righe 241–245):
   ```go
   if !f.FirstPacketPTSKnown {
       problems = append(problems, "timestamp iniziale video non misurato (atteso 0); re-indicizza il file")
   } else if math.IsNaN(f.FirstPacketPTSTime) || math.IsInf(f.FirstPacketPTSTime, 0) {
       problems = append(problems, "timestamp iniziale video non valido (atteso 0); re-indicizza il file")
   } else if f.FirstPacketPTSTime != 0 {
       problems = append(problems, fmt.Sprintf("timestamp iniziale video %.6f s (atteso 0)", f.FirstPacketPTSTime))
   }
   ```
   E in `Metadata()` (righe 280–283): scrivere `MetaVideoFirstPacketPTSKnown = "true"` e `MetaVideoFirstPacketPTS` **solo** se `f.FirstPacketPTSKnown && !math.IsNaN(f.FirstPacketPTSTime) && !math.IsInf(f.FirstPacketPTSTime, 0)`; altrimenti scrivere `MetaVideoFirstPacketPTSKnown = "false"`.

### Passo 2 — Chiudere il caso analogo su `HasBFrames` (sentinel negativo su parse fallito)

Senza cambiare il tipo pubblico di `VideoFacts.HasBFrames` (`int`) né rompere i costruttori struct literal dei test esistenti (dove `HasBFrames: 0` in memoria resta 0):

1. Aggiungere helper `parseNonNegativeInt(raw string) (int, bool)`:
   ```go
   func parseNonNegativeInt(raw string) (int, bool) {
       trimmed := strings.TrimSpace(raw)
       if trimmed == "" {
           return 0, false
       }
       value, err := strconv.Atoi(trimmed)
       if err != nil || value < 0 {
           return 0, false
       }
       return value, true
   }
   ```
2. In `FromMetadata` (riga 307):
   ```go
   bframes, bframesOK := parseNonNegativeInt(get(MetaVideoBFrames))
   if !bframesOK {
       bframes = -1 // non misurato / malformato: non può passare f.HasBFrames == 0
   }
   ```
   e assegnare `HasBFrames: bframes`.
3. In `Deficiencies()` (righe 174–176):
   ```go
   if f.HasBFrames < 0 {
       problems = append(problems, "b_frames non misurato (atteso 0); re-indicizza il file")
   } else if f.HasBFrames != 0 {
       problems = append(problems, fmt.Sprintf("b_frames=%d (atteso 0)", f.HasBFrames))
   }
   ```
   *(Verificare che tutti i test esistenti che costruiscono `VideoFacts{...}` in memoria con `HasBFrames: 0` continuino a funzionare invariati; solo i metadata corrotti/vuoti in `FromMetadata` producono `-1`.)*

### Passo 3 — Verificare tutti gli altri chiamanti di `parseFloatOrZero` / `FromMetadata`

Eseguire `git grep -n parseFloatOrZero internal/platform/media/assemblyready/` per confermare che `parseFloatOrZero` non abbia altri chiamanti prima di rimuoverlo (evita regressi su `make verify-deadcode`).

### Passo 4 — Cosa NON fare

- **NON** rimuovere la chiave `MetaVideoFirstPacketPTSKnown`: resta necessaria per distinguere righe pre-audit da righe misurate.
- **NON** convertire `"NaN"` o `""` in `0` da nessuna parte nel probe `ffprobe` (`probe.go`): verificare che anche il parser di `ffprobe` in `internal/platform/media/assemblyready/` applichi `parseFiniteFloat` prima di impostare `FirstPacketPTSKnown = true`.

---

## 5. Piano di test e comandi di verifica esatti

Aggiungere casi in `internal/platform/media/assemblyready/facts_test.go`:

1. `TestFromMetadata_PTSKnownTrueWithEmptyValueIsNotCertified`: `video_first_packet_pts_known="true"`, `video_first_packet_pts_time=""` → `FirstPacketPTSKnown == false`, `AssemblyReady() == false`.
2. `TestFromMetadata_PTSKnownTrueWithMalformedValueIsNotCertified`: tabella con `"N/A"`, `"abc"`, `"NaN"`, `"Inf"`, `"-Inf"`, `"+Inf"` → per ogni caso `FirstPacketPTSKnown == false`, `AssemblyReady() == false`.
3. `TestFromMetadata_PTSKnownTrueWithZeroIsCertified`: `video_first_packet_pts_known="true"`, `video_first_packet_pts_time="0.000000"` (e `"-0.000000"`, `"0"`) → `FirstPacketPTSKnown == true`, `FirstPacketPTSTime == 0`, `AssemblyReady() == true`.
4. `TestFromMetadata_PTSKnownTrueWithNonZeroReportsDeficiency`: `"0.021000"` → `FirstPacketPTSKnown == true`, `Deficiencies()` contiene `"0.021000"`.
5. `TestFromMetadata_BFramesMissingOrMalformedIsNotCertified`: `video_has_b_frames` uguale a `""`, `"N/A"`, `"-1"` → `HasBFrames == -1`, `AssemblyReady() == false`, `Deficiencies()` contiene `"b_frames non misurato"`.
6. `TestDeficiencies_RejectsNonFinitePTSInMemory`: `VideoFacts{..., FirstPacketPTSKnown: true, FirstPacketPTSTime: math.NaN()}` e `math.Inf(1)` → `AssemblyReady() == false`.
7. `TestMetadata_DoesNotSerializeNonFinitePTSAsKnown`: `Metadata()` con `NaN`/`Inf` scrive `video_first_packet_pts_known="false"` e omette `video_first_packet_pts_time`.

### Comandi di verifica
```bash
cd /home/pierone/src/go-master/projects/Pyt/VeloxEditing/refactored
go test -race -count=1 -v ./internal/platform/media/assemblyready/...
go test -race -count=1 ./internal/app/wiring/scriptpreflight/...
make verify-deadcode
```

---

## 6. Criteri di accettazione

- [ ] `parseFloatOrZero` rimosso e sostituito da `parseFiniteFloat() (float64, bool)`.
- [ ] `video_first_packet_pts_known="true"` con valore vuoto, malformato, `NaN` o `Inf` produce `FirstPacketPTSKnown=false` e fallisce `AssemblyReady()`.
- [ ] `video_has_b_frames` vuoto o malformato in `FromMetadata` non passa mai come `0`.
- [ ] `go test -race ./internal/platform/media/assemblyready/...` e `./internal/app/wiring/scriptpreflight/...` verdi.
- [ ] `make verify-deadcode` verde (nessun simbolo orfano introdotto).

---

## 7. Rischi e rollback

- **Rischio:** righe storiche in `media_assets` che avevano `video_probe="ffprobe"` ma `video_has_b_frames=""` cominceranno a essere segnalate al preflight come `"b_frames non misurato; re-indicizza il file"`.  
  **Mitigazione:** è il comportamento corretto (fail-closed) e il messaggio dice già esattamente quale comando eseguire (`index-drive-clip` / `ingest-stock-folder`). Verificare sul DB con una `SELECT COUNT(*)` prima del deploy quante righe attive hanno `video_has_b_frames` vuoto o `video_first_packet_pts_known='true'` con `video_first_packet_pts_time` non numerico.
- **Rollback:** revert del solo file `facts.go` + test.

---

## 8. Verifica eseguita (2026-12-11)

Commit: `b6eff183c`.

```
$ go test -race -count=1 ./internal/platform/media/assemblyready/
ok  github.com/Marcuss-ops/PipelineGen/internal/platform/media/assemblyready  1.095s

$ go test -race -count=1 ./internal/app/wiring/scriptpreflight/
ok  github.com/Marcuss-ops/PipelineGen/internal/app/wiring/scriptpreflight  1.268s
```

Coperti: PTS `known=true` con valore vuoto, `N/A`, `abc`, `NaN`, `Inf`,
`-Inf`, `+Inf`, `  `; PTS zero valido (`0`, `0.000000`, `-0.000000`); PTS
non-zero che riporta `0.021000`; B-frames vuoto/malformato/negativo che produce
il sentinella `-1` e il messaggio `b_frames non misurato`; B-frames zero
misurato che resta valido; PTS `NaN`/`Inf` in memoria e in `Metadata()`.

`parseFloatOrZero` è stato eliminato: `git grep parseFloatOrZero` non trova più
chiamanti nel package.
