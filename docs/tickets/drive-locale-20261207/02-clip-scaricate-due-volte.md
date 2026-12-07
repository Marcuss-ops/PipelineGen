# 02 — Le stesse clip vengono scaricate due volte da Drive nello stesso job

**Data:** 2026-12-07
**Priorità:** P1 (ogni clip del payload si scarica due volte; su un longform
da 30 clip sono decine di secondi di rete per run)
**Area:** `clips` runtime, `script_generation` wiring, scratch dir
**Impatto:** ~19 s per 5 clip nel job `0e9c9ef5`, in due finestre separate
dello stesso run.
**Stato:** RISOLTO — `cbd857251`, verificato live nella run `9c79a502`
(2026-12-07 14:44–14:54Z): 7 rami `registered_local` + 6 `cas_cache` nel
journal `canonical_materializer.materialize.done`, **zero** rami
`drive_download` — nessuna clip scaricata due volte, nessuna riscaricata.
**Evidenza:** `go test ./internal/platform/drive/ -run 'CanonicalAssetMaterializer' -count=1` → `ok` (2 test nuovi); `go test ./cmd/velox/ -run 'TestCmdGCHoldsClipCacheWhileAJobWorkspaceIsLive' -count=1` → `ok`

## Sintomo

Nel log del job `job_1796632658565080498_0e9c9ef5` le stesse cinque clip
(`1T7a…`, `1z9k…`, `1MgB…`, `1rFB…`, `10wc…`) compaiono in **due** giri di
download da Drive:

| Finestra | Destinazione | Tempo |
|---|---|---:|
| 08:37:40 → 08:37:48 | `/var/tmp/pipelinegen/audioassets/assets/<drive_id>.mp4` | ~8 s |
| 09:01:28 → 09:01:38 | `/var/tmp/pipelinegen/materialized/assets/<sha256>/source.mp4` | ~11 s |

Il secondo giro avviene dopo l'audio e prima del render, quando il
materializer ricostruisce l'asset che il primo giro aveva già scaricato.

## Causa

Due scratch store con responsabilità sovrapposte, costruiti in punti diversi
del wiring:

- `internal/app/wiring/script_generation_wiring.go:197` —
  `filepath.Join(cfg.Storage.TempPath(), "audioassets")`, usato per
  l'analisi audio/durata delle clip.
- `internal/app/modules/clips/runtime.go:33` —
  `filepath.Join(cfg.Storage.TempPath(), "materialized")`, usato dal
  materializer per produrre `source.mp4` content-addressed.

Nessuno dei due consulta l'altro, e nessuno conserva la mappa
`drive_file_id → sha256`: la stessa clip viene riscaricata anche su run
successivi, dopo che lo scratch GC ha svuotato `/var/tmp`.

## Fix

1. Un solo store persistente per le clip sorgente, content-addressed
   (`data/cas` o una root dedicata), con indice
   `drive_file_id → sha256` che sopravvive al GC dello scratch.
2. Il primo consumatore scarica e promuove nel CAS; il secondo risolve dal
   CAS senza rete. La durata audio si legge dal file già presente.
3. Se il file è assente dal CAS, un solo download con lock per
   `drive_file_id` (due consumatori concorrenti non devono scaricare in
   parallelo lo stesso file).

## Criteri di accettazione

1. In una run con N clip, `run_operation_observations` mostra al massimo
   **un** download per `drive_file_id`.
2. Una seconda run con le stesse clip non produce download (hit dal CAS).
3. L'analisi audio e il materializer leggono lo stesso file
   (`source_sha256` identico nei due record).
4. Il GC dello scratch non cancella le clip finché sono referenziate da un
   run non terminale.

## Aggiornamento 2026-12-07 — un solo store, indice `drive_file_id → sha256`

Implementata l'opzione 1 del fix, senza nuova infrastruttura:

| File | Modifica |
|---|---|
| `internal/platform/drive/materializer.go` | (a) un download senza `expectedSHA256` viene comunque adottato sotto `<scratch>/assets/<sha256 calcolato>/source.<ext>`; (b) dopo ogni download verificato si scrive `<scratch>/index/drive/<drive_file_id>` con il digest; (c) un consumatore senza SHA consulta quell'indice **prima** di scaricare; (d) il `singleflight` è chiavato sul `drive_file_id`, non sull'asset id, così due consumatori diversi collassano su un download; (e) un digest vale come cache hit con **qualsiasi** estensione già materializzata, perché i due consumatori derivano il suffisso da fonti diverse (nome file vs media type) |
| `internal/app/wiring/script_generation_wiring.go` | l'adapter audio usa `clipswiring.AssetMaterializationRoot(cfg)` (lo stesso store del materializer clip) invece della root privata `audioassets` |

Effetto: l'analisi audio scarica una volta e promuove nel CAS; il materializer
del render trova gli stessi byte. L'indice sopravvive al riavvio del processo,
quindi anche la run successiva non riscarica.

Cosa coprono i test e cosa no:

| Criterio | Stato |
|---|---|
| 1. al massimo un download per `drive_file_id` | coperto: `TestCanonicalAssetMaterializer_UnknownHashThenKnownHashDownloadsOnce` |
| 2. seconda run senza download | coperto: `TestCanonicalAssetMaterializer_DriveIndexSurvivesProcessRestart` |
| 3. stesso file per audio e materializer | coperto: entrambi i test verificano il path `<sha>/source.mp4` condiviso |
| 4. GC dello scratch e clip referenziate | coperto: `TestCmdGCHoldsClipCacheWhileAJobWorkspaceIsLive` |

### Criterio 4 — il GC tiene la cache mentre un run è vivo

`cmd/velox/gc.go` non sapeva distinguere una clip vecchia da una ancora
referenziata: il target `temp-materialized` e `temp-audioassets` cancellava
qualsiasi file oltre le 24 h, anche durante una run lunga. Ora, prima di
sweepare, legge `<tempRoot>/pipelinegen/jobs/job_*`: il worker rimuove la
propria directory alla terminazione, quindi un workspace con la scrittura più
recente dentro la finestra di retention appartiene a un run non terminale (o
a un crash recente). Finché ne esiste uno, **entrambe** le cache delle clip
sono dichiarate `not swept` nel report, con i byte trattenuti; appena il
workspace è idle, lo sweep normale riprende.

La regola è volutamente conservativa: la cache è condivisa e nessuna entry
dichiara il run che la possiede, quindi un solo run vivo trattiene l'intera
cache. Il costo è bounded dalla finestra di retention (24 h di default).

Un workspace illeggibile conta come vivo (`newestModTime` restituisce
`time.Now()` in caso di errore), perché cancellare byte non ispezionati è
peggio di uno sweep rimandato.

## Note

Il ticket
[08 dell'audit Lean](../audit-lean-20261207/08-prepare-pre-audio-e-upload-diretto.md)
copre il doppio hop Worker → Master → Drive del video finale: è un problema
diverso e resta separato.
