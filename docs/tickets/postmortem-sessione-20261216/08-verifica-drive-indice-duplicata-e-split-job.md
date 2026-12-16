# Ticket 08 — Verifica Drive/indice duplicata per job e fragile con più job sulla stessa cartella

**Stato:** RISOLTO (2026-12-16)
**Priorità:** P2
**Area:** script di verifica consegna clip (`verify.py`, `verify_indexed.py`), API job/media/assets, Drive
**Data:** 2026-12-16

---

## 1. Sintomo osservato ed evidenze

Nel batch `ops/jobs/clips_20261216/` la verifica iniziale era composta da due script copiati nella cartella job:

- `verify.py`: legge `jobs.json` e confronta l'esito job (`uploaded`, `indexed`, `failed`, `terminal`) con i segmenti attesi.
- `verify_indexed.py`: interroga `/api/media/search` e l'inventario operator (`/api/assets/operator/assets?source=youtube&index_state=INDEXED&search=<vid>`), verifica `assembly_ready=true` e `index_state=INDEXED`.

Problemi incontrati:

1. **Atteso preso dall'output invece che dai payload**: dopo l'append Yaya, `output/yaya-eaAHXmTPJEA.json` conteneva 58 segmenti (unione) mentre i job erano due (10 + 48). `verify.py` è stato modificato per leggere il conteggio dai `payloads/<name>.json` e gestire i job split; altrimenti avrebbe fallito o controllato il valore sbagliato.
2. **Due job sulla stessa cartella**: `verify_indexed.py` è stato aggiornato per aggregare per cartella Drive e per sommare i segmenti di job multipli sullo stesso video (`eaAHXmTPJEA` = 10 + 48 = 58; 181/181 totali, `yaya` folder 58 ready/searchable).
3. **Script duplicati e divergenti**: `verify.py` di `bugalalla_garlasco_20261216` è stato copiato da quello di `clips_20261216` e `verify_indexed.py` riscritto; ogni job ha la sua copia. Non c'è test; un job con un solo job per cartella e uno con job split usano comportamenti diversi.
4. **Verifica manuale Drive separata**: il conteggio file su Drive è stato fatto con `bin/admin drive-ls -folder <id> -recursive -files-only` e letto a occhio (`Total: 16/19/30`, 58 per Yaya), non integrato nella verifica automatica.
5. **Nessun controllo duplicati**: la verifica controlla la cardinalità ma non che gli asset siano unici (stesso `asset_id` o stessa finestra ripetuta) né che cartella/subfolder siano quelli attesi dai payload.

---

## 2. Causa radice

Non esiste un comando canonico “verifica batch clip” che conosca il modello dati del batch:
- più job possono scrivere nella stessa cartella (append);
- l'output editoriale può essere unito e non corrispondere 1:1 al payload;
- la sorgente di verità degli asset è il catalogo media (`/api/media/search`, inventario operator) e Drive;
- gli script sono copiati per job e modificati “a caldo” in base al caso.

---

## 3. Serve un cambiamento strutturale?

**SÌ.** Serve un verificatore unico che legga la mappa job/payload/cartelle, gestisca job multipli per video/cartella, verifichi catalogo e Drive e dia exit code affidabile. Deve essere riutilizzato da tutti i batch (ticket 01, 04, 06).

---

## 4. Risoluzione passo per passo (per filo e per segno)

### Fase A — Specifica del verificatore canonico `ops/tools/clips_verify.py`

1. Posizione: `refactored/ops/tools/clips_verify.py`.
2. Input:
   ```bash
   ./scripts/with-velox-auth python3 ops/tools/clips_verify.py \
     --jobs-json ops/jobs/bugalalla_garlasco_20261216/jobs.json \
     --payload-dir ops/jobs/bugalalla_garlasco_20261216/payloads \
     --sources ops/jobs/bugalalla_garlasco_20261216/sources.json \
     --output-json verify-result.json
   ```
   Per ogni job, il payload fornisce: `url` (video id), `destination.folder_id`, `destination.subfolder_name`, numero segmenti. Se `jobs.json` mappa nome → job ID, il nome convenzionale `<group>-<vid>` o `<group>-<vid>-more` determina il payload.
3. Raggruppamento:
   - raggruppare per `folder_id` + `subfolder_name` (o per video id) e sommare i segmenti attesi di tutti i job che puntano alla stessa destinazione;
   - verificare che il `folder_id` sia quello atteso da `sources.json` per quel gruppo (o da una mappa esplicita) e che il `subfolder_name` inizi con la data batch attesa (`20261216-clips-<vid>`).
