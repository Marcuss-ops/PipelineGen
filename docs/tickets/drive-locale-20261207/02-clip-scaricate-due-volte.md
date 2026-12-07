# 02 — Le stesse clip vengono scaricate due volte da Drive nello stesso job

**Data:** 2026-12-07
**Priorità:** P1 (ogni clip del payload si scarica due volte; su un longform
da 30 clip sono decine di secondi di rete per run)
**Area:** `clips` runtime, `script_generation` wiring, scratch dir
**Impatto:** ~19 s per 5 clip nel job `0e9c9ef5`, in due finestre separate
dello stesso run.
**Stato:** APERTO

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

## Note

Il ticket
[08 dell'audit Lean](../audit-lean-20261207/08-prepare-pre-audio-e-upload-diretto.md)
copre il doppio hop Worker → Master → Drive del video finale: è un problema
diverso e resta separato.
