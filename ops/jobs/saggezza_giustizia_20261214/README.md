# Saggezza — giustizia e misteri italiani (2026-12-14)

Tre temi chiesti dall'utente: 1) caso Gregori/Orlandi, 2) Stato e mafia
(De Gennaro, Contorno, Gratteri, Saviano), 3) processi e sentenze
(Cecchettin/Turetta, Impagnatiello, Paganelli, Sofia Stefani).
Piu' due video su Paolo Crepet arrivati durante il lavoro.

Le finestre vengono dalle trascrizioni, lette a mano. `copyright` attivo su
tutte (`zoom_percent 5`, `mirror true`, `old_tv_audio true`).

## Sorgenti (12 video, 109 segmenti)

| Tema | Video | Canale | Iscritti | Seg. | Job | Drive |
|---|---|---|---:|---:|---|---:|
| Gregori | `ptzpRoQ2LM0` Sulle tracce di Mirella Gregori | Roberta Bruzzone | 224k | 12 | `job_1797240214878190523_f1e0cc96` | 12/12 |
| Orlandi | `u2wkb1evW7k` Ep.136 Il caso Orlandi | Muschio Selvaggio | 1,15M | 11 | `job_1797240214954103531_101fbadf` | 11/11 |
| De Gennaro | `vDPVKsxdQ-g` I misteri dell'antimafia, parte 1 | Italia Mistero | 130k | 10 | `job_1797240214702434535_d9f20569` | 10/10 |
| Gratteri | `BtBOXdzsLz8` Ep.106 Parliamo di mafia col magistrato | Muschio Selvaggio | 1,15M | 10 | `job_1797240214798786440_1c58cb2a` | 10/10 |
| Saviano | `-l8IMSZFgDc` Saviano passa dal BSMT | The BSMT | 951k | 9 | `job_1797240215183408160_bb489e08` | 9/9 |
| Contorno | `yPCdiaOyFDI` Parla il pentito Totuccio Contorno | Archivio Criminale | 28k | 10 | `job_1797240215024996894_49b3515d` | 10/10 |
| Cecchettin | `G90enTlEHy8` L'amore per Giulia, oltre Giulia | il fienile | 27,9k | 9 | `job_1797240214612370539_bf4a35fb` | 9/9 |
| Paganelli | `DjTEiQECASA` L'ultima udienza del processo | Fanpage.it | 3,35M | 8 | `job_1797240215092210607_1cfde1d5` | 8/8 |
| Stefani | `Efd9DmtOifc` Parla la madre di Sofia Stefani | Canale 122 | 54,7k | 9 | `job_1797240215258444622_a4298df0` | 9/9 |
| Impagnatiello | `0HFy4Oa5Q_s` Il femminicidio di Giulia Tramontano | Bugalalla Crime | 339k | 8 | `job_1797240215344662376_a4636765` | 8/8 |
| Crepet | `zAH2g_QyyrI` Social vietati agli adolescenti | Sette Vite | 51,6k | 8 | `job_1797242601882230730_a0671138` | 8/8 |
| Crepet | `Bc-5sEgWdZM` Violenza giovanile, l'analisi | La7 Attualità | 1,63M | 5 | `job_1797242601923924880_6bcc81df` | 5/5 |

11 job su 12 SUCCEEDED con `delivery.terminal: true`. `yPCdiaOyFDI` (Contorno)
ha chiuso FAILED con `delivery_timeout: drive_pending=2`: al controllo i
10 MP4 sono sulla cartella, quindi non l'ho reinviato (un reinvio avrebbe
creato doppioni). E' lo stesso difetto della barriera di consegna a 15 minuti
gia' visto il 13/12 e il 14/12.

Verifica fatta con `bin/admin drive-ls --recursive` sulle nove cartelle.
Tutti i conteggi coincidono con i segmenti inviati.

## Cartelle di destinazione

Nuove, create sotto `Clips/Saggezza` (`1zXTzVAzeveuzDJvwRL5lDQSDtlxmXiK4`):

