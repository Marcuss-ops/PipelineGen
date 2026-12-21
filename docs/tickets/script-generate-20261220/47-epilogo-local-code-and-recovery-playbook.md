# SG-47 · Diagnosi puntuale e playbook di recupero v23 (`epilogo-finale`) senza rilanciare v24

**Stato:** Aperto — **NON rilanciare v24 finché v23 non è riconciliato**  
**Priorità:** P0  
**Area:** `internal/capabilities/scripts/finaljob/final_job_payload_builder.go`, `final_job_clip_assets.go`, `final_job_phrase_clip.go`, `final_job_split_handoff.go`, `internal/capabilities/scripts/artifact_checkpoint_resume.go`  
**Correlati:** SG-26, SG-29, SG-30, SG-31, SG-35

## Problema ed evidenza verificata

Al termine della sessione del 20 dicembre (righe 90165–90244 di `codex-session-01a29378-35e1-7f11-9e14-56f18d9c063b.md`), Villa Milano v23 (`job_1797797349296153431_871773d4`, `run_1797808363039132767_52368fe07628`, chiave `villa-milano-v23-final-video-20261220`) ha fallito al **70%/85%** in `PUBLISHING_DOCUMENTS` con:

```text
generate job handler: durable run failed: run=run_70d67d1f-40a3-4e81-942f-93002ad22fac
status=FAILED stage=PUBLISHING_DOCUMENTS run attempt 1/3 code=ENQUEUE_FAILED
message=remote final job: final_job clip-only scene "epilogo-finale" has no certified rendered clip
for language "it": refusing to hand the unmodified source clip to the runtime;
phrase-only fallback did not apply for scene "epilogo-finale"
(need exactly one text_phrase item with a certified copy-eligible video artifact)
(class=deterministic_contract stage=PUBLISHING_DOCUMENTS code=ENQUEUE_FAILED)
```

In precedenza v23 aveva già completato:
- script generato,
- TTS delle voci e compilazione audio master (`AUDIO_COMPILE` ok),
- tutti i 124 segmenti GPU (dopo aver ridotto Chronon a 1 corsia).

Il tentativo originale era rimasto in attesa di `PREPARE` all'85% con `remote_final_job_status="requested"`, `remote_final_job_id=""`, connessione TCP attiva verso `51.91.11.36:443` (Master 51), mentre l'ultimo evento mostra il fallimento deterministico del retry sopra riportato.

## Le 3 cause verificate nel sorgente locale (`refactored/`)

Tutte e tre esistono davvero nel codice corrente. Occorre identificare **quale** (o quali) si siano attivate nel payload/run di v23:

### Causa A — Ultima scena senza visual in `nextCertifiedClipVisual`
In `internal/capabilities/scripts/finaljob/final_job_payload_builder.go`:
- `appendClipScene` (righe 596–631) chiama `clipSceneRuntimeAsset` per `segment.ID = "epilogo-finale"`.
- In caso di errore, ripiega su `b.nextCertifiedClipVisual(localScene)` (righe 607, 659–689).
- `nextCertifiedClipVisual` itera su `b.result.Scenes` cercando **solo** scene con `candidate.Index > scene.Index && candidate.ExecutionMode.IsFixedMedia()` (riga 668).
- **Bug strutturale:** essendo `epilogo-finale` l'**ultima** scena dell'episodio, non esiste alcun `candidate.Index > scene.Index`. Ritorna sempre `(nil, 0, false, nil)`.

### Causa B — Certificazione dipendente da `DriveFileID` senza Object Store
In `internal/capabilities/scripts/finaljob/final_job_clip_assets.go`:
- `LocalizedRenderIsCertifiedClip` (righe 165–183):
  - Richiede `len(SHA256) == 64` e `DurationMS > 0`.
  - Se `!FinalJobObjectStoreConfigured()`, richiede `strings.TrimSpace(rendered.DriveFileID) != ""` (riga 170).
  - Se `FinalJobObjectStoreConfigured()`, accetta `LocalPath != ""` oppure `SizeBytes > 0 && (StorageKey != "" || ArtifactURL != "")`.
- In `internal/capabilities/scripts/artifact_checkpoint_resume.go` (riga 128), `localizedRenderSkipsDrive(finalJob)` disabilita l'upload Drive per i render intermedi solo in modalità `final_job` + Object Store configurato.
- **Conflitto strutturale:** se sul processo/worker che costruisce il piano `FinalJobObjectStoreConfigured()` risulta `false` (env mancante o diversa tra Producer e worker), una clip **effettivamente renderizzata** ma volutamente *non* caricata su Drive (consegna solo MP4 finale!) viene scartata silenziosamente da `LocalizedRenderIsCertifiedClip` e produce esattamente `"has no certified rendered clip for language \"it\""`!

