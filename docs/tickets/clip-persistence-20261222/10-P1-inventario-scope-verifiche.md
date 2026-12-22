# CP-10 · Scope delle verifiche e affidabilità dell'inventario

**Stato:** APERTO · P1 · proposto il 2026-12-22
**Area:** `ops/tools/clips_verify.py`, `ops/drive_inventory/`, `bin/folderhierarchy`, job dir Ballando/Sibaldi
**Evidenza:** Ballando 258 issue iniziali = 122 ricevute + 136 asset “estranei”; Sibaldi 267 = 137 + 130. Complessivo 266 falsi positivi di scope.

[Indice della wave](00-INDEX.md) · Correlati: [CP-04](04-P0-certificazione-prima-di-succeded.md), [CP-07](07-P0-finalizzatore-automatico.md), [CP-11](11-P1-orchestratore-unico-resume.md)

## Problema

`clips_verify.py` ha già `--inventory-scope` con valori `full_folder` e
`batch_subset` (`clips_verify.py:742`), ma la modalità predefinita è
`full_folder`. Quando i job condividono una cartella padre, la ricerca
ricorsiva restituisce tutti i clip del batch per ogni sotto-cartella attesa:
Ballando e Sibaldi hanno prodotto 266 segnalazioni di asset estranei che non
erano difetti.

Inoltre `state.json` non è presente per i batch recenti: esiste solo per alcuni
job Obama storici. Una verifica `full_folder` senza inventario affidabile non
può distinguere “asset inatteso” da “asset legittimo non inventariato”.

## Causa radice

Due concetti diversi usano lo stesso verdetto:

- **Verifica del batch:** i segmenti attesi devono essere presenti e certificati;
  gli altri asset della cartella sono contesto.
- **Audit della cartella:** tutto ciò che è nella cartella deve appartenere
  all'inventario canonicale.

## Soluzione passo per passo

### 1. Rendi `batch_subset` la modalità ordinaria per i nuovi batch

Mantenere `full_folder` come default solo per compatibilità con gli script
esistenti? No: per i nuovi batch la config `batch.json` di CP-08 deve imporla
esplicitamente. Aggiungere un avviso se `--inventory-scope` non è dichiarato.

### 2. Separare i conteggi nel report

In `verify-result.json`, distinguere:

```json
{
  "scope": "batch_subset",
  "expected": 122,
  "found": 122,
  "unexpected_in_surrounding_folder": {
    "count": 136,
    "issue": false,
    "needs_inventory": true
  },
  "issues": 0
}
```

Oggi il campo esiste in forma parziale (`surrounding_asset_count`); va
documentato e reso stabile, con `needs_inventory` esplicito.

### 3. Gestire `state.json` come fonte dichiarata

Regola:

- Se `state.json` è presente, fresco e con `inventory_root` coerente,
  `full_folder` può emettere `unexpected_asset`.
- Se assente/obsoleto/incompleto, `full_folder` emette
  `INVENTORY_UNAVAILABLE` e **non** conta gli asset estranei come difetto.
- `batch_subset` non dipende da `state.json` per il verdetto principale.

### 4. Rigenerare lo stato dell'inventario, senza toccare i job

Ricostruire `ops/drive_inventory/latest/state.json` dalle fonti canonicali
(Drive + `media_folder_edges` + catalogo), con:

- `generated_at`;
- `inventory_root`;
- `asset_count`;
- `unresolved_ids`;
- `trashed_ids`;
- `source` (`folderhierarchy -jobs-dir ops/jobs`).

Il file è attualmente modificato nel working tree (`M ops/drive_inventory/latest/state.json`):
prima di rigenerarlo, salvare lo snapshot attuale e documentare la differenza.
Non riscrivere i `verify-result.json` dei batch chiusi: aggiungere eventualmente
un `verify-result-full-folder.json`, come già fatto per Ballando/Sibaldi.

### 5. Riconciliare Ballando/Sibaldi

Per i due batch:

1. Rileggere `verify-result-full-folder.json` e `verify-result.json`.
2. Confermare che le 266 segnalazioni siano tutte `surrounding` e non `missing`.
3. Produrre `RECONCILIATION.md` con conteggi e spiegazione dello scope.
4. NON cambiare gli esiti `ok=true` già certificati.

### 6. `bin/folderhierarchy`

Il tool ha già ricostruito 1.897 edge, con 360 ID storici non risolubili e 6 in
Cestino (vedi changelog 22/12). Aggiungere un flag `--report-only` che stampi
gli stessi conteggi senza `--apply`, così la riconciliazione è verificabile in
lettura.

## Test obbligatori

`ops/tools/tests/test_clips_verify_scope.py`:

1. Fixture con cartella padre condivisa → `batch_subset` 0 issue,
   `full_folder` 136 `unexpected` ma con `state.json` assente →
   `INVENTORY_UNAVAILABLE`, non issue.
2. `state.json` valido → `full_folder` conta gli estranei.
3. `state.json` con `generated_at` vecchio oltre soglia → scaduto.
4. Ballando e Sibaldi: conteggi 122/136 e 137/130 riprodotti.

```bash
python3 -m pytest ops/tools/tests/test_clips_verify_scope.py -q
bin/folderhierarchy -jobs-dir ops/jobs --report-only
```

## Criteri di chiusura

- [ ] `batch_subset` documentata come scope ordinario.
- [ ] `state.json` rigenerato con provenienza e data.
- [ ] Ballando/Sibaldi riconciliati senza modificare i verify chiusi.
- [ ] Nessun falso “segmento inatteso” nei nuovi batch.

## Aggiornamento implementativo — 22/12/2026

**Stato: IMPLEMENTATO nel repository.** Rimane la rigenerazione con Agent
Drive, non disponibile in questa sessione.

- `ops/tools/clips_inventory_scope.py` espone `state_status`,
  `apply_scope_policy`, `regenerate_state` e `reconcile_report`.
- `batch_subset` è lo scope ordinario e non sopprime issue inattese;
  `full_folder` resta audit con `state.json` dichiarato.
- `state.json` rigenerato localmente con backup (`state.json.bak`): 4.259
  asset, 331 video, provenienza `local_only`.
- Riconciliazione Ballando/Sibaldi in
  `ops/drive_inventory/latest/reconciliation-ballando-sibaldi.md`.
- Verifica: `python3 -m pytest ops/tools/tests/test_clips_inventory_scope.py -q`
  → **5 passed**.

**Rimane da fare:** rigenerare lo stato con Agent Drive quando disponibile
(sostituendo `local_only`) e rivedere la riconciliazione con approvazione
esplicita; i `verify-result.json` verdi restano intatti.

---

## Verifica chiusura — 22/12 16:20 UTC

**Stato al controllo:** APERTO · P1 · proposto il 2026-12-22 — **non chiuso**.

**Manca per la chiusura:** Rimane la rigenerazione con Agent Drive, non disponibile in questa sessione.

**Evidenza disponibile:** test Go e `pytest ops/tools/tests` verdi (134 passed) e hash dei sei batch storici invariati; restano le prove operative/canary fuori dal repository. Riepilogo in `00-INDEX.md`.
