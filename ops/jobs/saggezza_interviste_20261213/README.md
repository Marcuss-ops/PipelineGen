# Saggezza — interviste per persona (batch 1, 2026-12-13)

Scopo: per ognuna delle sei coppie di `Clips/Saggezza` prendere le interviste,
trovare i momenti interessanti e produrre clip con `POST /api/clips/process`.
Non è uno stock cieco: le finestre vengono dalle trascrizioni, lette a mano.

## Sorgenti
73 video presi dai payload stock già usati l'11/12 (10-14 per gruppo).
Trascrizioni: `POST` no, `GET /api/clips/transcript` con `?language=it` (fallback `en`).

- 57 trascrizioni su 73 usabili (`transcripts-index.json`).
- 16 KO: 13 `no_captions_on_video`, 2 `yt-dlp failed`, 1 lingua auto-tradotta.
- `language=it` esplicito evita il difetto già visto: senza parametro il policy
  provider serve auto-caption tradotte (es. `aa-IT`) e il testo è inutilizzabile.

File: `fetch_transcripts.py`, `digest.py` (blocchi da 15-20 s con timestamp),
`digests/batch1.txt` (i trascritti usati per la selezione).

## Batch 1: un'intervista per persona (tutti SUCCEEDED)

| Gruppo | Video | Titolo | Seg. | Job | Drive (MP4) | Indice |
|---|---|---|---:|---|---:|---|
| Gerry Scotti | `s-PvGKWskQI` | Gerry Scotti si racconta - Radio Norba | 22 | `job_1797180803091207546_bfeb9751` | 22/22 | 22/22 |
| Fedez / Ferragni | `eSQqa7xVBQc` | *DOMANDE A NASTRO* A FEDEZ! | 21 | `job_1797180809367335377_e4ace3c9` | 21/21 | 21/21 |
| Briatore / Gregoraci | `QKwrrUQyyso` | Intervista di Roberto Re a Briatore (2013) | 21 | `job_1797180812397503831_0cfae8a2` | 21/21 | 21/21 |
| Bonolis / Bruganelli | `KngK1EkVVhA` | Separati, ma più uniti che mai - Vanity Fair | 24 | `job_1797180815419798437_a8738b7f` | 24/24 | 24/24 |
| Costanzo / De Filippi | `pc_wOA_empI` | Faccia a Faccia - il guru della tv | 25 | `job_1797180818456701328_c8a17bd5` | 25/25 | 25/25 |
| Berlusconi | `a0ExxoWXCxU` | Come è diventato imprenditore - Raro | 25 | `job_1797180822268371746_8022e282` | 25/25 | 25/25 |

Totale 138 segmenti, `delivery.terminal: true` su tutti, 0 falliti, 0 duplicati
`(1)` nelle cartelle. Verifica fatta con `drive-ls` sulle sei sottocartelle.
Le sottocartelle `20261213-stock` sono rimaste al loro posto: il reconcile ha
agito solo dentro le sottocartelle nuove.

## Batch 2: seconda intervista per persona (tutti SUCCEEDED)

| Gruppo | Video | Titolo | Seg. | Job | Drive (MP4) | Indice |
|---|---|---|---:|---|---:|---|
| Gerry Scotti | `BVre9SwxHQI` | Racconta la sua esperienza - Radio Deejay | 13 | `job_1797182330104978468_4f69baf7` | 13/13 | 13/13 |
| Fedez / Ferragni | `HTAltapqZSo` | Lavorare 24 ore con Fedez - Giorno di Prova | 21 | `job_1797182333134603308_289aa835` | 21/21 | 21/21 |
| Briatore / Gregoraci | `rXn-yU9ocdk` | Leadership e cultura del risultato | 24 | `job_1797182336164034174_8f56f20a` | 24/24 | 24/24 |
| Bonolis / Bruganelli | `D_wbWxYVoyM` | Sonia Bruganelli - Il Colibrì | 21 | `job_1797182339213646110_c06a33e0` | 21/21 | 21/21 |
| Costanzo / De Filippi | `8rK8KdzU5OE` | La Confessione con Peter Gomez | 22 | `job_1797182342240867435_a82612a4` | 22/22 | 22/22 |
| Berlusconi | `7K6uEuGWU0c` | Berlusconi parla a Il Giornale | 20 | `job_1797182345264630431_07450d2d` | 20/20 | 20/20 |

