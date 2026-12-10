# 03 — Sorgente YouTube geo-bloccata: nessun preflight, il run muore al download

**Data:** 2026-12-10
**Priorità:** P2 (una URL su 18 non è processabile; senza esclusione manuale
avrebbe fatto fallire l'intero run)
**Osservato durante:** preparazione del run Belén
**Area:** `internal/capabilities/assets/stock` (submit), probe sorgenti
**Stato:** FIXED (2026-12-10, vedi §6)

---

## 1. Cosa è successo

La URL `https://www.youtube.com/watch?v=e3aj0BGr4QE` (intervista Belén, lista
fornita dall'operatore) risponde a `yt-dlp` con:

```text
ERROR: [youtube] e3aj0BGr4QE: The uploader has not made this video available in your country
This video is available in Italy, San Marino, Holy See (Vatican City State).
You might want to use a VPN or a proxy server (with --proxy) to workaround.
```

L'ho esclusa manualmente dal payload; le altre 17 sorgenti sono state
processate. Se fosse rimasta nella lista, `stage_sources` avrebbe fallito e —
per il comportamento del ticket [01](01-una-sorgente-lenta-uccide-il-run.md) —
l'intero run da 600 s sarebbe stato marcato `FAILED`.

## 2. Causa

`POST /api/stock-pipeline/run` valida schema, URL, contratto durate e path, ma
non verifica la disponibilità della sorgente. L'unico punto che scopre la
restrizione geografica è `yt-dlp` durante lo staging, cioè dopo che il job è
stato accettato (`202 QUEUED`) e dopo che le altre sorgenti hanno iniziato a
scaricare.

## 3. Impatto

- L'operatore scopre il problema solo dal fallimento del job, non dal submit.
- Con una lista eterogenea basta una URL geo-bloccata per perdere l'intero run.
- Non c'è modo di marcare una sorgente come "opzionale/skip" nel payload.

## 4. Criterio di accettazione

1. Il submit (o un preflight dedicato) probe-a le sorgenti dirette e riporta
   `unavailable_in_region` con la lista delle URL, **prima** di accodare il job.
2. In alternativa, `direct_urls` accetta una modalità `skip_unavailable` che
   esclude la sorgente e ricalcola il contratto durate sul numero effettivo di
   sorgenti, riportando l'elenco degli esclusi nel job result.
3. Test: una URL che risponde con restrizione geografica non fa fallire le
   altre.

## 5. Evidenza

- Output `yt-dlp --skip-download --print` del 2026-12-10 (sopra).
- Payload effettivo con 9 sorgenti Belén invece di 10:
  `ops/jobs/belen_stefano_stock_20261210/belen.stock-run.json`.

---

## 6. Chiusura (2026-12-10)

**Stato: FIXED (criterio 1 + criterio 2; test + prova live).**

- Nuovo `POST /api/stock-pipeline/preflight` (`handler.go`): probe-a le
  `direct_urls` prima dell'enqueue e risponde con `sources[]`,
  `unavailable[]` e `unavailable_in_region[]`. Un probe lento è marcato
  `inconclusive` e NON viene trattato come geo-block.
- `skip_unavailable_sources` nel payload: in `enrichDirectURLDurations` le URL
  con restrizione geografica vengono rimosse prima del planning, il contratto
  durate si ricalcola sulle sorgenti effettive e l'elenco finisce in
  `source_errors` / `ExcludedSources`.
- Test: `core/source_availability_test.go` (classificatore + filtro),
  `stock/handler_preflight_test.go` (endpoint 200 con una URL bloccata e una
  disponibile). Passano.
- Prova live: `e3aj0BGr4QE` → `available=false, unavailable_in_region=true`;
  l'altra URL resta processabile (`unavailable` non la contiene).
