# CP-01 · UPSERT PostgreSQL sovrascrive certificazioni già valide

**Stato:** PARZIALE · P0 · proposto il 2026-12-22
**Area:** `internal/platform/postgres/media/committer.go`, `internal/kernel/asset/commit_types.go`, `internal/platform/postgres/media/writer.go`
**Evidenza:** `committer.go:154` e `committer.go:246`; manifest di riparazione dei sei batch (1.613 ricevute).

[Indice della wave](00-INDEX.md) · Correlati: [CP-02](02-P0-resume-consegna-senza-riestrazione.md), [CP-04](04-P0-certificazione-prima-di-succeded.md), [CP-06](06-P0-patch-bulk-strutturato.md), [CP-14](14-P0-test-e2e-regressione.md)

## Problema

`PostgresAssetCommitter.CommitTxRaw` ricostruisce `metadata_json` da zero a ogni
commit:

```go
metadataMap := req.Metadata.ToMap()
...
ON CONFLICT (id) DO UPDATE SET
    content_sha256 = excluded.content_sha256,
    drive_file_id  = excluded.drive_file_id,
    folder_id      = excluded.folder_id,
    folder_path    = excluded.folder_path,
    metadata_json  = excluded.metadata_json,
    ...
```

Non c'è nessun confronto fra lo SHA già certificato e quello incoming, nessuna
preservazione di `copyright_receipt`, nessuna distinzione fra “patch descrittiva”,
“spostamento di cartella” e “nuovi byte”.

Se un commit successivo arriva con `req.Metadata.CopyrightReceipt == nil` — per
esempio una ripresa dopo `job_deferred`, una reindicizzazione o un percorso
amministrativo — la ricevuta valida scritta dal primo commit viene cancellata.
Il job può terminare `SUCCEEDED` e il verifier esterno trova 0 ricevute, come
accaduto a Malanga (428/428), Ballando (122/122), Sibaldi (137/137) e Garlasco
seconda onda (706/706).

**Importante:** la forma del difetto è verificata nel codice. La sequenza esatta
“secondo commit con metadati parziali” è l'ipotesi principale e va dimostrata con
la riproduzione strumentata di CP-14 prima di dichiarare chiusa la causa.

## Causa radice

L'UPSERT treata tutti i campi come appartenenti al commit corrente. Invece esistono
tre classi di dati con semantica diversa:

| Classe | Esempi | Regola corretta |
|---|---|---|
| Identità fisica | `content_sha256`, durata misurata, frame count, FPS | Cambia solo con nuovi byte; invalida le certificazioni vecchie |
| Certificazione | `copyright_receipt`, ricevute di durata/frame | Appartiene a uno SHA specifico; non può essere copiata su byte diversi |
| Proiezione/posizione | `folder_id`, `folder_path`, `drive_file_id`, titolo | Si aggiorna solo con intenzione esplicita o si preserva se vuota |

Oggi tutte e tre sono trattate come `excluded.*`.

## Soluzione passo per passo

### 1. Introdurre il concetto di certificazione legata allo SHA

Creare `internal/kernel/asset/certification.go` con una piccola politica
esplicita, non un generico `map[string]any` merge:

```go
type CertificationPolicy struct {
    AssetID      string
    SHA256       string
    Receipt      *kernelmedia.TransformReceipt // copia di commit_types.TypedMetadata
    FolderID     string
    FolderPath   string
    MeasureKeys  []string // duration_us, frame_count, fps, ...
}
```

Aggiungere errori typed in `internal/kernel/asset/certification_errors.go`:

- `ErrCertificationConflict`: stessa identità, stessa SHA, ricevute incompatibili.
- `ErrCertificationWithoutReceipt`: policy attiva ma ricevuta obbligatoria assente.
- `ErrCertificationStale`: ricevuta proveniente da SHA diverso.

Questi errori devono essere retryable=false e non devono mai trasformarsi in
`delivery_pending`.

### 2. Leggere lo stato precedente dentro la stessa transazione

