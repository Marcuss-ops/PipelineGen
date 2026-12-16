# Riccardo Argint — omicidio a Milano (8-15/12/2026) — 20261216

Batch per processare i video sul caso di **Riccardo Argint**, 16enne
accoltellato l'8 dicembre 2026 in un parco di via Dezza a Milano.

Cartella Drive creata: `Clips/Saggezza/Riccardo Argint`
(`19iZzC393RVVm7Mtcg2rBL7J_SEh4yVn2`, sotto Saggezza
`1zXTzVAzeveuzDJvwRL5lDQSDtlxmXiK4`; non esisteva prima).
Sottocartelle `20261216-clips-<video_id>`.

Tutti i payload usano la policy copyright completa:
`copyright: {"zoom_percent": 5, "mirror": true, "old_tv_audio": true}`.
Per i servizi TV e le interviste i clip sono sotto i 15 s (`max_clip: 14`),
gli hook sono <= 15 s e i microclip sono da 1 a 5 frasi (<= 10 s).

## Esito

- Fonti processate: 24 video YouTube (19 di cronaca Rai/Tg1/Tgcom24/altri +
  5 video di esperti/analisi).
- Video processati: 24. Segmenti unici caricati: 196 (113 clip + 33 hook + 50 micro).
- Job inviati: 24. Tutti `SUCCEEDED`.
- Cartelle Drive: 24 (`20261216-clips-<video_id>`), sotto
  `Clips/Saggezza/Riccardo Argint` (`19iZzC393RVVm7Mtcg2rBL7J_SEh4yVn2`).
- Trascrizioni: 24/24 in italiano originale da sottotitoli YouTube
  (`it`/`it-orig`); `audit_transcripts.py`: 0 tradotte, 0 originali mancanti.
- Validazione payload: `0 violazioni`; copertura editoriale `OK` per 23 video;
  `Xx11ZancfiU` (16,5 min) ha override motivato in
  `output/argint-Xx11ZancfiU.coverage-override.json` (con bucket da 10 min
  esistono solo 2 bucket: la soglia 3 non è raggiungibile sotto i 20 min).
- Verifica canonica (`verify-result.json`): `ok=true`, `jobs_total=24`,
  `jobs_ok=24`, `segments_total=196`, `issues=0`;
  24 cartelle e 24 inventari corrispondono a catalogo e Drive (`search=unique=ready=expected=drive`).

## Video processati

