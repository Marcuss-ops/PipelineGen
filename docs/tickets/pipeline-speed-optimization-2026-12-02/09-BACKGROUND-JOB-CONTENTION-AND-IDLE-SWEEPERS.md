# Ticket 09 — Contesa di risorse da background job (`asset.text.materialize` su Ollama, `system.cleanup`, sweeper VLM a vuoto)

**Data:** 2026-12-02  
**Priorità:** P2 — degrada la latenza di coda Ollama/CPU e causa timeout sporchi durante `script.generate`  
**Stato:** PARZIALMENTE RISOLTO NEL CODICE — sweeper VLM  
**Impatto stimato:** Riduce la `queue_wait` su Ollama (misurata a **30.7s** in `de-r8-final`!), elimina CPU stealing durante `semantic-engine` / `map_render` / `audio_compile`, e riduce i `PROVIDER_TIMEOUT` su `gemma4:e4b`.

---

## 1. Problema ed Evidenza Reale

Durante l'esecuzione di **`de-r8-final-20261202`** (`12:32:14 → 12:42:27`), dai log `journalctl -u pipelinegen` e da `/api/jobs` risultano attivi in contemporanea al job principale:

1. **35 job `asset.text.materialize` accodati ed eseguiti in parallelo (durata 1–9 min ciascuno!):**
   - Alle `12:32:46`–`12:32:54` (proprio mentre `de-r8-final` sta generando le scene 4 e 5 con `gemma4:e4b`!), Argos rigetta traduzioni troncate e fa **fallback su Ollama**:
     ```json
     {"caller":"translation/fallback_translator.go:123","msg":"translation: degenerate answer rejected","provider":"argos","model":"argos-it-id","issues":["truncated"]}
     ```
   - Risultato misurato in `run_operation_observations` di `de-r8-final`: **`generate / ollama / generate` ha pagato `30.7s` di `queue_wait_ms`**!
   - Alle `12:33:21` e `12:36:19` altri job `asset.text.materialize` continuano a tradurre sottotitoli in 9 lingue e a fare re-indexing (`search_text_rebuilt`) contendendo CPU a `semantic-engine` e `embedding_server`.
2. **Job `system.cleanup` (`backup` + `maintenance` / deep orphan scan) lanciati durante il render:**
   - Alle `12:33:38` (durante `editorial_enrichment` di `de-r8-final`) partono contemporaneamente `system.cleanup (backup)` e `system.cleanup (maintenance)` con scansione `deep orphan file cleanup` su `data/media/assets`, causando I/O su disco e lock sui DB SQLite.
   - Negli ultimi 200 job in coda, **71 su 200 (35.5%)** sono `system.cleanup`.
3. **`vlm auto-tag sweep` gira periodicamente e fallisce a vuoto:**
   - Alle `12:32:37`:
     ```json
     {"level":"warn","caller":"lifecycle/lifecycle_sweepers.go:290","msg":"vlm auto-tag sweep failed","error":"VLM client is disabled"}
     ```
   - `config.yaml:434` ha `vlm.enabled: false`, ma lo sweeper viene schedulato comunque.

---

## 2. Causa Radice (verificata nel codice e nella configurazione)

1. **Pool condiviso senza priorità/preemption né isolamento Ollama:**
   - I worker `jobs/worker_execution.go` prendono sia `script.generate` sia `asset.text.materialize` sullo stesso nodo con lo stesso budget condiviso `OLLAMA_NUM_PARALLEL=3` (`config.yaml:70-78`).
   - Quando `asset.text.materialize` fa fallback da Argos a Ollama, occupa gli slot di inferenza di `gemma4:e4b` (e può persino causare `PROVIDER_TIMEOUT` su `script.generate` — 4 job Totti sono falliti così nelle ultime 36h!).
