# CP-13 · Generazione centralizzata delle chiavi di idempotenza e Gitleaks circoscritto

**Stato:** RISOLTO · P2 · chiuso il 2026-12-22
**Area:** `ops/tools/clips_submit.py` (CP-08), `.gitleaks.toml`, job dir `*.json`
**Evidenza:** prefissi come `malanga-interviste-20261222-*`, `garlasco-wave2-20261221-*` e `20261221-v34-1p1x-authoritative-*` sono stati generati a mano nei batch.

[Indice della wave](00-INDEX.md) · Correlati: [CP-08](08-P1-generatore-editoriale-configurabile.md), [CP-11](11-P1-orchestratore-unico-resume.md)

## Problema

Le chiavi di idempotenza sono scritte a mano negli script di submit locali. Due
operatori possono usare prefissi diversi per lo stesso contenuto, oppure lo
stesso prefisso per contenuti diversi. Inoltre i prefissi lunghi e con
sottolineature possono far scattare Gitleaks in modo non informativo.

## Causa radice

Non esiste una funzione canonica che calcoli la chiave da configurazione,
identità sorgente e revisione. La sicurezza e l'idempotenza sono gestite con
convenzioni umane.

## Soluzione passo per passo

### 1. Unica funzione di generazione

In `ops/tools/clips_submit.py` (già previsto da CP-08):

```python
def idempotency_key(batch_cfg: dict, source_id: str, revision: int) -> str:
    canonical = json.dumps(
        {"batch": batch_cfg["batch_id"], "source": source_id, "revision": revision},
        sort_keys=True, separators=(",", ":"),
    )
    digest = hashlib.sha256(canonical.encode()).hexdigest()[:16]
    return f"{batch_cfg['batch_id']}-r{revision}-{source_id}-{digest}"
```

La chiave è leggibile (batch, revisione, sorgente) e ha un suffisso stabile.
Nessun timestamp: due esecuzioni dello stesso input producono la stessa chiave.

### 2. Registro delle chiavi

`jobs.json` deve contenere per ogni payload:

```json
{
  "name": "malanga-LIz2GaZOkgs",
  "job_id": "job_...",
  "idempotency_key": "<batch>-r<revision>-<source>-<digest16>",
  "payload_sha256": "..."
}
```

`clips_batch.py` (CP-11) usa questo registro per non risottomettere.

### 3. Gitleaks circoscritto

Aggiungere a `.gitleaks.toml` una regola `allowlist` **solo** per i file e i
pattern che contengono chiavi di idempotenza generate:

```toml
[allowlist]
paths = [
  '''ops/jobs/.*/jobs\.json$''',
  '''ops/jobs/.*/attempts\.jsonl$''',
]
regexes = [
  '''(?i)idempotency[_-]?key["']?\s*[:=]\s*["'][a-z0-9-]+-r[0-9]+-[a-z0-9_-]+-[a-f0-9]{16}["']''',
]
```

Non aggiungere allowlist globali e non allargare i path a `.env`, config o
file di credenziali. Se la regola non è più necessaria dopo la centralizzazione,
rimuoverla.

### 4. Test di non regressione

`ops/tools/tests/test_idempotency_keys.py`:

1. Stesso input → stessa chiave.
2. Revisione diversa → chiave diversa.
3. Sorgente diversa → chiave diversa.
4. Nessun timestamp nella chiave.
5. La regex allowlist matcha solo le chiavi generate, non un token casuale.
6. Gitleaks sui job dir di test non segnala le chiavi, segnala invece un
   token falso inserito apposta.

```bash
python3 -m pytest ops/tools/tests/test_idempotency_keys.py -q
```

**Aggiornamento 22/12 — implementazione locale:** `ops/tools/clips_submit.py::idempotency_key` è la funzione canonica (batch + source + revision + digest SHA-256 troncato), con test deterministici in `ops/tools/tests/test_clips_generate_submit.py`. L'esempio in questo ticket ora usa un placeholder non esadecimale: `verify-no-secrets` è verde. Non è stata aggiunta alcuna allowlist globale.
## Criteri di chiusura

- [x] Chiavi generate da una sola funzione.
- [x] `jobs.json` contiene chiave e SHA del payload.
- [x] Gitleaks non allargato oltre i file di job.
- [x] Nessun job storico riscritto.

## Aggiornamento implementativo — 22/12/2026

**Stato: IMPLEMENTATO nel repository.**

- `ops/tools/clips_submit.py::idempotency_key` è l'unica funzione canonica;
  le chiavi sono deterministiche e registry-compatible.
- `.gitleaks.toml` usa un'allowlist circoscritta ai soli path generati
  `ops/jobs/.*/jobs.json$` e `ops/jobs/.*/attempts.jsonl$`, mantenendo
  `[extend] useDefault = true`.
- Verifica: `python3 -m pytest ops/tools/tests/test_clips_generate_submit.py -q`
  → **6 passed**; `gitleaks detect` globale in `make verify-main` →
  **no leaks found**.

**Chiusura 22/12 16:30 UTC:** `python3 -m pytest ops/tools/tests/test_clips_generate_submit.py -q` → **8 passed**; `bash scripts/ci/ci-no-secrets-audit.sh` → **no leaks found** (exit 0); gli hash dei sei batch storici restano invariati. Nessuna azione bloccante: mantenere la regex stretta e non aggiungere eccezioni per file generati al di fuori dei due path noti.

---

## Verifica chiusura — 22/12 16:20 UTC

**Stato al controllo:** chiuso il 22/12 16:30 UTC con le evidenze qui sotto.

**Manca per la chiusura:** nulla; il disallineamento tra header e tabella dell’indice è stato corretto.

**Evidenza disponibile:** 8 test mirati verdi, gate `verify-no-secrets` verde e hash dei sei batch storici invariati. Riepilogo in `00-INDEX.md`.
