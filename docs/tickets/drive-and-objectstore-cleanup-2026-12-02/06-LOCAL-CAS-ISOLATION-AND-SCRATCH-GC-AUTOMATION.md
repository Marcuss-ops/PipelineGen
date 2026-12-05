# Ticket 06 — Isolare lo staging Drive dal CAS immagini e automatizzare il GC locale (~17 GB accumulati)

**Data:** 2026-12-02  
**Priorità:** P1 — ~17 GB di file temporanei/staging locali non vengono mai ripuliti automaticamente  
**Stato:** CHIUSO (2026-12-02) — implementato, deployato su host e verificato dove raggiungibile; restano solo le certificazioni live per-job.  
**Impatto stimato:** Recupera subito **~13–15 GB** di disco su `77` ed evita la saturazione periodica del filesystem (già accaduta il 2026-11-23 al 98% disco), proteggendo al tempo stesso la cache locale delle immagini entità.

---

## 1. Problema ed Evidenza Reale

Fotografia reale del disco su `refactored/data/` e `/var/tmp/pipelinegen` il **2026-12-02**:

| Directory | Spazio occupato | Cosa contiene | Chi la pulisce oggi? |
|---|---:|---|---|
| `/var/tmp/pipelinegen/pipelinegen-final-*.mp4` | **~7,5 GB** | MP4 finali scaricati dal Master 51 per `post_writer_finalize` | **Nessuno** |
| `refactored/data/cas` | **4,2 GB** | **Mix pericoloso:** immagini entità `vidrush` (cache duratura) **+** copie da 200–452 MB di `final_video.mp4` e 40 MB di `final_audio.m4a` messe lì da `finalize_drive_outbox` | **Nessuno** (`finalize_drive_outbox.go:213` non le cancella mai; `velox gc` salta `cas` senza `--include-cas`) |
| `refactored/data/final-audio` | **3,3 GB** | File `final_audio.m4a` compilati dei job passati | **Nessuno** |
| `refactored/data/final-job-fragments` | **2,0 GB** | Frammenti MP4 assemblati per `remote_final_job` | Solo `velox gc` **manuale** (`168h` = 7 giorni) |
| **Totale scratch/staging non gestito** | **~17,0 GB** | *(oltre ai 24,37 GB di `docker_objectstore-data`, vedi Ticket 05)* | **`pipelinegen-retention.timer` fa solo DB SQLite; `system.cleanup` pulisce solo `data/media` orfani e `data/tmp` > 7gg** |