### Causa C — Proiezione split rimuove tutti gli overlay prima di `PREPARE`
In `internal/capabilities/scripts/finaljob/final_job_split_handoff.go`:
- `finalJobSourceResult` (righe 119–131) azzera esplicitamente:
  `OverlayPlan`, `OverlayRender`, `LocalizedOverlayRenders`, `OverlayRenderHistory`, `OverlayAudit`, `OverlayPlanIntake`, `FinalJobPreflight`.
- Quando `appendClipScene` arriva al secondo fallback `finalJobPhraseOverlayClip(b.ctx, b.result, segment.ID)` (riga 620), se `b.result` è la proiezione split priva di overlay, il fallback `text_phrase` **non può mai riuscire** e stampa esattamente `phrase-only fallback did not apply for scene "epilogo-finale"`.

## Esito della verifica read-only (2026-12-21)

- Il run `run_70d67d1f-40a3-4e81-942f-93002ad22fac` contiene 124 localized render, tutti `RENDERED`, con SHA-256 di 64 caratteri, durata positiva, `copy_eligible=true`, `storage_key` e `local_path` presente. Tutti hanno `DriveFileID` vuoto; il processo Producer espone `OBJECTSTORE_PUBLIC_URL`. I file cache locali sono ancora presenti; la lettura remota dell'Object Store non è stata provata. La causa B non spiega l'assenza del render dell'epilogo.
- La scena `epilogo-finale` è l'ultima scena (indice 85), senza clip, stock o localized render. Non esistono localized render associati alla scena. La richiesta registrata non associa `clip_ids` all'epilogo e il piano overlay non ha `items`; il budget overlay riporta 5 richiesti e 0 materializzati. Il log del fallimento combacia con `nextCertifiedClipVisual`: non esiste una scena fixed-media successiva. **Causa A confermata.** La causa C non è dimostrata dai dati di questo run: non c'è un artefatto `text_phrase` per l'epilogo da preservare o perdere.
- Il master audio M4A è presente in cache locale. I tre file cache principali hanno la stessa dimensione (18.602.095 byte) e lo stesso SHA-256 (`3d0ec953ab524f5c66200547a19cc7d085adc90abcae849371bf121e0e5529c1`).
- Lo stato locale del job è `FAILED` in `PUBLISHING_DOCUMENTS`, con `remote_final_job_status=PREPARE_INTENT` e `remote_final_job_id` vuoto. La verifica remota di Master 51 non è riuscita: l'endpoint di lookup provato ha restituito 404 e l'endpoint autenticato di capabilities ha rifiutato il token M2M con 401. **Non è quindi provato che Master 51 non abbia ricevuto il primo PREPARE; non inviare un nuovo PREPARE finché la verifica remota non riesce.**
- Il Producer locale risponde `/health` 200 e dichiara `git_dirty=false`; questo non prova lo stato dei processi Master 51 e Worker 57.

Questi dati identificano la causa locale del fallimento, ma non chiudono il recupero end-to-end: manca ancora la riconciliazione remota su Master 51 e la consegna finale su Drive.

## Playbook operativo di diagnosi e recupero (filo e per segno)

### Fase 1 — Sola lettura (OBBLIGATORIA prima di qualsiasi retry o submit)

1. **Leggere lo stato completo del job v23 sul Producer 77**:
   ```bash
   refactored/scripts/with-velox-auth bash -c '
   curl -sS -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" \
     "${VELOX_BASE_URL:-http://127.0.0.1:8000}/api/jobs/job_1797797349296153431_871773d4/full" \
     > /var/tmp/v23-full.json
   jq "{status,progress,current_stage,remote_final_job_id,remote_final_job_status,final_video_delivered,drive_file_id,error}" /var/tmp/v23-full.json
   '
   ```
2. **Verificare su Master 51** (SG-30 / SG-35) se il primo `PREPARE` (con chiave `villa-milano-v23-final-video-20261220`) ha creato un job remoto o un output:
   - Se esiste già un job attivo → collegarsi a quello, **zero** nuovi `PREPARE`.
   - Se esiste un output finale completo → verificare hash/byte e completare solo la consegna Drive.
   - Se non esiste nessun job su 51 → confermare che il fallback non crei duplicati e passare allo step 3.
