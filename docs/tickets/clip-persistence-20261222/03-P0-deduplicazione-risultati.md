# CP-03 · Deduplicazione dei risultati per identità canonica

**Stato:** PARZIALE · P0 · proposto il 2026-12-22
**Area:** `internal/capabilities/youtube/jobs/job_handler.go` (`buildResultMap`), `internal/capabilities/youtube/usecase/`, `internal/kernel/job/`
**Evidenza:** Ballando 237 `result.items` / 122 clip uniche (115 ripetuti); Sibaldi 263 / 137 (126 ripetuti).

[Indice della wave](00-INDEX.md) · Correlati: [CP-02](02-P0-resume-consegna-senza-riestrazione.md), [CP-04](04-P0-certificazione-prima-di-succeded.md), [CP-14](14-P0-test-e2e-regressione.md)

## Problema

I retry e il rientro dopo `job_deferred` aggiungono elementi a `result.items`
invece di aggiornare l'elemento con la stessa identità canonica. Nei due batch
esaminati:

| Batch | `result.items` | Identità uniche | Ripetuti |
|---|---:|---:|---:|
| Ballando | 237 | 122 | 115 |
| Sibaldi | 263 | 137 | 126 |

Gli SHA delle identità ripetute risultano coerenti: non c'è un conflitto di byte,
ma c'è duplicazione di proiezione. Questo gonfia i manifest, complica la verifica
e rende ambigua la conta dei segmenti.

## Causa radice

`buildResultMap` e la persistenza del result trattano `resp.Items` come una
lista append-only. L'identità canonica `yt_<videoID>_<start>_<end>_<policy>` non
viene usata come chiave di upsert; il verifier la usa, il producer no.

## Soluzione passo per passo

### 1. Centralizzare la chiave canonica

Creare `internal/capabilities/youtube/identity.go`:

```go
func ResultItemKey(videoID, policy string, startMS, endMS int64) string {
    // yt_<videoID>_<start>_<end>_<policy>, stessa regola di commit_types/
    // clips_verify.py; policy vuota → "v1".
}
```

Aggiungere test che confrontino la chiave Go con alcune identità reali dei
manifest (`yt_LJetayjy8y4_320_334_v1`, `yt_-DBl-EFdoB8_540_546_v1`, ...).

### 2. Rappresentare il result come mappa ordinata

In `buildResultMap`, costruire:

```go
itemsByKey := map[string]ExtractItem{}
order := []string{}
for _, item := range resp.Items {
    key := ResultItemKey(...)
    prev, exists := itemsByKey[key]
    if !exists {
        order = append(order, key)
        itemsByKey[key] = item
        continue
    }
    if prev.SHA256 != "" && item.SHA256 != "" && prev.SHA256 != item.SHA256 {
        return error typed CONFLICTING_RESULT_SHA
    }
    // same SHA: ultima ricevuta valida vince, altrimenti preserva la precedente
    itemsByKey[key] = preferCertified(prev, item)
}
```

L'ordine di output resta deterministico (`order`), così i diff dei job result
sono stabili.

### 3. `preferCertified` non può inventare ricevute

- Se `item` ha una ricevuta valida e `prev` no → vince `item`.
- Se `prev` ha ricevuta valida e `item` no → vince `prev`.
- Se entrambe valide e uguali → idempotente.
- Se entrambe valide e diverse → errore `CONFLICTING_RESULT_RECEIPT`.

Questa regola protegge il lavoro di CP-01: un retry non può sovrascrivere una
buona certificazione con una risposta parziale.

### 4. Applicare la dedupe anche al checkpoint

Il checkpoint di CP-02 deve salvare `SegmentKeys` e `OutputSHA256` per chiave
canonica, non per indice di array. In ripresa, il result viene ricostruito dalla
mappa, non dalla risposta grezza.

### 5. Aggiungere un gate prima del result terminale

Prima di scrivere il result `SUCCEEDED`, asserire:

```text
len(itemsByKey) == len(expectedSegmentKeys from payload)
0 chiavi con SHA vuoto se register=true
0 ricevute mancanti se policy attiva
```

In caso contrario restituire un errore typed; non scrivere un result “verde”.

### 6. Manutenzione storica: solo audit, poi approvazione

Non modificare i job Ballando/Sibaldi chiusi. CP-14 produce un report read-only
che elenca le identità ripetute e gli SHA. Se l'utente approverà una maintenance
window separata, si deduplicheranno i result con backup del DB e ricalcolo di
`result_hash`, usando la procedura già applicata a Rapina Villa Milano
(`ops/jobs/rapina_villa_milano_20261221/REPORT.md`) come riferimento.

## Test obbligatori

`result_dedupe_test.go`:

1. 10 item con la stessa identità e SHA → 1 item finale.
2. Stessa identità, ricevuta presente solo in uno → ricevuta preservata.
3. Stessa identità, SHA diverso → errore `CONFLICTING_RESULT_SHA`.
4. Stessa identità, ricevute valide diverse → errore `CONFLICTING_RESULT_RECEIPT`.
5. Ordine stabile tra esecuzioni diverse.
6. Conteggio finale coerente con il payload di Malanga (428) e Ballando (122).

```bash
go test ./internal/capabilities/youtube/jobs -run 'ResultDedupe|BuildResult' -count=1
make verify-main
```

**Aggiornamento 22/12 — implementazione locale:** `result_identity.go` usa la chiave canonica `yt_<video>_<start>_<end>_<policy>`, rifiuta SHA in conflitto e preferisce l'item più certificato; `buildResultMap` emette `result_item_count`. Test: `go test ./internal/capabilities/youtube/jobs -run 'ResultDedupe|BuildResult|Dedupe' -count=1` → OK. I job storici Ballando/Sibaldi restano intatti; il report read-only di audit non è stato rieseguito.
## Criteri di chiusura

- [ ] Nuovi batch con 0 `result.items` duplicati.
- [ ] Conflitti SHA/receipt terminano il job, non producono un result verde.
- [ ] Checkpoint di CP-02 usa la chiave canonica.
- [ ] Report storico read-only prodotto; nessun job chiuso toccato.

## Aggiornamento implementativo — 22/12/2026

**Stato: IMPLEMENTATO nel repository.** Chiusura finale subordinata a CP-14.

- `internal/capabilities/youtube/jobs/result_identity.go` centralizza la
  chiave canonica e deduplica `result.items` in mappa ordinata.
- Conflitti di SHA o ricevuta terminano con `CONFLICTING_RESULT_SHA` /
  `CONFLICTING_RESULT_RECEIPT` invece di produrre un result verde.
- `result_item_count` espone il conteggio post-dedupe; la dedupe è applicata
  anche al checkpoint di CP-02.
- Verifica: `go test ./internal/capabilities/youtube/jobs -run ResultDedupe -count=1`
  → **OK**.

**Rimane da fare:** canary con zero duplicati e report storico read-only dei
sei batch (già inventariati: 241 item ripetuti su Ballando/Sibaldi), senza
riscrivere i job chiusi.

---

## Verifica chiusura — 22/12 16:20 UTC

**Stato al controllo:** PARZIALE · P0 · proposto il 2026-12-22 — **non chiuso**.

**Manca per la chiusura:** Chiusura finale subordinata a CP-14.

**Evidenza disponibile:** test Go e `pytest ops/tools/tests` verdi (134 passed) e hash dei sei batch storici invariati; restano le prove operative/canary fuori dal repository. Riepilogo in `00-INDEX.md`.
