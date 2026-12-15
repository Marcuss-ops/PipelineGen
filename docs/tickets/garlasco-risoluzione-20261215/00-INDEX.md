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
| 10 | [Copertura visiva stock dell'epilogo](10-copertura-stock-epilogo.md) | Epilogo TTS più lungo della singola clip visiva; local render supera la durata sorgente | P0 | Canarino Ep.01 |
| 11 | [Onboarding stock e AssetCommitter canonicale](11-onboarding-stock-canonical-registry.md) | CLI admin disabilitava media PostgreSQL e `onboard-folder` non ricollegava il dispatcher | P1 | 10 |
| 12 | [Proiezione audio obsoleta nel final job](12-proiezione-audio-finaljob-obsoleta.md) | Il canarino fallisce in `COMPILING_AUDIO` senza path audio per la clip intro | P0 | 03, 09 |
| 13 | [Autorizzazione `allow_script_overlap`](13-autorizzazione-allow-script-overlap.md) | Override senza operatore, motivo o riferimento; nessuna prova auditabile | P1 | 07, 14 |
| 14 | [Revisione editoriale e identità del retry](14-revisione-editoriale-e-identita-retry.md) | `episode_id` solo nello script ledger; job/run/idempotenza e revisione non distinti | P1 | 07, 13, 08 |

## Ordine di esecuzione

1. Completare i fix già dimostrati dal canarino: invalidazione di `ResolvedScenes` nel final job (12) e canonical `AssetCommitter` per l'onboarding (11).
   - Per i residui del ticket 07: chiudere autorizzazione `allow_script_overlap` (13) e propagazione revisione/identità a job/run/idempotenza (14).
2. Eseguire test mirati e static check per 11/12; verificare build/install/revisione del binario e `/ready`.
3. Rilanciare solo Ep.01, con stock canarino curato, 25–30 minuti di clip originali e epilogo da 10–15 minuti; raccogliere piano, durata, hash e manifest.
4. Estrarre e ascoltare il master e l'MP4, verificando il profilo TTS sui byte effettivi (01/08) e l'alternanza audio (03).
5. Chiudere i ticket che il canarino certifica. Non inviare né modificare gli altri nove payload fino all'approvazione dell'utente.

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
| 09 Canary | Payload stock2 pronto; preflight positivo; job fallito in `COMPILING_AUDIO` prima della correzione del ticket 12 | Test/build/install del codice aggiornato, retry Ep.01 e verifica audiovisiva |
| 10 Copertura stock | Sotto-pool di un file certificato, preflight positivo e render 50/50; originale immutato | Retry dopo ticket 12; misurare continuità del piano stock e sottotitoli |
| 11 Onboarding stock | Dispatcher canonicale collegato nel codice; indicizzazione del file canarino riuscita via `ingest-stock-folder` con media PostgreSQL abilitato | Build e verifica mirata del comando `onboard-folder` |
| 12 Proiezione audio | `FinalJobAudioInput` invalida `ResolvedScenes`; test mirato verde | Test di regressione audio, binario aggiornato e canarino Ep.01 riuscito |
| 13 Autorizzazione overlap | Implementato e testato in locale; canary 2/3 corretti con autorizzazione esplicita | Preflight/canary live con binario installato; correzione payload storici senza autorizzazione prima di ogni invio |
| 14 Revisione/retry | Implementato e testato in locale: revisione, run/job/script, chiave derivata, riconciliazione con prova run | Deploy approvato con migrazioni 312/313, verifica reale episodio 03 e canary (ticket 09) |

## Registro lavoro

| Data UTC | Lavoro | Stato |
| --- | --- | --- |
| 2026-12-15 | Riuso/checkpoint TTS: fingerprint canonico, run ID e SHA-256 propagati e validati | Implementato; test mirati verdi |
| 2026-12-15 | Identità del master audio: fingerprint e SHA inclusi negli eventi del piano; il final job verifica piano, riferimento e byte | Implementato; test di regressione verdi; prova runtime nel canarino |
| 2026-12-15 | Guardia budget editoriale: massimo 45 parole per raccordo, almeno 25 min di clip, epilogo stimato 1.500–2.300 parole | Implementata; test unitari e preflight canarino da ripetere sul binario aggiornato |
| 2026-12-15 | Payload canarino solo Ep.01: 32 placement originali, 25:16 di audio clip dichiarato, epilogo 1.810 parole, preflight API `ok:true` | Primo invio fallito al render: epilogo legato a clip da 62 s. Retry in corso con stock pool Garlasco dopo onboarding |
| 2026-12-15 | Stock canarino isolato | Copiato e indicizzato un file assembly-ready in una cartella Drive dedicata; originali non modificati; API preflight `ok:true` |
| 2026-12-15 | Job canarino stock2 | Fallito dopo 50/50 render scene in `COMPILING_AUDIO`: intro clip asset assente nel piano |
| 2026-12-15 | Fix proiezione audio stale e ticket 12 | Applicati; test unitario mirato verde; build/install e nuovo job in sospeso |

Durata parole/velocità è una stima per l'epilogo; la prova finale usa la durata dell'artifact TTS e l'MP4 misurati. I precedenti `jobs.duration_ms` sono durate di esecuzione del job e non vanno usati come durata video.