3. **Discriminare con certezza quale delle 3 cause (A, B, C) ha colpito `epilogo-finale`**:
   - Controllare in `/var/tmp/v23-full.json` (e nel DB SQLite di `run_70d67d1f-40a3-4e81-942f-93002ad22fac`):
     - `FinalJobObjectStoreConfigured()` nel runtime del Producer 77 (`OBJECTSTORE_PUBLIC_URL` presente e raggiungibile?).
     - Se `epilogo-finale` ha voci in `LocalizedRenders` per lingua `"it"`:
       - `0` voci → **Causa A o C** (non è mai stato generato un render clip/stock né mantenuto un overlay phrase).
       - `>=1` voci ma `DriveFileID == ""` e ObjectStore off → **Causa B**.
       - `>=1` voci ma `len(SHA256) != 64` o `DurationMS <= 0` → artefatto corrotto/incompleto.
       - `>=1` voci ma lingua diversa da `"it"` → mismatch lingua risolta (`FinalJobRenderLanguage`).
     - Se nel run era attivo lo split handoff e `epilogo-finale` è una scena solo testo con `text_phrase` → **Causa C**.
4. **Verificare la cartella Drive di destinazione**: deve risultare vuota (nessun MP4 finale consegnato, nessun residuo intermedio).

### Fase 2 — Recupero mirato (senza rigenerare script, TTS né i 124 segmenti)

| Componente | Azione |
|---|---|
| Script generato | Riutilizzare da `run_70d67d1f-...` / cache |
| 43 TTS completati | Riutilizzare (zero nuove chiamate provider) |
| Master audio compilato | Verificare digest e durata, riutilizzare |
| 124 segmenti GPU certificati | Recuperare dalla cache locale / Object Store |
| `epilogo-finale` | Applicare la correzione corrispondente alla causa identificata (A, B o C) |
| `PREPARE` remoto | Solo dopo conferma che Master 51 non ha già il job |
| Assembly finalizzazione | Completare su Worker 57 |
| Drive | Consegnare **un solo** MP4 finale |

### Fase 3 — Correzione strutturale nel codice per impedire il ripetersi

1. **Per Causa A** (`final_job_payload_builder.go`):
   - Nel preflight (`handler_preflight.go` / SG-26 / SG-29), rifiutare **prima di LLM/TTS** una scena `clip_only` testuale che sia ultima (o senza `fixed-media` successivo) e priva sia di stock autorizzato sia di clip dedicata certificabile.
   - Mai affidarsi silenziosamente a `nextCertifiedClipVisual` sull'ultima scena.
2. **Per Causa B** (`final_job_clip_assets.go` + preflight):
   - In modalità `delivery_mode=final_video`, il preflight deve fallire closed **prima del TTS** se `FinalJobObjectStoreConfigured()` è `false` (impedendo anche a monte l'upload degli intermedi su Drive, vedi SG-31).
   - Emettere nel log/errore di `LocalizedRenderIsCertifiedClip` il **motivo preciso** dello scarto di ogni candidato (`sha_invalid`, `duration_zero`, `drive_id_missing_no_objectstore`, `local_and_storage_missing`, `wrong_language`).
3. **Per Causa C** (`final_job_split_handoff.go`):
   - Prima di instradare un job sullo split `PREPARE`, verificare se **qualsiasi** scena (specie `epilogo-finale`) dipende da un overlay `text_phrase` come unica sorgente visiva.
   - In tal caso: o includere il visual base già certificato, oppure disattivare il percorso split per quell'episodio e usare il percorso completo non-split *prima* di chiamare `PrepareJob` (evitando di costruire piani monchi che falliscono solo al `PUBLISHING_DOCUMENTS` dopo ore di render).

## Test da aggiungere

1. `final_job_epilogue_test.go`:
   - Ultima scena `epilogo-finale` solo testo in modalità `clip_only` senza stock né overlay → errore chiaro **al preflight**, non dopo il render.
   - Ultima scena con render certificato locale + `OBJECTSTORE_PUBLIC_URL` impostato ma `DriveFileID == ""` → accettata.
   - Stessa scena ma `OBJECTSTORE_PUBLIC_URL` vuoto → errore che indica esplicitamente `drive_id_missing_no_objectstore` (e bloccato già al preflight per `final_video`).
   - Scena `epilogo-finale` dipendente da unico overlay `text_phrase` in percorso split → non viene instradata su `finalJobSourceResult` senza visual.

## Criteri di chiusura

- [ ] Causa esatta di v23 (A, B, C o combinazione) identificata dai dati reali del run e annotata in questo ticket e in SG-29.
- [ ] Stato di Master 51 verificato prima di qualunque nuovo `PREPARE`.
- [ ] Episodio Villa Milano v23 consegnato con **un solo** MP4 finale verificato su Drive (decodificabile, durata audio/video coerente, epilogo presente).
- [ ] Tutte e tre le guardie (A, B, C) implementate e coperte da test prima di sbloccare Argint, Subway Attack e gli altri episodi.
