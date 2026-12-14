# 09 — La stima di durata del builder sbaglia di 2-5 minuti

## Cosa è successo

`build_series.py` stima i minuti così:

```python
estimate_minutes = round(clips_ms / 60000 + params["target_words"] / 3.134 / 60, 1)
```

Con 4870 parole di target la stima dice ~40 minuti. Le durate misurate dei
quattro run sono state:

| Payload | Stima builder | Durata reale |
|---|---|---|
| massive-raid `-v3` | 40.3 min | 35.58 min |
| snitched-on-himself `-v3` | 39.7 min | 33.40 min |
| raid-traphouse-life `-v4` | 38.7 min | 33.00 min |
| press-conference-viral `-v4` | 38.3 min | 33.00 min |

Il tasso reale è circa 4.0 parole al secondo sulla traccia finale, non 3.134,
e il modello scrive meno parole del target: due cause che si sommano.

## Perché fa danni

La stima è stata usata per decidere che un payload era "a posto" (38-40 min).
Tre video su quattro sono poi usciti sotto il minimo di 35 minuti, con un
costo di ~25 minuti di render per ogni tentativo.

## Fix proposto

- Usare nella stima il tasso misurato (4.0 w/s) e il rapporto medio
  parole_reali/target (~0.89), oppure leggere la durata reale da
  `result.result.canonical_timeline.duration_us` dopo il primo run.
- Aggiungere al builder una soglia: `estimate_minutes < 38` → errore, così il
  payload non parte senza margine.

Valori di riferimento utili per i prossimi job di questa serie: durata ≈
durata_clip + parole_target × 0.89 / 4.0.
