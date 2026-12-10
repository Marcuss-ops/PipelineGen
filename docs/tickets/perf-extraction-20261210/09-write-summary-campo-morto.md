# 09 — `write_summary` è un campo morto: nessun consumer lo legge

**Data:** 2026-12-10
**Priorità:** **P3** — pulizia e verità del payload; non è la causa dei 2 m 01 s
**Area:** `internal/capabilities/youtube/dto/types.go`, payload clip-extract
**Stato:** APERTO

---

## 1. Il problema

`ExtractRequest` dichiara:

```go
WriteSummary *bool `json:"write_summary,omitempty"`
```

(`internal/capabilities/youtube/dto/types.go:81`), ma **nessun codice Go lo
legge**. La ricerca su `refactored/internal` trova solo la dichiarazione; tutte
le altre occorrenze sono JSON di payload o fixture.

L'analisi del 2026-12-10 ipotizzava che `write_summary: true` costasse tempo e
che impostarlo a `false` avrebbe risparmiato. Non è così: il campo non ha
effetto. I 2 m 01 s post-estrazione sono la barriera `AwaitDelivery` dietro
l'outbox seriale (ticket 02).

Il campo resta pericoloso perché:

- suggerisce un controllo che non esiste;
- viene copiato nei payload template e nei builder (`scripts/tclip.py:220`,
  `build_payload.py:120`);
- un operatore che lo mette a `false` crede di aver disattivato un costo.

## 2. Evidenza

```bash
grep -rn 'WriteSummary\|write_summary' refactored/internal
# solo: internal/capabilities/youtube/dto/types.go:81
```

Payload che lo impostano: `scripts/tclip.py`, i builder dei job
`sauce_walka_federal_case_20261210`, `sauca_walka_obsession_20261209`,
`canelo_benavidez_interviews_20261112`, `de_gennaro_new_clips_20261202`,
`pfaIAdqvlig`, e le fixture. Sono tutti innocui, ma fuorvianti.

## 3. Soluzione

### Passo 1 — Decidere: rimuovere o implementare

- **Rimuovere (raccomandato).** Non c'è una specifica di prodotto per un
  summary per clip; la trascrizione, i metadata e l'enrich coprono già il
  bisogno. Un campo no-op va tolto.
- **Implementare (solo se c'è una specifica).** Richiede un consumer, un
  formato, un costo e un test; non è un flag da lasciare in attesa.

### Passo 2 — Rimuovere dal DTO

In `internal/capabilities/youtube/dto/types.go` eliminare il campo. Il decode
JSON ignora le chiavi sconosciute, quindi i payload storici continuano a
funzionare: nessuna migrazione, nessun breaking change sul wire.

Aggiungere un test:

```go
func TestExtractRequestIgnoresLegacyWriteSummary(t *testing.T) {
    var req ExtractRequest
    if err := json.Unmarshal([]byte(`{"url":"x","write_summary":true}`), &req); err != nil {
        t.Fatal(err)
    }
    // compila e non cambia comportamento
}
```

### Passo 3 — Pulire i template, non gli artefatti

Rimuovere `"write_summary": True` da:

- `scripts/tclip.py`;
- `ops/jobs/sauce_walka_federal_case_20261210/build_payload.py`;
- `ops/jobs/sauca_walka_obsession_20261209/build_payload.py`;
- gli altri builder/template riusabili.

**Non** toccare i JSON delle run già eseguite: sono artefatti storici (stessa
regola della speed-wave 05).

### Passo 4 — Documentare

Aggiungere una nota nel payload schema dei clip extract (dove vive la
documentazione del job `youtube_clip.extract`) che il campo è stato rimosso e
che l'eventuale summary è responsabilità di `metadata.enrich.requested`.

Se esiste un lint dei payload clip-extract, aggiungere un warning
`WRITE_SUMMARY_IGNORED` per i payload nuovi; se non esiste, non crearne uno
solo per questo.

## 4. Criteri di accettazione

- [ ] `grep -rn 'WriteSummary\|write_summary' refactored/internal` non trova
      nulla.
- [ ] `go build ./...` e i test del package `dto` passano.
- [ ] I payload template non contengono più la chiave; gli artefatti storici
      sono invariati.
- [ ] Un job con e uno senza `write_summary` hanno lo stesso risultato e gli
      stessi tempi (prova che il campo non faceva nulla).

## 5. Rollback

Ripristinare il campo è un revert di una riga; non ci sono dati o contratti
dipendenti.

## 6. Rischi

- **API pubblica.** Se un client esterno invia `write_summary`, continuerà a
  funzionare perché la chiave viene ignorata. Se un client lo legge dalla
  risposta, non era comunque mai valorizzato.
- **Aspettative.** Chi credeva che il flag generasse un summary va informato:
  la rimozione rende esplicito che non è mai stato implementato.
