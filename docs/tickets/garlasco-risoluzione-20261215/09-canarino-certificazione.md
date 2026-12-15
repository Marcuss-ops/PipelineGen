# Canarino longform: Episodio 1

**Stato** — IN CORSO — il canary2-stock è stato giudicato non valido dall'utente; payload canary3-refined preparato ma non inviato: il preflight del server attivo rifiuta l'autorizzazione overlap del checkout aggiornato
**Priorità** — P0
**Collegati** — [01 · Intro multiclip](../garlasco-longform-20261214/01-intro-multiclip.md), [04 · Identità TTS](../garlasco-longform-20261214/04-voce-pitch-mix.md), [16 · Piano e criteri d'accettazione](../garlasco-longform-20261214/16-piano-di-lavoro-e-accettazione.md)

## Regola

Su richiesta dell'utente si procede un episodio alla volta e direttamente con il primo video completo. Gli altri nove payload e job restano fermi fino alla sua approvazione dell'Episodio 1.

## Revisione della baseline richiesta dall'utente (15 dicembre 2026)

L'utente ha precisato che i dieci episodi consegnati la sera precedente erano una baseline valida. Il canary2-stock non è un esempio da seguire: il suo risultato è stato rifiutato perché i clip originali non erano trattati correttamente, le didascalie non corrispondevano alla voce e il voiceover aveva pitch variabile. Il nuovo canarino riprende quindi la struttura e il trattamento dei dieci job precedenti e applica solo le tre correzioni richieste: più copertura di clip originali, epilogo più breve e pitch stabile.

Payload aggiornato: `ops/jobs/garlasco_serie10_20261214/payloads/garlasco-ep01-metodo-garofano-ris-canary3-refined.generate.json`.

- 32 scene clip con audio originale, 1.516 secondi (25:16); il vecchio Episodio 1 ne aveva 23 per 1.178 secondi (19:38).
- 19 segmenti narrati; epilogo ridotto da 1.810 a 1.663 parole, con obiettivo totale aggiornato a 2.149 parole.
- `force_refresh: true`, come nei job consegnati, per rigenerare i chunk TTS.
- Voce/pitch: normalizzazione post-TTS del median F0 a 163 Hz per `it-IT-GiuseppeMultilingualNeural`, con invalidazione della cache e copertura anche del fallback legacy. La compilazione dei package audio e voiceover è riuscita; la misura sui byte del nuovo canarino è ancora da eseguire.
- Il preflight live ha confermato tutti i 51 asset clip, ma rifiuta la policy `voiceover_with_ducked_clip` e richiede `voiceover_only`. Il payload segue tale vincolo live.
- Il preflight live rileva l'overlap atteso col precedente Episodio 1 (script 365, job `job_1797277822284139887_cebad6e2`). Il payload registra l'autorizzazione di remake richiesta dall'utente. Il runtime attivo (commit `8872fa722`) rifiuta però `script_overlap_authorization` come campo JSON sconosciuto: il preflight non passa e il job non è stato inviato.
- Il rilascio è bloccato dal worktree sporco e dal disallineamento checkout/runtime; non sostituire il binario live né aggirare il preflight. Dopo un rilascio attribuibile, ripetere il preflight e solo se `ok:true` inviare questo payload.

### Primo rilascio e stop su `cap-06`

Il commit `2245dfe7e` è stato compilato in worktree pulita e installato con identità binaria verificata; preflight live positivo. Il job `job_1797347366413557356_55d1c2ac` si è fermato in `GENERATING_VOICEOVERS` su `cap-06`: l'`audio_post` del taglio silenzi ha ricevuto un edit terminale 10.667 ms oltre la durata del file pitch-shiftato. Il percorso scriptgen ora non taglia silenzi: i timing parola richiesti restano legati ai byte sintetizzati, come già previsto dal fanout scene. Da rilanciare con un nuovo commit/binario e una nuova chiave idempotente.

## Payload storico canary2-stock (non valido; solo registro dell'incidente)

`ops/jobs/garlasco_serie10_20261214/payloads/garlasco-ep01-metodo-garofano-ris-canary2-stock.generate.json`

Questo payload è stato tentato prima della precisazione dell'utente del 15 dicembre. I criteri e gli esiti sottostanti documentano quel tentativo e non descrivono il payload canary3-refined corrente.

È derivato dal payload dell'Episodio 1; non ricostruisce da zero il workflow. Mantiene audio combinato, BGM esplicita, sottotitoli, sfondo e chromatic aberration. Le correzioni circoscritte sono: più audio clip originale, raccordi brevi, epilogo finale sostanziale da 10–15 minuti e `voiceover_only` per eliminare gli audio clip accidentali sotto le scene narrate. Le scene marcate `no_voiceover` sono fixed media protette dal compilatore e conservano l'audio originale.

| Criterio | Valore nel payload / prova | Stato |
| --- | --- | --- |
| Un solo episodio | Solo `canary2-stock`; gli altri nove restano fermi | Rispettato |
| Audio originale udibile | 32 placement `no_voiceover`, durata dichiarata totale 1.516 s = 25:16 | Preflight API `ok:true`; piano da verificare dopo ticket 12 |
| Epilogo unico | 1.810 parole; precedente TTS di 1.778 parole misurato a 11:51.2 | Stima 12:02; misurare nuovo artifact |
| Raccordi brevi | 18 raccordi, 22–32 parole | Presenti |
| Narratore uniforme | `it-IT-GiuseppeMultilingualNeural`, pitch `-12Hz`; fingerprint e SHA verificati dal codice | TTS reused 19/19; audio master e MP4 da verificare |
| Audio alternato | `voiceover_only` preserva i cutaway fixed `no_voiceover` | Job fallito in `COMPILING_AUDIO` su intro clip; fix nel ticket 12, retry richiesto |
| Ultime informazioni Garofano | Epilogo riporta la presentazione spontanea del 9 dicembre, la sua posizione e lo stato d'indagine con attribuzione | Nel testo, da controllare nel montato |
| Durata totale | Clip 25:16 + raccordi/epilogo e intro; visual stock ciclico sull'epilogo | Preflight `ok:true`; durata MP4 da misurare |

La durata dell'epilogo stimata dal conteggio parole è solo orientativa. La chiusura usa il tempo certificato dal TTS e quello dell'MP4. I precedenti `jobs.duration_ms` sono elapsed time di elaborazione, non durata del video.

## Procedura conclusiva

1. Completare la suite script/payloadcheck, il gate statico, `check-tickets.sh` e `git diff --check`.
2. Costruire il binario da commit pulito, verificare hash e versione, installarlo e attendere `/ready` con zero job attivi.
3. Eseguire il preflight del payload sul binario aggiornato; inviare **solo** questo job.
4. Salvare job ID, durata MP4, secondi di clip audio originali, raccordi, epilogo, ordine dei placement, fingerprint/voce/pitch/rate/SHA di ogni TTS, hash piano/master/video e link Drive.
5. Estrarre l'audio finale e confrontare gli artifact iniziale, centrale, finale e dell'epilogo. Verificare che l'MP4 usi gli stessi SHA sorgente previsti, che tutte le clip originali siano udibili e che non vi siano due narratori sovrapposti.

## Primo tentativo: errore di copertura visiva dell'epilogo

Il primo canarino (`job_1797325204796503654_5319358e`) ha completato la maggior parte dei render, poi è fallito in `RENDERING_VIDEO / LOCALIZED_RENDER_FAILED`: la scena `epilogo-finale` conteneva circa 1.810 parole, ma era associata alla sola clip `yt_jdr5-Qx479g_592_654_v1`, lunga 62 secondi. Il local render ha richiesto `source_out_ms=724000`, fuori dalla durata fisica della sorgente. Il problema non è il testo né la sintesi: è il binding della visuale.

### Correzione approvata

- [x] Usare la cartella stock Garlasco fornita dall'utente: `1af5FidEsOQyPiKvowEvfLdqaph0jOGhE`.
- [x] Conservare testo, voce, pitch e budget del canarino. Togliere il clip da 62 secondi dal solo segmento epilogo.
- [x] Legare `epilogo-finale` al folder pool in modalità `mixed`; il builder `appendExpandedStockPoolScene` cicla gli asset del pool in finestre distinte fino a coprire la durata TTS.
- [ ] Onboardare e certificare gli asset della cartella nel catalogo del progetto; il primo preflight ha rilevato 240 video ma zero asset certificati.
- [ ] Ripetere il preflight API; nessun invio finché l'asset pool non risulta risolto/certificato.
- [ ] Rilanciare solo Ep.01 con nuova chiave idempotente.
- [ ] Verificare che il piano finale mostri stock placements per l'intera durata dell'epilogo e che il render completi senza richiedere una finestra oltre la sorgente.
- [ ] Misurare durata clip audio originali, TTS dell'epilogo, durata MP4 e profilo vocale/byte e aggiornare questo ticket.

## Secondo tentativo: stock pronto, proiezione audio stale

Il payload `canary2-stock` usa una cartella isolata contenente una copia indicizzata e assembly-ready di un file dalla cartella Drive indicata dall'utente. Il preflight è passato (`ok:true`, zero errori) e tutte le 50 scene, incluso l'epilogo stock, sono state renderizzate. Il job `job_1797328215886705538_a64217ad` è poi fallito in `COMPILING_AUDIO` con `scene intro-clip-01 clip audio asset is missing`.

La causa è `FinalJobAudioInput` che conservava una proiezione `ResolvedScenes` precedente alle modifiche dei path audio. La correzione di invalidazione è implementata e il test unitario mirato è verde nel [ticket 12](12-proiezione-audio-finaljob-obsoleta.md). Restano build/install, un nuovo preflight e retry del solo Ep.01 con nuova chiave.

Il primo errore è una regressione del payload di canarino, non una ragione per interrompere la produzione: il visual stock a pool è il percorso supportato per coprire narrazione lunga; l'onboarding è il requisito operativo del pool.
6. Consegnare all'utente per ascolto e approvazione. Non avviare gli altri nove finché non conferma.

## Prova di chiusura

Job dell'Episodio 1 consegnato e verificato su durata e audio effettivi, con manifest e hash conservati; approvazione dell'utente ricevuta. Solo allora la coda degli altri episodi potrà essere pianificata.

## Limiti ancora aperti

- Questo longform non simula un errore del bridge: se manca un artifact, applicare il ticket 06 e riprovare lo stesso contenuto.
- Non riutilizza apposta la stessa clip con finestre diverse; la chiusura strutturale del ticket 04 resta dipendente dal suo test mirato.
- L'intro contiene cinque segmenti fixed distinti con durate variabili, ma non sostituisce il test d'integrazione della forma top-level `intro.clip_ids`.

## Esito verifica repository (15 dicembre 2026)

- Il payload canary2-stock ha superato il preflight API e ha completato 50/50 render; il job non ha raggiunto l'handoff a causa del difetto audio descritto.
- Il test mirato del fix `FinalJobAudioInput` è verde. Build/install del binario aggiornato, retry, misure del file e ascolto restano da fare; nessun altro episodio va inviato prima dell'approvazione.
