# JF-01 · Durata visiva non certificata travestita da errore provider

**Stato:** RISOLTO · certificazione pre-TTS e codice stabile dal 22/12
**Priorità:** P0
**Area:** `internal/capabilities/scripts/visual_coverage.go`, `internal/capabilities/scripts/visual_source_preflight.go`, `internal/capabilities/scripts/runner_retry.go`, `internal/capabilities/scripts/jobs/failure_class.go`
**Evidenza:** test `visual_source_preflight_test.go`, `runner_retry_error_code_test.go`, `failure_class_test.go`; replay dei sei job con scene/clip esatti e zero provider call.

[Indice della wave](00-INDEX.md) · Correlati: [SG-01](../script-generate-20261220/01-durata-sorgente.md), [SG-02](../script-generate-20261220/02-finestre-audio-video.md), [SG-11](../script-generate-20261220/11-errori-terminali.md)

## Problema ed evidenza verificata

Sei job `script.generate` del 21/12 sono terminati in
`GENERATING_VOICEOVERS` con `code=VOICEOVER_FAILED` e messaggio:

```text
VISUAL_SOURCE_DURATION_UNVERIFIED: scene "..." clip "..." has a
narration-estimated window but no measured physical duration; certify the
source before render
```

| Job | Creato | Progresso | Chiave |
|---|---|---:|---|
| `job_1797849946347120009_36420916` | 10:45:46Z | 60 | `villa-milano-v24-regression-20261221` |
| `job_1797861404682617956_1b981d80` | 13:56:44Z | 41 | `villa-milano-v31-windowfix-20261221` |
| `job_1797861435418894291_5d83efbe` | 13:57:15Z | 40 | `villa-milano-v32-windowfix-fallback-20261221` |
| `job_1797866726283696637_e5f3b0f3` | 15:25:26Z | 40 | `20261221-v34-1p1x-authoritative-r3` |
| `job_1797867217291345797_12653fd4` | 15:33:37Z | 40 | `20261221-v34-1p1x-authoritative-r5` |
| `job_1797867347561590101_8cb6175d` | 15:35:47Z | 40 | `20261221-v34-1p1x-authoritative-r6` |

Il controllo nasce in `visual_coverage.go:60` ed è una verifica locale di
copertura: non c'è stata alcuna chiamata TTS da ripetere. Tuttavia
`deriveErrorCode` (`runner_retry.go:23`) arriva allo switch finale e trova la
sottostringa `voiceover` nel messaggio, restituendo `VOICEOVER_FAILED`.
`classifyRunFailure` (`jobs/failure_class.go:165`) mappa quel codice a
`FailureProvider`, quindi il runner concede il tentativo 1/3 a un errore che
non può cambiare senza ricertificare la sorgente.

## Causa radice

L'ordine delle regole è sbagliato: la classificazione semantica
(`VISUAL_SOURCE_DURATION_UNVERIFIED`) arriva dopo l'euristica testuale
generica. Il nome del messaggio contiene la parola `voiceover` solo perché la
verifica è invocata dalla fase voiceover, non perché il provider TTS abbia
risposto male.

## Soluzione passo per passo

1. In `visual_coverage.go` restituire un errore typed con
   `Code() == "VISUAL_SOURCE_DURATION_UNVERIFIED"` (o usare
   `ErrMediaPreflight`), invece di un errore testuale.
2. In `runner_retry.go` intercettare il codice typed prima dello switch
   `containsAny(errStr, "voiceover")` e restituire un codice stabile dedicato.
   Non riutilizzare `VOICEOVER_FAILED`.
3. In `jobs/failure_class.go` aggiungere il nuovo codice a
   `FailureDeterministic`, insieme agli altri rifiuti di preflight.
4. Spostare la verifica nel preflight del job, prima del TTS, quando la
   durata fisica del clip è nota: i sei job mostrano comunque il difetto a
   progresso 40–60%, quindi la sorgente andava certificata prima.
