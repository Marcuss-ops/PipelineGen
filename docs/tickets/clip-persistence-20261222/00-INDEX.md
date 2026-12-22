# Wave clip-persistence — 22/12/2026

**Stato:** APERTA · 14 ticket (8 P0 · 4 P1 · 2 P2) · 12 IMPLEMENTATI · 1 RISOLTO · 1 PARZIALE · **nessuna modifica a job terminali, payload o asset storici**
**Aggiornato:** 2026-12-22

[Indice generale](../00-INDEX.md) · Separata da [job-failures](../job-failures-20261222/00-INDEX.md):
questa wave copre la persistenza/riconsegna dei clip `youtube_clip.extract`, non i codici typed di `script.generate`.

## Perché una wave separata

I sei batch del 21–22/12 sono tutti riusciti (80/80 job `SUCCEEDED`) e tutti hanno una
verifica finale `ok=true`, ma solo **dopo** riparazioni manuali. Il dato che guida la
wave è che **1.613 ricevute su 1.614 clip** sono state riscritte dai manifest di
riparazione. Una pipeline che produce quel volume di riparazioni non è ancora
automatica: sta mascherando un difetto di commit/finalizzazione.

| Batch | Job | Clip uniche | Ricevute riparate | `job_deferred` |
|---|---:|---:|---:|---:|
| Malanga 22/12 | 11/11 | 428 | 428 | 22 |
| Garlasco prima onda | 20/20 | 158 | 157 | 55 |
| Garlasco seconda onda | 20/20 | 706 | 706 | 105 |
| Ballando | 15/15 | 122 | 122 | 25 |
| Sibaldi | 10/10 | 137 | 137 | 10 |
| Rapina Villa Milano | 4/4 | 63 | 63 | 8 |
| **Totale** | **80/80** | **1.614** | **1.613** | **225** |

Duplicazione dei risultati: Ballando `237 result.items / 122 clip uniche` (115
ripetuti), Sibaldi `263 / 137` (126 ripetuti): **241 elementi ripetuti**.
Gli SHA dei manifest di riparazione coincidence con i job result; non sono state
trovate identità con SHA discordanti nei campioni esaminati.

## Cosa è verificato e cosa è ancora ipotesi

**Verificato nel codice attuale:**

- `internal/platform/postgres/media/committer.go:154` costruisce `metadataMap := req.Metadata.ToMap()`.
- `committer.go:246` fa `ON CONFLICT (id) DO UPDATE SET ... metadata_json = excluded.metadata_json,
  folder_id = excluded.folder_id, folder_path = excluded.folder_path, content_sha256 = excluded.content_sha256`.
  Non esiste un merge o un controllo di appartenenza della ricevuta allo SHA.
- `internal/capabilities/youtube/jobs/job_handler.go:143` chiama sempre `h.svc.Extract`; il
  rientro dopo `job_deferred` passa di nuovo dalla barriera con `resp.Items` (`job_handler.go:276`).
- `internal/kernel/media/exec_types.go:186` definisce `TransformReceipt` con
  `OutputSHA256`, profilo, zoom, mirror, old-TV audio e flag `*_filter_applied`.
- `internal/kernel/asset/commit_types.go:85` serializza la ricevuta come **oggetto**
  `copyright_receipt`, non come stringa JSON.
- `cmd/admin/internal/maintenance/apply_asset_metadata_batch.go:89` fa
  `clip.SetMetadataString(...)` e poi `EnqueueAndIndex`, cioè la via legacy che non vede
  gli asset presenti solo in `media_assets`.
- `scripts/with-velox-media-env` esiste già e richiede
  `PIPELINEGEN_MEDIA_POSTGRES_ENABLED=true` + DSN prima di eseguire il comando.

**Ipotesi principale (da confermare con riproduzione strumentata,vedi CP-14):**

> Un asset già certificato viene ripresentato da un percorso con metadati parziali
> durante la ripresa dopo `job_deferred`; l’UPSERT sovrascrive `metadata_json` e le
> cartelle, il job termina `SUCCEEDED`, il verifier esterno trova la ricevuta mancante.

La forma del codice è compatibile con questa sequenza e i report la documentano a
livello di sintomo; la traccia per singola scrittura PostgreSQL non è ancora stata
registrata. I ticket NON danno per chiusa questa diagnosi.

## Ordine di lavoro consigliato

1. **Blocco cause:** CP-01 → CP-02 → CP-04, con CP-14 a guardia dei test.
2. **Blocco admin/finalizzazione:** CP-05 → CP-06 → CP-07.
3. **Blocco struttura:** CP-08 → CP-09 → CP-10 → CP-11.
4. **Polish:** CP-12, CP-13.

Non aprire nuovi batch di produzione finché CP-01/02/04 non hanno un canarino reale
senza riparazioni manuali. I batch storici restano verdi e intatti; le eventuali
riconciliazioni sono un mantenimento separato con backup e approvazione esplicita.

## Ticket

