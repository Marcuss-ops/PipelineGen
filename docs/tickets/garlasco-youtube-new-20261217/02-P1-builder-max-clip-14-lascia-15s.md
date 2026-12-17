# 02 — [P1] `clips_payload_builder` con `max_clip: 14` lascia passare segmenti da 15 s

**Data:** 2026-12-17
**Stato:** RISOLTO (2026-12-17)
**Area:** `ops/tools/clips_payload_builder.py` (`_process_editorial`, `round_end_down`, `validate_payloads`)

## Evidenza misurata

Batch `ops/jobs/garlasco_youtube_new_20261217` con `max_clip: 14` negli
editoriali (requisito utente: tutte le clip **sotto i 15 s**). Dopo il primo
build:

```text
garlasco-NnaoioJ0yIc: 9 segmenti (5 clip, 2 hook, 2 micro) | coverage=OK
  ATTENZIONE 1: dichiarata 15s, tagliata a 15s (max 15s)
```

e nel payload:

```text
('garlasco-NnaoioJ0yIc.json', 'hook', '02:12', '02:27', 15)
('garlasco-NnaoioJ0yIc.json', 'hook', '01:13', '01:28', 15)
total 82 max 14 → prima del fix: max 15, 2 segmenti >= 15 s
```

## Causa e impatto

- Il dizionario `limits` di `_process_editorial` applica `max_clip` a
  `clips`. `hooks` e `micro` hanno un cap fisso a 15 s. Quindi una hook
  da 15 s è conforme al cap effettivo calcolato oggi.
- La tolleranza di +1 s consente di tentare lo snap e il taglio di un
  intervallo editoriale più lungo. Il filtro dei cue nella stessa fascia
  rende il log ambiguo, ma `round_end_down` riduce già l'output al cap di
  categoria e la guardia finale è stretta su quel cap.
- `validate_payloads` applica un confronto stretto. La CLI
  `--validate-job` lo chiama senza leggere `max_clip` dagli editoriali e
  usa quindi anche per le clip ordinarie i valori predefiniti.

Il batch richiedeva un massimo globale di 14 s. I due output da 15 s
passavano la validazione e avrebbero violato tale requisito.

## Workaround applicato nel batch

In `ops/jobs/garlasco_youtube_new_20261217/gen.py` hooks e micro sono stati
limitati a `MAX_CLIP` (14) invece di 15, poi rebuild:

```text
total 82 max 14 >=15 0
validate ... 0 violazioni
```

## Soluzione passo-passo

1. In [`clips_payload_builder.py`](../../../ops/tools/clips_payload_builder.py)
   condividere il calcolo della policy tra generazione e validazione. Con
   `max_clip` assente mantenere 40 s per `interview` e 15 s per `hook` e
   `micro`. Con `max_clip=N` usare `N` per `interview` e
   `min(N, 15)` per `hook` e `micro`. Rifiutare valori non interi o
   inferiori al minimo di 4 s e riportare il file editoriale nel messaggio.
2. Con il cap effettivo, accettare un intervallo dichiarato fino al cap e
   rifiutare l'eccesso prima dello snap. Per un intervallo valido il cui snap
   oltrepassa il limite, scegliere l'ultimo cue ammissibile e, se manca,
   usare il limite del taglio. Applicare insieme i limiti di durata sorgente
   e di output con timestamp interi, quindi ricontrollare
   `4 <= end-start <= cap` sul risultato serializzato. Riferire nel warning
   l'intervallo realmente scritto. Se la sorgente non permette 4 s validi,
   usare la raccolta errori di `build_files` prima di qualunque scrittura.
3. In `--validate-job` risolvere per ogni payload il medesimo editoriale
   tramite gruppo, URL/ID e relazione base/append. Usare la policy di
   quell'editoriale per i segmenti che ha generato. Un job può avere cap
   diversi per video e il file append può definire il proprio. Per payload
   storici senza editoriale dichiarare i default usati. Se il riferimento
   esiste ma è ambiguo o invalido, produrre una violazione. Tenere la policy
   negli artefatti locali se serve alla riproducibilità, preservando il
   contratto JSON stretto di `/api/clips/process`.
4. Riprodurre il caso in una copia temporanea del batch. Portare una hook
   a 15 s e verificare il rifiuto del build senza file nuovi o mutati.
   Inserire poi un payload già serializzato con la stessa hook e verificare
   che `--validate-job` esca con codice 1. Ripristinare l'editoriale e
   usare la copia integra per il confronto con la consegna.

## Verifica che chiude il ticket

- Eseguire `python3 -m pytest ops/tools/tests/test_clips_payload_builder.py -q`
  con regressioni per 14 e 15 s, snap su cue a +15, arrotondamenti di mezzo
  secondo, durata sorgente minima, micro, append, batch con cap diversi e
  batch storico senza override.
- Eseguire il builder sulla copia integra e poi
  `python3 ops/tools/clips_payload_builder.py --job-dir "$JOB_COPY" --validate-job`.
  Un controllo indipendente sulle differenze dei timestamp nei `segments`
  deve trovare 10 payload, 82 segmenti e zero durate superiori a 14 s.

## Chiusura (2026-12-17) — RISOLTO

Commit: `90890c8cf`.

- `ops/tools/clips_payload_builder.py` centralizza `editorial_limits(max_clip)`
  e `category_limit`: con `max_clip=N` il cap vale per tutte le categorie
  (clip, hook, micro) con `min(N, 15)` per hook/micro; un valore dichiarato
  oltre il cap fallisce la build prima di qualsiasi scrittura. Aggiunta la
  validazione fail-closed della durata dichiarata e risoluzione del cap per
  payload in `--validate-job` tramite editoriale (base/append) e override
  per-item di `speakers` (precedenza anche su `[]`).
- Rimossi i workaround locali: `gen.py` del batch usa `editorial_limits(14)` e
  produce 82/82 segmenti <= 14 s.

Verifica:

```text
$ python3 ops/jobs/garlasco_youtube_new_20261217/build_payloads.py --job-dir ops/jobs/garlasco_youtube_new_20261217 --validate-job
0 violazioni (10 payload, 82 segmenti, max 14 s)
$ python3 -m pytest ops/tools/tests/test_clips_payload_builder.py -q
22 passed
```