### Trappola architetturale rilevata su `data/cas`
Oggi `data/cas` è condiviso da **due workload con cicli di vita opposti**:
1. **Cache duratura piccola:** [`BuildVidRushCASStore`](../../../internal/app/modules/vidrush/cas_promotion.go#L23) usa `data/cas` come archivio locale delle immagini entità (che con il Ticket 01 diventa l'**unica** persistenza fisica delle immagini, al posto di Google Drive!).
2. **Staging effimero enorme:** [`BuildFinalizeDriveObjectStore`](../../../internal/app/wiring/finalizedrive/finalize_drive_outbox.go#L268-L282) copia nella **stessa** `data/cas` ogni `final_video.mp4` (300–450 MB), `final_audio.m4a` (40 MB) e `script.json` prima dell'upload async su Drive, e a upload completato **non rimuove nulla** ([`finalize_drive_outbox.go:213-214`](../../../internal/app/wiring/finalizedrive/finalize_drive_outbox.go#L213-L214): *"No staged-copy cleanup"*).

Lanciare `velox gc --include-cas --apply` oggi cancellerebbe **anche** le immagini entità riutilizzabili di `vidrush`!

---

## 2. Piano di Risoluzione Dettagliato

### Passo 1 — Separare lo staging dell'outbox Drive dal `data/cas` delle immagini
1. In [`internal/app/wiring/finalizedrive/finalize_drive_outbox.go:268-282`](../../../internal/app/wiring/finalizedrive/finalize_drive_outbox.go#L268-L282):
   - Spostare la root di `BuildFinalizeDriveObjectStore` da `<data>/cas` a una directory dedicata **`<data>/finalize-staging`** (es. con migrazione trasparente in lettura da `<data>/cas` per eventuali eventi in-flight al momento del restart).
2. **Cleanup immediato a consegna Drive completata:**
   - Al termine di `finalizeDriveDeliveryHandler.Handle` ([`finalize_drive_outbox.go:213-220`](../../../internal/app/wiring/finalizedrive/finalize_drive_outbox.go#L213-L220)), dopo che Drive ha confermato l'upload e `job_results` è stato aggiornato, rimuovere il file da `<data>/finalize-staging` (verificando che nessun altro evento `outbox_events` pendente referenzi la stessa `storage_key`).
   - Risultato: `data/cas` resta piccolo, pulito e dedicato alle immagini/asset riutilizzabili; `<data>/finalize-staging` torna a **0 byte** appena l'upload del video finale termina.

### Passo 2 — Estendere `velox gc` e automatizzarlo con un `systemd timer`
1. Estendere [`cmd/velox/gc.go:68-78`](../../../cmd/velox/gc.go#L68-L78) per includere tutti gli scratch directory realmente effimeri (mai `data/cas` immagini di default):
   - `data/final-job-fragments` (retention default **`24h`** invece di `168h`)
   - `data/final-audio` (retention default **`24h`**)
   - `data/finalize-staging` (retention safety **`24h`**, per residui di job falliti/cancellati)
   - `data/tmp` (retention **`24h`**)
   - `/var/tmp/pipelinegen/pipelinegen-final-*.mp4` e `pipelinegen-final-audio-*` (retention **`24h`**, oltre alla rimozione immediata in `defer` subito dopo il staging del video finale se il download locale è avvenuto).
2. Installare un timer systemd giornaliero (o ogni 6h), es. `/etc/systemd/system/pipelinegen-scratch-gc.timer` + `.service` (analogo a `pipelinegen-retention.timer`), che esegua `bin/velox gc --older-than 24h --apply` in `Nice=10` / `IOSchedulingClass=idle`.
3. **GC reference-aware per i vecchi residui video/audio già dentro `data/cas`:**
   - Per bonificare una tantum i **~4 GB** già accumulati in `data/cas` senza toccare le immagini entità, rimuovere da `data/cas` solo gli oggetti non referenziati da `entity_image_catalog_materializations` / `media_assets` (es. file > 10 MB con magic bytes MP4/M4A non presenti in `media_assets` né in `outbox_events` pendenti).

---

## 3. Test e Criteri di Accettazione

1. **Unit test (`finalize_drive_outbox_test.go`, `cmd/velox/gc_test.go`):**
   - Dopo `finalizeDriveDeliveryHandler.Handle` riuscito, il file staged in `data/finalize-staging` viene cancellato; se esiste un secondo evento pendente con stessa `storage_key`, il file viene conservato fino all'ultimo completamento.
   - `velox gc --older-than 24h --apply` pulisce `final-job-fragments`, `final-audio`, `finalize-staging`, `tmp` e `/var/tmp/pipelinegen/pipelinegen-final-*.mp4` più vecchi di 24h, **senza toccare** `data/cas` (immagini entità) né file di job attivi (`< 24h`).
2. **Verifica live:**
   - `systemctl list-timers` mostra `pipelinegen-scratch-gc.timer` attivo.
   - Dopo 24h di esercizio continuo, la somma di `data/final-audio` + `data/final-job-fragments` + `data/finalize-staging` + `/var/tmp/pipelinegen` resta stabile sotto **1–2 GB**.

---

## Esito implementazione e deploy (2026-12-02)

- Staging di delivery spostato in `data/finalize-staging` (`FinalizeDriveStagingDir`), con lettura del legacy `data/cas` in sola lettura per gli intent già in volo; la copia staged viene cancellata dopo la consegna salvo eventi pendenti con la stessa `storage_key`.
- `velox gc` copre per default 24h: `final-audio`, `finalize-staging`, `final-job-fragments`, `tmp` e `/var/tmp/pipelinegen/pipelinegen-final-*.mp4` (`VELOX_GC_VAR_TMP_DIR`, `-` disabilita); il CAS entità resta escluso salvo `--include-cas`.
- `pipelinegen-scratch-gc.service` + `.timer` installati e abilitati su host: `pipelinegen-scratch-gc.timer` attivo, ogni 6h (`OnBootSec=15min`), primo run applicato con **3,13 GiB** recuperati (final-audio 2,43 GiB + var-tmp 0,71 GiB).
- Test: `cmd/velox/gc_test.go`, `finalize_drive_outbox_test.go` (verdi).
- Residuo: la stabilizzazione sotto 1–2 GB si misura dopo 24h di esercizio.

## Estensione 2026-12-05 — cache di `storage.temp_dir`

Il GC copriva solo `<data>/{final-job-fragments,final-audio,finalize-staging,tmp}`
e `/var/tmp/pipelinegen/pipelinegen-final-*`. Le cache che il servizio scrive
sotto `storage.temp_dir` (`VELOX_TEMP_DIR`, sul master `/var/tmp/pipelinegen`)
non erano coperte da nessun target, perché l'unico target var-tmp è
prefix-scoped: al 2026-12-05 valevano **6,14 GiB** stabili.

- Nuovi target, file per file con lo stesso cutoff 24h: `temp-localization`
  (work dir dei render localizzati, `localization`), `temp-audioassets`
  (materializer degli asset audio, `audioassets`), `temp-materialized`
  (cache content-addressed condivisa da clip.render/localization).
- Sono tutte cache rigenerabili e verificate: il materializer ricalcola lo
  SHA-256 a ogni cache hit, e la reuse dei render ha la riga durevole nel DB.
- Il target `tmp` ora **delega** questi tre alberi quando `storage.temp_dir`
  risolve a `<data>/tmp`: il test d'età su una directory legge la mtime della
  *directory*, che non cambia quando un job scrive in un file esistente, quindi
  il vecchio sweep avrebbe cancellato un albero di cache ancora fresco.
- Il report stampa il `temp root` risolto, così una riga a 0 entry si spiega
  (env file non caricato) invece di sembrare rotta; e un target disabilitato
  dichiara il motivo vero (`disabled` vs `--include-cas`).
- Test: `TestCmdGCCleansConfiguredTempCaches`,
  `TestCmdGCDelegatesCachesNestedUnderTmp` (`cmd/velox/gc_test.go`).
- Applicazione live 2026-12-05 17:39 UTC: `temp-localization` 3,03 GiB (280
  file), `temp-audioassets` 1,48 GiB (177), `temp-materialized` 1,48 GiB (180),
  `var-tmp-final` 0,16 GiB — **6,14 GiB** recuperati; nessun file sotto le 24h
  toccato.

## Estensione 2026-12-05 — workspace dei job

`worker.Workspace.Cleanup` elimina `<tempRoot>/pipelinegen/jobs/<job_id>` al
termine di ogni run e gli artefatti sono già stati caricati sul Master, quindi
una directory ancora presente appartiene a un tentativo interrotto (crash o
kill). Al 2026-12-05 ne restavano **549 MiB in 56 job dir**.

- Nuovo target `temp-job-workspaces` su `pipelinegen/jobs`, con prefix `job_`:
  nessuna entry estranea viene toccata.
- L'età è la **mtime più recente del sottoalbero**, non quella della directory
  del job: il layout `input/work/output` è creato all'avvio, quindi la mtime
  della dir resta ferma mentre un run lungo scrive in `output/`. Se il walk non
  è leggibile l'entry è considerata fresca (fail-safe).
- Con `storage.temp_dir = <data>/tmp` il target `tmp` delega `pipelinegen/`
  insieme alle cache, per lo stesso motivo (mtime di directory).
- Test: `TestCmdGCCleansIdleJobWorkspaces` e il caso aggiunto in
  `TestCmdGCDelegatesCachesNestedUnderTmp`.
- Applicazione live 2026-12-05 18:53 UTC: 7 workspace idle su 56, **0,23 GiB**;
  i 49 restanti avevano almeno un file sotto le 24h e sono rimasti (albero
  `pipelinegen/jobs` da 549 MiB a 311 MiB).
