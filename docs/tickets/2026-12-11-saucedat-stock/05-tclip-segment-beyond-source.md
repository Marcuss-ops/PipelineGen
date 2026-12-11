# 05 — Segmento tclip oltre la durata della sorgente (`q4Ay_5XzM7g`)

## Sintomo

Nella lavorazione precedente (clip Lunghe/Microclip per Sauce Walka / Lil
Durk), il job del video `q4Ay_5XzM7g` si fermava al 95% con un errore di
durata. Il piano dichiarava la fine del video a `27:33` (1653 s), ma il probe
misurava una durata leggermente inferiore; nella versione del payload che ha
fallito l'ultimo segmento arrivava a `27:52`. Il clip risultante aveva durata
reale inferiore a quella dichiarata e la validazione del job falliva.

## Evidenza

- `ops/jobs/sauce_walka_20261211/segments_q4Ay_5XzM7g.json`: `end` massimo
  `00:27:33`, cioè esattamente il limite dichiarato.
- `ffprobe` sulla sorgente: `duration=1653.xxx` (27:33), quindi un `end` a
  `27:33` è già al limite e qualunque arrotondamento verso l'alto lo supera.
- Il job falliva in modo non deterministico: a volte il clip veniva prodotto
  (troncato), a volte il probe rifiutava la durata dichiarata.
- Correzione applicata: `segments_q4Ay_5XzM7g_fix1.json` con l'ultimo
  intervallo `27:01–27:33`.

> Nota di verifica: il file `segments_q4Ay_5XzM7g.json` conservato oggi ha
> `max(end)=27:33`, non `27:52`. Il valore `27:52` apparteneva al payload/
> versione intermedia che ha fallito; per la diagnosi definitiva va confrontato
> il `segments` effettivamente inviato al job fallito, non solo il file
> corrente. La fix resta valida: clamp e validazione contro la durata misurata.

## Causa radice

Il builder dell'analisi (`ops/jobs/sauce_walka_20261211/build_analysis.py`) e/o
il planner dei segmenti accettano un `end_sec` derivato dalla trascrizione
senza clampare alla durata reale del media. La sorgente YouTube ha un outro/
silenzio oltre l'ultima battuta trascritta; il modello produce un timestamp
oltre la fine.

Non esiste una validazione `start < end <= duration` nel payload tclip prima
del submit: l'errore emerge solo a valle, dopo il download/render.

## Impatto

- Job finali falliti o parziali (95%) con spreco di download/render.
- Clip con durata dichiarata diversa dalla reale: i controlli di montaggio
  (packet-copy, PTS, copertura) possono rifiutarli.
- Il problema è sistemico per ogni sorgente con outro/silenzio finale.

## Fix completo

### Passo 1 — Clamp alla durata reale nel builder

In `build_analysis.py`, dopo aver letto la durata con ffprobe:

```python
duration = float(ffprobe_duration(path))  # durata MISURATA, non dichiarata
for seg in segments:
    seg["start"] = max(0.0, min(seg["start"], duration - 0.1))
    seg["end"]   = max(seg["start"] + 1.0, min(seg["end"], duration))
```

Regole:

- `end` non può superare `duration` (tolleranza massima 1 frame, es. 0.05 s);
- se `end - start < 1.0`, scartare il segmento o estenderlo all'indietro;
- loggare ogni clamp con `video_id`, `original_end`, `clamped_end`.

### Passo 2 — Validazione nel payload tclip

Prima del submit (`scripts/submit-and-poll.sh` o il builder del payload):

```python
assert 0 <= start < end <= duration + 0.05, (
    f"{video_id}: segmento {start}-{end} oltre la durata {duration}"
)
```

Il preflight tclip deve rifiutare il payload con un errore esplicito, non
lasciare che il job parta e fallisca al 95%.

### Passo 3 — Test

- Unit test del builder con una sorgente finta di 100 s e un segmento
  `95–105`: atteso `95–100`.
- Unit test con segmento interamente oltre la fine (`101–110`): atteso scarto
  o errore, mai un clip.
- Test del validatore payload: `end=duration+0.2` → errore.

### Passo 4 — Retry idempotente

Se un job è già fallito, correggere il JSON dei segmenti e risottomettere con
la stessa idempotency key **solo dopo** aver verificato che il payload sia
diverso; altrimenti il retry riusa il piano vecchio. Nel caso `q4Ay` è stato
usato il file `_fix1`.

## Verifica

```bash
ffprobe -v error -show_entries format=duration -of csv=p=0 <source>
python3 -c "import json; d=json.load(open('segments_..._fix1.json')); \
  print(max(s['end'] for s in d))"
# max(end) <= duration misurata
```

Poi preflight + submit:

```bash
VELOX_PREFLIGHT_ONLY=1 refactored/scripts/submit-and-poll.sh payload.json <project>
```

Il job deve arrivare a `SUCCEEDED` e il clip finale deve avere
`duration_ms` coerente con `end-start`.

## Prevenzione

- La durata sorgente è un dato di input obbligatorio per il planner, non una
  stima della trascrizione.
- Ogni payload che contiene `start_sec`/`end_sec` deve passare dal validatore
  prima del submit.
- Nel report del job, includere un check "segmenti dentro la sorgente" come
  metrica di qualità.

## Stato e chiusura residua (2026-12-11)

**Stato:** `CHIUSO-CODICE/TEST`; lookup durata obbligatorio, clamp/rifiuto pre-submit e test Python presenti; parallelismo default 5. Completamento: (1) eseguire `python3 -m unittest scripts/test_tclip.py`; (2) con API raggiungibile, simulare un segmento che termina oltre la durata e verificare il clamp, poi un segmento vuoto e verificare il rifiuto prima della submit; (3) fare un run controllato e verificare che concorrenza 5 resti entro i limiti worker/API e non aumenti retry o rate-limit. Conservare payload validato, job ID e misure. Il rollout aspetta il gate/deploy pulito descritto in [RUN-20261211](RUN-20261211.md).
