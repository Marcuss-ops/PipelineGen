# Ticket 04 — Aggiungere clip a un video già processato: flusso append/dedupe assente

**Stato:** RISOLTO (2026-12-16)
**Priorità:** P1
**Area:** batch clip editoriali, riuso sottocartella Drive, output JSON, verifica
**Data:** 2026-12-16

---

## 1. Sintomo osservato ed evidenze

Per `Yaya Mayweather` (`eaAHXmTPJEA`, intervista NoJumper) il primo job `job_1797407565357251877_d67c5b38` aveva prodotto **10 segmenti** nella cartella Drive `1-hfqPYD8KAe3SyQNNDVbia9PBdi2il8n` (`Clips/Boxe/Yaya Mayweather`). L'utente ha chiesto più clip. Il flusso eseguito è stato:

1. Nuovo editoriale separato: `ops/jobs/clips_20261216/editorial/yaya-eaAHXmTPJEA-more.json` (34 clip, 7 hook, 7 micro = 48 segmenti, ID clip 7–40, hook 3–9, micro 3–9).
2. Nuovo payload: `payloads/yaya-eaAHXmTPJEA-more.json`, con stessa `destination.folder_id` e stesso `subfolder_name` del primo job (`create_subfolder: true`): la cartella esistente è stata riusata (GetOrCreate), senza creare una seconda cartella.
3. Job extra `job_1797409910607305589_86dc98a4`, `SUCCEEDED`, 48/48 caricati e indicizzati.
4. Per non perdere l'output originale:
   - `output/yaya-eaAHXmTPJEA.base.json` = copia dei 10 segmenti originali;
   - `output/yaya-eaAHXmTPJEA.json` = JSON unito (40 clip, 9 hook, 9 micro);
   - `output/yaya-eaAHXmTPJEA-more.json` = solo i 48 nuovi;
   - `build_yaya_more.py` esegue il merge e rigenera il payload.
5. `verify.py` e `verify_indexed.py` sono stati modificati a mano per gestire due job sulla stessa cartella (atteso = somma dei segmenti dei due payload; aggregazione per cartella).

Verifica finale: cartella Yaya 58/58 file, 58 `searchable`/`assembly_ready`, inventario `search=eaAHXmTPJEA` = 58. Ma tutto il processo è manuale e fragile.

---

## 2. Causa radice

1. **Nessun modello di “batch aggiuntivo”**: l'editoriale canonico per video è un unico file; rigenerare `build_payloads.py` sul vecchio editoriale sovrascriverebbe output e payload originali.
2. **Nessun controllo delle finestre già presenti**: prima di inviare nuovi segmenti non viene interrogato il catalogo/Drive per quel video; un nuovo editoriale potrebbe duplicare clip già caricate.
3. **ID e output non gestiti in append**: gli ID devono continuare (7–40, non 1–34) per non collidere con l'output unito; il merge è stato fatto con uno script ad hoc (`build_yaya_more.py`).
4. **Verifica non progettata per job multipli**: `verify.py`/`verify_indexed.py` presupponevano 1 job = 1 payload = 1 video; sono stati adattati dopo.
5. **Rischio idempotenza**: se il job extra viene reinviato con una nuova idempotency key dopo un esito parziale, i file già caricati nella stessa cartella possono essere duplicati (nessun controllo `start/end` lato server).

---

## 3. Serve un cambiamento strutturale?

**SÌ.** Serve un flusso append canonico, con dedupe basato su video + finestre già presenti, ID progressivi, output unito ricostruibile e verifica multi-job. Va integrato nel builder canonico del ticket 01 e nella verifica del ticket 08.

---

## 4. Risoluzione passo per passo (per filo e per segno)

### Fase A — Leggere lo stato esistente prima di costruire

1. Nel builder canonico aggiungere un comando:
   ```bash
   python3 ops/tools/clips_payload_builder.py \
     --job-dir ops/jobs/<job> \
     --video-id eaAHXmTPJEA \
     --append \
     --editorial editorial/yaya-eaAHXmTPJEA-more.json
   ```
2. Il comando deve:
   - leggere eventuali `output/<gruppo>-<vid>*.json` (base, merged, more) per ricavare gli ID già usati (max `clip_id`, `hook_id`, `micro_id`) e le finestre già coperte;
   - interrogare la sorgente di verità remota per gli asset già presenti:
     ```bash
     GET /api/assets/operator/assets?source=youtube&index_state=INDEXED&search=<vid>&limit=200
     ```
     e/o `/api/media/search` filtrando la cartella Drive del video; estrarre `start_ms`/`end_ms` o i metadati disponibili;
   - scansire le finestre dell'editoriale nuovo e **rifiutare** (o rinumerare automaticamente) ogni segmento che si sovrapponga a uno esistente per più di 2 secondi (tolleranza snap cue) o che abbia lo stesso topic normalizzato. Eccezione esplicita `--allow-overlap` documentata.
