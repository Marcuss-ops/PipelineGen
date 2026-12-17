# Audit longform — 2026-12-17

**Stato:** 13 ticket aperti (11 su PipelineGen, 1 su VeloxEditiingg, 1 su BrainRust). Nessuna correzione di codice o prova di produzione eseguita da questo audit. I workaround riportati nei log non costituiscono chiusura. Riferimento del codice PipelineGen consultato: `23f79ab61923169d16cc9e6407767527cee9fc02` (ricerca sul branch di default); il runtime va verificato separatamente.

## Ticket e sequenza di attuazione

| Ticket | Priorità | Owner | Dipendenze |
|---|---|---|---|
| [121 — TTS e copertura](121-tts-coverage.md) | P0 | PipelineGen | 124, 129 |
| [122 — Provenienza clip](122-clip-scope.md) | P0 | PipelineGen | 126, #115 |
| [123 — Audio originale](123-original-audio.md) | P0 | PipelineGen | 133 |
| [124 — Frame grid](124-frame-grid.md) | P0 | PipelineGen | 132, 133 |
| [125 — Tracce testo](125-text-tracks.md) | P1 | PipelineGen | 122 |
| [126 — Stock scope](126-stock-scope.md) | P0 | PipelineGen | 122 |
| [127 — Preflight remoto](127-remote-preflight.md) | P1 | PipelineGen | 132, #114 |
| [128 — Ledger batch](128-batch-ledger.md) | P1 | PipelineGen | 127, 130 |
| [129 — Budget editoriale](129-editorial-budget.md) | P1 | PipelineGen | 121, 123, 124 |
| [130 — Overlap e retry](130-overlap-retry.md) | P1 | PipelineGen | 128 |
| [131 — Preview effetti](131-effects-preview.md) | P1 | PipelineGen | #119; renderer solo se percorso coinvolto |
| [VeloxEditiingg #47 — Master/worker](132-master-worker-contract.md) | P0 | VeloxEditiingg | 124, 127 |
| [BrainRust #2 — Media executor](133-rust-media-contract.md) | P1 | BrainRust | 123, 124 |

1. Mettere in sicurezza selezione e stock (122/126); fixture negative con manifest di provenienza.
2. Certificare media facts audio/video e frame grid (123/124/132/133). Verificare quale executor è realmente usato; evitare implementazioni parallele.
3. Chiudere contratto TTS e budget (121/129), dependency closure testuale (125) e test negativi pre-render. Non aumentare tolleranze alla cieca.
4. Rendere robusti error classification, resume, ledger, overlap e idempotenza (127/128/130).
5. Preview breve approvata (131), poi un solo canarino end-to-end con plan hash, revisioni, frame count, durata e consegna Drive; soltanto dopo autorizzare il batch.
6. Replay dei payload incidentali e proof bundle per ogni ticket: commit, comandi, output, asset/placement fingerprint e risultato finale. `QUEUED`, `RUNNING` e preflight positivo non equivalgono a consegna.

## Repository: ricognizione e confini

Sono visibili 23 repository. Il primo passaggio ha tentato la lettura del README di tutti; 17 leggibili e 6 assenti/non accessibili a quel path. L'audit codice mirato è stato eseguito soprattutto su PipelineGen; non è una scansione completa di tutti i sorgenti.

| Repository | Esito |
|---|---|
| PipelineGen | README, ricerca codice, guardie TTS, ticket storici e issue aperte esaminati. Owner principale. |
| VeloxEditiingg | README, confini Master/RemoteCodex, issue aperte. Ticket #47, prova integrazione. |
| BrainRust | README e issue aperte. Ticket #2; verificare se media executor coinvolto. |
| RenderingGen | README e contratti overlay letti. Nessun bug indipendente attribuito dai log; verificare solo eventuali plan effettivamente transitati. |
| Chronon3d | README e CURRENT_STATUS, issue aperte. Motore rasterizzazione: verificare parity quando coinvolto. Nessuna nuova regressione localizzata. |
| VeloxEditing (privato) | Visibile, README root e refactored/README.md non leggibili via API; non assumere identità con PipelineGen. |
| VeloxFrontend | README/package.json non trovati; codice UI non verificato. |
| transcriber | README/pyproject.toml non trovati; non dimostrato uso di questo repo per ASR. |
| RuStream | README: media processing Rust; non dimostrato percorso runtime coinvolto. |
| InstaeditLogin | README: OAuth e social delivery; non attribuire errori Drive senza evidenza. |
| My-Video-Tool-Youtube- | README minimale uploader; nessuna prova di coinvolgimento. |
| browser-data-scraper | README: ingest/scraping; nessuna prova di coinvolgimento nell'incidente. |
| ChrononMotion3d | README: rigging/motion; nessuna prova di coinvolgimento. |
| ChrononTemplate | README: preset/composizione; nessuna prova di coinvolgimento. |
| ChrononPlugin | README: plugin specializzati; nessuna prova di coinvolgimento. |
| TimelineFork | README: editor timeline separato; nessuna prova di coinvolgimento. |
| Heyavatar | README: avatar engine; nessuna prova di coinvolgimento. |
| Comicsss | README: PDF/comic analysis; fuori perimetro incidente. |
| Courser | README: corsi digitali; fuori perimetro incidente. |
| courserpierone | README: corsi digitali; fuori perimetro incidente. |
| AppHone | README 404; non verificato. |
| GoogleAccounting (privato) | README 404; non verificato. |
| VeloxFinal | GitHub segnala repository vuoto. |

## Riferimenti esistenti

- [Garlasco longform 14/12](../garlasco-longform-20261214/00-INDEX.md): preflight/runtime, lingua, retry, drain e delivery.
- [Risoluzione 15/12](../garlasco-risoluzione-20261215/00-INDEX.md): budget, audio, placement, stock, overlap e canarino.
- [Audit strutturale 09/12](../audit-2026-12-09-strutturale/00-INDEX.md): frame alignment, staging, lease e recovery.
- [Effetti e plate 13/12](../effects-subs-plate-20261213/00-INDEX.md): fingerprint, unità native e warning.
- Issue già aperte PipelineGen [#114](https://github.com/Marcuss-ops/PipelineGen/issues/114), [#115](https://github.com/Marcuss-ops/PipelineGen/issues/115), [#119](https://github.com/Marcuss-ops/PipelineGen/issues/119).

Non duplicare il codice già presente; usare questi ticket come regressioni/certificazioni complementari. I problemi delle repository non correlate non sono stati inventati né dichiarati assenti.
