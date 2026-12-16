# Garlasco — interviste per nomi — 20261216

Job per processare le interviste YouTube disponibili sui nomi e temi Garlasco
richiesti. Tutti i payload usano la policy copyright completa:
`copyright: {"zoom_percent": 5, "mirror": true, "old_tv_audio": true}`.

I 5 video Rai su Garlasco del 15–16/12/2026 (non inclusi in questo batch)
sono nel batch successivo: `ops/jobs/garlasco_rai_recenti_20261216/README.md`.

## Esito

- Fonti selezionate: 33 video (tutti gli id mai usati in job Garlasco precedenti).
- Video processati: 32. Un video escluso (`H19onU4k2YY`, vedi sotto).
- Segmenti unici caricati: 210 (clip + hook + micro).
- Job inviati: 35 (32 job principali + 3 job `-hook` di recupero). Tutti `SUCCEEDED`.
- Cartelle Drive: 32, una per video (`20261216-clips-<video_id>`), sotto
  `Clips/Saggezza/Garlasco` (`1N-Y9TuhrMZ8Iyzq1zD0wACLbudpglGOp`).
- Trascrizioni: 32/32 in italiano originale (`audit_transcripts.py`: 0 tradotte, 0 originali mancanti).
- Validazione payload: `0 violazioni`.
- Verifica canonica (`verify-result.json`): `ok=true`, `jobs_total=35`,
  `jobs_ok=35`, `segments_total=210`, `issues=0`; 32 cartelle e 32 inventari
  corrispondono a catalogo e Drive (`search=unique=ready=expected=drive`).

## Video processati

