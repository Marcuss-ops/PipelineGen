# Wave QT — Qualità dei testi generati (`script.generate`) · 2026-12-24

**Stato:** 5/5 RISOLTI il 2026-12-24 (3 P0, 2 P1). Fix applicati e verificati (go test,
pytest builder, purge payload, check-tickets).
**Scopo:** far smettere i nostri `script.generate` di produrre testi che «parlano del metodo»
invece di raccontare una storia, e portare la struttura del testo a livello del canale di
riferimento (`Rap Savage`: video *Keefe D's Jail Life Is Horrible, But How His Family Survives Is
SAD*, 28 min, 5.501 parole).
**Area:** `internal/capabilities/scripts/usecase/gencore`, `internal/capabilities/scripts/generation`,
payload `ops/jobs/*longform*`.

[Indice generale](../00-INDEX.md)

## Diagnosi in una riga

Non è (solo) il modello: i nostri payload longform **contengono già un disclaimer metodologico
di ~90 parole copiato identico in 18 segmenti su 19**, e il motore lo rimanda al modello come
`Source text`. Il modello (gemma4:e4b) lo espande, e la narrazione parla di «come si racconta»
invece di raccontare. In parallelo i payload non hanno nessuna struttura narrativa (hook, tesi,
posta, arco, citazioni) e le clip sono assegnate a rotazione, non per storia.

## Evidenza fattuale (numeri verificati il 2026-12-24)

| Prova | Misura | Comando / file |
|---|---:|---|
| Payload con il boilerplate IT | **33 file** in `ops/jobs` | `grep -rl "In questa parte è utile fermarsi" ops/jobs --include=*.json` |
| Segmenti per episodio con lo stesso paragrafo | **18 su 19** | `ops/jobs/longform_batch_20261223/payloads/*.generate.json` |
| SRT di voiceover che rileggono il boilerplate | **29 file** | `grep -rl "verificare quale fonte sostiene" data/media/voiceovers --include=*.srt` |
| Payload whack100 con istruzioni redazionali dentro `source_text` | **24 file** | `grep -rl "Treat the clip as a limited source" ops/jobs --include=*.json` |
| Boilerplate originato da | sessione `codex-session-01a29f3e-...md` r. 8279–8386 | script one-off `/tmp/create_italian_payloads.py` + `append=...` |
| Modello usato per longform | `gemma4:e4b` | `internal/capabilities/scripts/generation/plan_builder.go:100-135` |
| Guidelines imposte | "Expand the supplied segment source_text… Build length through clear explanation…" | `script_params.guidelines` nei payload |
| Confronto ritmo narrativo | rif. 13 domande / 67 citazioni / 22 «tu-noi»; nostri 0/0/0 | `tmp/yt_ref/keefe_transcript.txt` vs SRT 22–24/12 |

### Perché il filtro esistente non lo prende

`internal/capabilities/scripts/usecase/gencore/segment_meta_commentary.go:30-48` filtra solo
frasi **imperative** («Scrivi…», «Non inventare…») o meta-frame espliciti («La narrazione
deve…»). Il boilerplate è **declarativo**: «Una dichiarazione va mantenuta nel suo contesto…»,
non inizia con un verbo di comando, quindi passa indenne e arriva al modello.

`internal/capabilities/scripts/usecase/gencore/engine_prompt.go:64-85` (`cleanSegmentSourceText`)
chiama lo stesso filtro e poi `buildSegmentBody` (riga ~313) stampa `Source text:\n<source>` con
la regola `REWRITE RULE: rewrite this source text…`. Con un modello piccolo la «riscrittura» è
un'espansione letterale: il disclaimer torna nel voiceover.

## Mappa dei ticket

| ID | Problema | Priorità | File | Stato |
|---|---|---|---|---|
| [QT-01](QT-01-boilerplate-source-text.md) | Boilerplate IT in `source_text` + guardia strutturale | P0 | `generation_validator.go`, `segment_meta_commentary.go`, payload | RISOLTO |
| [QT-02](QT-02-meta-commentary-narrazione.md) | Il testo generato parla del metodo: filtro IT/EN + gate di qualità | P0 | `segment_meta_commentary.go`, `engine_prompt.go`, `segment_validation_outcomes.go` | RISOLTO |
| [QT-03](QT-03-struttura-narrativa-payload.md) | Payload senza arco narrativo (hook/tesi/posta/beats) | P0 | nuovo builder + `docs/operations/script-generate-payload-schema.md` | RISOLTO |
| [QT-04](QT-04-selezione-clip-storia.md) | Clip assegnate a rotazione, non per storia | P1 | builder/pipeline di discovery | RISOLTO |
| [QT-05](QT-05-budget-parole-e-epilogo.md) | Budget parole gonfiato con padding; epilogo ripetuto 2–3× | P1 | payload builder + `qa_word_budget.go` | RISOLTO |

## Ordine di esecuzione consigliato

1. **QT-01** (data purge + validatore): elimina il difetto oggi visibile in 29 SRT.
2. **QT-02** (filtri + gate): impedisce che meta-testo entri in futuro anche con payload sporchi.
3. **QT-03** (builder narrativo): è il vero salto di qualità concettuale.
4. **QT-05** (budget): evita che il builder nuovo venga «allungato» di nuovo con padding.
5. **QT-04** (clip): chiude la coerenza clip↔storia.

## Criterio di chiusura della wave

- `grep -rl "In questa parte è utile fermarsi" ops/jobs` → 0 file.
- Su un episodio rigenerato (progetto `whack100` o un nuovo episodio IT): 0 frasi meta nel
  voiceover (meta-ratio < 1%), almeno 1 domanda diretta e ≥ 3 citazioni con `«»` o «disse»,
  una tesi esplicita nel primo segmento, un arco riconoscibile (cold open → sviluppo → svolta →
  chiusura con domanda).
- Test nuovi verdi: `go test ./internal/capabilities/scripts/usecase/gencore/... -count=1`.
- `bash scripts/ci/check-tickets.sh docs/tickets/qualita-testi-20261224/00-INDEX.md` verde.