Totale 121 segmenti, `delivery.terminal: true` su tutti, 0 falliti. Verifica con
`drive-ls`: MP4 = segmenti in tutte e sei le sottocartelle
(`gerry 1x0SQQ…`, `fedez 1iaM9p…`, `briatore 1cTpFmx…`, `bonolis 1h-PWxV…`,
`costanzo 1jT4iCF…`, `berlusconi 1zYfhNS…`).

Batch 1 + 2: 12 interviste, 259 segmenti, due video per persona.

## Batch 3: terza intervista per persona (tutti SUCCEEDED)

| Gruppo | Video | Titolo | Seg. | Job | Drive (MP4) | Indice |
|---|---|---|---:|---|---:|---|
| Gerry Scotti | `_CUbxC34vj4` | World Radio Day 2026 | 22 | `job_1797187222794864898_b4d9a5b3` | 22/22 | 22/22 |
| Fedez / Ferragni | `mOGQFvmJseE` | Business, Belve, Luis e Muschio Selvaggio | 24 | `job_1797187225822095401_7caf9fee` | 24/24 | 24/24 |
| Briatore / Gregoraci | `HfVaAZntI6w` | I segreti del successo - dentro lo yacht | 28 | `job_1797187228849733927_99e4b3ba` | 28/28 | 28/28 |
| Bonolis / Bruganelli | `aHpqc6mHkss` | Paolo Bonolis si racconta | 23 | `job_1797187231905198570_a644d445` | 23/23 | 23/23 |
| Costanzo / De Filippi | `0V5zWwNjOd0` | Costanzo intervista Maria De Filippi (2017) | 31 | `job_1797187234936012299_e7f03ec1` | 31/31 | 31/31 |
| Berlusconi | `cAJMqxDjfdw` | D'Amico vs Berlusconi, SkyTG24 | 26 | `job_1797187237972576156_602bce9c` | 26/26 | 26/26 |

Totale 154 segmenti, `delivery.terminal: true` su tutti, 0 falliti, 0 duplicati.
Verifica con `drive-ls` (folder `1U92Exp…`, `1sSVBnd…`, `1NCh6nB…`,
`1ztIOIU…`, `1h3PWST…`, `1c1AQkr…`).

Batch 1 + 2 + 3: 18 interviste, 413 segmenti, tre video per persona.

## Batch 4: quarta intervista per persona (tutti SUCCEEDED)

| Gruppo | Video | Titolo | Seg. | Job | Drive (MP4) | Indice |
|---|---|---|---:|---|---:|---:|
| Gerry Scotti | `l1AnqBLP_GA` | A scuola di vita - BSMT | 28 | `job_1797189467108336205_c165b182` | 28/28 | 28/28 |
| Fedez / Ferragni | `-AK3V8nkUps` | Chiara Ferragni commenta il documentario | 15 | `job_1797189467152706717_93aa3a9b` | 15/15 | 15/15 |
| Briatore / Gregoraci | `C-rhoxQA_94` | Intervista a Flavio Briatore - Excellence | 16 | `job_1797189467187831245_ba3fdd2d` | 16/16 | 16/16 |
| Bonolis / Bruganelli | `4lS34KOMuLc` | La nuova Mediaset, Sanremo, la separazione - Fanpage | 32 | `job_1797189467228369371_a4a1b5f3` | 32/32 | 32/32 |
| Costanzo / De Filippi | `H3Kurrb_kDE` | Si racconta a FqMagazine | 23 | `job_1797189467257724455_49a49176` | 23/23 | 23/23 |
| Berlusconi | `JbDKRsQLUFA` | Intervista integrale a Radio 105 | 23 | `job_1797189467299044113_8a12c2b8` | 23/23 | 23/23 |

