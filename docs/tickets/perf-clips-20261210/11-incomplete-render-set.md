# 11 — `INCOMPLETE_RENDER_SET`: 67 successi + 4 falliti su 67 attesi

**Data:** 2026-12-10
**Priorità:** P0 — job finale in DLQ, pipeline rotta
**Area:** conteggio render set, `PUBLISHING_DOCUMENTS`,
`runner_lifecycle.go`
**Stato:** **RISOLTO nel codice** (`bcf329e9a`); il job r5 resta in DLQ finché non viene riaccodato sul binario nuovo

---

## 1. Evidenza

Job: `job_1796899177668490860_af9cba86`
(`sauce-walka-rappers-react-20261210-r5`, `script.generate`).
Run: `run_da9d4cc2-7972-4114-b38c-32594f018e70`.

```text
2026-12-10T11:32:01Z  scriptgeneration: stage failed
                      run_id=run_da9d4cc2-7972-4114-b38c-32594f018e70
                      failed_stage=PUBLISHING_DOCUMENTS
                      error=INCOMPLETE_RENDER_SET:
                      expected=67 successful=67 failed=4
2026-12-10T11:32:01Z  job failed: ... attempt 2/3
                      code=INCOMPLETE_RENDER_SET
2026-12-10T11:32:01Z  job moved to dead letter queue
```

Il conto è incoerente: `67 successi + 4 falliti = 71` rispetto a
`expected=67`. Il gate rifiuta il run anche se tutti i 67 render attesi
risultano riusciti.

## 2. Ipotesi

1. Il set dei falliti contiene **ID duplicati o stale** (tentativi precedenti
   dello stesso scene ID) e viene contato come 4 unità distinte.
2. `successful` conta le righe del render set (inclusi duplicati), mentre
   `expected` conta gli scene ID unici.
3. Il retry ha lasciato 4 righe `failed` di un tentativo precedente nello
   stesso run, e il gate le somma ai 67 nuovi successi.

La correzione deve partire dal conteggio **per scene ID unico**, non dal
numero di righe.

## 3. Procedura completa

### Passo 1 — Estrarre il render set

Dal job full:

```bash
cd refactored
./scripts/with-velox-auth bash -c '
  curl -sS "$VELOX_BASE_URL/api/jobs/job_1796899177668490860_af9cba86/full" \
    -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN"
' > /tmp/r5_full.json
jq '{status, error, render_status, result, stages}' /tmp/r5_full.json
```

Se il full non espone le righe per scena, leggere la tabella del run
(canonical DB path via `scripts/ops.sh env` o `canonical_primary_db_path`):

```bash
sqlite3 -readonly "$DB" \
  "select scene_id, status, count(*) from render_set
   where run_id='run_da9d4cc2-7972-4114-b38c-32594f018e70'
   group by scene_id, status order by scene_id;"
```

Adattare il nome tabella allo schema effettivo (`render_*`, `scene_*`).

### Passo 2 — Classificare i 4 falliti

Per ogni scena fallita verificare:

- se lo stesso `scene_id` ha anche una riga `successful` più recente;
- se il fallimento è di un attempt precedente (`attempt < current_attempt`);
- se il file/asset esiste ed è certificato;
- se il fallimento è un duplicato dello stesso scene ID.

Il criterio atteso: **un solo stato per scene ID**, quello dell’attempt
corrente. I fallimenti storici non devono entrare nel conteggio.

### Passo 3 — Correggere l’aggregazione

In `internal/capabilities/scripts/runner_lifecycle.go`
(`completeRun`/`failRunWithRetry`), il calcolo di
`INCOMPLETE_RENDER_SET` deve:

```text
unique_expected   = numero di scene ID attesi
unique_successful = scene ID con stato SUCCEEDED nell’attempt corrente
unique_failed     = scene ID senza SUCCEEDED e con FAILED terminale
```

