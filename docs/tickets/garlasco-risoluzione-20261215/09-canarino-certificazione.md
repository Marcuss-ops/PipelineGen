# Canarino longform: Episodio 1

**Stato** — IN CORSO — payload pronto e preflight API superato; binario aggiornato/job/valutazione audiovisiva ancora da completare
**Priorità** — P0
**Collegati** — [01 · Intro multiclip](../garlasco-longform-20261214/01-intro-multiclip.md), [04 · Identità TTS](../garlasco-longform-20261214/04-voce-pitch-mix.md), [16 · Piano e criteri d'accettazione](../garlasco-longform-20261214/16-piano-di-lavoro-e-accettazione.md)

## Regola

Su richiesta dell'utente si procede un episodio alla volta e direttamente con il primo video completo. Gli altri nove payload e job restano fermi fino alla sua approvazione dell'Episodio 1.

## Payload

`ops/jobs/garlasco_serie10_20261214/payloads/garlasco-ep01-metodo-garofano-ris-canary1.generate.json`

È derivato dal payload dell'Episodio 1; non ricostruisce da zero il workflow. Mantiene audio combinato, BGM esplicita, sottotitoli, sfondo e chromatic aberration. Le correzioni circoscritte sono: più audio clip originale, raccordi brevi, epilogo finale sostanziale da 10–15 minuti e `voiceover_only` per eliminare gli audio clip accidentali sotto le scene narrate. Le scene marcate `no_voiceover` sono fixed media protette dal compilatore e conservano l'audio originale.

| Criterio | Valore nel payload / prova | Stato |
| --- | --- | --- |
| Un solo episodio | Solo `canary1`; nessun payload degli altri nove modificato o inviato | Rispettato |
| Audio originale udibile | 32 placement `no_voiceover`, durata dichiarata totale 1.516 s = 25:16 | Preflight API `ok:true`; da misurare nel piano e ascoltare nell'MP4 |
| Epilogo unico | 1.810 parole; precedente TTS di 1.778 parole misurato a 11:51.2 | Stima 12:02; misurare nuovo artifact |
| Raccordi brevi | 18 raccordi, 22–32 parole | Presenti |
| Narratore uniforme | `it-IT-GiuseppeMultilingualNeural`, pitch `-12Hz`; fingerprint e SHA verificati dal codice | Test unitari verdi; ascolto e confronto byte muxati ancora da fare |
| Audio alternato | `voiceover_only` rimuove clip audio non protetti; i cutaway fixed `no_voiceover` restano originali | Policy testata; preflight passato; prova sul file da fare |
| Ultime informazioni Garofano | Epilogo riporta la presentazione spontanea del 9 dicembre, la sua posizione e lo stato d'indagine con attribuzione | Nel testo, da controllare nel montato |
| Durata totale | Vincolo 35–50 min; clip 25:16 + raccordi/epilogo e intro | Preflight API `ok:true`; durata MP4 da misurare |

La durata dell'epilogo stimata dal conteggio parole è solo orientativa. La chiusura usa il tempo certificato dal TTS e quello dell'MP4. I precedenti `jobs.duration_ms` sono elapsed time di elaborazione, non durata del video.

## Procedura conclusiva

1. Completare la suite script/payloadcheck, il gate statico, `check-tickets.sh` e `git diff --check`.
2. Costruire il binario da commit pulito, verificare hash e versione, installarlo e attendere `/ready` con zero job attivi.
3. Eseguire il preflight del payload sul binario aggiornato; inviare **solo** questo job.
4. Salvare job ID, durata MP4, secondi di clip audio originali, raccordi, epilogo, ordine dei placement, fingerprint/voce/pitch/rate/SHA di ogni TTS, hash piano/master/video e link Drive.
5. Estrarre l'audio finale e confrontare gli artifact iniziale, centrale, finale e dell'epilogo. Verificare che l'MP4 usi gli stessi SHA sorgente previsti, che tutte le clip originali siano udibili e che non vi siano due narratori sovrapposti.
6. Consegnare all'utente per ascolto e approvazione. Non avviare gli altri nove finché non conferma.

## Prova di chiusura

Job dell'Episodio 1 consegnato e verificato su durata e audio effettivi, con manifest e hash conservati; approvazione dell'utente ricevuta. Solo allora la coda degli altri episodi potrà essere pianificata.

## Limiti ancora aperti

- Questo longform non simula un errore del bridge: se manca un artifact, applicare il ticket 06 e riprovare lo stesso contenuto.
- Non riutilizza apposta la stessa clip con finestre diverse; la chiusura strutturale del ticket 04 resta dipendente dal suo test mirato.
- L'intro contiene cinque segmenti fixed distinti con durate variabili, ma non sostituisce il test d'integrazione della forma top-level `intro.clip_ids`.