Totale 137 segmenti, `delivery.terminal: true` su tutti, 0 falliti, 0 duplicati.
Verifica con `drive-ls` (folder `1i22eqx…`, `1Yi1d0P…`, `1SFPppr…`,
`1Rw-83h…`, `18w32Kq…`, `1nvKeEx…`).

Batch 1 + 2 + 3 + 4: 24 interviste, 550 segmenti, quattro video per persona.

## Batch 5: sei soggetti nuovi di `Clips/Saggezza`

Le fonti non esistevano: i video sono stati cercati con `yt-dlp ytsearch` e i
trascritti presi con `GET /api/clips/transcript?language=it`.

| Gruppo | Video | Titolo | Seg. | Job | Drive (MP4) | Indice |
|---|---|---|---:|---|---:|---:|
| Albano / Romina Power | `RXs0C8krgRk` | Romina Power - L'appuntamento TMC 1992 | 31 | `job_1797190769526142862_d45a2c27` | 31/31 | 31/31 |
| Belén / De Martino | `ZNDpt8cjrKk` | Belén, il tradimento e la depressione - Domenica In | 29 | `job_1797192071833763787_194da1f9` | 29/29 | 28/29 |
| Gigi D'Alessio / Tatangelo | `gIH-H_MsUEg` | Anna Tatangelo si racconta - Da noi... a ruota libera | 27 | `job_1797190769602643696_adfae1c8` | 27/27 | 27/27 |
| Vieri / Canalis | `NiJo48DYxK0` | Elisabetta Canalis su Bobo Vieri - Belve | 16 | `job_1797192071875485531_6bea2607` | 16/16 | 16/16 |
| Bova / Rocío Muñoz | `iBrrcSHAtpw` | Rocío: Raoul Bova, l'amore della mia vita - Domenica In | 18 | `job_1797190769689948533_70493992` | 18/18 | 18/18 |
| Totti / Ilary Blasi | `JP6BrYSa_yw` | Ilary Blasi: sposare Totti è una causa - Belve | 19 | `job_1797190769734185970_7de74992` | 19/19 | 19/19 |

Totale 140 segmenti. Con i batch 1-4: 30 interviste e 690 segmenti in
`Clips/Saggezza` (24 per le sei coppie, 6 per i nuovi soggetti).
Cinque job su sei SUCCEEDED. `belen-1` ha chiuso con
`delivery_timeout: drive_pending=1`, ma i 29 MP4 sono tutti sulla cartella
(`1b7eNcMn…`): al momento della chiusura l'indice ne vedeva 28 su 29.
`vieri-1` al primo invio è fallito (`partial_success`, 15/16) perché il
segmento finiva oltre la durata reale del video: finestra corretta a
`04:50-05:05` e secondo invio SUCCEEDED 16/16. Lo stesso problema aveva
`belen-1` (micro a 18:55-19:04, oltre la fine): finestra spostata a
`18:47-18:57`.

Cartelle di destinazione: `Albano Romina Power` (`1KkkEad…`),
`Belén Rodríguez e Stefano De Martino` (`1AUwbXT…`),
`Gigi D_Alessio e Anna Tatangelo` (`1xUxbBX…`),
`Christian Vieri ed Elisabetta Canalis` (`1858m9u…`),
`Raoul Bova e Rocío Muñoz Morales` (`1Gse1Jj…`),
`Francesco Totti e Ilary Blasi` (`1bKoXXX…`).

## Copertura e lavoro rimasto

Sorgenti usate: 24 su 57 con trascrizione usabile, più 6 soggetti nuovi
(fonti cercate con `yt-dlp`).

| Gruppo | Fatti | Restanti | Senza sottotitoli |
|---|---:|---:|---:|
| gerry | 4 | 5 | 1 |
| fedez | 4 | 4 | 3 |
| briatore | 4 | 8 | 2 |
| bonolis | 4 | 10 | 0 |
| costanzo | 4 | 4 | 4 |
| berlusconi | 4 | 2 | 6 |

Restanti con trascrizione già scaricata (si possono processare senza riscaricare,
seguendo `editorial/*-3.json` come schema):