4. Per ogni job interrogare `GET /api/jobs/<id>/full`:
   - `status == "SUCCEEDED"` (o gestire `FAILED`/`CANCELLED` con errore);
   - `result.delivery.drive`: `uploaded == expected_job`, `pending == 0`, `failed == 0`, `required == true`;
   - `result.delivery.index`: `indexed == expected_job`, `pending == 0`, `failed == 0`;
   - `result.delivery.terminal == true`;
   - salvare `drive_folder_id` restituito dal job e verificare che coincida con quello del payload / altri job della stessa cartella.
5. Per ogni cartella aggregata:
   - `POST /api/media/search` con filtro cartella ricorsivo, paginando fino a esaurire i risultati (limite 100); contare asset unici per `id`;
   - verificare `count == expected_folder`, `assembly_ready == true` per tutti, nessun asset duplicato;
   - verificare `index_state == INDEXED` (dall'asset o dall'inventario).
6. Per ogni video:
   - `GET /api/assets/operator/assets?source=youtube&index_state=INDEXED&search=<vid>&limit=200` paginato;
   - filtrare asset con id `yt_<vid>_...` (e/o campo `folder_id` della cartella) e verificare che il conteggio coincida con `expected_folder`;
   - opzionale: controllo duplicati per `(start_ms, end_ms)` se esposti dal catalogo; segnalare eventuali sovrapposizioni identiche.
7. Drive (opzionale ma richiesto per chiusura completa): integrare `bin/admin drive-ls -folder <id> -recursive -files-only` o l'API Drive usata internamente; verificare `file(s) == expected_folder`. Se il comando non è disponibile nell'ambiente, segnalare `SKIPPED_DRIVE` ma non dichiarare verde pieno.
8. Output e exit code:
   - tabella per job e per cartella (`OK`/`CHECK`);
   - `verify-result.json` con tutti i conteggi;
   - exit 0 solo se tutti i controlli sono verdi; exit 1 su qualsiasi mismatch; exit 2 su errore di rete/API.

### Fase B — Sostituire le copie per-job

1. In `ops/jobs/clips_20261216/` e `ops/jobs/bugalalla_garlasco_20261216/` lasciare `verify.py` e `verify_indexed.py` come wrapper minimo (o rimuoverli e documentare il comando canonico).
2. Aggiungere test con fixture/mock API:
   - 1 job, 10 segmenti, cartella con 10 asset → exit 0;
   - 2 job (10 + 48) stessa cartella → atteso 58, verde solo con 58 asset unici;
   - un asset mancante o `assembly_ready=false` → exit 1;
   - job `FAILED` → exit 1;
   - due job con `folder_id` diverso per lo stesso video → errore di configurazione.
3. Rieseguire sui due batch reali:
   ```bash
   python3 ops/tools/clips_verify.py --jobs-json ops/jobs/clips_20261216/jobs.json --payload-dir ops/jobs/clips_20261216/payloads --output-json /tmp/verify-clips.json
   # atteso: 181/181, 16/16 job OK
   python3 ops/tools/clips_verify.py --jobs-json ops/jobs/bugalalla_garlasco_20261216/jobs.json --payload-dir ops/jobs/bugalalla_garlasco_20261216/payloads --output-json /tmp/verify-bugalalla.json
   # atteso: 65/65, 3/3 job OK, cartelle 16/19/30
   ```
4. Salvare gli output JSON nel job (es. `verify-result.json`) come prova di chiusura del batch e aggiornare il README con il comando unico.

---

## 5. Criteri di accettazione e prove di chiusura

- [x] Esiste un solo verificatore canonico con test automatici.
- [x] Gestisce job multipli sulla stessa cartella (Yaya 10+48=58) e cartelle condivise.
- [x] Verifica job full, catalogo media, inventario indexed e Drive; controlla eventuali duplicati.
- [x] Exit code semantici: 0 verde, 1 mismatch, 2 errore API.
- [x] Rieseguito su `clips_20261216` (181/181) e `bugalalla_garlasco_20261216` (65/65) con esito verde.
- [x] Le copie per-job di `verify.py`/`verify_indexed.py` sono rimosse o ridotte a wrapper.

---

## Esito risoluzione (2026-12-16)

Strumenti canonici creati in `ops/tools/` con test in `ops/tools/tests/`; le copie per-job sono state sostituite da wrapper minimi. Dettaglio operativo e comandi in `docs/operations/media-clip-discovery-and-review.md` §5. Verifica finale: `ops/tools/tests` verde e `clips_verify.py --drive` verde su entrambi i batch (181/181 segmenti `clips_20261216`, 65/65 `bugalalla_garlasco_20261216`, 0 issue).