| Video ID | Upload | Canale | Titolo | Durata | Segmenti | Job | Cartella Drive |
|---|---:|---|---|---:|---:|---|---|
| `OykoWBpNl8Y` | 2026-12-09 | Rai | Riccardo ucciso a Milano a 16 anni: era una promessa del calcio - Vita in diretta 09/12/2026 | 218s | 9 | `argint-OykoWBpNl8Y`: SUCCEEDED | `20261216-clips-OykoWBpNl8Y` (`1Qm1C_oNcDES_HwYO-wMIftXjXepZWgGI`) |
| `s74W8XTuHQA` | 2026-12-09 | Tg1 | Milano, l'omicidio del 16enne: in casa trovati contanti e droga | 85s | 7 | `argint-s74W8XTuHQA`: SUCCEEDED | `20261216-clips-s74W8XTuHQA` (`1LXGn9bwYUSyBLUi82nIDbNE-zs1ZJDkE`) |
| `QZwqmrqwYYI` | 2026-12-09 | La Repubblica | Omicidio del 16enne a Milano, una residente: "Qui gira una banda, aggredito anche mio figlio" | 126s | 7 | `argint-QZwqmrqwYYI`: SUCCEEDED | `20261216-clips-QZwqmrqwYYI` (`1gWT2fRURE25Cfwq23V3GT4KmHgR4TpHV`) |
| `AH6f4zdvwSw` | 2026-12-09 | TG2000 | Milano, morto il 16enne accoltellato nella notte. Inutili i soccorsi | 53s | 7 | `argint-AH6f4zdvwSw`: SUCCEEDED | `20261216-clips-AH6f4zdvwSw` (`1eWXs33Oh1mwElZY-_EIBSbmHglTfZiDt`) |
| `y6HkVn8S1aQ` | 2026-12-10 | Rai | Omicidio del 16enne Riccardo Argint, il dolore di amici e compagni - 1mattina News 10/12/2026 | 86s | 7 | `argint-y6HkVn8S1aQ`: SUCCEEDED | `20261216-clips-y6HkVn8S1aQ` (`1nasZvIZpp6u1QLlHUJYuXM9eXYNnILwH`) |
| `2oI7RL8N624` | 2026-12-10 | Tgcom24 | Fiori e candele per ricordare Riccardo Argint, ucciso a coltellate a soli 16 anni | 93s | 7 | `argint-2oI7RL8N624`: SUCCEEDED | `20261216-clips-2oI7RL8N624` (`1Q9poli5I3cBDbPDFPDv2lijpH8WroMQa`) |
| `t1S6z1jSqHY` | 2026-12-11 | Rai | Delitto Riccardo Ardint, la svolta: ucciso per 500 euro di "fumo" - Porta a porta 10/12/2026 | 106s | 7 | `argint-t1S6z1jSqHY`: SUCCEEDED | `20261216-clips-t1S6z1jSqHY` (`1yTuhhsJlxWXSEdvj2RADWeyS5b9On1h-`) |
| `MERSAkzrB8Y` | 2026-12-11 | Rai | Riccardo Argint, la confessione del 21enne indagato - 1mattina News 11/12/2026 | 69s | 7 | `argint-MERSAkzrB8Y`: SUCCEEDED | `20261216-clips-MERSAkzrB8Y` (`1jxfHowGOxaB96R63npZRJkoLEcgDK_EV`) |
| `b5CIaevlmsg` | 2026-12-11 | Rai | David Gatti confessa l'omicidio di Riccardo Argint a Milano - Ore 14 del 11/12/2026 | 120s | 7 | `argint-b5CIaevlmsg`: SUCCEEDED | `20261216-clips-b5CIaevlmsg` (`1R5qbiLzVmmziBCVoj6wPVRu8RLciwfC2`) |
| `3trnXjZqqLQ` | 2026-12-11 | Tgcom24 | Omicidio Riccardo Argint, chi è il ventunenne che lo ha ucciso | 81s | 7 | `argint-3trnXjZqqLQ`: SUCCEEDED | `20261216-clips-3trnXjZqqLQ` (`1q7O_d1CsJnARXaTcddV4JQNhK5lbkbL2`) |
| `Gc5-cWVRwO0` | 2026-12-13 | Il Mattino | Milano, 16enne accoltellato: fermato anche il secondo ragazzo | 56s | 7 | `argint-Gc5-cWVRwO0`: SUCCEEDED | `20261216-clips-Gc5-cWVRwO0` (`1kf-STaEfEZHZ4UJW6DH6i9fRlMK5x2VU`) |
| `Ejvz9ODOJKI` | 2026-12-14 | Rai | "Violenza incontrollata", così è stato ucciso Riccardo Argint - 1Mattina News 14/12/2026 | 83s | 7 | `argint-Ejvz9ODOJKI`: SUCCEEDED | `20261216-clips-Ejvz9ODOJKI` (`1fHjsAHlKYPkxUzxkLgdt9SfvfkHcLUFG`) |
| `5quWTY--32o` | 2026-12-14 | Rai | Omicidio Riccardo Argint, fermato il complice dell'assassino - Ore 14 del 14/12/2026 | 155s | 9 | `argint-5quWTY--32o`: SUCCEEDED | `20261216-clips-5quWTY--32o` (`1D4twcrQtb0aiFRh5baONyCVALX5ZOzfs`) |
| `LIi3P-8ocSI` | 2026-12-14 | Rai | Sedicenne accoltellato, il killer: "Non volevo ucciderlo" - Vita in Diretta 14/12/2026 | 255s | 9 | `argint-LIi3P-8ocSI`: SUCCEEDED | `20261216-clips-LIi3P-8ocSI` (`1bN6b0628XCx21NOiedMb41ayLxw3hcry`) |
| `LgpL082E5k8` | 2026-12-14 | alanews | Omicidio Argint, terminato l'interrogatorio di Tufano. Il legale: "Non volevano ucciderlo" | 235s | 9 | `argint-LgpL082E5k8`: SUCCEEDED | `20261216-clips-LgpL082E5k8` (`1rkNFwBck07Aou2LXOw7ArGkmuuhkGReE`) |
| `fsKH2nZwHMo` | 2026-12-14 | Milano Pavia NEWS, l'informazione di MilanoPaviaTV | Omicidio Argint, la legale di Gatti: “È devastato, è qualcosa più grande di lui” | 108s | 7 | `argint-fsKH2nZwHMo`: SUCCEEDED | `20261216-clips-fsKH2nZwHMo` (`15FvxVspyToaiXJtS9EOewSApIhU_8-iY`) |
| `zCVMjmFU3RA` | 2026-12-14 | Leggo | Gatti in carcere per l'omicidio di Riccardo Argint: «È devastato da una cosa più grande di lui» | 54s | 7 | `argint-zCVMjmFU3RA`: SUCCEEDED | `20261216-clips-zCVMjmFU3RA` (`1xpRAMsBdCDmSS_1ZEnsbHYSl30BBPCBi`) |
| `jGdDQNw8vD4` | 2026-12-15 | Rai | Omicidio di Riccardo Argint, le accuse ai due fermati - 1mattina News 15/12/2026 | 79s | 7 | `argint-jGdDQNw8vD4`: SUCCEEDED | `20261216-clips-jGdDQNw8vD4` (`1GfWHqOBH_U-KD6vFLBXqaEU5q672up33`) |
| `m2mrrwdnuaY` | 2026-12-15 | Il Mattino | Omicidio Argint, i legali dei due indagati:"Ragazzi distrutti" | 46s | 7 | `argint-m2mrrwdnuaY`: SUCCEEDED | `20261216-clips-m2mrrwdnuaY` (`1Dfx8cO4X2pFsKZvGUVyjyrCUEUruWDQY`) |

## Video esperti / analisi (aggiunti il 16/12/2026)

