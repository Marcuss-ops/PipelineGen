# Ticket 05 — I payload pinnano `concurrency: 1` e `render_concurrency: 1`, ignorando la config

**Data:** 2026-12-04
**Priorità:** P1 — 3–4 minuti per longform su `generate`
**Stato:** DONE (2026-12-04) — pin `script_params.concurrency` rimossi dai payload riusabili; lint e test impediscono che rientrino.
**Ambito:** `refactored/ops/jobs/**` (payload operativi) + `payloadlint`

## Problema

Il runner sa generare in parallelo, ma i payload della trilogia De Gennaro e della serie Gratteri dichiarano esplicitamente larghezza 1. Il pin vince sulla config: `script_generation_concurrency: 3` e `OLLAMA_NUM_PARALLEL=3` non vengono mai esercitati.

## Evidenza verificata

1. `ops/jobs/de_gennaro_trilogia_20261203/esperti-carte-de-gennaro-long-coda-v6.generate.json:80` — `"script_params": { ... "concurrency": 1 }`.
2. Stesso file, riga `734` — `"render_concurrency": 1`.
3. Grep sui payload della trilogia: **16 file** dichiarano `"concurrency": 1` alla riga 80 (`figlio-riina-*`, `contorno-*`, `esperti-*`, incluse le varianti `long-coda-v2..v6`).
4. `ops/jobs/gratteri_longform_20261203/gratteri-de-gennaro-listenability-chromatic-aberration-v8.generate.json:1197` — `"render_concurrency": 1` (la v1 lo ha alla riga 76).
5. `config.yaml:337` — `script_generation_concurrency: 3` (default che nessun payload usa).

## Soluzione

1. **Rimuovere i pin** dai payload invece di sostituirli: un payload che non dichiara `concurrency` eredita la config, e la prossima taratura non richiede di toccare 16 file. Se si preferisce essere espliciti, usare `3` allineato alla config.
2. `render_concurrency` passa a `2` **solo dopo** la certificazione VRAM del binario Chronon3d `ed8ccdb7b`; fino a lì resta 1. Non è un knob indipendente da `gpu_lanes`.
3. Aggiungere un controllo a `payloadlint`: warning quando un payload duplica un knob di config con un valore **inferiore** al default (è il pattern che ha causato questo ticket).
4. Non toccare i payload storici già eseguiti (sono artefatti di run): la modifica vale per i payload template riusati e per i nuovi.

## Criteri di accettazione

- Un run da ~55 scene con `concurrency: 3` porta `generate` nella forbice 1 m 45 s – 2 m 15 s (baseline 5–7 min).
- Nessuna scena troncata, ripetuta o con testo fuori budget (`min_words`/`max_words` invariati).
- **Determinismo**: a parità di seed e input, l'ordine di completamento non deve cambiare il testo prodotto; se lo cambia, il ticket va chiuso fissando l'ordine di applicazione e non alzando la concorrenza.
- `payloadlint` segnala il caso "pin inferiore al default" con un test dedicato.

## Esito implementazione (2026-12-04)

1. `internal/capabilities/scripts/payloadcheck/payloadcheck.go` — nuova warning `CONCURRENCY_PIN_BELOW_DEFAULT` per `script_params.concurrency < 3` e `output.render.render_concurrency < 2`; i default sono documentati accanto alle costanti e specchiano `config.yaml` + `OutputSpec.Normalize`.
2. Test: `payloadcheck_concurrency_pin_test.go` (pin 1/1 → due warning; omesso, 3/2 e 6/4 → nessun warning).
3. Il corpus reale ora riporta i pin (83 envelope su 216 hanno almeno un finding, molti preesistenti): il lint è la garanzia per i payload **nuovi**, senza riscrivere gli artefatti delle run passate.

**Completamento (2026-12-04)**: rimossa la chiave `script_params.concurrency: 1` da **26 payload riusabili** (18 della trilogia De Gennaro, 8 della serie Gratteri), lasciando intatti gli artefatti di run non riusabili. Ogni file è stato rivalidato con `json.loads` prima e dopo l'edit; un payload senza il pin eredita `script_generation_concurrency: 3`.

**Residuo intenzionale**: `render_concurrency: 1` resta nei payload della serie Gratteri perché il ticket lo subordina alla certificazione VRAM; `payloadlint` lo segnala ma non è un errore. La misura 1 m 45 s – 2 m 15 s richiede una run con `concurrency: 3`.
