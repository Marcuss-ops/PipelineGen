# 05 — 35 segmenti su 74 ri-encodati a fine pipeline per `source_decoder_configuration`

**Data:** 2026-12-07
**Priorità:** P1 (175,3 s di CPU per run, evitabili alla fonte)
**Area:** `refactored/internal/platform/media/finaljob/segment_prepare.go`
**Impatto:** 47,3% delle finestre di r17b ri-encodate in
`PUBLISHING_DOCUMENTS`; 175,3 s di encode somma su una run da 401 s.
**Stato:** APERTO — non eseguito: richiede normalizzazione cross-repo (Chronon3d/RenderingGen), asset reali e una run di verifica.
**Piano:** [PIANO-COMPLETAMENTO.md](PIANO-COMPLETAMENTO.md) — come risolverlo e come completarlo.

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
