# CP-04 · `SUCCEEDED` deve significare certificazione completa

**Stato:** PARZIALE · P0 · proposto il 2026-12-22
**Area:** `internal/capabilities/youtube/jobs/job_handler.go`, `internal/capabilities/youtube/usecase/`, `ops/tools/clips_verify.py`
**Evidenza:** Malanga 11/11 job `SUCCEEDED`, 428/428 Drive/indice, prima verifica 428 issue, seconda verifica 0 issue.

[Indice della wave](00-INDEX.md) · Correlati: [CP-01](01-P0-upsert-preservazione-certificazioni.md), [CP-03](03-P0-deduplicazione-risultati.md), [CP-07](07-P0-finalizzatore-automatico.md), [CP-10](10-P1-inventario-scope-verifiche.md)

## Problema

Oggi la barriera di `job_handler.go` verifica sostanzialmente che Drive e indice
siano terminali. Non verifica che:

- le ricevute siano presenti e strutturate;
- la ricevuta corrisponda alla policy richiesta e allo SHA del file;
- le identità dei segmenti siano univoche;
- la cartella sia quella attesa;
- non restino intent di consegna pending.

Per questo Malanga ha avuto `SUCCEEDED` con 428 ricevute mancanti. Il verifier
Python ha scoperto il problema solo dopo la fine del batch.

## Causa radice

“Successo del job” e “successo operativo del batch” sono due contratti diversi.
Il primo è interno al producer; il secondo è misurato da uno strumento esterno.
La pipeline automatica può chiudere il primo e lasciare il secondo da sistemare
a mano.

## Soluzione passo per passo

### 1. Introdurre un verifier interno Go

Creare `internal/capabilities/youtube/usecase/certification_verifier.go` con:

```go
type CertificationVerifier struct {
    Catalog   AssetReader      // media_assets / CanonicalAssetReader
    Outbox    DeliveryReader   // intent Drive + indice
    Policy    CopyrightPolicyReader
}

func (v CertificationVerifier) Verify(ctx context.Context, in VerificationInput) (VerificationReport, error)
```

`VerificationInput` contiene:

- identità attese dal payload;
- result items deduplicati (CP-03);
- SHA certificati dal checkpoint (CP-02);
- destinazione Drive attesa;
- flag `drive_required`, `index_required`, `copyright_required`.

### 2. Implementare i dieci controlli obbligatori

| # | Controllo | Esito se fallisce |
|---:|---|---|
| 1 | Tutti i segmenti previsti sono presenti | `TERMINAL_INCOMPLETE` |
| 2 | Identità univoche | `TERMINAL_DUPLICATE` |
| 3 | SHA256 valido e coerente col result | `TERMINAL_SHA_MISMATCH` |
| 4 | Ricevuta originale presente se richiesta | `TERMINAL_RECEIPT_MISSING` |
| 5 | Ricevuta strutturata, non stringa JSON | `TERMINAL_RECEIPT_SHAPE` |
| 6 | `TransformReceipt.ValidateFor` OK per policy/SHA | `TERMINAL_RECEIPT_POLICY` |
| 7 | Cartella corretta se richiesta | `TERMINAL_FOLDER_MISMATCH` |
| 8 | Drive completato se richiesto | `DEFER_DRIVE_PENDING` |
| 9 | Indice completato se richiesto | `DEFER_INDEX_PENDING` |
| 10 | Nessuna certificazione appartenente a byte precedenti | `TERMINAL_STALE_CERT` |

I casi 8–9 sono deferral: non bruciano retry budget. I casi 1–7 e 10 sono
terminali: non cambiano senza intervenire su causa o metadata.

### 3. Chiamare il verifier prima della transizione terminale

In `job_handler.go`, dopo `AwaitDelivery` e prima di restituire `nil`:

```go
report, err := h.verifier.Verify(ctx, VerificationInput{...})
if err != nil { return result, err }
if report.HasTerminalIssues() {
    return result, classifiedFailureError(report, "certification_failed", ...)
}
if report.HasPendingDelivery() {
    return result, fmt.Errorf("delivery_pending: %w",
        kerneljob.DeferredAfter(clipsDeliveryDeferralDelay(), "..."))
}
```