In `CommitTxRaw`, estendere il `SELECT ... FOR UPDATE` già presente
(`committer.go:130`) per prendere anche:

```sql
SELECT COALESCE(metadata_json::jsonb->>'copyright_receipt', '') ...,
       COALESCE(folder_id, ''), COALESCE(folder_path, ''),
       COALESCE(NULLIF(binary_sha256,''), NULLIF(content_sha256,''), ...)
FROM media_assets WHERE id = $2 FOR UPDATE
```

Il lock serve a rendere il controllo atomico: due commit concorrenti non devono
poter scambiarsi ricevute diverse.

### 3. Applicare le regole prima di `json.Marshal(metadataMap)`

Implementare `mergeCanonicalCertification(prev, incoming)` con questa tabella,
da rispettare letteralmente:

| Situazione | Azione |
|---|---|
| SHA identico, ricevuta valida già presente, incoming senza ricevuta | **Preserva** `copyright_receipt`; non recomputare nulla |
| SHA identico, ricevuta equivalente | Operazione idempotente: nessun nuovo evento, nessun cambiamento |
| SHA identico, ricevute incompatibili (profilo/zoom/mirror/output SHA) | `ErrCertificationConflict`, rollback |
| SHA diverso, policy attiva, nuova ricevuta valida | Sostituisci ricevuta; invalida vecchie misure (`duration_us`, `frame_count`, `fps`, `indexed_content_hash`) |
| SHA diverso, policy attiva, senza ricevuta | `ErrCertificationWithoutReceipt`, rollback |
| `folder_id`/`folder_path` incoming vuoti | Preserva i valori precedenti con `COALESCE(NULLIF(excluded...,''), media_assets...)` |
| Spostamento esplicito di cartella | Solo tramite `AssetPatch`/comando dedicato (vedi CP-06), non tramite commit ordinario |
| Patch solo descrittiva (titolo/tags/summary) | Aggiorna solo quei campi; non toccare certificazioni e misure |

Usare `TransformReceipt.ValidateFor(policy, outputSHA256, noAudio)` già presente
in `exec_types.go:200` come validatore, non riscrivere la logica di policy.

### 4. Non fare un merge JSON indiscriminato

`mergeCanonicalCertification` deve lavorare su chiavi note. Un `jsonb_merge`
generico copierebbe ricevute vecchie su byte nuovi, esattamente il rischio che
vogliamo eliminare. Se una chiave non è nella lista nota, va conservata o rifiutata
in modo esplicito, non fusa per compatibilità.

### 5. Allineare la colonna SQL

Nell'UPSERT, per i campi di posizione usare:

```sql
folder_id   = COALESCE(NULLIF(excluded.folder_id, ''), media_assets.folder_id),
folder_path = COALESCE(NULLIF(excluded.folder_path, ''), media_assets.folder_path),
```

`metadata_json` resta `excluded.metadata_json`, ma ora arriva già mergeato dal
passo 3. Aggiungere un commento che spieghi che il merge è avvenuto prima, non
in SQL.

### 6. Rendere esplicita l'intenzione di spostamento

Aggiungere a `persistence.AssetPatch` un campo `FolderMove *FolderMove` con
`From/To` e motivazione. La patch tecnica di una ricevuta non deve avere il
potere di cambiare cartella. Il comando di CP-06 userà questo campo solo quando
il manifest contiene una destinazione dimostrabile.

### 7. Emissione di un evento di audit

Dentro la stessa transazione, emettere un evento
`asset.certification.decision` con:

- `asset_id`, `sha_before`, `sha_after`;
- `receipt_kept`, `receipt_replaced`, `receipt_dropped`;
- `reason` (`same_sha`, `new_bytes`, `conflict`, `explicit_move`).

Nessun segreto, nessun URL firmato. Questo evento è la prova che CP-14 userà per
dimostrare la sequenza.

### 8. Rollout senza toccare i batch chiusi

