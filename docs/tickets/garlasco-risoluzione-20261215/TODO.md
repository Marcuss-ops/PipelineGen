# TODO operativo — Episodio 1 Garlasco

Aggiornare questa checklist subito dopo ogni passaggio. È la fonte di stato per il lavoro canarino; gli altri nove video restano fermi fino all'approvazione dell'utente.

## Revisione richiesta dall'utente: usare i dieci job già consegnati come baseline

- [x] Confrontare il vecchio payload Ep.01 con il canarino esteso: da 23 scene clip / 19:38 a 32 / 25:16.
- [x] Preparare `canary3-refined` mantenendo i trattamenti dei job precedenti, con epilogo ridotto da 1.810 a 1.663 parole e 2.149 parole totali.
- [x] Impostare `force_refresh: true` e registrare l'autorizzazione auditabile per il remake dello script già consegnato.
- [x] Implementare normalizzazione post-TTS del median F0 a 163 Hz per la voce italiana Giuseppe; aggiornare fingerprint e coprire worker persistente e fallback legacy.
- [x] Compilare i package audio, voiceover e renderunits; compilare il server in `/tmp/pipelinegen-garlasco-canary3` senza installarlo o riavviare il servizio; `git diff --check` pulito.
- [x] Eseguire il preflight API read-only: gli asset risultano tutti risolti; la policy richiede `voiceover_only`; il runtime attivo rifiuta `script_overlap_authorization` perché non ha il contratto del checkout corrente.
- [x] Rilasciare il commit `2245dfe7e`, ottenere preflight `ok:true` e avviare il solo canarino: `job_1797347366413557356_55d1c2ac` si è fermato su `cap-06` in `audio_post` perché il taglio silenzio superava la durata probata di 10.667 ms.
- [x] Correggere la causa nel percorso scriptgen: mantenere l'audio TTS senza taglio silenzi, coerente col contratto dei timing parola e con il fanout scene già esistente.
- [x] Rilevare e correggere nel tentativo la incompatibilità del merger chunk MP3 con l'output M4A del normalizzatore; la normalizzazione mantiene ora MP3 e usa fingerprint v2. Il tentativo `job_1797347694923962415_ef1411ed` è stato annullato dopo il merge fallito.
- [ ] Rilasciare il checkout aggiornato con il workflow attribuibile e pulito; poi ripetere il preflight fino a `ok: true`.
- [ ] Ricostruire/installare il binario dal commit correttivo, ripetere il preflight e inviare Ep.01 con una nuova chiave; verificare video, clip audio, epilogo e F0 sui byte.

## Diagnosi e preparazione

- [x] Leggere lo schema payload e il workflow standard di generazione.
- [x] Verificare il fallimento del primo canarino: epilogo da 1.810 parole legato a una sorgente di 62 secondi.
- [x] Controllare la cartella Drive fornita: 240 video, 24 assembly-ready, 216 fuori profilo.
- [x] Evitare la normalizzazione in place degli originali.
- [x] Creare una cartella canarino separata e copiare un file già assembly-ready dalla cartella utente.
- [x] Indicizzare la copia nel media registry PostgreSQL canonicale, senza stampare il DSN.
- [x] Correggere `onboard-folder` perché ricolleghi il dispatcher al canonical `AssetCommitter` e fallisca subito se il media DB non è configurato.
- [x] Preparare il payload canary2-stock con 32 placement originali (25:16 dichiarati), raccordi brevi, un epilogo verbatim da 1.810 parole e visual stock ciclico solo sull'epilogo.
- [x] Verificare il preflight API: `ok:true`, zero errori.
- [x] Inviare solo Ep.01 con chiave idempotente nuova.
- [x] Registrare il fallimento dopo 50/50 render scene: `intro-clip-01 clip audio asset is missing` in `COMPILING_AUDIO`.

## Fix e ricertificazione

- [x] Diagnosticare la proiezione `ResolvedScenes` stale in `FinalJobAudioInput`.
- [x] Invalidare `ResolvedScenes` quando il final-job audio input riscrive `Scenes`.
- [x] Aggiungere il test `TestFinalJobAudioInputDropsStaleResolvedSceneProjection`.
- [x] Eseguire il test mirato del package finaljob: verde.
- [x] Eseguire test mirati di compilazione audio per una scena fixed `original_clip` dopo materializzazione clip audio.
- [x] Eseguire l'intera suite dei package `scripts/...`, preflight, localization, kernel script, SQLite scripts e onboarding admin.
- [x] Eseguire `check-tickets.sh`, `git diff --check` e il controllo di formattazione Go.
- [x] Chiudere `verify-fast`: il finding era il valore letterale dell'header `Idempotency-Key` in uno script operativo, non una credenziale; aggiunta allowlist ancorata al solo valore, lasciando attive tutte le regole.
- [x] Costruire i binari aggiornati da questo checkout: `pipelinegen`, `worker`, `velox`, `admin` ricompilati con sostituzione atomica (15 dic 10:58), **non avviati/installati/riavviati**.
- [x] Eseguire `check-tickets.sh` (34 file OK), `git diff --check` e `gofmt -l` sui file Go toccati: verdi.
- [ ] Drenare i job, installare/riavviare il binario e attendere `/ready` verde con revisione attesa.
- [ ] Ripetere preflight del payload canary2-stock sul binario installato.
- [ ] Rilanciare esclusivamente Ep.01 con nuova idempotency key e attendere consegna.

## Verifica del canarino consegnato

- [ ] Salvare job ID, run ID, log, piano finale, manifest e hash di tutti gli artifact.
- [ ] Verificare che l'intro e i placement marcati `no_voiceover` abbiano asset audio nel piano e siano udibili.
- [ ] Verificare che il narratore TTS sia unicamente Giuseppe -12Hz sui byte di ogni chunk, master e traccia estratta dall'MP4.
- [ ] Misurare audio originale clip: obiettivo circa 25–30 minuti.
- [ ] Misurare TTS epilogo: obiettivo circa 10–15 minuti; confermare che la traccia stock lo copra a ciclo.
- [ ] Misurare durata totale e controllare l'avviso sottotitoli nelle scene stock; decidere se è accettabile prima dell'approvazione.
- [ ] Consegnare il link Drive all'utente e raccogliere approvazione esplicita del canarino.
- [ ] Solo dopo l'approvazione, preparare/inviare gli altri nove episodi uno per volta con pool e profilo verificati.

## Stato attuale

**Ultimo completamento:** ticket 13/14 implementati e testati in locale; test mirati, `go vet ./...`, `go build ./...` e suite migrazioni in locale verdi; documentazione schema aggiornata; `check-tickets.sh` 34 file OK, `git diff --check` e `gofmt -l` verdi; binari `pipelinegen/worker/velox/admin` ricompilati 15 dic 10:58 senza avvio. Worktree sporco (121 voci), nessun commit.  
**Prossimo passo:** gate documentazione/formato, rebuild dei binari in `bin/` senza avvio, poi — solo con zero job attivi e approvazione — deploy/migrazioni e preflight canary Ep.01. Ticket 09 e canary live restano aperti/bloccati.
