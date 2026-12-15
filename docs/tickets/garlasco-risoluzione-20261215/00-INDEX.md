# Risoluzione completa dei problemi Garlasco — 15 dicembre 2026

Questa raccolta contiene un ticket per ogni problema emerso dalla revisione del 15 dicembre 2026 sui longform Garlasco. Ogni ticket spiega il sintomo, la correzione e la prova di chiusura. I ticket sono aggiornati insieme al codice e al payload canarino; l'esecuzione è limitata all'Episodio 1 finché l'utente non approva il risultato.

Riferimenti primari:
- Ticket della serie: [`../garlasco-longform-20261214/00-INDEX.md`](../garlasco-longform-20261214/00-INDEX.md)
- Schema payload: [`../../operations/script-generate-payload-schema.md`](../../operations/script-generate-payload-schema.md)

## Mappa dei problemi

| # | Ticket | Problema | Priorità | Ticket collegati |
| --- | --- | --- | --- | --- |
| 01 | [Voce e pitch certificati sui byte finali](01-voce-pitch-certificazione-byte.md) | Il narratore cambia pitch; i log TTS non provano i byte usati | P0 | 04, 11, 17 della serie |
| 02 | [Budget editoriale, clip ed epilogo](02-budget-editoriale-e-outro.md) | Epilogo 1.800–3.250 parole; poche clip; durata colmata dall'epilogo | P0 | 03 della serie |
| 03 | [Mix audio e alternanza narratore/clip](03-mix-audio-e-alternanza.md) | Sovrapposizione fra narratore e parlato originale | P0 | 02, 16 della serie |
| 04 | [Identità di placement e artifact di render](04-identita-placement-e-render.md) | Stessa clip con finestre diverse associata a un artifact unico | P0 | 01, 02 della serie |
| 05 | [Frame mancanti in coda al final job](05-frame-mancanti-coda.md) | 2–3 frame mancanti; tentazione di alzare la tolleranza | P0 | 09 della serie |
| 06 | [Recupero degli asset mancanti sul bridge remoto](06-recupero-asset-remoto.md) | `asset not found` e sostituzione delle clip | P0 | 15 della serie |
| 07 | [Retry tecnico, identità dell'episodio e overlap](07-retry-tecnico-e-overlap.md) | Retry bloccato dall'overlap; copione riscritto inutilmente | P1 | 10 della serie |
| 08 | [Invalidazione selettiva invece di `force_refresh` globale](08-invalidazione-selettiva-cache.md) | `force_refresh` rigenera TTS, clip e render non dipendenti | P1 | 11 della serie |
| 09 | [Canarino di certificazione e primo longform](09-canarino-certificazione.md) | Nessun video va prodotto prima della certificazione | P0 | 01, 04, 16 della serie |

## Ordine di esecuzione

1. Codice: associare fingerprint e SHA dei byte TTS al piano/cache master e rifiutare riferimenti di checkpoint non verificati (01/08).
2. Applicare il budget chiesto dall'utente: clip originali udibili per circa 25–30 minuti, raccordi da massimo 45 parole, epilogo misurato da 10–15 minuti (02).
3. Usare `voiceover_only` per la voce singola, preservando le scene fisse esplicitamente marcate `no_voiceover` (03).
4. Compilare, installare e verificare il nuovo binario da una revisione pulita; inviare un solo Episodio 1 e raccogliere misure/hash dell'MP4 finale (09).
5. Risolvere gli altri ticket quando il canarino produce la relativa evidenza; non inviare né modificare gli altri nove payload fino all'approvazione dell'utente.

## Regole comuni

- Non introdurre nuovi servizi, cache o scheduler.
- Non dichiarare corretta la voce perché i log riportano `Giuseppe -12Hz`. Servono fingerprint, SHA-256 e ascolto.
- Non aumentare le tolleranze senza misurare la causa.
- Non usare `force_refresh: true` globale per riparare un profilo vocale.
- Non sostituire clip per aggirare un asset mancante o una collisione di identità.
- Non rigenerare i dieci longform prima del canarino.

## Stato delle verifiche

| Ticket | Stato corrente | Cosa resta per chiuderlo |
| --- | --- | --- |
| 01 Voce/pitch | Parziale; fingerprint/SHA arrivano al piano/master e resume valida il checkpoint | Manifest e misura/ascolto degli artifact grezzo, post-processato, master e MP4 del canarino |
| 02 Budget | Implementato e testato; canarino dichiara 25:16 di clip originali e un outro da 1.810 parole | Verificare sul piano e sull'MP4 i 25–30 min clip e i 10–15 min outro reali |
| 03 Mix | Guardie di separazione layer implementate e testate | Verificare nel piano e all'ascolto che le clip protette siano udibili senza doppia voce |
| 04 Placement/render | Identità per finestra e placement, lookup esatto e test; fixture fixed-media corretta | Certificazione end-to-end del riuso sorgente con finestre diverse |
| 05 Coda frame | Diagnostica estesa e fixture di regressione | Riprodurre/riparare con una telemetria live del final job |
| 06 Asset bridge | Documentazione del recupero e test oggetto locale ripubblicabile | Recupero live dei due artifact storici, se ancora riproducibile |
| 07 Retry/overlap | Controllo stesso progetto corretto; test del pacchetto script verde | Verifica retry reale del medesimo episodio con testo invariato e riconciliazione legacy |
| 08 Cache selettiva | Fingerprint profilo TTS e hash piano/master implementati | Misurare hit/miss e invalidazione non globale sul canarino |
| 09 Canary | Payload pronto, preflight già positivo; suite e static check verdi | Commit/build/install; attendere drain runtime, preflight sul nuovo binario, inviare e verificare solo Ep.01 |

## Registro lavoro

| Data UTC | Lavoro | Stato |
| --- | --- | --- |
| 2026-12-15 | Riuso/checkpoint TTS: fingerprint canonico, run ID e SHA-256 propagati e validati | Implementato; test mirati verdi |
| 2026-12-15 | Identità del master audio: fingerprint e SHA inclusi negli eventi del piano; il final job verifica piano, riferimento e byte | Implementato; test di regressione verdi; prova runtime nel canarino |
| 2026-12-15 | Guardia budget editoriale: massimo 45 parole per raccordo, almeno 25 min di clip, epilogo stimato 1.500–2.300 parole | Implementata; test unitari e preflight canarino da ripetere sul binario aggiornato |
| 2026-12-15 | Payload canarino solo Ep.01: 32 placement originali, 25:16 di audio clip dichiarato, epilogo 1.810 parole, preflight API `ok:true` | Preparato; non ancora inviato |
| 2026-12-15 | Installazione binario e job canarino | In attesa dei gate finali e di zero job attivi |

Durata parole/velocità è una stima per l'epilogo; la prova finale usa la durata dell'artifact TTS e l'MP4 misurati. I precedenti `jobs.duration_ms` sono durate di esecuzione del job e non vanno usati come durata video.