- Il cambiamento vale solo per commit futuri.
- Non eseguire backfill automatico dei sei batch.
- Se serve riconciliarli, farlo in una maintenance window separata con backup e
  manifest firmati; il finalizzatore di CP-07 farà da rete di sicurezza.

## Test obbligatori

Creare `internal/platform/postgres/media/committer_certification_test.go`
(setup PostgreSQL di test già usato dai test media) con casi table-driven:

1. Stesso asset, stesso SHA, ricevuta presente: 10 commit ripetuti → ricevuta
   sempre presente, 0 eventi di conflitto.
2. Stesso SHA, ricevuta equivalente riscritta → idempotente.
3. Stesso SHA, ricevuta con `mirror` diverso → `ErrCertificationConflict`.
4. SHA diverso con ricevuta valida → vecchia ricevuta rimossa, nuova valida.
5. SHA diverso senza ricevuta con policy attiva → `ErrCertificationWithoutReceipt`.
6. Commit con `folder_id=""` → cartella precedente preservata.
7. `AssetPatch.FolderMove` → cartella aggiornata e evento `explicit_move`.
8. Due goroutine che commitanno lo stesso ID con ricevute diverse → una vince,
   l'altra riceve conflitto; nessuno stato ibrido.

```bash
go test ./internal/platform/postgres/media -run 'Certification' -count=1
go test ./internal/kernel/asset -run 'Certification' -count=1
make verify-main
```

**Aggiornamento 22/12 — implementazione locale:** `committer.go` legge `metadata_json`, `folder_id`, `folder_path` e lo SHA precedente con `FOR UPDATE`; `certification_merge.go` applica il merge SHA-scoped (receipt_kept/replaced/dropped) e invalida le misure sui byte nuovi; `RequireCertification` produce `ErrCertificationWithoutReceipt`; l'evento `asset.certification.decision` è enqueued nella stessa transazione. Test: `go test ./internal/platform/postgres/media -run 'Certification|CP14' -count=1` → OK. Canary reale ancora richiesto dalla regola di chiusura.
## Criteri di chiusura

- [ ] Dieci commit ripetuti dello stesso asset non perdono la ricevuta.
- [ ] Cambio byte invalida la ricevuta vecchia e richiede una nuova prova.
- [ ] Nessuna patch tecnica cancella `folder_id`/`folder_path`.
- [ ] Nessun fallback a merge JSON generico.
- [ ] Evento `asset.certification.decision` presente con i cinque campi.
- [ ] CP-14 dimostra la sequenza sul canary e zero riparazioni manuali.

## Aggiornamento implementativo — 22/12/2026

**Stato: IMPLEMENTATO nel repository.** La chiusura formale resta legata a
CP-14 (trace PostgreSQL sul canary).

- `internal/kernel/asset/certification_errors.go`: errori typed
  `ErrCertificationConflict`, `ErrCertificationWithoutReceipt`,
  `ErrCertificationStale`.
- `internal/platform/postgres/media/certification_merge.go` + `committer.go`:
  merge SHA-scoped con lettura dello stato precedente nella stessa
  transazione; preservazione di SHA, metadata noti, `folder_id` e
  `folder_path`; emissione di `asset.certification.decision`.
- Nessun merge JSON generico introdotto.
- Verifica: `go test ./internal/kernel/asset ./internal/platform/postgres/media -run Certification -count=1` → **OK**.

**Rimane da fare:** riproduzione isolata della sequenza “secondo commit parziale”
con trace di scrittura PostgreSQL e canary reale senza riparazioni manuali.
Nessun job o asset storico è stato modificato.

---

## Verifica chiusura — 22/12 16:20 UTC

**Stato al controllo:** PARZIALE · P0 · proposto il 2026-12-22 — **non chiuso**.

**Manca per la chiusura:** La chiusura formale resta legata a CP-14 (trace PostgreSQL sul canary).

**Evidenza disponibile:** test Go e `pytest ops/tools/tests` verdi (134 passed) e hash dei sei batch storici invariati; restano le prove operative/canary fuori dal repository. Riepilogo in `00-INDEX.md`.
