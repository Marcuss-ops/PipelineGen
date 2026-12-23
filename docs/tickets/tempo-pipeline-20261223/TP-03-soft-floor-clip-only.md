# TP-03 · Soft-floor clip-only rivalidato e job ucciso

**Stato:** PRONTO (codice+test; live da certificare)
**Priorità:** P0
**Area:** `internal/capabilities/scripts/usecase/gencore/segment_validation_rules.go`
**Evidenza:** 23/12 il job Whack Timeline v6 è fallito in `GENERATING_SCENE_TEXT`: `chapter-15` aveva 134 parole contro un minimo effettivo di 141. Il soft-floor l'aveva accettato (`word_budget_policy=soft_floor`, `soft_floor_used=1/2`), e 3 ms dopo lo stesso stage lo ha ucciso.

[Indice della wave](00-INDEX.md) · Correlati: [SG-11](../script-generate-20261220/11-errori-terminali.md), [TP-06](TP-06-guardia-retry-duplicati.md)

## Problema

`validateSegmentTextsWithSoftFloor` calcola l'elenco `tolerated` dei segmenti accettati con deficit di parole, poi nel ramo clip-only chiamava `validateClipOnlySegmentTexts(plan, texts, settings, &report)` **senza passargli `tolerated`**. La funzione rivalidava `actual < budget.Min` e segnava il report invalido. Il margine esisteva nel contratto (40% sui `target_words`) ma veniva ignorato dalla seconda validazione.

Nella sessione la correzione temporanea è stata aggiungere margine al payload (`min_words=125` contro `target=235`). È un workaround: non risolve il bug e sposta il problema sui testi.

## Dove intervenire

- [`segment_validation_rules.go`](../../../internal/capabilities/scripts/usecase/gencore/segment_validation_rules.go)
- [`segment_validation_cliponly_softfloor_test.go`](../../../internal/capabilities/scripts/usecase/gencore/segment_validation_cliponly_softfloor_test.go)

## Soluzione passo per passo

1. **Passare `tolerated` a `validateClipOnlySegmentTexts`.** Il fix nel working tree aggiunge il parametro `tolerated map[int]struct{}` e imposta `belowMin = false` per gli indici già tollerati. La funzione continua a controllare fatti obbligatori, massimo e totale: il soft-floor copre solo il minimo.
2. **Calcolare il verdetto una volta sola.** `belowMin` va deciso in un unico punto (`segmentBudgetFor` + ledger del soft-floor) e non ricalcolato nel ramo clip-only. Preferibile estrarre una funzione `segmentWordVerdict(plan, i, actual, settings, tolerated)` usata da entrambi i percorsi.
3. **Non toccare il significato di `tolerated`.** Un indice entra nel ledger solo se il deficit è dentro la tolleranza percentuale; oltre soglia resta un errore duro. Il test deve dimostrare sia il caso tollerato (134 vs 141 con deficit dentro il 40%) sia quello oltre soglia (rifiutato).
4. **Rimuovere il workaround dal payload.** Rigenerare i payload Whack con `min_words` coerente col contratto (vedi [TP-11](TP-11-profilo-editoriale-payload.md)), senza margini artigianali del -47%.
5. **Log e metrica.** Il log del soft-floor deve riportare `segment index`, `actual`, `min`, `deficit%`, `tolerated=true/false` e `policy` in un unico evento, così il prossimo caso si diagnostica senza grep sulla sessione.
6. **Verifica di regressione sul caso reale.** Costruire un test con un piano clip-only a 16 segmenti in cui `chapter-15` ha 134 parole e min 141 dentro tolleranza: il report deve essere valido, con `tolerated[14]` e nessun `InvalidIndexes`.

## Test da aggiungere

- Segmento clip-only sotto minimo dentro tolleranza → valido, `soft_floor_used=1`.
- Stesso segmento fuori tolleranza → invalido con motivo parole.
- Segmento tollerato ma con fatto obbligatorio mancante → invalido (il soft-floor non copre i fatti).
- Segmento tollerato ma sopra `max_words` → invalido.
- Totale parole sotto `min_total_words` → invalido.

```bash
cd refactored
go test ./internal/capabilities/scripts/usecase/gencore -run 'ClipOnly|SoftFloor|Segment' -count=1
```

## Criteri di chiusura

- [ ] Nessun job fallisce più dopo un soft-floor accettato.
- [ ] Test del caso 134/141 verde e test fuori tolleranza verde.
- [ ] Payload Whack rigenerati senza margini manuali eccessivi.
- [ ] Evidenza live: un job clip-only con soft-floor accettato che arriva a `SUCCEEDED`.

## Non fare

- Non allargare la tolleranza percentuale per far passare un testo debole.
- Non cancellare `validateClipOnlySegmentTexts`: il controllo clip-only resta necessario per fatti e massimo.

## Stato operativo — 2026-12-23

- `validateClipOnlySegmentTexts` riceve `tolerated` e non rivalida `belowMin` per i segmenti già accettati dal soft-floor; fatti, massimo e totale restano attivi.
- Test `segment_validation_cliponly_softfloor_test.go` verde (`go test ./internal/capabilities/scripts/usecase/gencore -run 'ClipOnly|SoftFloor'`).
- Resta: rigenerare i payload Whack con `min_words` coerente (vedi TP-11) e un job clip-only live con soft-floor accettato.

**Commit:** `eb13b53e9` · **Verifica:** `go build ./...` ok; test dei pacchetti toccati verdi; suite completa verde a `aab78a866` (382 pacchetti ok, 0 FAIL); post-TP-15 pacchetti impattati e `-race` verdi (dettaglio in [00-INDEX](00-INDEX.md)); `check-tickets.sh` ok.