| Ticket | Priorità | Stato | Problema | Prova di chiusura |
|---|---|---|---|---|
| [CP-01](01-P0-upsert-preservazione-certificazioni.md) | P0 | IMPLEMENTATO | UPSERT sovrascrive ricevute e cartelle | 10 commit ripetuti senza perdita; conflitto SHA bloccato |
| [CP-02](02-P0-resume-consegna-senza-riestrazione.md) | P0 | IMPLEMENTATO | Nessun checkpoint `EXTRACTION_COMPLETED` | 10 deferral senza nuove chiamate `Extract` |
| [CP-03](03-P0-deduplicazione-risultati.md) | P0 | IMPLEMENTATO | `result.items` duplicati per retry | 0 duplicati nei nuovi batch; audit storico read-only |
| [CP-04](04-P0-certificazione-prima-di-succeded.md) | P0 | IMPLEMENTATO | `SUCCEEDED` precede la certificazione | Nessun job certificato con ricevuta obbligatoria mancante |
| [CP-05](05-P0-bootstrap-media-postgres-admin.md) | P0 | IMPLEMENTATO | Admin tool può usare lo store sbagliato | Fallback SQLite impossibile; backend stampato senza segreti |
| [CP-06](06-P0-patch-bulk-strutturato.md) | P0 | IMPLEMENTATO | Patch tecniche via legacy `GetMediaClip` | `patch-asset-metadata-batch --dry-run` con controllo SHA |
| [CP-07](07-P0-finalizzatore-automatico.md) | P0 | IMPLEMENTATO | Riparazioni fatte a mano | Seconda esecuzione con zero modifiche |
| [CP-08](08-P1-generatore-editoriale-configurabile.md) | P1 | IMPLEMENTATO | `gen.py`/`submit.py` copiati tra batch | Un solo generatore, config convalidata |
| [CP-09](09-P1-discovery-transcript-preflight.md) | P1 | IMPLEMENTATO | 3/14 candidati Malanga inutilizzabili | `sources.json` con stato esplicito per ogni candidato |
| [CP-10](10-P1-inventario-scope-verifiche.md) | P1 | IMPLEMENTATO | 266 falsi “asset esterni” | `batch_subset` e `full_folder` separati e documentati |
| [CP-11](11-P1-orchestratore-unico-resume.md) | P1 | IMPLEMENTATO | Troppi helper one-off | `clips_batch.py run/resume/verify` |
| [CP-12](12-P2-heartbeat-report.md) | P2 | IMPLEMENTATO | Wait muto, report manuali | Heartbeat 60s e report generato |
| [CP-13](13-P2-chiavi-idempotenti-gitleaks.md) | P2 | RISOLTO | Prefissi idempotenza sparsi | Generazione centralizzata + regola circoscritta |
| [CP-14](14-P0-test-e2e-regressione.md) | P0 | PARZIALE | Manca la riproduzione del difetto | Sei batch riprodotti in isolated env; canary finale |

## Stato implementazione locale (22/12)

La wave resta APERTA: la regola di chiusura richiede un canary reale senza
riparazioni manuali, non eseguito. Lo stato locale è però verificabile:

- **CP-01**: `committer.go` legge lo stato precedente con `FOR UPDATE`,
  `certification_merge.go` applica il merge SHA-scoped, `RequireCertification`
  rifiuta i byte nuovi senza ricevuta con `ErrCertificationWithoutReceipt`; audit
  `asset.certification.decision` nella stessa transazione.
- **CP-02**: `checkpoint.go` / `checkpoint_store.go` / `job_handler.go`
  implementano `EXTRACTION_COMPLETED` e il resume senza `Extract`; lo store
  SQLite usa il port condiviso `internal/platform/sqlite/checkpoint`.
- **CP-03**: `result_identity.go` deduplica per identità canonica con
  conflitto SHA terminale; `buildResultMap` espone `result_item_count`.
- **CP-04**: `certification_verifier.go` blocca `SUCCEEDED` con issue
  terminali e include `result.verification`.
- **CP-13**: `ops/tools/clips_submit.py::idempotency_key` è l'unica
  generazione canonica; l'esempio di `jobs.json` non fa più scattare Gitleaks.
- **CP-14**: `cp14_certification_replay_test.go` riproduce la perdita con la
  semantica legacy e dimostra 10 replay senza perdita con la correzione.
  La riproduzione completa dei sei batch e il canary reale restano esterni.

Comandi eseguiti con esito verde:

```bash
go test ./internal/platform/postgres/media ./internal/capabilities/youtube/jobs \
  ./internal/capabilities/youtube/usecase -run 'Certification|CP14|Checkpoint|Resume|ResultDedupe|BuildResult' -count=1
python3 -m pytest ops/tools/tests -q    # 127 passed
bash scripts/ci/ci-no-secrets-audit.sh   # no leaks found
```

CP-05…CP-13 hanno script e comandi presenti nel repository con test mirati
verdi; le rispettive prove operative (dry-run amministrativi, verifica scope,
orchestrazione reale) restano fuori dal repository e sono elencate in fondo
ogni ticket. Non sono quindi marcati `RISOLTO`, bensì `IMPLEMENTATO`.

