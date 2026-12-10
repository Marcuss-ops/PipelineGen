# Sauce Walka — Rappers React To Sauce Walka's Arrest (2026-12-10)

English longform reaction roundup built from certified clips already in the
catalog. Final delivery is **r4**; r1-r3 are superseded iterations kept for
provenance.

## Final delivery — r4

- Job: `job_1796897758436238606_90089260` (SUCCEEDED, `final_video_delivered=true`)
- Drive: <https://drive.google.com/file/d/1FesJxZ9CMqlkjIYg_l39QgTmJN3kAxCb/view>
- Master: 523.386.010 byte, 24:38 (1.478.583 ms), 52/52 scene render, 0 failed
- Wall: 376 s (6:16); render 126,7 s; audio compile 96,8 s
- Payload: `payloads/sauce-walka-rappers-react-20261210-r4.generate.json`
- Drive folder: `sauce-walka-rappers-react-20261210-r4`
  (parent `1J_xUGo_bchzXDIGqSX04CU44c_Dm3SxS`)

### Structure

| Blocco | Contenuto | Segmenti |
|---|---|---|
| Intro | 8 microclip consecutive, `no_voiceover`, durata piena (9–19 s) | 8 |
| Commenti intro | 1 commento da 45 parole per clip | 8 |
| Corpo | 12 capitoli narrati da ~100 parole + 12 clip integrali (50–76 s) | 24 |
| Epilogo | 12 passaggi da 40 parole, uno per ogni clip del corpo | 12 |

Totale 52 segmenti (cap 100), 20 clip distinte, 1.929 parole generate
(target 2.040, minimo 1.428).

### Look e audio

- Glitch `amount 0.12`, `seed 7` (leggero)
- Grid Totti: `scope foreground`, `style lines`, `#9B8CD8`, 96 px, 1 px, 0.07
- SFX: `random_sfx_on_clip_start: true`
- Background `blur_source`, blur 30, zoom 1.1; foreground 72%
- Sottotitoli burn `inter_bold`, stroke `#5B2BD9`
- BGM `bgm4`, −26 dB, duck −30 dB sotto voce
- Voce `Velox Max`, lingua `en`

### Libreria clip

- 174 asset nel catalogo per "Sauce Walka" (8 video sorgente)
- 182 file nella cartella Drive canonica `Rap/Sauca Walka`
  (`1s5dNl6a5PvmtoKcWxtYqeorneTFGzJ6l`)
- 20 clip selezionate, tutte `assembly_ready=true`, `INDEXED` e presenti su
  Drive: 8 intro corte + 12 clip da 50–76 s.

## Iterazioni

| Run | Job | Esito |
|---|---|---|
| r1 | `job_1796895015742234312_6dab91bf` | SUCCEEDED 22:39, Drive `1gTnWQLX6W30uk_qy4LCmnKeTHvT3urN3`; prima versione, nomi meno controllati |
| r2 | `job_1796896516707397281_c8fc5f8d` | SUCCEEDED 6:58, Drive `1puSYGRFAcCCxgwJje5H0nTQ6TQeKuHQD`; regole nomi nel prompt |
| r3 | `job_1796897027516443677_11acbfaa` | primo tentativo CANCELLED dal Master in `PUBLISHING_DOCUMENTS`; retry API SUCCEEDED, Drive `1rD-_EgjQBEEoFRoquqHAgTd6seAxKD9w` |
| **r4** | `job_1796897758436238606_90089260` | **SUCCEEDED, consegna finale** |

## Nota di qualità del testo

Il modello locale `gemma4:e4b` scrive correttamente "Sauce Walka" nel corpo
(38 occorrenze), ma nelle 12 chiusure ha introdotto poche varianti:
"Sauce Walker" (1), "Paiso Paiso" (2), "Saul Swalker" (1) e "Albert Mondane"
(1). I capitoli del corpo e il capitolo su Sauce Lean sono corretti. Se serve
una versione audio completamente pulita anche nell'epilogo, il punto da
rifare è solo il blocco `epilogue-*` (gli r1-r4 condividono lo stesso impianto
visivo e le stesse 20 clip).

## Riproduzione

```bash
scripts/with-velox-auth python3 ops/jobs/sauce_walka_rappers_react_20261210/build_payload.py --verify --r4
VELOX_PREFLIGHT_ONLY=1 scripts/submit-and-poll.sh \
  ops/jobs/sauce_walka_rappers_react_20261210/payloads/sauce-walka-rappers-react-20261210-r4.generate.json \
  sauce_walka_rappers_react_20261210_r4 preflight-r4 --allow-server-revision
scripts/submit-and-poll.sh \
  ops/jobs/sauce_walka_rappers_react_20261210/payloads/sauce-walka-rappers-react-20261210-r4.generate.json \
  sauce_walka_rappers_react_20261210_r4 sauce-walka-rappers-react-20261210-r4 5400 --allow-server-revision
```