- `Mirella Gregori ed Emanuela Orlandi` `1e3lL_A3U5DUs1kmKfXnZtmad9Npvxx9Z` (23 file)
- `Giulia Cecchettin` `1tsNcdRc0VllLEeuAqbUZi3YQPMbxv0Sk` (9)
- `Pierina Paganelli` `16xZHCaGIszQYUxF7B49VmiH2fRr-JgEC` (8)
- `Sofia Stefani` `1218e2owyyN78f3iWb7ETSVlPqSk6uObb` (9)
- `Giulia Tramontano` `1FtaVZq54gZP_J7DhkBQ67s2iIZabf9cM` (8)
- `Paolo Crepet` `13KRgF0Tj-uDDiqSKShSPGZERapipI6ed` (13)

Gia' esistenti: `De Gennaro` `1QoYtmTOUHD0w7aLNDCx846StULFEHJDI` (487),
`Gratteri` `1oW6xyqgA9Q-vb2K0eucM4bwCiZrwDqFS` (124), `Saviano`
`1tsQmRFrMjIgVbSO4iQ2bicYymtpXDlNt` (16), `Mafia`
`1OL17zOidQ-2o0WLXfXyEVBn_uGrsKp99` (152).

Ogni video ha la sottocartella `20261214-giustizia-<video_id>`.

## Scelte editoriali

- Canali solo sopra i 25k iscritti. Scartati: Indagini Aperte (24,6k),
  Podcast Criminale (60), Il Corriere della Pera (144), FUCINA podcast (2,6k),
  Dentro le Mafie (123), L'Impero Invisibile (1,9k), Mafia d'Italia (1,1k),
  Crimeonair (722), HoshiCrime (7,2k).
- Emittenti televisive: scartate Rai, Mediaset, Sky, TG La7 e Tag24, tranne
  il video La7 che l'utente ha chiesto per link. Quel video e' al 100% di
  proprieta' dell'emittente: va trattato con attenzione in pubblicazione.
- Impagnatiello non ha fonti non-TV con iscritti sufficienti: il tema e'
  coperto con il video Bugalalla Crime su Giulia Tramontano.
- Finestre allineate ai confini dei cue. Nessuna finestra duplicata dentro lo
  stesso video (controllo automatico in `build_payloads.py`).
- Durate: clip <= 40 s, hook <= 15 s, micro <= 15 s. Il builder accorcia le
  finestre troppo lunghe sul cue precedente e lo scrive in output.

## File

- `sources.json` — video scelti (gruppo, url, titolo).
- `transcripts/<gruppo>/<video>.json` — trascrizioni da
  `GET /api/clips/transcript?language=it` (12 su 13 disponibili).
- `editorial/<gruppo>-<nome>.json` — selezione letta a mano (topic,
  `vector_description`, `summary`, finestre). Schema:
  `clips`, `hooks`, `micro`.
- `build_payloads.py` — aggancia start/end ai cue (tolleranza 4 s), taglia agli
  hard limit, scrive `payloads/*.json` e `output/*.json`.
- `submit.sh`, `submit_all.sh`, `poll.py`, `jobs.json` — invio e stato.
- `tx.py` — lettura trascritti: `grep`, `range`, `info`.

## Limiti noti

- `Bc-5sEgWdZM` (La7) non ha sottotitoli: nessuna trascrizione disponibile.
  Le 5 finestre sono a tempo e coprono quasi tutta l'intervista (0:20-3:00).
  I confini non seguono le frasi. E' l'unico video senza selezione dal testo.
- Le trascrizioni automatiche (Canale 122, Italia Mistero, Fanpage, Bugalalla)
  spezzano le frasi: alcuni tagli partono o finiscono a meta' frase. Dove il
  testo era umano (Muschio Selvaggio, il fienile, Sette Vite) i confini sono
  migliori.
- Non ho guardato le clip: la verifica e' su conteggi Drive e stato dei job,
  non sul contenuto delle immagini.
- `DjTEiQECASA` (Fanpage) e' una diretta di cronaca giudiziaria, non
  un'intervista: le clip sono commento dei giornalisti in attesa del verdetto.
