# Saggezza — Corrado Malanga, secondo batch (2026-12-14)

Continua il batch `saggezza_malanga_20261214`. Stessa cartella Drive
`Clips/Saggezza/Corrado Malanga` (id `1cNmJFAKBaHTbAhcnNDoDMyuik2CsmvVv`).
Il limite di 25k iscritti resta rimosso su richiesta dell'utente.

- 4 video nuovi elaborati, 33 segmenti, tutti con `copyright` attivo.
- Finestre agganciate ai cue (tolleranza 4 s). Limiti verificati dopo il
  build: clip ≤40 s, hook e micro ≤15 s.
- Le clip non sono state guardate a vista: i tagli seguono solo i sottotitoli.
- Sottocartelle: `20261214-malanga2-<video_id>`.

## Job

| Payload | Job id | Segmenti | File su Drive |
|---|---|---:|---:|
| malanga-4s7AR9k6Rck | `job_1797246660122634907_d8c9892f` | 8 | 8 |
| malanga-fJkLLRZiMhQ | `job_1797246660187926483_c9922e6a` | 8 | 8 |
| malanga-I2vaPdSLRfI | `job_1797246660253759329_0f921321` | 9 | 9 |
| malanga-xTmWkJP2JAE | `job_1797246660317537509_770acfd3` | 8 | 8 |

Stato finale: 4 job `SUCCEEDED`, `terminal=true`. Conteggio Drive verificato
con `bin/admin drive-ls --recursive`: cartella Malanga a 68 file in 8
sottocartelle (35 del primo batch + 33 di questo).

## Sorgenti elaborate

| Video | Canale | Iscritti | Durata |
|---|---|---:|---:|
| `xTmWkJP2JAE` | Symposium Podcast | 150.000 | 52:53 |
| `I2vaPdSLRfI` | Eye on the History | 47.700 | 1:49:23 |
| `fJkLLRZiMhQ` | Becciolini Network | 42.700 | 1:07:44 |
| `4s7AR9k6Rck` | Zainz Tv | 10.900 | 1:22:27 |

## Sorgenti escluse (questa volta)

| Video | Canale | Iscritti | Motivo |
|---|---|---:|---|
| `OlTggTqzwwI` | Spazio Interiore | 35.000 | Sottotitoli quasi vuoti (13 cue su 94 min): niente finestre affidabili |
| `6nCMU6UupQQ` | TVCITY Oltre la storia | 31.600 | Sottotitoli quasi vuoti (21 cue su 82 min): niente finestre affidabili |
| `Mhk0zdEoJ2s` | Mario Lorenzini - Interviste | 965 | Canale troppo piccolo |
| `BtwRqdCMGj4`, `0tibYn3xXHM` | MePiù | 826 | Canale troppo piccolo |
| `o7PWAT53ytQ` | AUDIOLIBRI - Corrado Malanga Experience Com | 1.580 | Ripubblicazione di Red Ronnie |
| `BwQbooOy4xk` | Centro Studi Akhenaton | 3.680 | Canale piccolo |
| `D-SNMFHrdN8` | Ipnosi Naturale - Caruso Colzi | 6.640 | Canale piccolo, sottotitoli tradotti |
| `-TuZQVQ1DR8` | Archivio Malanga | 6.980 | Vecchia registrazione 2010, audio scarso |
| `ggGjfylm51M` | Oltre la Terra | 3.930 | Canale piccolo |
| `FTfvVnZZmA8` | Mr Theta | 5.860 | Canale piccolo |
| `u6nYzbtZ4_g`, `4oeO-JtwcUo` | Spoletolistica | 4.870 | Canale piccolo |
| `OGEVujwWD8k` | Prossemica.Tv | 6.280 | Canale piccolo, sottotitoli in inglese |
| `rerZk6Bvr4M` | Tag24 | — | Emittente TV, esclusa come nel batch precedente |

Resta possibile elaborare `OlTggTqzwwI` e `6nCMU6UupQQ` con finestre a
tempo (blind), come fatto per il video La7 nel batch giustizia.

## Aggiornamento ASR: i 2 video senza sottotitoli sono ora elaborati

Su richiesta dell'utente i 2 video esclusi sopra sono stati recuperati con
trascrizione audio vera (ASR), non con finestre cieche a tempo.

- Audio scaricato con yt-dlp; trascrizione con il demone Whisper residente
  (`/run/velox-whisper/whisper.sock`, modello `large-v3-turbo` su GPU
  RTX A4000), lingua italiana forzata. Il demone cancella le richieste dopo
  300 s, quindi l'audio è stato tagliato in pezzi da 240 s e poi rifuso con
  gli offset giusti; nessun pezzo mancante e nessuna sovrapposizione oltre
  1 s ai confini dei pezzi. Script: `asr_loop.py` (copia di lavoro in
  `/tmp/malanga_asr/`).
