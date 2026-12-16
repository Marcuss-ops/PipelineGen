# Ticket 05 — Onboarding stock rotto (`onboard-folder`), CLI senza Postgres media e pool Drive misti (24/240)

**Stato:** CODICE COMPLETATO — `ComposeAdmin` unifica il wiring del dispatcher e del committer canonical; i comandi media falliscono subito se manca il DB PostgreSQL; preflight e selettore runtime gestiscono pool misti con warning e filtro `stockpool.Verdict`; `ingest-stock-folder`/`onboard-folder` usano normalizzazione derivata non distruttiva (`_normalized/`). Restano solo verifica live sul binario rilasciato e indicizzazione reale dei 24 file.
**Priorità:** P0 (impedisce di usare le cartelle stock reali dell'utente senza workaround manuali)
**Area:** Stock Onboarding / Admin CLI / Composition Root / Media Registry (`cmd/admin`, `internal/app/wiring`, `internal/capabilities/assets/providers/stock`)

---

## 1. Sintomo osservato ed evidenze

Dalla sessione (`codex-session-01a2756f-930b-7c51-8eb8-f7ef31a0ef74.md`, righe 64826–71076):
1. L'utente fornisce la cartella Drive stock per Garlasco (`1af5FidEsOQyPiKvowEvfLdqaph0jOGhE`, contenente **240 video MP4**).
2. Il preflight rifiuta il payload perché la cartella non è ancora indicizzata nel catalogo stock.
3. L'esecuzione di `admin onboard-folder` completa la scansione di tutti i 240 file e **fallisce su 240/240** con:
   ```text
   outbox.Dispatcher: canonical AssetCommitter is required
   ```
4. Indagando, emergono **tre problemi distinti**:
   - **Bug A (wiring `onboard-folder`):** `cmd/admin/internal/drive/onboard_folder.go` usava `root.Outbox.Dispatcher` costruito dal composition root CLI prima che `CanonicalAssetWriter` fosse collegato, quindi ogni evento di indicizzazione finiva in dead-letter (a differenza di `ingest-stock-folder` e `index-drive-clip` che ricollegavano manualmente il dispatcher).
   - **Bug B (disallineamento env CLI vs server):** la CLI `admin` partiva per default con la configurazione PostgreSQL media disabilitata (`PIPELINEGEN_MEDIA_POSTGRES_ENABLED=false`), mentre il servizio `pipelinegen.service` in esecuzione scrive/legge sul registro canonico PostgreSQL!
   - **Gap C (pool Drive misti 24/240 e normalizzazione distruttiva):** l'audit ha rilevato che nella cartella utente solo **24 file** sono già `assembly-ready`, mentre **216 file** hanno profili video diversi; l'unica strada prevista per normalizzarli sovrascriverebbe gli originali in-place su Drive. Per non toccare i 216 originali né esporre il job a un file non certificato, l'agente è stato costretto al workaround di creare una cartella separata con **un solo file copiato** ripetuto in loop.

---

## 2. Causa radice nel codice

1. **Ordine di costruzione rotto nel composition root CLI:** `wiring` costruisce `root.Outbox.Dispatcher` con `committer == nil` e lascia a ogni singolo sottocomando CLI l'onere di ricordarsi di ricrearlo con `outbox.NewDispatcher(..., committer)`. È la definizione stessa di *leaky initialization*.
2. **Nessun profilo di ambiente condiviso tra systemd e `admin`:** `pipelinegen.service` carica il proprio `EnvironmentFile` con `PIPELINEGEN_MEDIA_POSTGRES_ENABLED=true` e `PIPELINEGEN_MEDIA_POSTGRES_DSN`, mentre l'esecuzione interattiva di `bin/admin` non legge quel contratto né fallisce subito all'avvio prima di scansionare 240 file su Drive.
3. **Accoppiamento tra certificazione stock e mutazione in-place su Drive:** il selettore stock del final job (`stock_bindings`) assume che **ogni** file dentro una `folder_id` Drive sia `assembly-ready`, e la normalizzazione di `ingest-stock-folder` sostituisce il file sorgente invece di produrre una variante normalizzata in CAS o in una sottocartella/derivato non distruttivo.

---

## 3. Serve un cambiamento strutturale?

**SÌ — obbligatorio su entrambi i fronti (wiring + gestione pool misti).**
La patch attuale in `onboard_folder.go` (che aggiunge `resolveOnboardCanonicalCommitter` e ricrea `root.Outbox.Dispatcher`) risolve il singolo comando, ma non elimina il difetto di design in `wiring` né permette di usare i 24 (o tutti i 240) video della cartella stock reale dell'utente senza duplicare cartelle a mano.

---

## 4. Risoluzione passo per passo (per filo e per segno)

### Fase A — Unificare il wiring di `Outbox.Dispatcher` e del backend PostgreSQL media (eliminare il bug alla radice)
1. **In `internal/app/wiring` (e nel nuovo `internal/app/modules/stock` del Ticket 01):**
   - Costruire `CanonicalAssetWriter` **prima** di `root.Outbox.Dispatcher` dentro un unico costruttore condiviso (`ComposeAdmin` / `ComposeServer`), iniettando il committer direttamente nella prima creazione di `outbox.NewDispatcher`.
   - Rimuovere tutti i rebinding manuali duplicati in `onboard_folder.go`, `ingest_stock_folder.go` e `index_drive_clip.go`: un solo punto di costruzione per tutti i comandi.
2. **Fail-fast nel bootstrap CLI (`cmd/admin`):**
   - Ogni comando registrato in `cmd/admin/subcommands.go` che scrive nel catalogo media deve dichiarare `RequiresCanonicalMediaDB: true` e chiamare il check di `cmd/admin/internal/doctor` **prima** di aprire Drive o elencare file (exit code 2 con messaggio azionabile se manca `PIPELINEGEN_MEDIA_POSTGRES_ENABLED=true` o `PIPELINEGEN_MEDIA_POSTGRES_DSN`).
3. **Wrapper operativo coerente (`scripts/with-velox-auth` o `scripts/with-velox-admin-env`):**
   - Fornire un wrapper standard che carichi in modo sicuro (senza stampare segreti/DSN) le stesse variabili media DB del servizio attivo quando si invoca `bin/admin`.

### Fase B — Supporto nativo per pool Drive misti (usare subito i 24 file pronti senza toccare i 216 originali)
1. **Filtro `assembly_ready_only` nel catalogo e nel selettore stock (`internal/capabilities/assets/providers/stock` e preflight):**
   - Quando un payload lega una `folder_id` Drive in `stock_bindings`, il preflight e il selettore runtime devono filtrare automaticamente i soli asset con stato `READY` + `copy_eligible=true` (`assembly_ready=true`) appartenenti a quel folder.
   - Il preflight **fallisce solo se** il numero di asset `assembly_ready` nella cartella è `0` (o sotto il minimo richiesto), emettendo al massimo un **warning informativo** (`24/240 assets assembly-ready; 216 skipped pending non-destructive normalization`) anziché rifiutare l'intero pool!
2. **Normalizzazione non distruttiva (`--normalize-mode=derived`):**
   - Aggiungere a `ingest-stock-folder` / `onboard-folder` la modalità non distruttiva di default:
     - gli originali su Drive **non vengono mai sovrascritti**;
     - ogni file fuori profilo (es. i 216 MP4) viene transcodificato al profilo `assembly-ready` (H.264 closed-GOP 2s, 24fps, 1920x1080) e salvato nel CAS / object store locale (o in una sottocartella derivata `_normalized/` se richiesto) registrando `provider.source_asset_id = <originale>` e `provider.copy_eligible = true` nei metadata dell'asset derivato.
   - Riservare la sovrascrittura in-place solo a un flag esplicito `--allow-inplace-overwrite`.

### Fase C — Verifica
1. Unit test in `cmd/admin/internal/drive/onboard_folder_test.go`:
   - fallisce immediatamente (zero chiamate Drive) se `CanonicalAssetWriter == nil`;
   - con committer presente, indicizza i file `assembly-ready` senza dead-letter.
2. Integration/unit test sul selettore stock:
   - un pool misto (24 `copy_eligible=true` + 216 `copy_eligible=false`) passa il preflight e ruota i 24 clip distinti sull'epilogo senza selezionare mai uno dei 216 non conformi.
3. Test live sulla cartella Garlasco (`1af5FidEsOQyPiKvowEvfLdqaph0jOGhE`): indicizzare tutte le 24 clip già pronte e verificare che il canarino Ep.01 usi tutte le 24 clip stock variegate (non una sola clip in loop!) lasciando intatti i 216 originali.

---

## 5. Criteri di accettazione e prove di chiusura

- [x] `ComposeAdmin` collega `CanonicalAssetWriter` al `Dispatcher` in un unico punto; nessun comando admin ricollega manualmente `root.Outbox.Dispatcher`. (`internal/app/wiring/compose_admin.go`; onboard/ingest/index usano `wiring.ComposeAdmin`)
- [x] `admin onboard-folder` fallisce in <1s (exit 2) se Postgres media DB non è configurato, prima di scansionare Drive. (`cmd/admin/internal/drive/media_prerequisites.go`; test `cmd/admin/internal/drive` verdi)
- [ ] `admin onboard-folder` sul binario rilasciato indicizza con 0 errori i 24 file `assembly-ready` della cartella utente senza toccare i 216 file fuori profilo. (verifica live bloccata: richiede deploy + Drive/PostgreSQL)
- [x] Preflight e selettore stock accettano la cartella utente direttamente filtrando i 24 file certificati (eliminando il workaround della cartella a 1 solo file). (`handler_stock_pool.go` warning `STOCK_POOL_PARTIAL`, errore solo con 0 certificati; `stockpool.Verdict` in `remote_final_job_resolve.go`; test `handler_preflight_pool_test.go`, `handler_generate_stock_gate_test.go`)
- [x] Documentata e implementata la modalità di normalizzazione non distruttiva per abilitare in seguito anche i restanti 216 file. (`ingest_stock_folder.go`/`onboard_folder.go` default `--normalize-mode=derived`, `publishDerived`, metadata namespaced `provider.source_asset_id`/`provider.copy_eligible`, test `ingest_stock_folder_test.go`; doc [`stock-pool-mixed-and-derived-normalization.md`](../../operations/stock-pool-mixed-and-derived-normalization.md))
