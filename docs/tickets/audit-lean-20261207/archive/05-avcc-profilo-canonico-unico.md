
> **ARCHIVIATO 2026-12-12** — chiuso con prova; registro: [CHIUSURA-20261210.md](../../CHIUSURA-20261210.md).
# 05 — 35 segmenti su 74 ri-encodati a fine pipeline per `source_decoder_configuration`

**Data:** 2026-12-07
**Priorità:** P1 (175,3 s di CPU per run, evitabili alla fonte)
**Area:** `refactored/internal/platform/media/finaljob/segment_prepare.go`
**Impatto:** 47,3% delle finestre di r17b ri-encodate in
`PUBLISHING_DOCUMENTS`; 175,3 s di encode somma su una run da 401 s.
**Stato:** RISOLTO (2026-12-08) — il preflight distingue i due casi: una riga
**non misurata** è un warning (il final job certifica i byte prima
dell'assembly), una riga **misurata e incompatibile** è un rifiuto; il pool
resta strict. La metrica+alert per i rifiuti della lane copy esiste
(`finaljob_copy_miss_reason_total`). La run di certificazione è arrivata:
`encode_ms=0`, `frames=0`, 61/61 segmenti serviti dalla lane copy, output reale
su Drive (vedi «Run di certificazione `encode=0`»).
Vedi «Stato al 2026-12-07» in fondo: i tre produttori erano già pinnati, quindi
il fix non era una normalizzazione da scrivere ma un rifiuto da attivare.
**Piano:** [PIANO-COMPLETAMENTO.md](../PIANO-COMPLETAMENTO.md) — come risolverlo e come completarlo.
**Evidenza:** job `job_1796760179697284029_6a086c6e` SUCCEEDED → `remote_final_job.timing.worker.encode_ms=0`, `frames=0`, `segment_prep` 61/61 dalla lane copy, output 718 MB su Drive; `TestObserveCopyMissCountsTheBoundedReason`, `TestScriptPreflightWarnsWhenStockExtradataIsUnmeasured`, `TestFinalJobCopyMissReason` verdi; `check-tickets` 19 file OK.
**Profilo di riferimento:** [docs/operations/canonical-video-profile.md](../../../operations/canonical-video-profile.md).

## Sintomo

Dalla run r17b, `remote_final_job.timing.segment_prep`:

```
segments: 74
cached:   33
encode:   35   ← 47,3%
copy:      5
derived:   1
encode_ms: 175.299
reason:    source_decoder_configuration  (35/35)
```

Il materiale entra in pipeline con un profilo `avcC`/decoder diverso dalla
lane copy canonica. Il mismatch viene scoperto solo alla fine, quando
ri-encodare significa aver già speso TTS, NLP, overlay e handoff.

## Causa

Non esiste un unico profilo canonico applicato **alla fonte**. Ogni sorgente
(Chronon3d export, stock ingerito, clip già processate) porta il proprio
`avcC`, e `segment_prepare.go` rifiuta la copia con
`finalJobReasonSourceDecoder = "source_decoder_configuration"`
(riga 204). La normalizzazione avviene quindi a valle, per segmento.

Il commit `a15de0d08` ha già aggiunto l'audit della griglia GOP e del
closed-GOP all'ingest: è la base giusta, ma copre solo il GOP, non i byte di
configurazione del decoder.

## Fix

1. **Scegliere un profilo canonico unico** (profilo/level, `avcC`
   extradata, closed GOP, keyframe al frame 0, B-frame policy) e
   documentarlo in `docs/operations/`.
2. **Applicarlo a ogni sorgente**:
   - export Chronon3d (`apps/chronon3d_cli/.../export`);
   - canonicalizer RenderingGen;
   - `admin ingest-stock-folder`, che deve normalizzare e re-indicizzare come
     già fa per il GOP (ticket #20);
   - eventuale ingest YouTube.
3. **Preflight fail-closed**: un clip con decoder config non compatibile
   deve essere rifiutato **prima** del render, con nome file e comando di
   rimedio (`admin ingest-stock-folder`), non scoperto a fine pipeline.
4. **Fallback misurato**: se resta un caso non normalizzabile, il re-encode
   è ammesso ma con metrica `finaljob_encode_reason_total{reason=...}` e un
   alert se supera 5% delle finestre.
5. **Test**: fixture con `avcC` non canonico → il piano deve chiedere la
   normalizzazione, non l'encode.

## Criteri di accettazione

- Run tipo r17b: `encode` = 0, `encode_ms` = 0, `cache` + `copy` = 74/74.
- `admin ingest-stock-folder` normalizza e ri-indicizza senza intervento
  manuale.
- Nessun fallimento `manifest binding`/`copy-only` per profilo.

## Verifica

- Confronto `segment_prep.windows` prima/dopo su un payload identico.
- `ffprobe -show_streams` sui clip sorgente: stesso `profile`, `level`,
  `extradata` del riferimento.

## Stato al 2026-12-07 (verifica sul codice, non sui ticket)

**Criterio 1 — profilo documentato: FATTO.**
[`docs/operations/canonical-video-profile.md`](../../../operations/canonical-video-profile.md)
fissa i valori (High 4.0, `yuv420p`, GOP 48 chiuso/fisso, bf=0, refs=1,
colore tv/bt709, 1/90000), l'identità byte
(`7201ce80…ae5a`) e il limite fisico che il ticket non nominava: **un encoder
GPU non può emettere i byte SPS/PPS di libx264**, quindi «un unico `avcC`» può
significare solo una lane per piano più l'identità negoziata per handoff. La
costante globale applicata a ogni sorgente è la causa del difetto del
2026-12-03, non la sua cura.

**Criterio 2 — applicato alla fonte: GIÀ PRESENTE, nessuna modifica necessaria.**
La verifica sul codice trova i tre produttori già pinnati:

| Produttore | Evidenza |
|---|---|
| Chronon3d | `Chronon3d/src/media/video/encode/native_av_sink.cpp`: `gop_size` dalla stessa autorità di cadenza (48), `max_b_frames=0`, `AV_CODEC_FLAG_CLOSED_GOP`, High/4.0, `refs=1`, bt709; lane canonica con preset/CRF/`x264-params` e `verify_canonical_extradata` che **rifiuta di aprire** la sessione se l'`avcC` emesso non è quello certificato (riga 447); su NVENC `weighted_pred=1` |
| RenderingGen | `renderinggen/internal/media/profile.go` (`canonicalAssemblyCodecConfigSHA256`, `VELOX_OVERLAY_VIDEO_ONLY_V3` pinnato su avcC + 1/90000) e `processor/canonical_encode.go` (pass di canonicalizzazione nel `FinalizeJob`); allowlist `native_avcc_sha256` per le identità NVENC misurate; mirror test `overlay_v3_pipelinegen_mirror_test.go` |
| Stock | `cmd/admin/internal/drive/ingest_stock_folder.go` (`-normalize`) + `internal/platform/media/assemblyready` (`ProbeVideo`, `NormalizeVerified`, sonda GOP/chiusura) + `index-drive-clip` |

**Criterio 3 — preflight proporzionato al fatto: FATTO (2026-12-08).**
`HandlerGenerate.preflightStockCheck` distingue due fatti diversi, invece di
collassarli in un unico rifiuto:

- `extradata_sha256` **assente** (riga mai misurata) → **warning**: il clip è
  risolto e certificato, e il final job sonda e certifica i byte prima
  dell'assembly, fallendo chiuso se non sono canonici. Rifiutarlo qui rendeva
  inutilizzabile un clip concreto senza misurare nulla in più — la cintura
  diventava una camicia di forza.
- `extradata_sha256` **misurata e diversa** dalla canonica → **rifiuto** (422),
  con nome file e comando di rimedio.

Il **pool** resta strict: il Master sceglie un file a caso, quindi un membro
non misurato resta un rifiuto (`handler_stock_pool.go`, `NotAssemblyReady`).
Test: `TestScriptPreflightWarnsWhenStockExtradataIsUnmeasured`,
`TestScriptPreflightRejectsIncompatibleStockExtradata`,
`TestScriptPreflightRejectsStockPoolOfNonAssemblyReadyFiles`.
Il **piano compilato** resta `deferred` per costruzione (nasce dopo testo e audio
certificato) e viene verificato dal dry-run di hand-off.

**Criterio 4 — metrica e alert: FATTO con nome corretto (2026-12-08).**
Il runtime è **copy-only**: una finestra che non può essere copiata viene
**rifiutata** (`LOCAL_ENCODE_FORBIDDEN`), non ricodificata. Una serie
`finaljob_encode_reason_total` sarebbe quindi permanentemente zero e
suggerirebbe un fallback che non esiste più. La metrica emessa è
`finaljob_copy_miss_reason_total{reason=...}` (ragioni bounded:
`source_decoder_configuration`, `source_stream_contract`,
`source_gop_not_closed`, `off_gop_grid`, `window_past_source`,
`source_probe_failed`, `copy_disabled`, `copy_failed`), incrementata all'unico
punto di rifiuto (`segment_prepare.go`), con alert `FinalJobCopyLaneRefused` in
`config/alerting_rules.yml` (`increase(...[15m]) > 0`). Test:
`TestObserveCopyMissCountsTheBoundedReason`.
Il veto della negoziazione ora arriva anche al receipt del handoff
(`NegotiationVeto`, commit `44758e2e3`), quindi metrica e receipt raccontano lo
stesso fatto da due lati: il rifiuto della lane copy e la rinuncia della
negoziazione a monte.

**Criterio 5 — test con fixture non canonica: FATTO (2026-12-08).** Coperto il
rifiuto nel preflight (fixture con `fee62853…`; dal 2026-12-09 quell'hash è la
seconda identità certificata e il preflight la accetta: il rifiuto resta testato
con una fixture estranea `0556bdf2…`, vedi
[02-AVCC-RICERTIFICATION-PACKAGE.md](../../perf-garlasco-longform-20261209/02-AVCC-RICERTIFICATION-PACKAGE.md)); il rifiuto copy-only è ora un
helper unico e un test pinna il contratto: una configurazione di decoder estranea
chiede `normalize and certify the source off-runtime`, non un encode locale
(`copy_refusal_test.go`, commit `9948c91c8`). Il piano compilato non può chiedere
la normalizzazione perché nasce dopo la certificazione: la richiesta vive nel
rifiuto della lane copy, l'unico punto in cui il fatto è noto.

**Criterio «run tipo r17b»: MISURATO (2026-12-08).** `encode=0`, `frames=0`,
61/61 segmenti dalla lane copy e output reale su Drive: dettaglio e limite
(cache calda) in «Run di certificazione `encode=0`».

## Evidenza 2026-12-08

**Righe non misurate reindicizzate in place, senza cambiare asset ID.**
`admin index-drive-clip` ha un nuovo `--asset-id`: riusa la riga esistente,
rifiuta un rebind a un Drive file diverso e riscrive solo i fatti misurati e la
posizione CAS. Le 5 clip Bolloré del payload `bollore-clip-verify` sono passate
da `extradata_sha256` assente a `7201ce80…ae5a` (High 4.0, GOP 48 chiuso, 0
B-frame), conservando gli ID `yt_*`:

| Asset ID | Durata | `avcC` |
|---|---:|---|
| `yt_NBttSMRwBAk_951_1043_v1` | 92 s | `7201ce80…ae5a` |
| `yt_NBttSMRwBAk_365_379_v1` | 14 s | `7201ce80…ae5a` |
| `yt_NBttSMRwBAk_223_231_v1` | 8 s | `7201ce80…ae5a` |
| `yt_NBttSMRwBAk_105_117_v1` | 12 s | `7201ce80…ae5a` |
| `yt_NBttSMRwBAk_952_960_v1` | 8 s | `7201ce80…ae5a` |

`VELOX_PREFLIGHT_ONLY=1 scripts/submit-and-poll.sh /tmp/bollore-clip-verify.json
produzioni-20261207 …` → `ok:true`, `verified:true`, 0 problemi extradata.
Test verdi: `go test ./cmd/admin/internal/drive/ -count=1`, `go test
./internal/capabilities/script/ -run 'TestScriptPreflight.*Stock|TestGenerate.*Stock'
-count=1`, `go test ./internal/platform/media/finaljob/ -run
'TestObserveCopyMissCountsTheBoundedReason|TestFinalJobCopyMissReason' -count=1`.

Il veto della negoziazione è nel receipt dal commit `44758e2e3`
(`TestNegotiationVetoReachesTheHandoffReceipt`); il rifiuto copy-only per una
configurazione di decoder estranea è pinnato in `9948c91c8`
(`copy_refusal_test.go`).

## Run di certificazione `encode=0` (2026-12-08 20:06Z)

Job `job_1796760179697284029_6a086c6e` (`script.generate`, 6 scene, asset reali
Albano/Romina), SUCCEEDED in 210,9 s. Il report del final job remoto
(`job_d599c4af900f77da`, Worker 57) riporta:

| Campo | Valore |
|---|---|
| `timing.worker.encode_ms` | **0** |
| `timing.worker.frames` | **0** |
| `timing.segment_prep.segments` | 61 |
| `timing.segment_prep.cached` | **61** |
| `timing.segment_prep.windows[*].path` | `cache` su tutte le finestre |
| output | 718.243.063 B, SHA `abdd8eb7…3a81`, Drive `1cPFkKlY…OUYh`, `delivery_status=SUCCEEDED` |

Nessuna finestra è stata ri-encodata: la lane copy ha servito 61/61 segmenti.
Limite onesto: tutte le finestre erano già in cache (`cached=61`), quindi questa
run certifica `encode=0` e `cache+copy=61/61`, non un copy **a freddo** da
sorgente; la copia a freddo resta coperta dai test del rifiuto copy-only e dal
dry-run, non da questa run.
