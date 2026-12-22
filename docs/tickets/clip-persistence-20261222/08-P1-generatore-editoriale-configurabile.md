# CP-08 · Un solo generatore editoriale configurabile per tutti i batch

**Stato:** APERTO · P1 · proposto il 2026-12-22
**Area:** `ops/tools/`, `ops/jobs/*/gen.py`, `ops/jobs/*/submit.py`, `ops/tools/clips_payload_builder.py`
**Evidenza:** Malanga ha mostrato rischio di contaminazione con generatori copiati da Garlasco.

[Indice della wave](00-INDEX.md) · Correlati: [CP-09](09-P1-discovery-transcript-preflight.md), [CP-11](11-P1-orchestratore-unico-resume.md), [CP-13](13-P2-chiavi-idempotenti-gitleaks.md)

## Problema

Ogni batch ha copie locali di `gen.py` e `submit.py`. Quando vengono copiate da
un batch precedente, portano con sé soglie, prefissi, lingue e regole di
copyright del batch originale. La configurazione effettiva non è versionata e
la chiave di idempotenza non deriva in modo verificabile da essa.

## Causa radice

La logica applicativa vive dentro la cartella del job insieme ai dati. Non c'è
un confine fra “codice condiviso” e “configurazione del batch”.

## Struttura target

```text
ops/
├── tools/
│   ├── clips_discover.py          # da CP-09
│   ├── clips_preflight.py         # da CP-09
│   ├── clips_generate.py          # nuovo, unico
│   ├── clips_payload_builder.py   # esiste, validatore canonico
│   ├── clips_submit.py            # nuovo, unico
│   ├── clips_wait.py              # esiste
│   ├── clips_finalize.py          # da CP-07
│   ├── clips_verify.py            # esiste
│   └── clips_batch.py             # da CP-11
└── jobs/
    └── malanga_interviste_20261222/
        ├── batch.json
        ├── sources.json
        ├── transcripts/
        ├── editorial/
        ├── payloads/
        ├── jobs.json
        ├── attempts.jsonl
        ├── verify-result.json
        └── REPORT.md
```

La cartella del job contiene **solo configurazione, dati e risultati**. Nessun
`gen.py` o `submit.py` locale.

## Schema `batch.json`

```json
{
  "schema_version": 1,
  "batch_id": "malanga-interviste-20261222",
  "editorial": {
    "subject": "Corrado Malanga",
    "fallback_prefix": "Malanga",
    "language": "it",
    "people": ["Corrado Malanga"],
    "keywords": ["coscienza", "ipnosi", "interviste"]
  },
  "discovery": {
    "exclude_known": true,
    "require_original_transcript": true
  },
  "limits": {
    "max_segments_per_video": 40,
    "clip_max_s": 40,
    "hook_max_s": 15,
    "micro_max_s": 10
  },
  "copyright": {
    "zoom_percent": 5,
    "mirror": true,
    "old_tv_audio": true
  },
  "verification": {
    "inventory_scope": "batch_subset",
    "require_drive": true,
    "require_index": true,
    "allow_missing_receipt": false
  },
  "revision": 1
}
```

## Soluzione passo per passo

### 1. Estrarre la generazione

Spostare la logica dei `gen.py` dei sei batch in
`ops/tools/clips_generate.py`. La funzione pubblica deve essere:

```python
generate(batch_cfg: dict, sources: list[dict], transcripts: dict) -> EditorialPlan
```

Nessuna lettura da `os.environ` per valori editoriali: tutto viene da
`batch.json`.

### 2. Estrarre il submit

Creare `ops/tools/clips_submit.py` con:

```text
clips_submit.py --job-dir <dir> --idempotency-prefix <prefix> [--dry-run]
```

La chiave di idempotenza è calcolata come:

```text
SHA256(canonical_json(batch.json) + "|" + source_identity + "|" + revision)
```

`revision` è incrementata solo per una nuova elaborazione intenzionale. Due
batch con lo stesso contenuto non possono generare chiavi diverse per caso.

### 3. Validazione della configurazione

Prima di qualunque generazione, `clips_generate.py` verifica:

