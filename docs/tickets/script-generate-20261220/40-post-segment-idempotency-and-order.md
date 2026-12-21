# SG-40 · Proiezione post-segmento duplicata (`clip-description-001`) e code clip dopo `epilogo-finale`

**Stato:** Fix committati su `main` (`132d52976`, `fe8e78138`), verifica end-to-end aperta su v23+  
**Priorità:** P0  
**Area:** `internal/capabilities/scripts/finaljob/final_job_source.go`, `internal/capabilities/scripts/runner_phase_voiceover_metrics.go`  
**Correlati:** SG-03 (gruppi clip), SG-29 (epilogo v23), SG-33 (timeout audio)

## Problema ed evidenza verificata

Durante la sessione del 20 dicembre (`codex-session-01a29378-35e1-7f11-9e14-56f18d9c063b.md`) si sono presentati due difetti distinti sulla stessa proiezione dei post-segmenti:

1. **ID post-segmento duplicato (`clip-description-001`)** — job `job_1797783008981661092_29247790` (righe 42899–44745 della sessione):
   - La scena coda veniva aggiunta prima del render e poi aggiunta una seconda volta durante `AUDIO_COMPILE`.
   - `AUDIO_COMPILE` rifiutava due scene con lo stesso ID (`clip-description-001`), lasciando il job padre appeso al 70% fino all'annullamento manuale.
   - Commit correttivo locale: `132d52976` (`fix(script): make post-segment audio projection idempotent`).
2. **42 code clip finite *dopo* `epilogo-finale`** — job `job_1797784752006066261_b9b0f7f9` (v19, righe 51103–55864 della sessione):
   - `AUDIO_COMPILE` falliva perché la certificazione misurava un epilogo finale di **0 minuti** contro il budget richiesto di **10–15 minuti**.
   - L'output salvato mostrava le 42 code clip posizionate *dopo* `epilogo-finale`, benché appartenessero alle 42 scene precedenti.
   - Commit correttivo su `main`: `fe8e78138` (`fix(script): preserve post-segment order before epilogue`).

## Causa radice

La proiezione audio dei post-segmenti non era idempotente (poteva appendere due volte lo stesso `scene.ID`) e non preservava il vincolo ordinale «coda immediatamente dopo la scena padre, sempre prima di `epilogo-finale`». Quando una coda finiva dopo l'epilogo, il controllo editoriale che misura la durata dell'ultima sezione leggeva il segmento sbagliato (0 min) invece dell'epilogo vero.

In più, al fallimento di `AUDIO_COMPILE` il fan-out dei render video paralleli restava attivo e il job padre restava bloccato in `RUNNING` al 70%.

## Soluzione passo per passo

1. **Verificare la presenza di entrambi i commit nella build attiva** (non dare per scontato che `HEAD` coincida con il binario in esecuzione):
   - Eseguire `git merge-base --is-ancestor 132d52976 <runtime_sha>` e `git merge-base --is-ancestor fe8e78138 <runtime_sha>`.
   - Controllare `/ready` (campo `git_sha` / build identity) sul servizio attivo.
2. **Aggiungere invariante unica di proiezione prima di `AUDIO_COMPILE`**:
   - Verificare unicità assoluta di `segment.ID` su tutta la timeline proiettata: se un ID appare più di una volta, fallire subito con errore deterministico `DUPLICATE_TIMELINE_SEGMENT_ID` e cancellare il contesto dei render paralleli.
   - Verificare l'ordinamento: ogni `post-segment` deve avere indice immediatamente successivo alla scena padre e strettamente minore di qualsiasi scena epilogo finale.
3. **Verificare il contratto su `runner_phase_voiceover_metrics.go` e `final_job_source.go`**:
   - Controllare che eventuali modifiche locali nel worktree (`git diff`) non abbiano introdotto regressioni rispetto a `132d52976` e `fe8e78138`.
   - Confermare che la chiusura di `AUDIO_COMPILE` in errore cancelli il `renderCtx` del fan-out video così da non lasciare render orfani in `RUNNING` al 70%.
4. **Testare l'interazione con il budget editoriale e con `epilogo-finale`** (SG-29):
   - Assicurare che il fix di ordinamento (`fe8e78138`) venga validato insieme alla risoluzione del visual dell'epilogo finale (che non può dipendere da `nextCertifiedClipVisual` sull'ultima scena).

## Test da aggiungere / verificare

1. `final_job_audio_input_test.go`:
   - Chiamare due volte la proiezione con lo stesso post-segmento `clip-description-001` e verificare esattamente una sola occorrenza nella timeline risultante.
2. `final_job_audio_projection_test.go`:
   - Fixture con 42 scene + 42 post-segmenti + `epilogo-finale` da 12 min: verificare che ogni post-segmento segua la propria scena e che `epilogo-finale` resti **ultimo** con durata misurata 12 min.
3. Test di fallimento coordinato:
   - Indurre un errore in `AUDIO_COMPILE` mentre il fan-out video è attivo e verificare che `renderCtx` venga cancellato e che il job padre passi a stato terminale `FAILED` senza restare appeso al 70%.

## Criteri di chiusura

- [ ] Entrambi i commit `132d52976` e `fe8e78138` confermati antenati della revisione installata su runtime.
- [ ] Invariante esplicita su ID univoci + ordine pre-epilogo attiva e testata.
- [ ] Errore `AUDIO_COMPILE` propaga cancellazione ai render paralleli e chiude il job padre in stato terminale.
- [ ] Verifica end-to-end su un run completo (Villa Milano v23 recuperato o successivo) con `AUDIO_COMPILE=COMPLETED` e durata epilogo corretta.