2. **Mancato gate `vlm.enabled` alla registrazione dello sweeper** in `internal/app/modules/lifecycle/lifecycle_sweepers.go`.
3. **Maintenance/backup schedulati senza check di attività `script.generate` in corso.**

---

## 3. Piano di Risoluzione Dettagliato

### Passo 1 — Isolare/sospendere `asset.text.materialize` rispetto a `script.generate`
1. **Priority queue / admission gate nel dispatcher worker (`internal/capabilities/jobs/`):**
   - Dare priorità stretta a `script.generate` (es. `priority >= 10`) rispetto a `asset.text.materialize` (`priority = 0..2`) e `system.cleanup`.
   - Aggiungere un guard leggero nel worker claim (`ClaimNextJob`): quando esiste un job `script.generate` in stato `RUNNING` sullo stesso host, **mettere in pausa il claim di nuovi `asset.text.materialize` e `system.cleanup`** (oppure limitarli a 0 slot durante i picchi GPU/Ollama, riattivandoli automaticamente appena `script.generate` termina o supera la fase `generate`).
2. **Separare o bloccare il fallback Ollama di `asset.text.materialize` durante `script.generate`:**
   - Nel `FallbackTranslator` (usato da `texttracks/cue_translate.go`), quando `argos` rigetta una traduzione, **non inviare chiamate Ollama a priorità paritaria** sullo stesso semaforo di `script.generate`: usare una coda a bassa priorità (che cede immediatamente lo slot se un `script.generate` è in attesa) o mettere il job `asset.text.materialize` in `retry/backoff` invece di sottrarre VRAM/slot a un video interattivo.

### Passo 2 — Non eseguire `system.cleanup` (`backup`/`maintenance`) mentre un render è attivo
- In `internal/app/modules/lifecycle/maintenance.go`:
  - Controllare se sono presenti job `script.generate` `RUNNING`; se sì, posticipare `backup` e `maintenance` di 5–10 minuti (invece di lanciare backup SQLite + deep orphan scan nel mezzo di un job!).
  - Verificare perché negli ultimi 200 job ci sono ben 71 `system.cleanup` (nonostante `backup_interval: "6h"` e `maintenance_interval: "24h"` in `config.yaml:261-262`): probabilmente ogni restart del server ri-accoda immediatamente entrambi i job! Deduplicare per finestra temporale usando l'ultimo `completed_at` in DB invece di un timer in-memory che si resetta ad ogni restart.

### Passo 3 — Disabilitare lo sweeper VLM quando `vlm.enabled: false`
- In `internal/app/modules/lifecycle/lifecycle_sweepers.go`:
  - Se `!cfg.VLM.Enabled` (o client VLM nil), **non avviare proprio la goroutine/ticker** di `vlm auto-tag sweep` (eliminando polling e log di warning inutili).

---

## 4. Test e Criteri di Accettazione

1. **Unit test (`internal/capabilities/jobs/` + `internal/app/modules/lifecycle/`):**
   - Con un `script.generate` in stato `RUNNING`, verificare che `asset.text.materialize` e `system.cleanup` non vengano reclamati finché `script.generate` non termina (o non libera la fase Ollama/render).
   - Con `vlm.enabled: false`, verificare 0 esecuzioni dello sweeper VLM.
   - Dopo un restart entro `< 6h` dall'ultimo `system.cleanup (backup)` riuscito, verificare che non venga accodato un duplicato.
2. **Verifica live:**
   - Su un job `script.generate` Totti, `queue_wait_ms` su `generate / ollama / generate` scende da **30.7s** a **< 1s** (zero contesa da `asset.text.materialize`).
   - Zero warning `vlm auto-tag sweep failed` in `journalctl -u pipelinegen`.

## Stato implementazione (2026-12-02)

- Lo sweeper VLM viene registrato solo se la configurazione è disponibile e `vlm.enabled: true`.
- Restano aperti l'isolamento/priorità dei job concorrenti e la deduplicazione temporale di `system.cleanup`.