3. Se `--append` non trova output o asset esistenti, comportarsi come build normale (ID da 1).

### Fase B — Numerazione progressiva e merge canonico

1. In append, gli ID del nuovo editoriale vengono riassegnati automaticamente a partire da `max_id + 1` per ciascun tipo (clip, hook, micro), mantenendo l'ordine dell'editoriale. Esempio Yaya: clip 1–6 esistenti → nuovi clip 7–40.
2. Scrivere:
   - `output/<gruppo>-<vid>-more.json` (solo nuovo blocco, ID progressivi);
   - `output/<gruppo>-<vid>.json` (unione canonica: clip esistenti + nuovi, hook esistenti + nuovi, micro esistenti + nuovi);
   - `output/<gruppo>-<vid>.base.json` (backup del pre-append, solo se non esiste già);
   - `payloads/<gruppo>-<vid>-more.json` (payload del solo job extra, con `folder_id` e `subfolder_name` identici a quelli del video).
3. Aggiungere al payload/output un campo di lineage opzionale (es. `append_of` o `batch_id`) per ricostruire quale job ha prodotto quali segmenti; non deve rompere lo schema attuale (`video_url`, `title`, `clips`, `hook_clips`, `micro_clips`).

### Fase C — Idempotenza e invio

1. Documentare la regola: per un batch append usare una **nuova** idempotency key (`clips16-<vid>-more-v1`) e **non** riusare quella del primo job; la `folder_id` + `subfolder_name` deve essere identica per far riusare la cartella.
2. Se il job termina `SUCCEEDED` con `uploaded == segments`, non reinviare. Se termina `FAILED/CANCELLED`, prima di reinviare verificare via API quanti asset sono già presenti nella cartella per quel video e calcolare il residuo; non creare un secondo job con tutte le clip.
3. Aggiungere al server (se non esiste) un check di duplicato per `(video_id, start_ms, end_ms)` in fase di submit/clip extraction? Valutare come guardia aggiuntiva: se un asset identico è già indicizzato nella stessa cartella, saltarlo e riportarlo nel result (`skipped_duplicates`).

### Fase D — Verifica multi-job aggregata

1. Passare al ticket 08: `verify.py`/`verify_indexed.py` canonici devono raggruppare per `folder_id` (non per singolo job) e accettare più job che puntano alla stessa cartella.
2. Per ogni cartella:
   - atteso = somma dei segmenti di tutti i payload dei job che puntano a quella cartella;
   - caricati = somma `uploaded`; indicizzati = somma `indexed`;
   - file unici su Drive = atteso, senza duplicati per nome/asset id;
   - `search` per video = atteso.
3. Aggiornare `sources.json` o un `jobs.json` con associazione esplicita job → video → cartella (già presente in `clips_20261216/jobs.json` con chiave `yaya-eaAHXmTPJEA-more`).

### Fase E — Test e verifica sul caso reale

1. Test con fixture: output esistente 6 clip/2 hook/2 micro, editoriale nuovo 3 clip con una sovrapposizione → il builder segnala la sovrapposizione, assegna ID 7–9 e produce merged 9 clip.
2. Rieseguire in dry-run su Yaya:
   ```bash
   python3 ops/tools/clips_payload_builder.py --job-dir ops/jobs/clips_20261216 --video-id eaAHXmTPJEA --append --dry-run
   ```
   Deve stampare: esistenti 10, nuovi 48, totale 58, 0 sovrapposizioni, ID 7–40 / 3–9 / 3–9.
3. Verificare Drive: cartella `1-hfqPYD8KAe3SyQNNDVbia9PBdi2il8n` = 58 file, nessun duplicato.

---

## 5. Criteri di accettazione e prove di chiusura

- [x] Esiste un comando `--append` canonico che preserva l'output esistente e numera gli ID in progressione.
- [x] Il dry-run su Yaya conferma 10 esistenti + 48 nuovi = 58, zero duplicati.
- [x] Un nuovo editoriale con una finestra sovrapposta viene rifiutato (o marcato) prima del submit.
- [x] La verifica aggregata per cartella (ticket 08) dà 58/58 su Yaya e 65/65 Bugalalla.
- [x] La documentazione operativa descrive il flusso append, la regola idempotency e il controllo duplicati.

---

## Esito risoluzione (2026-12-16)

Strumenti canonici creati in `ops/tools/` con test in `ops/tools/tests/`; le copie per-job sono state sostituite da wrapper minimi. Dettaglio operativo e comandi in `docs/operations/media-clip-discovery-and-review.md` §5. Verifica finale: `ops/tools/tests` verde e `clips_verify.py --drive` verde su entrambi i batch (181/181 segmenti `clips_20261216`, 65/65 `bugalalla_garlasco_20261216`, 0 issue).
