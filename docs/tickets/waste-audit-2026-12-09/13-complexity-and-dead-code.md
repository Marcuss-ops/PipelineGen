# 13 — Complessità, wrapper e codice morto

**Priorità:** P2 (manutenibilità; non tagliare sulla sola dimensione)
**Stato:** APERTO
**Strumenti già presenti:** `dupl`, `cyclo-budget`, `archcheck`, dead-code
gate, `scripts/metrics/refactor_metrics.py` (VeloxEditiingg)

## 1. Dati storici

L'audit del 2026-11-26 riporta:

- 149 gruppi duplicati con `dupl -t 100 internal cmd pkg`;
- 47 duplicazioni fra file;
- 39 funzioni con complessità ciclomatica > 40;
- file più modificati in 90 giorni: `queue_client.go` (48),
  `runner_phase_voiceover.go` (32), `runner_overlay_plan_branch.go` (21).

Sono misure storiche, non uno scan eseguito oggi. Alcune duplicazioni sono già
state eliminate.

## 2. Regola

Non spezzare un file grande in dieci file piccoli solo per rispettare un
limite LOC. Prima individuare i comportamenti che possono essere **rimossi**
completamente. Una funzione di 600 righe eseguita raramente costa meno di una
funzione di 20 righe che fa una chiamata remota per scena.

## 3. Aree di demolizione mirata

| Componente | Cosa eliminare | Ticket |
|---|---|---|
| FinalJob placement | container artificiali e identità duplicate | 03 |
| FinalJob publisher | conversioni map → struct → map non necessarie | questo |
| Media repository | cicli di query singole | 01 (fatto) |
| Script contract | campi e rami V2 | 08 |
| Media resolution | fallback legacy senza utenti | 09 |
| Render orchestration | fan-out ripetuti e gruppi equivalenti | 06 |
| Queue client | policy retry replicate, se presenti | questo |
| Observability | snapshot identici e proiezioni ricostruite | 10 |
| Ops | payload temporanei, build copy, dump riproducibili | questo |

### 3.1 Conversioni map/struct

`prepareFinalJobSegmentMap` converte mappa → tipo, chiama il preparatore
tipizzato, riconverte in mappa. Il confine tipizzato esiste già: mantenere i
dati tipizzati internamente e serializzare solo al confine HTTP.

Intervento:

1. cambiare la firma interna per restituire il tipo;
2. eliminare la mappa intermedia;
3. serializzare una volta, al confine;
4. test golden sul JSON finale.

Il guadagno CPU è probabilmente molto inferiore a quello di evitare un encode:
misurarlo, non dichiararlo.

### 3.2 Wrapper senza chiamanti

```bash
cd refactored
bash scripts/ci/check-deadcode-baseline.sh   # oppure: make verify-deadcode
```

Per ogni simbolo:

- se ha chiamanti di test ma nessun chiamante di produzione, è un wrapper da
  valutare; il piano eseguibile e l'inventario delle 15 funzioni in deroga
  sono nel ticket [16](16-deadcode-deriva-226-vs-211.md);
- se è esportato per un'adapter, verificare il wiring;
- non eliminare un simbolo esportato senza controllare i consumer esterni.

### 3.3 File caldi

Per `queue_client.go`, `runner_phase_voiceover.go`,
`runner_overlay_plan_branch.go`:

1. eseguire `cyclo` e `dupl` sul file;
2. identificare le funzioni > 40 e i blocchi duplicati;
3. cercare comportamento rimovibile, non solo estraibile;
4. ogni estrazione deve avere un test che prima non esisteva o che copre il
   caso limite.

## 4. Metriche prima/dopo

Per ogni PR di demolizione:

| Indicatore | Direzione |
|---|---|
| Render fisici per video | ↓ |
| Encode per segmento | ↓ |
| Processi FFmpeg | ↓ |
| Remux artificiali | → 0 |
| Query PostgreSQL per batch | ↓ |
| HEAD per artifact | ↓ |
| Byte letti/scritti | ↓ |
| Byte trasferiti | ↓ |
| p50/p95 | ↓ |
| LOC di produzione | ↓ dove possibile |
| Qualità/funzionalità | invariata |

Nessuna nuova suite permanente: usare i contatori e i test esistenti.

## 5. Test di accettazione

| Test | Risultato richiesto |
|---|---|
| `dupl -t 100` | nessun nuovo gruppo rispetto alla baseline |
| `cyclo-budget` | verde |
| dead-code gate | verde |
| JSON finale del piano | golden invariato |
| Funzione estratta | test del caso limite |

## 6. Comandi di verifica

```bash
cd refactored
go run ./cmd/archcheck --strict          # oppure: make archcheck-strict
go run ./cmd/cyclo-budget -check        # oppure: make verify-cyclo
bash scripts/ci/check-deadcode-baseline.sh   # oppure: make verify-deadcode
go test ./... -count=1
```

## 7. Rischi e rollback

- **Rischio:** un refactor di forma cambia comportamento. Mitigazione: golden
  test e diff del JSON.
- **Rischio:** eliminare un simbolo usato fuori dal repository. Mitigazione:
  controllare i consumer esterni e i test di integrazione.
- **Rollback:** ogni intervento è un commit separato; revertire quello.

## 8. Dipendenze

- Ticket 03, 08, 09 per le demolizioni strutturali.
- Baseline aggiornata di `dupl`/`cyclo` prima di iniziare.
