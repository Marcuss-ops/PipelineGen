# Saggezza — Umberto Galimberti, batch 2026-12-14

Primo batch Galimberti in questo giro. Cartella Drive esistente
`Clips/Saggezza/Galimbe` (id `1JFriKTZ5q6s7rbs23DIMAuxx_LRoZGwN`,
nome tronco in Drive), già presente prima di questo lavoro.
Sottocartelle nuove: `20261214-galimberti-<video_id>`.

- 5 video nuovi elaborati, 70 segmenti (14 per video: 8 clip +
  3 hook + 3 micro), tutti con `copyright` attivo.
- Fonte del testo: sottotitoli italiani originali completi per tutti
  e 5 i video (provider `yt-dlp`, `source_language=it`,
  `is_original=true`). Nessun ASR necessario, nessuna finestra cieca.
  Finestre agganciate ai cue (snap ≤4 s). Limiti verificati dopo il
  build: clip ≤40 s, hook e micro ≤15 s, minimo 4 s.
  `bin/payloadlint`: ok, 5 envelope.
- Le clip non sono state guardate a vista: i tagli seguono solo i
  sottotitoli. I sottotitoli automatici possono sbagliare nomi rari
  (nei cue di origine compaiono storpiature, es. nomi propri).
- Sottocartelle: `20261214-galimberti-<video_id>`.
- Hook e micro stanno spesso dentro le clip lunghe dello stesso video:
  è lo stile già usato nei batch Malanga (file distinti, finestre diverse).
- Verifica destinazione: la cartella Saggezza è fuori dalla root
  canonica (avviso già noto, già usata per i batch Malanga). Nessuno
  spostamento è stato fatto.

## Lavoro precedente non duplicato

La cartella Galimbe conteneva già 15 file del video `19NjZoCqdhs`
("Galimberti spiega pulsioni, sentimenti ed emozioni"), con nomi
descrittivi non `yt_*`. Quel video non è stato incluso in questo batch.
I 5 video scelti sono nuovi: non sono `19NjZoCqdhs` e non compaiono
nei 108 video id già presenti nei batch saggezza esistenti in locale
(verifica anti-duplicato eseguita).

## Job

| Payload | Job id | Segmenti | File su Drive |
|---|---|---:|---:|
| galimberti-arVmczOyLpU | `job_1797254371254057380_f9f35dba` | 14 | 14 |
| galimberti-bz0AW5K5_GE | `job_1797254371328714771_013350d9` | 14 | 14 |
| galimberti-JpiuR5YeGN4 | `job_1797254371418040629_3ec19026` | 14 | 14 |
| galimberti-jRCrgo1Bh4c | `job_1797254371487391742_9114604c` | 14 | 14 |
| galimberti-ZeMal6pnR9s | `job_1797254371562106587_12d26c56` | 14 | 14 |

Stato finale: 5 job `SUCCEEDED`, `terminal=true`, `prog=100`
(poll reale: `done`). Conteggio Drive verificato con
`bin/admin drive-ls --recursive` sulla cartella Galimbe:
85 file in totale, di cui 70 nuovi `yt_*` (14 per ognuno dei 5 video
nuovi) + 15 vecchi di `19NjZoCqdhs` intatti.

## Sorgenti elaborate

| Video | Canale | Durata | Cue sottotitoli IT |
|---|---|---:|---:|
| `arVmczOyLpU` | MuschioSelvaggio | 79 min | 2236 |
| `ZeMal6pnR9s` | Alessandro Raggi | 68 min | 592 |
| `bz0AW5K5_GE` | Psicologia - Luca Mazzucchelli | 60 min | 1484 |
| `jRCrgo1Bh4c` | Marco Montemagno | 59 min | 1305 |
| `JpiuR5YeGN4` | Clinica Rizzola | 52 min | 1203 |

Iscritti dei canali: n.d. al probe (`yt-dlp` ha restituito NA;
il limite di 25k non è stato applicato, è solo informativo).

## Sorgenti escluse (questa volta)

- TV/emittenti e giornali: La7 (`MN7-1mN24Vc`, `VipbcfzO2wo`),
  La Repubblica (`LE1e_8bwoAg`), Tv2000it (`VQRbucAVcBQ`).
- Compilation/reupload/ritagli: Galimberti Mente, Silenzi Emotivi,
  Grandi Lezioni di Filosofia e Psicologia, Umberto Galimberti
  Podcast, QuelloCheDeviSapere, PsyMastery e simili (audio/video
  già ritagliati da altri, non interviste integre).
- Riserve buone non prese per tenere il batch a 5 video:
  `TBP7uFWOEdM` (Comune di Capannori, 62 min, 1451 cue, probe ok) e
  `BAQkBOcwsnU` (Rinascimento Culturale, 69 min, 1443 cue, probe ok).
  Restano recuperabili in un giro successivo senza ASR.

## Audit trascrizione + ANN (70 nuove clip)

Script: `audit_ann.py` → `audit.json`, `audit.csv`, cache in
`audit_cache/`. Asset verificati: i 70 file nuovi `yt_*` su Drive
(i 15 vecchi `19NjZoCqdhs` non sono `yt_*` e non sono stati auditati).

- Trascrizione italiana
  (`GET /api/clips/transcript?asset_id=...&language=it`):
  presente e non vuota **70/70**.
- Ricerca ANN (`POST /api/media/search`, query =
  `vector_description` editoriale, top 10): hit esatta **63/70**.
- Le 7 mancanti con query editoriale sono indicizzate lo stesso:
  con query = testo reale della trascrizione della clip, tutte e 7
  trovano l'asset esatto (rank 1, 1, 1, 1, 1, 1, 2). Nessun backfill
  lanciato: non serviva, come per i batch precedenti.

## Nota sull'endpoint

Come nei batch Malanga, l'invio usa `/api/clips/process` in modo
`explicit`: i segmenti sono già scelti qui dai cue. Il modo
`important` usa sottotitoli YouTube + analizzatore LLM e fallisce
chiuso senza sottotitoli validi; non passa da solo all'ASR audio.
In questo batch i sottotitoli IT erano completi, quindi non è servito
alcun ASR.
