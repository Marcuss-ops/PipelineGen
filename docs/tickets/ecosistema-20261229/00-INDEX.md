# Ecosistema VeloxEditing · revisione 29 dicembre 2026

**Ambito:** solo repository presenti in questo workspace (`VeloxEditing`, `PipelineGen` = `refactored/`, `BrainRust`, `RenderingGen`, `Chronon3d`, `ChrononMotion3D`, `ChrononPlugin`, `ChrononTemplate`). **Non** include modifiche ai servizi Master 51/57 o allo storage 77: dove il difetto è fuori da questo workspace lo si dichiara esplicitamente e non si finge di averlo risolto.

**Metodo:** ogni ticket parte da file e funzioni verificati nel checkout locale `PipelineGen 15accc3d51`, `BrainRust 5f82597c4e`, `VeloxEditing 8cf5b15c7a`. Le righe sono indicative; il contratto è il comportamento delle funzioni citate. Nessun ticket viene chiuso senza test o evidenza runtime.

## Priorità e ticket aperti

| Ticket | Priorità | Problema locale | Esito richiesto |
|---|---|---|---|
| [P0-01](P0-01-prepare-receipt-contract.md) | P0 | Il client PipelineGen non deserializza la ricevuta autorevole del Master (`prepare_id`, `prepared_at`, `expires_at`, `envelope_sha256`) | Contratto PREPARE/FINALIZE completo lato client, TTL del Master usato al posto dei 10 minuti locali |
| [P0-02](P0-02-capability-canary-evidence.md) | P0 | Capability `video_source_certification.v1` e canary R41/R42/R43 | Catena di verifica locale e prove di consegna; il difetto di advertise resta fuori dal workspace |
| [P1-01](P1-01-lean-evidence.md) | P1 | LEAN-01…LEAN-09 | Per ogni remediation: file, test e misura di produzione richiesta |
| [P1-02](P1-02-sl-rj-residual.md) | P1 | SL-05/17/18/19/20/21 e RJ-01…RJ-12 | Distinguere codice già presente da certificazione mancante |
| [P2-01](P2-01-pipelinegen-duplicate-work.md) | P2 | #133–#146 PipelineGen | Eliminare lavoro duplicato prima di aggiungere worker |
| [P2-02](P2-02-renderer-cost.md) | P2 | RenderingGen #2–#7, Chronon3d #70–#74, BrainRust #1–#4 | Misurare e certificare le ottimizzazioni già implementate |

RJ-13…RJ-19 hanno già schede dedicate aggiornate il 29/12 in [`../jobs-20261228/`](../jobs-20261228/00-INDEX.md): la correzione repository è documentata, la prova runtime resta aperta.

## Ordine di esecuzione consigliato

1. **P0-01**: è l'unico disallineamento contrattuale dimostrabile leggendo il codice delle due parti. Senza ricevuta autorevole, qualunque benchmark successivo misura un percorso che può ancora scadere.
2. **P0-02**: verificare che la catena locale (preflight → capability → submit) sia chiusa prima di rilanciare R43.
3. **P1-01 / P1-02**: trasformare i fix già presenti in evidenze, non riscriverli.
4. **P2-01 / P2-02**: solo dopo che il percorso finale è certificato, eliminare ricodifiche e attese; misurare prima e dopo.

## Regole operative

- Nessun `--no-verify`, nessun bypass dei gate, nessun commit su rami diversi da `main`.
- Ogni modifica deve arrivare con un test che fallisce prima e passa dopo.
- Un ticket si chiude solo con: testa del codice + versione distribuita + esito runtime. Le prime due senza la terza producono al massimo lo stato `PARZIALE`.
