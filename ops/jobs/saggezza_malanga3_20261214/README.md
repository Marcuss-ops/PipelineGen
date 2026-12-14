# Saggezza — Corrado Malanga, terzo batch (2026-12-14)

Terzo batch Malanga. Stessa cartella Drive `Clips/Saggezza/Corrado Malanga`
(id `1cNmJFAKBaHTbAhcnNDoDMyuik2CsmvVv`). Il limite di 25k iscritti resta
rimosso su richiesta dell'utente. Cartelle batch precedenti:
`saggezza_malanga_20261214` (35 clip) e `saggezza_malanga2_20261214` (60 clip,
di cui 27 recuperate con ASR). Totale Malanga dopo questo batch: **165 file
in 15 video**.

- 5 video nuovi elaborati, 70 segmenti (14 per video: 8 clip + 3 hook +
  3 micro), tutti con `copyright` attivo.
- Fonte del testo: sottotitoli italiani originali completi per tutti e 5
  i video (provider `yt-dlp`, `source_language=it`, `is_original=true`).
  Nessun ASR necessario, nessuna finestra cieca. Finestre agganciate ai
  cue (snap ≤4 s). Limiti verificati dopo il build: clip ≤40 s,
  hook e micro ≤15 s, minimo 4 s. `bin/payloadlint`: ok, 5 envelope.
- Le clip non sono state guardate a vista: i tagli seguono solo i
  sottotitoli. I sottotitoli automatici possono sbagliare nomi rari
  (es. transcrizioni storpiate nei cue di origine).
- Sottocartelle: `20261214-malanga3-<video_id>`.
- Hook e micro stanno spesso dentro le clip lunghe dello stesso video:
  è lo stile già usato nei batch 1 e 2 (file distinti, finestre diverse).
- Verifica destinazione: `scripts/validate-clips-destination.sh` segnala
  `DESTINATION_OUTSIDE_CANONICAL_ROOT` per questa cartella (exit 3). È lo
  stato già noto della cartella Saggezza, già usata per le 95 clip dei
  batch 1/2. Nessuno spostamento è stato fatto.

## Job

| Payload | Job id | Segmenti | File su Drive |
|---|---|---:|---:|
| malanga-8CC3P4l1Huw | `job_1797251810305053400_3e07c2b8` | 14 | 14 |
| malanga-92wcHUYU22s | `job_1797251810372835230_d91f5ef1` | 14 | 14 |
| malanga-hCseWofk_Uo | `job_1797251810437204084_52bc8edb` | 14 | 14 |
| malanga-p6rI-kD9Ozo | `job_1797251810503302964_4ac83629` | 14 | 14 |
| malanga-SnmA2n8xkVQ | `job_1797251810572724819_4245c09b` | 14 | 14 |

Stato finale: 5 job `SUCCEEDED`, `terminal=true`, `prog=100` (poll reale:
`done`). Conteggio Drive verificato con `bin/admin drive-ls --recursive`:
cartella Malanga a 165 file in 15 sottocartelle-video (95 dei batch
precedenti + 70 di questo batch, 14 per ognuno dei 5 video nuovi).

## Sorgenti elaborate

| Video | Canale | Durata | Cue sottotitoli IT |
|---|---|---:|---:|
| `hCseWofk_Uo` | Link Yourself | 132 min | 2618 |
| `SnmA2n8xkVQ` | PIANETAVERDE | 115 min | 2648 |
| `p6rI-kD9Ozo` | Universo Sogni | 84 min | 1775 |
| `8CC3P4l1Huw` | Evoluchannel Davide Cristallo | 68 min | 593 |
| `92wcHUYU22s` | lamberto artigiani | 60 min | 1509 |

Iscritti dei canali: n.d. al probe (`yt-dlp` ha restituito NA;
il limite di 25k è rimosso, quindi non è un filtro).
Nessun video scelto è tra i 10 già lavorati nei batch 1/2
(verifica anti-duplicato eseguita: intersezione vuota).

## Sorgenti escluse (questa volta)

- TV/emittenti: Tag24 (`rerZk6Bvr4M`, `85VTLeMxttQ`), Rai FarWest
  (`e13v4DABurE`).
- Ipnosi su addotte terze (Neuronic Channel, Cryptalis, Daniele Cataldi
  `wnbDlsN_4Hs`, PIT `J2ZT2hchFts`, Operation Moksha `X3NHF1Ascwg`):
  colloqui ipnotici con persone, non interviste pubbliche a Malanga.
- TCT/meditazioni guidate e ritagli <20 min (clip già ritagliate da
  altri canali, troppo pochi momenti).
- Reupload/compilation (Il Mistero dell'Esistenza, fafanana23,
  EXTRATERRESTRIALS & SCI-FI, AnteAnima e simili) e PRIVATE MASTER.
- Vecchie registrazioni 2008/2010 ad audio scarso (`nTIngR2bTmY`,
  `-TuZQVQ1DR8`) e lunghi >150 min con alternative buone già disponibili
  (The Open Square 181 min, Roma 172 min, Evideon 180 min,
  Gaining Consciousness EN 255 min).
- `BwQbooOy4xk` (Centro Studi Akhenaton): sottotitoli quasi vuoti
  (29 cue su 113 min). Resta recuperabile con ASR su richiesta.
- `j0RlDWjcirw` (Silvano Trotta): apertura incoerente e nessun momento
  forte certo nelle scansioni complete dei cue.
- `-sXNGM0F4sI` (Evoluchannel, conferenza in nave): scartato per non
  duplicare lo stesso canale/evento; è stato preso `8CC3P4l1Huw`.
- `CZmci5dCBVs` (Dog Coach): canale ambiguo, Malanga non protagonista
  chiaro nel contenuto verificato.

## Audit trascrizione + ANN (70 nuove clip)

Script: `audit_ann.py` → `audit.json`, `audit.csv`, cache in
`audit_cache/`. Asset verificati: i 70 file malanga3 su Drive.

- Trascrizione italiana (`GET /api/clips/transcript?asset_id=...&language=it`):
  presente e non vuota **70/70**.
- Ricerca ANN (`POST /api/media/search`, query =
  `vector_description` editoriale, top 10): hit esatta **65/70**.
- Le 5 mancanti con query editoriale sono indicizzate lo stesso:
  con query = testo reale della trascrizione della clip, tutte e 5
  trovano l'asset esatto (rank 1, 1, 3, 4, 8). Nessun backfill
  lanciato: non serviva, come per le 95 dei batch precedenti.

## Nota sull'endpoint

Come nei batch precedenti, l'invio usa `/api/clips/process` in modo
`explicit`: i segmenti sono già scelti qui dai cue. Il modo `important`
usa sottotitoli YouTube + analizzatore LLM e fallisce chiuso senza
sottotitoli validi; non passa da solo all'ASR audio. In questo batch
i sottotitoli IT erano completi, quindi non è servito alcun ASR.
