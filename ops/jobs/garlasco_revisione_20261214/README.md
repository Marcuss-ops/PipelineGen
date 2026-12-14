# Garlasco — due longform con gli aggiornamenti al 14 dicembre 2026

Due video in italiano sui fatti nuovi del caso: la richiesta di revisione per
Alberto Stasi e il filone Sempio (processo di febbraio 2027 e indagine
sull'archiviazione del 2017). I fatti, con fonti e date, sono in `BRIEF.md`.

## Stato del catalogo

Clip indicizzate sul tema Garlasco: **141** (fonte `youtube`, `index_state=INDEXED`),
più 238 clip `clip_drive` in stato `DISCOVERED` nel pool stock.
Cartelle: `Interviste_20261124` (122), `gM_7UnW1YZw - RIS Ermanno Cappa` (19).
Snapshot usato dal builder: `clip-pool.tsv` (143 righe, durate e titoli).

Le clip sono state ricertificate con
`admin index-drive-clip --asset-id <id>`: il preflight finale legge i fatti del
bitstream misurati, e prima di questa passata le righe non li avevano.

## Forma dei due payload

- 45 segmenti, 25 clip uniche, `gemma4:e4b`, `target_words 3600`.
- 5 microclip di apertura + 5 commenti, 15 capitoli (narrazione + clip integrale),
  5 note di chiusura con clip di appoggio.
- Italiano, sottotitoli bruciati (`inter_bold`, bordo rosso), BGM `bgm6` a -28 dB
  con ducking, `render_concurrency: 2`, consegna Drive obbligatoria.
- Durata stimata 36–38 minuti.

| File | Titolo | Sottocartella Drive |
|---|---|---|
| `payloads/garlasco-revisione-stasi-20261214.generate.json` | Garlasco: perché è stata chiesta la revisione per Stasi | `garlasco-revisione-stasi-20261214` |
| `payloads/garlasco-sempio-2027-20261214.generate.json` | Garlasco: Sempio, il processo di febbraio e l'archiviazione del 2017 | `garlasco-sempio-2027-20261214` |

## Comandi

```bash
python3 ops/jobs/garlasco_revisione_20261214/build_payloads.py
./bin/payloadlint -dir ops/jobs/garlasco_revisione_20261214/payloads -strict
bash ops/jobs/garlasco_revisione_20261214/certify_clips.sh
VELOX_PREFLIGHT_ONLY=1 ./scripts/submit-and-poll.sh \
  ops/jobs/garlasco_revisione_20261214/payloads/<file>.generate.json garlasco_revisione_20261214
```

Un job longform alla volta: la lane ha capacità 1.