5. Aggiornare il messaggio di polling per distinguere `provider_down` da
   `source_duration_unverified`, con ID clip e lingua.

## Prove da aggiungere

- `runner_visual_coverage_test.go`: estendere il caso esistente per asserire
  il codice typed e la classe `FailureDeterministic`.
- `failure_class_test.go`: fixture con il messaggio esatto dei sei job;
  verificare che non venga più restituito `FailureProvider`.
- Test di integrazione: un clip con finestra narrata ma senza durata misurata
  deve terminare in `FAILED` al preflight con `attempts <= 1`, senza chiamate
  al provider TTS.

```bash
go test ./internal/capabilities/scripts -run 'VisualCoverage' -count=1
go test ./internal/capabilities/scripts/jobs -run 'FailureClass' -count=1
```

## Implementazione del 22/12

1. `visual_coverage.go` avvolge il rifiuto in `ErrVisualSourceDurationUnverified`
   (`runner_stable_failures.go`). `deriveErrorCode` intercetta il codice
   typed prima dell'euristica `voiceover`, restituendo
   `VISUAL_SOURCE_DURATION_UNVERIFIED`. `classifyRunFailure` lo classifica
   `FailureDeterministic`, non `FailureProvider`.
2. `visual_source_preflight.go` certifica la durata fisica della sorgente
   prima di ogni sintesi TTS: usa solo `VideoDurationUS`/`DurationUS` con
   `DurationSource = kernelasset.DurationProbe`; non deduce durate da stime
   o dal nome del clip; limita `SourceOutMS` alla durata certificata e
   rifiuta le sorgenti non certificabili con lo stesso errore typed.
3. La verifica storica post-TTS resta intacta come seconda linea di difesa.
   Il commit `858a02bee` (`honor post-segment visual plans before TTS
   coverage`) copre già i binding leggeri post-segmento con piano visivo
   esplicito; il replay dei sei job conferma che non richiedono una nuova
   chiamata TTS.
4. `visual_source_preflight_test.go` usa le sei identità reali
   (`yt_NvN20PiwvMo_44_58_v1`, `yt_LJetayjy8y4_320_334_v1`,
   `yt_-ED-FCFYXpA_313_324_v1`, `yt_B1j6h4yxVLk_3_17_v1`,
   `yt_teE0CHVbf18_2_10_v1`, `yt_LJetayjy8y4_11_25_v1`) e verifica
   `VISUAL_SOURCE_DURATION_UNVERIFIED` sul run, `TTSCalls == 0` e zero
   render inviati per una sorgente non certificabile.

```bash
go test ./internal/capabilities/scripts -run 'VisualSourcePreflight' -count=1
go test ./internal/capabilities/scripts -run 'RetryErrorCode' -count=1
go test ./internal/capabilities/scripts/jobs -run 'MeasuredMessages' -count=1
```

## Criteri di chiusura

- [x] Nessun job del 21/12 con questo messaggio viene più classificato `VOICEOVER_FAILED`.
- [x] Il nuovo codice è deterministico e ferma il run al primo tentativo.
- [x] I sei job sono riconciliati come rifiuti di certificazione sorgente, non come outage TTS.
- [x] Test di regressione verdi e revisione registrata nel ticket.

---

## Verifica chiusura — 22/12 16:20 UTC

**Stato dichiarato:** RISOLTO · certificazione pre-TTS e codice stabile dal 22/12. **Verdetto:** chiusura non completata secondo la regola della wave (serve anche prova su job reale).

**Manca per la chiusura:** Un job reale post-deploy con certificazione sorgente verificata, `VISUAL_SOURCE_DURATION_UNVERIFIED` assente, job ID e assenza di retry identici. Deploy ≥ `3dc96533b` non presente (`/health` a `77ee35eeb`).

**Evidenza disponibile:** test mirati verdi e codice nel commit `3dc96533b`; i job storici conservano ancora i vecchi codici. Riepilogo in `00-INDEX.md`.
