# QS-04 — Epiloghi moraleggianti, astratti e senza fatti nuovi

**Stato:** CHIUSO — `validate_epilogue` + gate Go; 374-399 parole, 0 massime, ≥3 numeri su tutti i payload: l'epilogo è passato da chiusura moraleggiante a sintesi di fatti datati, con lo stesso budget di parole.
**Priorità:** P1 (l'epilogo è ciò che resta allo spettatore; il difetto è longitudinale su tutte le serie).
**Area:** `ops/jobs/mafia_magistrati_pentiti_5ep_20261225/build_payloads.py` (`epilogue_paragraphs`), `ops/jobs/malanga_5ep_20261225/build_payloads.py`, `ops/jobs/king_azoulay_downfall_20261225/build_payloads.py`, `internal/capabilities/scripts/usecase/gencore/{qa_word_budget.go,script_quality_gate.go}`.

## Sintomo

Gli epiloghi chiudono con la stessa «predica da AI»: inviti a verificare le fonti, distinguere fatti e ipotesi, non credere agli slogan, mantenere mente aperta. Sono frasi corrette ma sostituibili: varrebbero per qualunque puntata di qualunque argomento.

## Evidenza

**Evidenza:** testi `result.result.scenes[].text` e `epilogue_paragraphs` dei builder; metodo in [VERIFICA.md](VERIFICA.md).

| Job | Parole totali | Numeri/date (4 cifre o decimali) | `nums/100w` | Chiusura letterale |
|---|---:|---:|---:|---|
| `malanga_ep01` | 3.567 | 0 | 0,00 | «…un altro punto fermo nella tua giornata, anche se nessuno ti ha mai insegnato a vederlo.» |
| `malanga_ep05` | 3.468 | 0 | 0,00 | «…rigore sereno, pazienza costante e mente davvero aperta al confronto.» |
| `king_azoulay_downfall` | 2.130 | 0 | 0,00 | «…receipts, credibility, and consistent accountability remain the only currency…» (receipts ×3, credibility ×2, accountability ×5) |
| `mafia_v8_ep05` | 2.446 | 6 | 0,25 | «…non smettere mai di cercare le fonti originali…» |
| `garlasco_v8_ep01` | 2.009 | 13 | 0,65 | «…cerca sempre la frase intera, la data della sentenza e il nome esatto della fonte.» |

`malanga_ep05` contiene letteralmente `fonti primarie` ×2, `non credere` ×1, `slogan` ×1, `rigore sereno` ×1, `pazienza costante` ×1, `mente aperta` ×1. `mafia_v8_ep01` contiene `slogan` ×2.

I builder scrivono 8–10 paragrafi da ~120 parole ciascuno per epilogo (per esempio `mafia_v8_ep05` r.1–110 del blocco `epilogue_paragraphs`): il vincolo di quantità (`qa_word_budget.go:196`: contratto epilogo 500–800 parole) è soddisfatto, ma non esiste un vincolo di **concretezza**.

## Causa radice

1. L'epilogo è scritto a mano nei builder come «bilancio morale» della serie invece che come «cosa succede adesso»: contiene la tesi del canale, non l'evoluzione dei fatti.
2. `qa_word_budget.go` controlla solo il numero di parole e la ripetizione letterale (`repeatedSentenceRatio`, `script_quality_gate.go:234`): un epilogo con 0 numeri e 6 massime passa.
3. `policySentencePatterns` (`script_quality_gate.go:200`) vieta frasi come «le fonti disponibili» nei **corpi**, ma l'epilogo non è passato attraverso lo stesso gate con soglia specifica; molte massime sfuggono perché sono declarative, non imperative.
4. Il modello riceve l'epilogo come `source_text` con lo stesso `REWRITE RULE` dei corpi (`engine_prompt.go:310`), quindi lo espande senza inventare fatti — fedelmente riproducendo la genericità del brief.

## Soluzione completa

Vedi [SOLUZIONI-STRUTTURALI.md — §QS-04](SOLUZIONI-STRUTTURALI.md#qs-04--epiloghi-con-fatti-non-con-massime). Sintesi: riscrivere `epilogue_paragraphs` in 3 paragrafi (stato dei fatti / cosa è cambiato / cosa osservare nei prossimi mesi), richiedere ≥3 date o cifre verificabili, bandire la lista di massime con un gate `GenericEpilogueFindings`, e abbassare il target a 350–500 parole senza ripetere il corpo.

## Acceptance

- Per ogni epilogo rigenerato: 2–3 paragrafi, 350–500 parole, `nums/100w ≥ 0,3`, almeno 3 date/cifre con fonte richiamata nei fatti del corpo.
- Zero occorrenze di `verificare sempre le fonti`, `fonti primarie`, `non credere`, `slogan`, `mente aperta`, `rigore sereno`, `pazienza costante`, `receipts`, `credibility`, `accountability`.
- `velox preflight --offline --json` rifiuta un epilogo di prova con 0 numeri e una massima finale (`GENERIC_EPILOGUE`).
- `go test ./internal/capabilities/scripts/usecase/gencore/... -count=1` verde; `make verify` non regredisce sul contratto 500–800 parole esistente (il nuovo limite convive con quello vecchio finché i builder non sono migrati).