| Video ID | Upload | Canale | Titolo | Durata | Segmenti | Job | Cartella Drive |
|---|---:|---|---|---:|---:|---|---|
| `DZzTnQPDfQo` | 2026-12-11 | Avv. Alessandra Zoccatelli - Diritto&Criminologia | Omicidio Riccardo Argint: La doppia vita dei 16enni armati. L'emergenza lame a Milano | 1604s | 12 | `argint-DZzTnQPDfQo`: SUCCEEDED | `20261216-clips-DZzTnQPDfQo` (`1M2-4A5l4EqTQSMLgeqmV8f3Fp-6y08st`) |
| `-DBl-EFdoB8` | 2026-12-12 | Alground Geopolitica - Alessandro Trizio | Omicidio di Riccardo Argint. Tutto quello che non torna | 575s | 11 | `argint--DBl-EFdoB8`: SUCCEEDED | `20261216-clips--DBl-EFdoB8` (`1Iff_j-vU88m8VomkSKSjIZkW3Jwr7m5h`) |
| `Xx11ZancfiU` | 2026-12-14 | TrueCrimeTime | 16enne accoltellato a Milano 14/12/2026 | 989s | 12 | `argint-Xx11ZancfiU`: SUCCEEDED | `20261216-clips-Xx11ZancfiU` (`1kpzWp_4LoMTvwvv57fpJX3K7yjw2n1Mf`) |
| `kfg77u-yY_I` | 2026-12-10 | Eder McPallister | Riccardo Argint ucciso a Milano, «Sono stato io». Cosa è successo quella sera in via Dezza? | 441s | 11 | `argint-kfg77u-yY_I`: SUCCEEDED | `20261216-clips-kfg77u-yY_I` (`1CX8pc3XARubolXt6auzzwenZ0FupcFj9`) |
| `noBJODuQBho` | 2026-12-10 | Politics On Air | Porro esplode: “Con una coltellata ti ammazzano a Milano” | 487s (usati 0–158s, solo parte Argint) | 9 | `argint-noBJODuQBho`: SUCCEEDED | `20261216-clips-noBJODuQBho` (`1TSBaumYHvs6ZeF5T0SiZWg-2sCqk0gTQ`) |

## Controllo esperti (16/12/2026)

- **Paolo Crepet**: nessun video su questo caso. Il video TG La7
  `gwFOnsOlxbU` (18/11/2025) riguarda un altro accoltellamento a Milano
  (un 22enne, cinque ragazzi fermati), quindi escluso.
- Altri video controllati e non inclusi: `qvPArSrjHt0` (Storie italiane
  10/12, cronaca in studio senza esperti), `XhajPPKPFPI` (Vita in Diretta
  10/12, cronaca), `wDJb9VP7MAg` (Ore 14 09/12, cronaca), `9JjtEJfcXuw`
  (dichiarazione assessore Bertolé), `f63JVbf5wkE` (podcast Chora Media),
  `zYkWDuYIIlQ` (live 2h23m Canale 122). Nessun segmento su Argint trovato
  nelle puntate YouTube di Zona Bianca, Quarta Repubblica, Piazzapulita e
  DiMartedì di quelle date.

## Video scartati (nessuna voce / solo musica)

4 video trovati non sono stati inclusi: Youtube riporta solo `[musica]` e
Whisper (italiano) non rileva parlato (trascrizione vuota).

| Video ID | Canale | Titolo | Durata | Motivo |
|---|---|---|---:|---|
| `ZPF-qfd4QBM` | Il Mattino | Riccardo Argint, chi era il 16enne ucciso a Milano. Il Milan: custodiremo per sempre il tuo talento | 152s | nessuna traccia vocale / sottotitoli di solo [musica] |
| `bavrZm3ct4E` | La Repubblica | La veglia funebre per Riccardo Argint, il 16enne accoltellato in via Dezza a Milano | 98s | nessuna traccia vocale / sottotitoli di solo [musica] |
| `ME-Re5MmGYg` | Il Mattino | Morte Riccardo Argint, spunta una testimone: «Potrei aver visto chi l'ha ucciso» | 193s | nessuna traccia vocale / sottotitoli di solo [musica] |
| `Z_imhsa1WeY` | Corriere della Sera | La dedica al pianoforte: quando Riccardo Argint suonava con la maglia dei Pulcini del Milan | 57s | nessuna traccia vocale / sottotitoli di solo [musica] |

## Comandi di verifica eseguiti

```bash
cd refactored
python3 ops/jobs/saggezza_argint_20261216/build_payloads.py --validate-job
python3 ops/tools/audit_transcripts.py --job-dir ops/jobs/saggezza_argint_20261216
./scripts/with-velox-auth python3 ops/tools/clips_verify.py \
  --job-dir ops/jobs/saggezza_argint_20261216 \
  --sources ops/jobs/saggezza_argint_20261216/sources.json \
  --drive --output-json ops/jobs/saggezza_argint_20261216/verify-result.json
```

Risultato: validazione `0 violazioni`; audit trascrizioni `24/24 originali`;
verifica `TOTAL jobs 24/24 segments=196 issues=0`.

Nessun commit/push eseguito.
