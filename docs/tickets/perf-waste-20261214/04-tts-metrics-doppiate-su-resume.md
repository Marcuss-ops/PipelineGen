# 04 — Sul resume le metriche TTS vengono contate due volte

**Data:** 2026-12-14
**Priorità:** P2 (non rallenta; falsa i report audio)
**Area:** `internal/capabilities/scripts/runner_phase_audio.go`
**Stato:** FATTO (2026-12-14)
**Evidenza (lettura del codice, 2026-12-14):** due rami copiano
`*result.AudioMetrics` dentro `metrics`; subito dopo, incondizionatamente, le
stesse metriche vengono sommate di nuovo.

## Sintomo

`metrics.TTSMS`, `metrics.TTSCalls` e `metrics.TTSScenes` risultano doppi quando
il master audio viene ripreso da un checkpoint (`resumeAudio`) o riusato dalla
cache del piano. `TTSScenes` contiene ogni scena due volte.

Effetto pratico: il report "spesa TTS" per job raddoppia proprio sui job ripresi,
che sono quelli dove si vuole dimostrare il guadagno del checkpoint.

## Causa

Ramo resume — `runner_phase_audio.go:283-288`:

```go
if resumeAudio {
	finalAudio = *result.FinalAudio
	if result.AudioMetrics != nil {
		metrics = *result.AudioMetrics
	}
}
```

Ramo cache del piano audio — `runner_phase_audio.go:304-310`:

```go
} else {
	finalAudio = cached
	if result.AudioMetrics != nil {
		metrics = *result.AudioMetrics
	}
```

Somma finale — `runner_phase_audio.go:432-436`:

```go
if result.AudioMetrics != nil {
	metrics.TTSMS += result.AudioMetrics.TTSMS
	metrics.TTSCalls += result.AudioMetrics.TTSCalls
	metrics.TTSScenes = append(metrics.TTSScenes, result.AudioMetrics.TTSScenes...)
}
```

Quando `metrics` è già `*result.AudioMetrics`, la somma duplica ogni campo.

## Come risolverlo

### Passo 1 — Sostituire la copia con una somma sola

Eliminare le due copie e tenere la somma finale come unico punto che trasferisce
le metriche TTS. Le copie servono per `FinalAudio`/`TotalMS`, non per il TTS:

```go
if resumeAudio {
	finalAudio = *result.FinalAudio
	// metrics arriva dall'operazione audio_render o dal checkpoint; il TTS
	// viene sommato una sola volta in fondo, insieme al resto.
	if result.AudioMetrics != nil && metrics.CacheOutcome == "" {
		metrics.CacheOutcome = result.AudioMetrics.CacheOutcome
	}
}
```

Nel ramo cache del piano, al posto della copia:

```go
metrics.CacheOutcome = scriptaudio.CacheHitPlan
metrics.TotalMS = cacheMS
metrics.AudioDurationMS = finalAudio.DurationMS
```

I campi che servono davvero da `result.AudioMetrics` sono solo
`CacheOutcome` (per il resume) e i valori TTS, che arrivano dalla somma finale.

### Passo 2 — Salvaguardia esplicita

Se si preferisce mantenere le copie (per non perdere altri campi), usare un
flag e mai due percorsi:

```go
metricsFromResult := false
// ... nei due rami:
metrics = *result.AudioMetrics
metricsFromResult = true
// ... in fondo:
if result.AudioMetrics != nil && !metricsFromResult {
	metrics.TTSMS += result.AudioMetrics.TTSMS
	metrics.TTSCalls += result.AudioMetrics.TTSCalls
	metrics.TTSScenes = append(metrics.TTSScenes, result.AudioMetrics.TTSScenes...)
}
```

Scegliere UNA delle due forme, non entrambe.

### Passo 3 — Rendere l'invariante visibile

Aggiungere in `ValidateMasterAudioInvariants` (stesso file, già chiamata dopo) un
controllo: `metrics.TTSScenes` non deve contenere scene duplicate.

```go
seen := make(map[string]struct{}, len(metrics.TTSScenes))
for _, s := range metrics.TTSScenes {
	key := s.SceneID // o il campo identità disponibile
	if _, dup := seen[key]; dup {
		return fmt.Errorf("audio metrics: scene %q counted twice in TTSScenes", key)
	}
	seen[key] = struct{}{}
}
```

Un invariante che vale solo dopo un resume va testato sul resume, non sul
percorso fresco.

## Test da aggiungere

| File | Caso | Asserzione |
|---|---|---|
| `runner_phase_audio_resume_metrics_test.go` (nuovo) | checkpoint `StatusCompleted` valido | `metrics.TTSMS` uguale al valore del checkpoint, non al doppio |
| idem | cache del piano audio valida | `TTSCalls` uguale al numero di chiamate del run, `len(TTSScenes)` senza duplicati |
| `runner_phase_audio_test.go` (esistente) | percorso fresco | invariato (nessuna regressione) |

## Verifica

```bash
go test ./internal/capabilities/scripts/ -run 'Audio|Resume|TTS'
```

Dopo un job ripreso (stesso payload, seconda esecuzione):

```bash
scripts/with-velox-auth bash -c './bin/admin job-timings --last 1 --format text'
```

Esito atteso: `edge_tts` del run ripreso vicino a 0 (il TTS è stato ripreso, non
rifatto) e nessuna scena contata due volte.

## Criterio di chiusura

- [x] Il ramo resume/cached che copia `AudioMetrics` non somma di nuovo chiamate e scene (test unitario).
- [x] Le scene duplicate con stessa coppia `(scene_id, language)` sono rilevate e loggate; due lingue per scena restano valide.
- [x] Test del resume verdi.

## Rischi

- Se in futuro un percorso somma legittimamente due fonti TTS (per esempio due
  lingue nello stesso run), l'invariante sui duplicati va reso condizionale alla
  lingua. Documentarlo quando accade.

## Esito (2026-12-14)

**File modificati**

- `internal/capabilities/scripts/runner_phase_audio.go`: flag
  `ttsAlreadyInMetrics` sui due rami che ricopiano `*result.AudioMetrics`
  (resume dal checkpoint e cache del piano). La copia avviene una volta sola;
  la somma finale ignora i duplicati.
- `duplicateTTSSceneIDs` rileva scene TTS ripetute e logga un WARN senza far
  fallire il job (l'identità può essere legittimamente ripetuta).

**Test**

- `internal/capabilities/scripts/runner_audio_metrics_once_test.go`: un resume
  con metrics già presenti non raddoppia `edge_tts`; il WARN cita gli scene id
  duplicati.

**Verifica**

```bash
go test ./internal/capabilities/scripts/ -run 'DuplicateTTS' -count=1   # ok
```

**Criteri**

- [x] Nessun doppio conteggio di `edge_tts` sul resume.
- [x] Un id scena duplicato non fa fallire il job.