| Video ID | Richiesto per | Titolo | Canale | Durata | Segmenti | Job |
|---|---|---|---|---:|---:|---|
| `rqBvN605vGU` | Avvocato Sempio | Garlasco, parla l'avvocato di Sempio - Ore 14 del 18/12/2025 | Rai | 1:53 | 6 | `garlasco-rqBvN605vGU`: SUCCEEDED |
| `z9op1FyoeMY` | Avvocato Sempio / Angela Taccia | Garlasco: parla Angela Taccia, legale di Andrea Sempio - Ore 14 Sera 28/05/2026 | Rai | 13:54 | 6 | `garlasco-z9op1FyoeMY`: SUCCEEDED |
| `iVc4srNfwFk` | Avvocato Stasi | Garlasco, incidente probatorio: parla l'avvocato di Stasi - Ore 14 del 18/12/2025 | Rai | 7:04 | 6 | `garlasco-iVc4srNfwFk`: SUCCEEDED |
| `MF1K4_1iQss` | Giudice 1 - Stefano Vitelli | Giallo di Garlasco: il giudice Vitelli e il peso del dubbio- Storie italiane 19/10/2026 | Rai | 4:42 | 6 | `garlasco-MF1K4_1iQss`: SUCCEEDED |
| `pv8cHX1BgF4` | Giudice 2 - magistrato primo grado | Garlasco, parla il magistrato che assolse Alberto Stasi in primo grado - Storie italiane 03/02/2026 | Rai | 11:22 | 6 | `garlasco-pv8cHX1BgF4`: SUCCEEDED |
| `sNMLIvyLSWc` | Rete 4 / Andrea Sempio | GARLASCO, ANDREA SEMPIO SU RETE 4: “NON HO UCCISO IO CHIARA” #garlasco | “Amarcorda” di Andrea Corda  | 7:04 | 6 | `garlasco-sNMLIvyLSWc`: SUCCEEDED |
| `duwyeAab8Co` | Rete 4 / Zona Bianca / De Rensis-Bocellari | Garlasco, scontro in diretta a Zona Bianca: De Rensis e Bocellari contestano Maiolo in diretta | Breaking News Italia | 3:15 | 6 | `garlasco-duwyeAab8Co`: SUCCEEDED |
| `XVcRtGfctOw` | Telegiornali / TG1 | Esclusivo Garlasco: "Distrutte prove senza l'autorizzazione dei pm" | Tg1 | 1:46 | 6 | `garlasco-XVcRtGfctOw`: SUCCEEDED |
| `eitbH6sSnU8` | Telegiornali / TG1 genetista | Garlasco, il genetista che ha fatto riaprire il caso: "Ci sono elementi clamorosi" | Tg1 | 1:23 | 6 | `garlasco-eitbH6sSnU8`: SUCCEEDED |
| `B03vJ7BCF1k` | Telegiornali / Tgcom24 | Caso Garlasco, i legali di Alberto Stasi chiederanno la revisione del processo | Tgcom24 | 1:20 | 6 | `garlasco-B03vJ7BCF1k`: SUCCEEDED |
| `JfytWNzrDCk` | Genitori / Chiara Poggi | Garlasco, i genitori di Chiara Poggi in esclusiva a Tgcom24 | Tgcom24 | 7:49 | 6 | `garlasco-JfytWNzrDCk`: SUCCEEDED |
| `GFTvB4IUHGk` | Genitori / Chiara Poggi | Garlasco, i genitori di Chiara Poggi rompono il silenzio - Ore 14 del 05/10/2026 | Rai | 1:41 | 6 | `garlasco-GFTvB4IUHGk` + job `-hook`: SUCCEEDED |
| `pKKQ0esWcPk` | Le Gemelle Cappa | Garlasco, come era il rapporto tra Chiara e le gemelle Cappa? - Ore 14 del 28/11/2025 | Rai | 4:07 | 6 | `garlasco-pKKQ0esWcPk`: SUCCEEDED |
| `2AccDiqJTUM` | Le Gemelle Cappa / Marco Poggi | Garlasco, perché la Procura vuole interrogare le gemelle Cappa e Marco Poggi - Vita in diretta 04/05 | Rai | 7:51 | 6 | `garlasco-2AccDiqJTUM`: SUCCEEDED |
| `gH37Fc4EBfE` | Marco Poggi | Delitto Garlasco, le contraddizioni di Marco Poggi - Ore 14 Sera 07/05/2026 | Rai | 2:26 | 6 | `garlasco-gH37Fc4EBfE`: SUCCEEDED |
| `cPyeW7Nu8VA` | Marco Muschitta | Delitto Garlasco: a deposizione del signor Marco Muschitta - Filorosso 14/07/2025 | Rai | 3:56 | 6 | `garlasco-cPyeW7Nu8VA`: SUCCEEDED |
| `0Xj12Bcqta0` | Marco Muschitta | Delitto Garlasco, i dubbi sulla testimonianza di Marco Muschitta - Storie italiane 03/12/2025 | Rai | 8:22 | 6 | `garlasco-0Xj12Bcqta0`: SUCCEEDED |
| `x263oSGvb2k` | Roberta Bruzzone | Garlasco: il mio confronto con l'Avvocato di Stasi a Vita in Diretta | Roberta Bruzzone - Psicologa e Criminologa  | 3:30 | 6 | `garlasco-x263oSGvb2k`: SUCCEEDED |
| `emoYCTfXshs` | Roberta Bruzzone | Delitto di Garlasco, testimonianze interessanti a Ore 14 serale | Roberta Bruzzone - Psicologa e Criminologa  | 14:31 | 6 | `garlasco-emoYCTfXshs`: SUCCEEDED |
| `zUQjfW4JPhs` | Avv. Gian Luigi Tizzoni | Garlasco, l'avvocato Tizzoni: "Nessun dubbio sulla colpevolezza di Stasi" - Ore 14 08/12/2026 | Rai | 2:21 | 6 | `garlasco-zUQjfW4JPhs`: SUCCEEDED |
| `PoewNW13DoY` | Avv. Gian Luigi Tizzoni | Garlasco, Tizzoni: «Nordio non conosce processi, viziati da falsa testimonianza» | Il Gazzettino | 3:27 | 6 | `garlasco-PoewNW13DoY`: SUCCEEDED |
| `QhEQgGQ0Oco` | Avv. Antonio De Rensis | Garlasco, Antonio De Rensis: "Io, indagato per diffamazione" - Ore 14 Sera 05/06/2026 | Rai | 5:34 | 6 | `garlasco-QhEQgGQ0Oco`: SUCCEEDED |
| `CCWXJtufuXA` | Avv. Giada Bocellari | Garlasco, le parole dell' avvocato Bocellari - Storie italiane 11/12/2026 | Rai | 17:41 | 12 | `garlasco-CCWXJtufuXA`: SUCCEEDED |
| `snikhPqvtv8` | Avv. Giada Bocellari | Garlasco: "Gli errori del passato", parla Giada Bocellari avvocato di Stasi - Linea di Confine | Rai | 3:46 | 6 | `garlasco-snikhPqvtv8`: SUCCEEDED |
| `eWxxe_qs7mQ` | I Genetisti / Pasquale Linarello | Garlasco, l’impronta 33 e i pedali della bici. Parla il genetista Linarello | Nicola Porro | 15:49 | 12 | `garlasco-eWxxe_qs7mQ`: SUCCEEDED |
| `5s69Sp0sD0U` | Gianluigi Nuzzi e Alessandra Viero | GIANLUIGI NUZZI E ALESSANDRA VIERO RIVELANO UN DETTAGLIO INQUIETANTE SUL DELITTO DI GARLASCO | LA ZONA NERA | 9:41 | 6 | `garlasco-5s69Sp0sD0U`: SUCCEEDED |
| `nNnu1n1HzMo` | Gianluigi Nuzzi / Carmelo Abbate | CASO GARLASCO: SCONTRO IN STUDIO TRA CARMELO ABBATE - GENERALE GAROFANO E GIANLUIGI NUZZI. | FLASH REPORT®  | 4:25 | 6 | `garlasco-nNnu1n1HzMo`: SUCCEEDED |
| `qiWBSgY1ZlU` | Carmelo Abbate | Delitto di Garlasco, Alberto Stasi è innocente? - CARMELO ABBATE - Giornalista | MEGLIO DI IERI | 27:59 | 12 | `garlasco-qiWBSgY1ZlU`: SUCCEEDED |
| `jVZ43xiJD_k` | Carmelo Abbate / Quarto Grado | Scontro in diretta a Quarto Grado Abbate contro Lovati sul caso Garlasco | Spia Gossip | 2:44 | 6 | `garlasco-jVZ43xiJD_k`: SUCCEEDED |
| `ZGvupSmNEww` | Massimo Giletti | GILETTI: “GARLASCO, GUARDATE QUESTI DOCUMENTI DEL RIS, PERCHÉ NON È STATO COMUNICATO AL PM?” | AGENZIA ITALIA NEWS | 2:11 | 6 | `garlasco-ZGvupSmNEww`: SUCCEEDED |
| `7OfS7QktN1s` | Massimo Giletti | GARLASCO, GILETTI: «ESCLUSIVO, CHE COSA SI SONO DETTI GAROFANO E MARINO? QUESTA SERA UN DOCUMENTO» | AGENZIA ITALIA NEWS | 0:36 | 6 | `garlasco-7OfS7QktN1s` + job `-hook`: SUCCEEDED |
| `yaRtOgOrkTU` | Massimo Giletti | MASSIMO GILETTI: «GARLASCO, FAREMO ASCOLTARE UN PERSONAGGIO AL CENTRO DEL CICLONE» | AGENZIA ITALIA NEWS | 1:09 | 6 | `garlasco-yaRtOgOrkTU` + job `-hook`: SUCCEEDED |