- `OlTggTqzwwI` (Spazio Interiore, 35k): 1021 cue, fine 1:34:01 su audio di
  94:01. Job `job_1797248622429566474_1f2d5435`, 14 segmenti, 14 file su Drive.
- `6nCMU6UupQQ` (TVCITY Oltre la storia, 31,6k): 745 cue, fine 1:21:22 su
  audio di 81:55 circa. Job `job_1797248622469405731_bf433d4f`, 13 segmenti,
  13 file su Drive. Il vecchio file sottotitoli quasi vuoto è conservato come
  `6nCMU6UupQQ.subtitle-empty.json`.
- Entrambi i job `SUCCEEDED`, `terminal=true`. `payloadlint` ok su tutti e
  6 gli envelope del batch. Limiti rispettati: clip ≤40 s, hook/micro ≤15 s,
  minimo 4 s, blocco copyright su tutti i segmenti.
- Sottocartelle Drive: `20261214-malanga2-OlTggTqzwwI` (14 file),
  `20261214-malanga2-6nCMU6UupQQ` (13 file).
- I tagli non sono stati guardati a vista: le finestre seguono le cue ASR.
  L'ASR può sbagliare nomi rari (es. "maldasena", "Zucco" per Mazzucco).

### Nota sull'endpoint /api/clips/process

L'utente ha chiesto perché l'endpoint non avesse fatto tutto da solo.
Dal codice (`selection.mode`, `segment_selection.go`):

- modo `explicit` (quello usato dai nostri payload): usa i segmenti già
  scelti nel payload. Non sceglie finestre e non trascrive il video intero.
- modo `important`: scarica i sottotitoli YouTube e li manda a un analizzatore
  LLM per trovare i momenti. Senza sottotitoli validi fallisce chiuso
  (`ErrSubtitleUnavailable`), non passa all'ASR audio da solo.

Per questo i 2 video senza sottotitoli richiedevano ASR esterno e scelta
editoriale delle finestre, come fatto qui.

## Audit trascrizione + ANN (tutti i batch Malanga, 2026-12-14)

Script `audit_ann.py`, risultati in `audit.json` / `audit.csv`, cache in
`audit_cache/`. Per ogni file su Drive (95) si ricava l'`asset_id` dal nome
(`yt_<vid>_<start>_<end>_v1`), poi:

1. `GET /api/clips/transcript?asset_id=…&language=it` deve dare `ok:true`,
   lingua `it`, testo non vuoto.
2. `POST /api/media/search` in modo `ann` con query dalla
   `vector_description` editoriale deve restituire l'asset esatto in top 10.

Risultati finali:

| Controllo | Esito |
|---|---:|
| Clip totali verificate | 95 (35 batch 1 + 60 batch 2) |
| Trascrizione italiana presente e non vuota | 95/95 |
| Hit ANN esatta con query editoriale | 93/95 |
| Hit ANN con query = testo reale della trascrizione | 95/95 |

Le 2 clip senza hit con la query editoriale corta sono micro-clip dentro un
passaggio già coperto da una clip lunga vicina:

- `yt_6nCMU6UupQQ_4664_4677_v1` — query corta "porta sfondato non richiude
  problema ragazzi scientifico" non la trova in top 10; con il testo reale
  ("abbiamo sfondato una porta… mi puoi ammazzare, puoi ammazzare Filippo")
  la ricerca ANN la trova al 1° posto.
- `yt_OlTggTqzwwI_4112_4121_v1` — query corta su Shiva/Vishnu non la trova;
  con il testo reale ("siamo tantissimi, molti più di voi") la trova al 1°
  posto.

Conclusione: le 95 clip hanno trascrizione italiana indicizzata; la ricerca
ANN le trova tutte con le parole reali del parlato. Con la sola query
editoriale corta 93/95 sono in top 10. Per queste 2 non serviva backfill:
la traccia c'era già, era la query a essere debole. Nessun
`text-tracks-backfill` è stato lanciato.

Conteggi per video (file su Drive, tutti verificati): FC_WZAGpPyE 9,
HFGDKlo5RUs 9, TPp1Uydq9fY 8, ye-Fa5_UIjE 9, xTmWkJP2JAE 8, I2vaPdSLRfI 9,
fJkLLRZiMhQ 8, 4s7AR9k6Rck 8, OlTggTqzwwI 14, 6nCMU6UupQQ 13. Totale 95.

## Aggiornamento: terzo batch Malanga (2026-12-14)

Altri 5 video Malanga sono stati elaborati nel batch
`saggezza_malanga3_20261214`: 70 nuove clip, 5 job `SUCCEEDED`
(`terminal=true`), sottotitoli IT completi (nessun ASR necessario).
Cartella Malanga su Drive aggiornata: **165 file in 15 video**
(95 di questo documento + 70 del terzo batch). Audit del terzo batch:
trascrizione italiana 70/70, hit ANN 70/70 (65/70 con query editoriale,
5/5 recuperate con il testo reale della trascrizione).