- `schema_version` supportato;
- `batch_id` univoco;
- `language` coerente con `require_original_transcript`;
- limiti clip/hook/micro entro le regole canoniche;
- policy copyright completa (zoom/mirror/audio);
- `inventory_scope` ammesso;
- `allow_missing_receipt` sempre `false` in produzione.

In caso di errore, exit non zero e nessun payload scritto.

### 4. Unificare il validatore payload

`clips_payload_builder.py --validate-job` resta il gate finale. Il generatore
deve chiamarlo automaticamente prima di scrivere i payload; non è più un passo
manuale.

### 5. Migrazione dei batch storici

Non riscrivere i sei batch chiusi. Aggiungere solo un `batch.json` ricostruito
come documento di provenienza, marcato `"reconstructed": true`, senza toccare
payload, result o verifica.

## Test obbligatori

`ops/tools/tests/test_clips_generate.py`:

1. Config valida → piano con limiti rispettati.
2. `hook_max_s=20` → rifiuto.
3. `require_original_transcript=true` con sorgente tradotta → rifiuto.
4. Stessa config + sorgente → stessa chiave di idempotenza.
5. `revision=2` → chiave diversa.
6. Nessun `gen.py` locale nei nuovi job dir (test di struttura).

```bash
python3 -m pytest ops/tools/tests/test_clips_generate.py -q
python3 ops/tools/clips_generate.py --job-dir ops/jobs/<nuovo> --dry-run
```

## Criteri di chiusura

- [ ] Un solo generatore e un solo submitter.
- [ ] Config versionata e validata prima della generazione.
- [ ] Chiavi di idempotenza deterministiche.
- [ ] Nessun batch storico modificato.

## Aggiornamento implementativo — 22/12/2026

**Stato: IMPLEMENTATO nel repository.** Serve la prova con una `batch.json`
reale.

- `ops/tools/clips_generate.py` e `ops/tools/clips_submit.py` sostituiscono
  generatori/submitter copiati per batch.
- Chiavi di idempotenza deterministiche, validazione della configurazione
  prima della generazione e riutilizzo di job esistenti invece di risubmit.
- Verifica: `python3 -m pytest ops/tools/tests/test_clips_generate_submit.py -q`
  → **6 passed**.

### Validazione reale 22/12 (secondo passo)

- `batch.json` reale in `ops/jobs/bugalalla_garlasco_latest2_20261222/`:
  `clips_generate.py --dry-run` → `validated batch=… sources=1`;
  `clips_submit.py` dry-run → chiave
  `bugalalla-garlasco-latest2-20261222-r1-RcxlPOdvvXY-05ad5cbd93b4f86b`.
- `validate_config()` ora rifiuta hook/micro oltre il tetto canonico di 15 s;
  `load_sources()` converte i `sources.json` storici a gruppi con array
  paralleli `urls`/`titles`; il piano include `subfolder_name` con il titolo
  del video (`20261222-clips-<vid> - <titolo>`) e path sanitizzato.
- Nuovo `ops/tools/clips_enrich_editorial.py`: genera descrizioni vettoriali
  dense (≥30 parole, canale/titolo, frase reale della trascrizione) **prima**
  del payload builder, eliminando il secondo ciclo di arricchimento e reindex
  dopo la consegna. Test dedicato: `test_clips_enrich_editorial.py`.
- Test: `pytest ops/tools/tests/test_clips_generate_submit.py` +
  `test_clips_enrich_editorial.py` → **8 passed**.

**Rimane da fare:** usare questi strumenti come unico percorso per i batch
nuovi (nessun `gen.py`/`submit.py` copiato) e non modificare i batch storici.

---

## Verifica chiusura — 22/12 16:20 UTC

**Stato al controllo:** APERTO · P1 · proposto il 2026-12-22 — **non chiuso**.

**Manca per la chiusura:** Serve la prova con una `batch.json` reale.

**Evidenza disponibile:** test Go e `pytest ops/tools/tests` verdi (134 passed) e hash dei sei batch storici invariati; restano le prove operative/canary fuori dal repository. Riepilogo in `00-INDEX.md`.
