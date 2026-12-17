# Garlasco — ricerca YouTube e batch clip 2026-12-17

**Data:** 2026-12-17
**Job dir:** [`ops/jobs/garlasco_youtube_new_20261217/`](../../../ops/jobs/garlasco_youtube_new_20261217/README.md)
I singoli ticket contengono evidenza, stato e criteri di verifica.

Esito del batch: 10 video nuovi (ricerca YouTube `garlasco`, assenti dal
catalogo), 82 segmenti (tutti <= 14 s, trattamento copyright richiesto nei payload), 10/10 job
`SUCCEEDED`, verifica `TOTAL jobs 10/10 segments=82 issues=0`.

La revisione dei tool ha riprodotto altri due falsi positivi con fixture
locali. **Tutti i 10 ticket sono chiusi il 2026-12-17** (commit
`90890c8cf`; BrainRust `8d8895b6b`): vedi le sezioni "Chiusura" nei singoli
ticket, i report in `ops/jobs/garlasco_youtube_new_20261217/` e il runbook
aggiornato (`docs/operations/media-clip-discovery-and-review.md` §0/§2c/§5).
La verifica storica resta verde di consegna; la ricevuta copyright è
`indeterminate` sui 78+4 asset legacy e verificata su un nuovo job staging.

## Ticket

- [01 — P1 — Trascrizioni: il server restituisce la traccia inglese per video italiani e ignora `language=it`](01-P1-trascrizioni-server-traccia-inglese.md)
- [02 — P1 — `clips_payload_builder` con `max_clip: 14` lascia passare segmenti da 15 s](02-P1-builder-max-clip-14-lascia-15s.md)
- [03 — P2 — `validate-clips-destination.sh` dà falso negativo sulle cartelle `Clips/Saggezza/Garlasco`](03-P2-validate-destination-falso-negativo-garlasco.md)
- [04 — P2 — `velox clips inspect-folder 1N-Y9…` restituisce `total: 0` nonostante i clip esistano](04-P2-inspect-folder-total-zero.md)
- [05 — P1 — Metadati: `speakers` contiene `Marco Travaglio` hardcoded su tutti i 10 video (82 clip)](05-P1-speakers-marco-travaglio-hardcoded.md)
- [06 — P2 — Copyright transform senza prova per asset e senza controllo in `clips_verify`](06-P2-copyright-transform-non-tracciato.md)
- [07 — P3 — `clips_wait.py` non emette progresso live se stdout è rediretto su file](07-P3-clips-wait-buffering-log.md)
- [08 — P3 — Manca uno strumento canonico per la ricerca YouTube testuale (solo discovery per canale)](08-P3-manca-ricerca-youtube-testuale.md)
- [09 — P2 — `clips_wait --resume` può restituire codice 0 dopo un batch fallito](09-P2-clips-wait-resume-falso-verde.md)
- [10 — P2 — `clips_verify` può dare verde con intervalli diversi dal payload](10-P2-clips-verify-segmenti-sbagliati.md)

## Ordine operativo

- Per gli 82 asset consegnati, verificare prima l'identità dei singoli
  intervalli (10), poi applicare e verificare la riparazione metadata (05).
- Prima del prossimo batch, chiudere le regressioni su lingua delle
  trascrizioni (01), limiti del builder (02) e speaker alla generazione (05).
- Il gate destinazione (03) e l'inventario ricorsivo (04) risolvono due
  problemi distinti dello stesso albero. La verifica delle trasformazioni
  (06) riusa la corrispondenza puntuale del ticket 10.
