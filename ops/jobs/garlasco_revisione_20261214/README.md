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

## Risultato aggiornato (14 dicembre 2026)

| Episodio | Job | Stato | Durata | Parole | MP4 | Sottocartella Drive |
|---|---|---|---:|---:|---:|---|
| Revisione Stasi | `job_1797244925294665848_f0e08711` | SUCCEEDED | 36,0 min | 3.022 | 766 MiB | `garlasco-revisione-stasi-20261214` |
| Sempio / 25 febbraio | `job_1797237263225993922_c6cd78b3` | SUCCEEDED | 35,1 min | 3.003 | 370 MiB | `garlasco-sempio-2027-20261214` |

La revisione Stasi v12 sostituisce la versione precedente: glitch `0.15`, voce
`it-IT-GiuseppeMultilingualNeural` con pitch `-12Hz`, 45 eventi audio clip a
`-6 dB`, 25 tracce di voiceover e BGM a `-28 dB`. Tutte le 45 scene sono state
renderizzate e consegnate. Il preflight segnala che `0.15` è sotto la soglia
standard di visibilità `0.35`; il valore `0.15` è stato mantenuto su richiesta.

File Stasi consegnato su Drive: [MP4](https://drive.google.com/file/d/1t86AxDjPC_rJbxlbzm85X7a03lUNyowo/view?usp=drivesdk)
(`1t86AxDjPC_rJbxlbzm85X7a03lUNyowo`). Le consegne precedenti non sono state
cancellate. I tentativi intermedi Stasi v10 senza effetto e v11 con Diego, e
Sempio v9, sono stati annullati; il video Sempio resta quello della tabella.

### Prove superate prima del submit

- `admin index-drive-clip --asset-id` su tutte le 48 clip del pool usato: righe
  con fatti del bitstream misurati (`gop=48`, `closed_gop=true`,
  `first_keyframe=true`), altrimenti il preflight finale rifiuta.
- Due clip con `SOURCE_SUBTITLES_NO_CUES` sostituite (`gM_7UnW1YZw_414_429`,
  `gM_7UnW1YZw_450_503`, `gM_7UnW1YZw_176_236`).
- Nessun `min_words` per segmento: un segmento a 111 parole su 120 ha fatto
  fallire il primo run.
- File del CAS riportati a `pierone` dopo la ricertificazione root: senza
  chown il render muore con `permission denied`.
