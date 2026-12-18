# Audit summary 2026-12-17 — stato e piano chiusura ticket

**Data:** 2026-12-17  
**Fonte:** repo `refactored`, DB SQLite live, codice sorgente, servizi in esecuzione (pipelinegen mode=all su localhost:8000, renderinggen-worker su :8081, PostgreSQL media)

---

## A. Audit 02/08 — avcC e final job (Ilary Totti 03 + Orsini 01)

### Causa radice identificata

I job `ilary_totti_03_oltre_i_gossip_cosa_non_tornava` e `orsini_01_guerra_nato_diplomazia` falliscono in fase `PUBLISHING_DOCUMENTS` con:

```
LOCAL_ENCODE_FORBIDDEN: segment "segment-XXXX" ... is not copyable (source_decoder_configuration)
```

**Flusso nel codice (`segment_prepare.go`):**
1. Il SegmentPreparer è **copy-only**: non esiste fallback encode a runtime.
2. Per ogni frammento, il `sourceCensus` probe ffprobe estrae l'`extradataSHA256`.
3. `certifiedFor(identity)` confronta con l'avcC canonico (`7201ce80...`).
4. Se non match → copia rifiutata, ritorno `source_decoder_configuration`.
5. Se `!copied` → errore `finalJobLocalEncodeForbidden` che blocca il job.

**Identità certificate attuali:**
- Canonical libx264: `7201ce80a2b2b32a0c1a89501851099f267c1767d59ff799db744f72032aae5a`
- NVENC fixed-GOP: `fee62853c6f6e500c24bf2b83b4c0f7b4a9a143fc7b747da0f2410d7e4bddd4d`

I frammenti Chronon (render GPU) producono extradata che non corrisponde a nessuna delle due identità.

### Soluzioni possibili

**Opzione 1 (minima invasività):** Aggiungere gli SHA dei frammenti Cronon falliti alla allowlist certificata come terza identità, se i loro GOP sono chiusi conformi. Richiede:
- ffprobe sui `.bin` o frame dump dei frammenti problematici
- Verifica GOP closed + stream contract OK
- Patch a `certified_video_identity.go` per aggiungere un terzo hash

**Opzione 2 (robusta):** Re-indicizzare le clip fonte coinvolte come assembly-ready x264. I frammenti errati vengono da clip che non hanno passato la normalizzazione all'ingest.

**Opzione 3 (architeturale):** Abilitare encode locale nel SegmentPreparer come fallback quando la copia è impossibile. Questo significa modificare la politica copy-only (`finalJobLocalEncodeForbidden` → encode con policy canonica).

### Test esistenti verificati

Tutti i test `finaljob` passano (PASS):
- `TestFinalJobCopyMissReasonNamesTheBlocker/foreign_decoder_configuration` ✓
- `TestFragmentWindowCopyableRejectsTheFactThatBlocksTheLane/foreign_decoder_configuration` ✓
- `TestCertifiedVideoIdentitiesAreClosedAndPaired` ✓

### Azioni richieste

1. Identificare quale lane ha prodotto i frammenti `b91dc164...` e `831882c3...`
2. Determinare se possono essere certificati (GOP chiuso, high 4.0, no B-frames)
3. Se sì → aggiungere a `certified_video_identity.go`
4. Se no → re-indicizzare le clip oppure abilitare fallback encode

---

## B. Ticket 15 — Finestra video dopo TTS

### Stato codice

- Fix presente: `generation_finalize.go` controlla durata misurata nella finalizzazione generazione
- `localized_render_request.go` convalida limite effettivo della richiesta
- Test mirati verdi (`gencore` - PASS 0.367s)

### Problema /health

Il binario live (`bin/pipelinegen`) è stato compilato **senza ldflags**. Risultato:
- `/health.build.git_commit` = vuoto
- `/health.build.version` = "dev"
- `/health.build.release_sha` = vuoto
- `/health.git_dirty` = false (corretto, albero pulito)

La build corretta usa `-ldflags` via `make build.mk`:
```bash
LDFLAGS = -X $(BUILDINFO_PKG).Version=$(VERSION) \
    -X $(BUILDINFO_PKG).GitCommit=$(COMMIT) \
    -X $(BUILDINFO_PKG).BuildTime=$(BUILD_TIME) \
    -X $(BUILDINFO_PKG).GitDirtyOverride=$(BUILD_GIT_DIRTY)
```

### Azioni

1. Ricostruire binary con `make build`
2. Drenare e riavviare pipelinegen
3. Inviare canarino Garlasco 06 con payload corretto
4. Misurare finestra per scena vs copertura certificata

---

## C. Tickets 3/04/11/12/14 — Prestazioni residue

### Endpoint residui (misure dal vivo)

| Endpoint | Tempo osservato | Target |
|---|---|---|
| `/ready` | 3.1–4.4 s | <1.0 s |
| `/script/preflight` | ~7.2 s | <3.0 s |
| `/script/generate` | ~3.1 s | <1.0 s |
| `/clips/transcript` | ~2.9 s | <1.0 s |
| `/assets/:id/assets` | ~682 ms | <500 ms |

### Cronon profiling

Dalla analisi del 16/12:
- `VOICEOVER` occupa 83–91% del wall time
- Render GPU + canonico x264 dominano
- Code finali: `remote_final_job` 150–326s, `audio_compile` 100–262s

### Scheduling live verificato

Configurazione attuale (dal `/ready` e `config.yaml`):
- `gpu_lanes: 3` con 3 socket
- `script_longform_max_concurrent: 2`
- VRAM a riposo: 1161 MiB
- Parity: OK (`lanes: 3, slots: 3, parity_ok: true`)

### Azioni

1. Profilazione Chronon sul canarino post-deploy
2. Ridurre `audio_compile` target <15s, `remote_final_job` <120s
3. Completare estrazione YouTube → Drive → materialize
4. Verifica A/B 1 vs 2 longform concorrenti

---

## D. Test suite — status

Totale package: ~320
- **ok**: 260+
- **FAIL** (build failed): ~80 (submodule dipendenze assenti)
- **FAIL** (test run): 2 reali
  - `TestLoopbackLiteralsStayInConfigAuthority` — URL loopback non autorizzato in `cmd/folderhierarchy/main.go:277`
  - `TestStoreService_*_Stage_*` — spazio disco temporaneo insufficiente (/tmp)

**Nessun FAIL correlato ai ticket attivi.**

---

## Piano di chiusura prioritario

1. **[P0]** Build attribuitiva (`make build`) + deploy drenato
2. **[P0]** Diagnosi frammenti NVENC → certificato o fallback encode
3. **[P1]** Canary Garlasco 06 con payload corretto
4. **[P1]** Misure post-canary (queue, wall, per-pass, cache, audio, final job)
5. **[P1]** Fix config loopback literal + fix staging tmpfs
6. **[P2]** Profilazione Chronon + ottimizzazioni residuali