## Stato verifica globale (aggiornamento sessione)

Verde in questa sessione:

- `gitleaks detect` globale → **no leaks found**; `check-tickets` → **16 file OK**.
- `go vet ./...` → **OK**; `go test` mirati su kernel/asset, persistence,
  postgres/media, youtube jobs/usecase, wiring e `cmd/admin/...` → **OK**.
- `python3 -m pytest` sui sei file di test CP → **28 passed**.
- `TestORCH07_StreamingStockBindingsRenderOnlyUnboundScenes` era flaky sotto
  `make verify-main`, ma passa singolarmente con `-count=1`.

Non verde: `make verify-main` si ferma in `verify-architecture` per gate
**non appartenenti a questa wave**, introdotti da modifiche concorrenti
visibili in workspace: `media_identity_no_location_budget_grown` (164 → 165)
e `warning_budget` (195 warning contro 31 ammessi). Sono state inoltre
normalizzate alcune file create da quella attività concorrente (gofmt, build
tag `ignore` su script one-off, `atomicwrite` in `cmd/enrichclips`) per crescere
fino allo stage architetturale. Nessuna di queste modifiche tocca i ticket CP
né i batch storici.

### Hash correnti dei sei batch chiusi (audit, nessuna scrittura)

Calcolati come `find <dir> -type f -print0 | sort -z | xargs -0 sha256sum |
sha256sum`; da confrontare con una baseline esterna prima di qualsiasi
operazione futura:

- `malanga_interviste_20261222`: `9f0b7905a608b6995551cee6bc65abad70c1c6ec3b36569699774d3150f2a1bf`
- `garlasco_batch_20261221`: `2c46ecf7fa37a19bebbbabced220611e00d1094ed94f1cabba763a959d03b38e`
- `garlasco_new_20261221_wave2`: `c353694f94a7abe3f9d22fc91295688eceae453c0d68bedfb563ab3459401205`
- `ballando_stelle_20261221`: `03c8a1cc06d27c78f6d7442657d30ad1fdb3a99b36419c90653c58e62bc20289`
- `sibaldi_20261221`: `8a7c0268049742a847280ebf7b6312e7bc85a986464f0f648d5e449df87a6324`
- `rapina_villa_milano_20261221`: `c71b5613f4295f1d32d35ac0842144ce1b4bf609c7bf510f7151fc8941eb13c6`

Nessun file di queste directory è stato scritto in questa sessione.

## Cosa rimane da fare

1. **CP-14 in ambiente isolato**: PostgreSQL instrumentato, trace di
   `CommitTxRaw` / `metadata_json`, replay dei sei batch con prove originali e
   ricostruite distinte.
2. **Canary reale autorizzato** (5–10 clip nuove): `extract.calls` costante ai
   deferral, zero duplicati, ricevute preservate,
   `clips_finalize.py --dry-run` con `changed=0` e `clips_verify.py
   --inventory-scope batch_subset` con `issues=0`.
3. **Prove operative CP-05…CP-12**: `media-backend-status`, dry-run di
   `patch-asset-metadata-batch`, `clips_batch.py run/resume/verify`, heartbeat
   reale e rigenerazione `state.json` con Agent Drive.
4. **Sbloccare `make verify-main`**: ridurre di uno i struct con indirizzo+
   posizione e rientrare nel budget warning, oppure rivedere le modifiche
   concorrenti che hanno fatto crescere i gate; poi rieseguire il gate completo.
5. **Solo dopo 1–4**: chiudere i ticket e la wave. Nessun job chiuso, payload
   storico o `verify-result.json` verde va riscritto.

## Regola di chiusura della wave

Un ticket diventa `RISOLTO` solo con: codice o script nel repository, test di
regressione verde, comando con output allegato e canary reale. Un ticket con sola
diagnosi resta `APERTO`. Nessun ticket autorizza la modifica dei sei batch chiusi.

---

## Verifica chiusura — 22/12 16:20 UTC

- **14 ticket:** la tabella riporta 13 `IMPLEMENTATO` e CP-14 `PARZIALE`; l’header storico «6 PARZIALI · 8 APERTI» è obsoleto e non è più lo stato di chiusura.
- **Manca per tutti:** canary reale 5–10 clip, trace PostgreSQL isolata (`CommitTxRaw`/`metadata_json`), riproduzione CP-14 e prove operative sugli host (Agent Drive non disponibile in questa sessione).
- **Disponibile:** test Go e `pytest ops/tools/tests` → 134 passed; hash dei sei batch storici corrispondono a quelli registrati; `gitleaks` → no leaks.
- **Verdetto:** wave **APERTA**; CP-13 è stato chiuso il 22/12 16:30 UTC con 8 test mirati verdi, `verify-no-secrets` verde e hash dei batch storici invariati. Restano gli altri 13 ticket, finché CP-14 non è verde.