- gerry: `rcWx3uamWAI`, `b7d_IJkQo5o`, `vz1t3makAz0`, `dx2WWYqePWs`, `KCUFsGVQCC4`
- fedez: `BtdnTZ3bJ_k`, `KaWfl0YO_60`, `I6O2X8ZcjO0`, `6dSN9EuHuRM`
- briatore: `cEFvjasyTa4`, `9Pnaj-ezoX8`, `2aQ4mwt7l-I`, `6uPbyBPSjzk`, `Vf3Q1-VasDI`, `F6_Uy6X2jgA`, `JT2Ebh1PIcY`, `4p_bC5pJqYY`
- bonolis: `JaaxsUuyKBA`, `prAmur4fK6I`, `EZSmxauWUGc`, `Ry7-aTA_zks`, `jS-SBCaXpLQ`, `RZLibN8H1Gc`, `VqxmvxokTV4`, `sPuJN6cW4Bc`, `ZKVrpjqUTi0`, `DfQX2HkeGy8`
- costanzo: `3cCoz_s9FJQ`, `4PzFmZdv0eQ`, `Z82EoBPzIWI`, `AOxrD6TihXU`
- berlusconi: `lR8tu6IDAh4`, `JHPX31v69NA`

Per usarli basta copiare lo schema di `editorial/briatore-3.json` (finestre,
`vector_description`, `summary`), poi `python3 build_payloads.py` e `./submit.sh`.
`build_payloads.py` accetta i gruppi `-2`, `-3` (usa `group.split('-')[0]` per i trascritti).

Ogni video ha tre sezioni: `clips` (max 40 s), `hooks` (max 15 s, per l'apertura
dei video), `micro` (max 15 s, 1-5 frasi: frasi dette, uscite criptiche,
passaggi su amore, soldi, conflitti).

## Contratto e difese
- `copyright` attivo su tutte: `zoom_percent 5`, `mirror true`, `old_tv_audio true`.
  Nell'endpoint è un oggetto, non un booleano.
- Destinazione: cartella della celebrità in `Clips/Saggezza`, sottocartella
  `20261213-interviste-<video_id>` per ogni video. Serve perché il reconcile della
  run cancella dalla destinazione gli artefatti fuori dal piano nuovo.
- `selection.mode=important` non è usabile (fail closed: analyzer non cablato),
  quindi finestre esplicite.
- `vector_description` non esiste nel DTO: le parole chiave finiscono in
  `tags`/`topics`, così entrano nel testo di ricerca dell'indice.

## File
- `editorial/<gruppo>.json` — selezione (topic, vector_description, summary, finestre).
- `build_payloads.py` — aggancia start/end ai cue (tolleranza 4 s), taglia agli
  hard limit 40 s / 15 s, scrive payload e output.
- `payloads/<gruppo>-<video>.json` — payload inviato a `/api/clips/process`.
- `output/<gruppo>-<video>.json` — JSON editoriale nello schema richiesto.
- `submit.sh`, `poll_all.sh` — invio e stato dei job.

## Limiti noti
- I tagli automatici ai 40/15 s accorciano alcune finestre: dove la finestra
  dichiarata era più lunga, il clip copre l'inizio del segmento (dove sta la frase
  che apre il riassunto). Il dettaglio è nel log di `build_payloads.py`.
- ASR: le trascrizioni di La Zanzara e di alcune interviste radio hanno errori
  evidenti. Per questo La Zanzara (`I6O2X8ZcjO0`) non è ancora usata.
- 16 sorgenti su 73 non hanno trascrizione: 13 `no_captions_on_video`,
  2 `yt-dlp failed`, 1 lingua auto-tradotta. Per queste non si possono scegliere
  finestre dal testo. Le strade possibili sono due: Whisper sul worker
  (`scripts/verify-whisper.sh` fa il probe dell'immagine; il modello non è
  installato in locale), oppure finestre date a mano video per video.
- Tre sorgenti gerry restano bloccate: `s-PvGKWskQI` (acquisition_failed),
  `kPTV2szTnNA` (no_captions_on_video), `vz1t3makAz0` (44 s, troppo corta).
- Le clip non sono state viste: la verifica è su conteggi Drive e indice, non
  sul contenuto delle immagini.
