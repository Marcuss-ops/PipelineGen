# 05 — 35 segmenti su 74 ri-encodati a fine pipeline per `source_decoder_configuration`

**Data:** 2026-12-07
**Priorità:** P1 (175,3 s di CPU per run, evitabili alla fonte)
**Area:** `refactored/internal/platform/media/finaljob/segment_prepare.go`
**Impatto:** 47,3% delle finestre di r17b ri-encodate in
`PUBLISHING_DOCUMENTS`; 175,3 s di encode somma su una run da 401 s.
**Stato:** APERTO — il rifiuto nel preflight è implementato e verificato; restano
la metrica con alert e la run di certificazione (`encode=0`) su asset reali.
Vedi «Stato al 2026-12-07» in fondo: i tre produttori erano già pinnati, quindi
il fix non era una normalizzazione da scrivere ma un rifiuto da attivare.
**Piano:** [PIANO-COMPLETAMENTO.md](PIANO-COMPLETAMENTO.md) — come risolverlo e come completarlo.
**Profilo di riferimento:** [docs/operations/canonical-video-profile.md](../../operations/canonical-video-profile.md).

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
[`docs/operations/canonical-video-profile.md`](../../operations/canonical-video-profile.md)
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

**Criterio 3 — preflight fail-closed: FATTO per le sorgenti dichiarate.**
`HandlerGenerate.preflightStockCheck` ora **rifiuta** (422) sia
`extradata_sha256` assente sia un'identità diversa dalla canonica; la frase
nomina il file e il comando di rimedio (`admin ingest-stock-folder` /
`index-drive-clip`). Prima era un warning: la riga indicizzata senza misura
passava il preflight e diventava una ricodifica o un rifiuto a fine run. Il pool
stock era già coperto (`handler_stock_pool.go`, `NotAssemblyReady`). Test:
`TestScriptPreflightRejectsStockWithoutMeasuredExtradata`,
`TestScriptPreflightRejectsIncompatibleStockExtradata`.
Il **piano compilato** resta `deferred` per costruzione (nasce dopo testo e audio
certificato) e viene verificato dal dry-run di hand-off.

**Criterio 4 — metrica e alert: NON FATTO.** `finaljob_encode_reason_total` e la
soglia 5% non esistono. Nota misurata: `finalJobCopyMissReason` controlla
l'identità di decoder **prima** di contratto e GOP, e
`NegotiateVideoSegmentIdentity` restituisce la lane canonica **senza registrare
il veto**: il `35/35 source_decoder_configuration` di r17b non distingue «avcC
davvero diverso» da «la negoziazione ha rinunciato per un altro fatto». Finché
manca quel dato, la metrica non sarebbe interpretabile.

**Criterio 5 — test con fixture non canonica: PARZIALE.** Coperto il rifiuto nel
preflight (fixture con `fee62853…`); non esiste ancora un test che, su un piano,
pretenda la normalizzazione invece dell'encode, perché il piano non esiste in
quel punto del flusso.

**Residuo per chiudere:**

- una run tipo r17b con `encode=0` e `cache+copy=74/74` (richiede asset reali e
  accesso ai worker);
- il veto della negoziazione nel receipt, prerequisito dell'alert;
- la riga di catalogo per file indicizzati prima dell'audit: senza
  `video_extradata_sha256` ora il preflight li **rifiuta**, quindi vanno
  re-indicizzati prima della prossima run stock.