Il gate fallisce solo se `unique_successful < unique_expected` **oppure**
`unique_failed > 0` dopo i retry. Non sommare righe storiche.

### Passo 4 — Test di regressione

Aggiungere un test con:

- 67 scene ID attesi;
- 67 SUCCEEDED nell’attempt corrente;
- 4 righe FAILED di un attempt precedente sugli stessi ID;
- atteso: `completeRun` passa, nessun `INCOMPLETE_RENDER_SET`.

E un test negativo: 66 SUCCEEDED + 1 FAILED corrente → il gate fallisce.

### Passo 5 — Ripristinare il job

Dopo il fix:

1. ricostruire e riavviare (finestra con `running_count=0`);
2. riaccodare il job dalla DLQ (`/api/jobs/{id}/retry` o comando admin);
3. verificare che riparta da `PUBLISHING_DOCUMENTS` senza rifare i 67 render;
4. verificare il final job remoto `SUCCEEDED`.

### Passo 6 — Criterio di chiusura

- [ ] I 4 falliti sono identificati come stale/duplicati o reali.
- [ ] Il conteggio usa scene ID unici per attempt.
- [ ] Il test 67+4 stale passa; il test 66+1 reale fallisce.
- [ ] Il job r5 arriva a `SUCCEEDED` o resta in DLQ con una causa reale.
- [ ] Nessun altro job finisce in DLQ per lo stesso codice.

## 4. Esito implementazione (2026-12-10)

Commit: `bcf329e9a` — `fix(scripts): certificare il render set per identità,
non per ricevuta`.

Il fix non si limita a deduplicare i successi: normalizza l'intero set su una
identità (`scene_id` + `clip_id` + lingua) e applica una precedenza esplicita.

- `renderunits.RenderIdentityKey` costruisce la chiave canonica dell'unità.
- `renderunits.PruneCertifiedRenderFailures` elimina i fallimenti la cui
  identità è coperta da un successo certificato nello stesso attempt: sono
  ricevute residue di un tentativo precedente, non unità mancanti.
- `renderunits.CertifyLocalizedRenderSet` restituisce i conteggi certificati
  (`expected`, `successful`, `failed`) e la lista degli ID realmente falliti.
- `completeRun` usa il set certificato; l'errore `INCOMPLETE_RENDER_SET` porta
  ora `failed_ids`, così la DLQ dice quali unità mancano davvero.
- Gli helper di calcolo vivono in `renderunits`; il facade `scripts` conserva
  solo gli alias, per rispettare il budget LOC del package.

Verifica eseguita:

```bash
go test ./internal/capabilities/scripts/ \
  -run 'TestCertifyLocalizedRenderSet|TestRenderSetSatisfiesExpectation|TestRecomputeLocalizedRenderMetrics' \
  -count=1
# PASS (6 test)
go test ./internal/capabilities/scripts/ ./internal/capabilities/assets/texttracks/ -count=1
# ok scripts 62.2s; ok texttracks 0.8s
go build ./...
# exit 0
go run ./cmd/archcheck
# 0 errori, 0 hard gate; restano 11 warning max-lines già noti
```

Criteri verificati nel repository:

- [x] Il conteggio usa identità uniche, non righe di ricevuta.
- [x] Il test 67 successi + 4 fallimenti stale passa.
- [x] Il test 66 successi + 1 fallimento reale (anche duplicato) fallisce.
- [ ] I 4 falliti del run r5 classificati come stale/duplicati sul DB live:
  non eseguito; il fix è indipendente dalla loro classificazione perché pota
  ogni fallimento coperto da un successo certificato.
- [ ] Il job r5 arriva a `SUCCEEDED`: richiede deploy del binario nuovo e
  riaccodamento dalla DLQ.

## 5. Rollback

Il fix è nel conteggio, non nel bitstream. Se il nuovo gate è troppo
permissivo, ripristinare il vecchio conteggio e tenere il job in DLQ finché
non si decide quali fallimenti sono reali.