`buildResultMap` deve includere `verification: {ok, issues, scope}` nel result
terminale, così il report operativo può essere generato senza rieseguire il
verifier esterno (CP-12).

### 4. Mantenere `clips_verify.py` come verifica indipendente

Non sostituire il tool Python: deve restare il controllo esterno che legge il
catalogo “da fuori”. La differenza è che ora il backend non può dichiarare
`SUCCEEDED` con un difetto che il verifier interno avrebbe visto.

### 5. Non usare flag permissivi nel percorso automatico

`--allow-missing-copyright-receipt` resta disponibile solo per audit storici
espliciti. Il verifier interno non ha un equivalente: se la policy richiede la
ricevuta, la ricevuta serve.

### 6. Gestire probe e `register=false`

I job `probe`/`register=false` non creano asset né intent: per essi i controlli
8–9 e 4–6 sono skip in modo esplicito e il report riporta `scope=probe`.
Questo evita il deferral infinito già corretto per il canary mirror.

### 7. Rollout graduale

- Fase A: verifier in modalità `observe`, scrive eventi ma non blocca.
- Fase B: canary reale con un batch piccolo, blocchi attivi.
- Fase C: default per tutti i batch `clips.process`.

Il canary di fase B è la prova di chiusura insieme a CP-14.

## Test obbligatori

`certification_verifier_test.go` con fixture dai batch reali:

1. Malanga pre-repair: 428 `TERMINAL_RECEIPT_MISSING`.
2. Malanga post-repair: 0 issue.
3. Ballando con `full_folder`: 136 `unexpected` separati, non conteggiati come
   fallimento in `batch_subset`.
4. Ricevuta come stringa JSON → `TERMINAL_RECEIPT_SHAPE`.
5. Ricevuta valida ma `output_sha256` diverso → `TERMINAL_RECEIPT_POLICY`.
6. Drive pending → solo deferral, zero retry spesi.
7. `probe` → skip documentato.

```bash
go test ./internal/capabilities/youtube/usecase -run 'CertificationVerifier' -count=1
go test ./internal/capabilities/youtube/jobs -run 'CertificationBarrier' -count=1
make verify-main
```

**Aggiornamento 22/12 — implementazione locale:** `certification_verifier.go` implementa i dieci controlli, distingue issue terminali da deferral e `job_handler.go` scrive `result.verification` prima della transizione terminale. Test: `go test ./internal/capabilities/youtube/jobs -run 'CertificationBarrier|VerifyCertification' -count=1` → OK. Canary di fase B ancora richiesto.
## Criteri di chiusura

- [ ] Nessun job `SUCCEEDED` con ricevuta obbligatoria mancante.
- [ ] `result.verification` presente nei job futuri.
- [ ] Nessun uso automatico di flag permissivi.
- [ ] Canary reale completato senza riparazioni manuali.

## Aggiornamento implementativo — 22/12/2026

**Stato: IMPLEMENTATO nel repository.** Chiusura finale subordinata a CP-14.

- `internal/capabilities/youtube/jobs/certification_verifier.go` e
  `internal/capabilities/youtube/usecase/certification_reader.go`
  implementano il verifier interno e l'iniezione del reader.
- La transizione a `SUCCEEDED` passa da `verifyBeforeSuccess`: le issue
  terminali bloccano il job e il result include `result.verification`.
- `clips_verify.py` resta la verifica indipendente; nessun flag permissivo
  è usato nel percorso automatico.
- Verifica: `go test ./internal/capabilities/youtube/jobs ./internal/capabilities/youtube/usecase -run 'Certification|CertificationVerifier' -count=1`
  → **OK**.

**Rimane da fare:** canary reale con ricevute obbligatorie complete e nessun
intervento manuale; `probe`/`register=false` devono essere confermati in
contesto operativo.

---

## Verifica chiusura — 22/12 16:20 UTC

**Stato al controllo:** PARZIALE · P0 · proposto il 2026-12-22 — **non chiuso**.

**Manca per la chiusura:** Chiusura finale subordinata a CP-14.

**Evidenza disponibile:** test Go e `pytest ops/tools/tests` verdi (134 passed) e hash dei sei batch storici invariati; restano le prove operative/canary fuori dal repository. Riepilogo in `00-INDEX.md`.