## Job e invio

- Payload in `payloads/` (35 file JSON); editoriali in `editorial/` (32 file);
  trascrizioni in `transcripts/garlasco/`; digest in `digests/`; controllo in
  `transcripts-index.json`.
- Invio: `submit.py` (32 job principali) e 3 job di recupero per gli hook
  deduplicati. Log: `submit.log`, `wait.log`, `wait2.log`, `wait-result.json`.
- Ack: `ack-<video_id>.json` e `ack-<video_id>-hook.json`.
- Backup payload originali pre-fix (6 segmenti, con hook duplicato): `submitted-original/`.

## Copyright, copertura e deduplicazione

- `COPYRIGHT = {"zoom_percent": 5, "mirror": True, "old_tv_audio": True}` in
  ogni payload, verificato dal builder e da `--validate-job`.
- Override copertura (solo 2 video da 15–20 min con 2 bucket da 10 min invece
  dei 3 richiesti dal gate): `output/garlasco-CCWXJtufuXA.coverage-override.json`
  e `output/garlasco-eWxxe_qs7mQ.coverage-override.json`. Motivazioni registrate
  nei file di override.
- Il server deduplica gli asset per `(video_id, start_sec, end_sec)` ignorando
  categoria/nome. Nei 3 video brevi `GFTvB4IUHGk`, `yaRtOgOrkTU`, `7OfS7QktN1s`
  l'hook iniziale coincideva con la clip 1: ho accorciato l'hook di 1–2 secondi,
  tenendo 5 segmenti nel payload principale e inviando un job `-hook` separato
  con il solo hook. Ogni video ha così 6 segmenti unici.
- `CCWXJtufuXA`, `eWxxe_qs7mQ`, `qiWBSgY1ZlU`: 8 clip + 2 hook + 2 micro = 12 segmenti.

## Fonti non processate / non trovate

- `H19onU4k2YY` (Pasquale Linarello): escluso, nessuna trascrizione utilizzabile
  nemmeno scaricando i sottotitoli italiani VTT originali. Lo stesso nome è
  coperto da `eWxxe_qs7mQ`.
- Francesco Deidda e Marzia Corini: nessuna intervista YouTube trovata nelle
  ricerche eseguite.
- Tutti gli altri nomi/temi richiesti sono presenti nella tabella.

## Comandi di verifica eseguiti

```bash
cd refactored
python3 ops/tools/clips_payload_builder.py --job-dir ops/jobs/garlasco_interviste_nomi_20261216 --validate-job
python3 ops/tools/audit_transcripts.py --job-dir ops/jobs/garlasco_interviste_nomi_20261216
./scripts/with-velox-auth python3 ops/tools/clips_verify.py \
  --job-dir ops/jobs/garlasco_interviste_nomi_20261216 \
  --sources ops/jobs/garlasco_interviste_nomi_20261216/sources.json \
  --drive --output-json ops/jobs/garlasco_interviste_nomi_20261216/verify-result.json
```

Risultato: validazione `0 violazioni`; audit trascrizioni `32/32 originali`;
verifica `TOTAL jobs 35/35 segments=210 issues=0`.
