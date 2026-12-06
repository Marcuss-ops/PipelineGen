# Epilogo: il totale non è vincolato (1.787 parole) e il massimo per blocco uccide il job per 2 parole

**Status:** RESOLVED (2026-12-06) — totale esplicito fail-closed + trim per blocco
**Priority:** P1 (un video è stato pubblicato fuori specifica; tre job persi)
**Area:** Script generation / word-budget / segmenti epilogo
**Observed:** 2026-12-06, run `produzioni-20261206`
**Job:** `job_1796505351835789946_cd87f554` (totale),
`job_1796507620275858217_e654738d` (132/130),
`job_1796510609593636884_4af73af1` (148/130)
**Payload:** `ops/jobs/produzioni-20261206/*.v16-22clips.generate.json`,
`*.v30-remy-it-20261206.generate.json`

## Problema

Due comportamenti opposti dello stesso validatore:

1. **Nessun limite sul totale.** L'epilogo richiesto era 500–800 parole; il
   video pubblicato da `job_1796505351835789946_cd87f554` ha un epilogo di
   **1.787 parole**, misurate sul `script.json` del job:

   ```text
   epilogo-riflessione-01  178
   epilogo-riflessione-02  376
   epilogo-riflessione-03  348
   epilogo-riflessione-04  258
   epilogo-riflessione-05  306
   epilogo-finale          321
   epilogo totale         1787
   ```

   Il file è stato consegnato (`job_22a587124f09601a`, 488.582.095 byte,
   Drive `1tFkMlJFrckQphKdtT301wnossIFmb5k-`) e dura 40:13.

2. **Massimo per blocco rigido senza riparazione.** Con blocchi da
   `target: 120`, `maximum: 130`, un blocco a 132 parole fa fallire l'intero
   run in `GENERATING_SCENE_TEXT`:

   ```text
   segment[0] words=132 exceeds explicit maximum=130 target=120
   TEXT_GENERATION_FAILED (attempt 1/3)
   ```

   Stessa cosa a 148 parole su 130 (`riina-jr-memoria-familiare…`). Il modello
   produce 2–18 parole in più e non esiste un trim/riparazione: i tre tentativi
   sono deterministici e il job muore.

## Impatto

- Un video è stato pubblicato con un epilogo più che doppio rispetto alla
  specifica, senza che né preflight né post-render lo segnalassero.
- Almeno tre job sono stati persi per uno scarto di 2 e 18 parole.
- La correzione manuale (portare il massimo del blocco a 160, target ~100) ha
  richiesto di annullare e rilanciare i job già in coda.

## Correzione richiesta

1. Vincolare il **totale** dell'epilogo: somma dei blocchi `epilogo-*` dentro
   `[min_total_words, max_total_words]`, con errore tipizzato che nomina i
   blocchi fuori range.
2. Trattare il superamento del massimo per blocco come **riparabile**: trim
   deterministico all'ultima frase completa (come già fatto per i contesti nel
   ticket 01) invece di rifiutare il segmento; registrare
   `segment_trimmed_to_max`.
3. Verificare il totale anche **dopo** la generazione e prima del render, non
   solo in fase di composizione del piano.
4. Esporre nel risultato del job il conteggio parole per blocco e il totale,
   così la verifica di consegna non dipende da un `jq` manuale sul
   `script.json`.

## Criteri di accettazione

- [x] Un payload con `max_total_words: 800` e un epilogo a 1.787 parole viene
      rifiutato: `checkExplicitTotalBudget` applica la finestra senza tolleranza
      (`TestExplicitTotalBudgetRejectsOversizedEpilogue`, anche con policy `warn`).
- [x] Un blocco a 132/130 viene trimmato, non fa fallire il job
      (`TestTrimSegmentTextToMaxRepairsSmallOvershoot`, taglio a frase completa).
- [x] Il totale pubblicato è verificabile dai metadati del job: `output.word_count`
      è il conteggio dell'intera narrazione ed è proiettato in `result.word_count`
      (`runner_phase_script.go`, asserito in `runner_happy_path_test.go`).

## Note

Workaround applicato: massimo per blocco a 160 e target a ~100; le consegne
successive hanno epiloghi 826–960 parole (range richiesto 800–1.200). Collegati:
`de_gennaro_contorno_20261204/48-trilogia-epilogo-target-150-minimo.md`,
`51-saviano-epilogo-sotto-target-150.md`.

## Correzione applicata il 2026-12-06

- `ScriptSpec`/`ResolvedGenerationPlan` accettano `min_total_words` e
  `max_total_words`; `generation.BuildPlan` li propaga.
- `segmentTotalBounds` usa i totali espliciti al posto della somma dei massimi
  per blocco e applica il minimo dichiarato.
- `CheckScriptWordBudgetWithTolerances` valuta il totale esplicito come finestra
  rigida, senza il ±40%: 800 è il tetto, non 1.120.
- `enforceWordBudget` fallisce sempre con `WordBudgetError` quando esiste un
  contratto totale esplicito, anche con la policy `warn` di default, e i
  `Details` nominano ogni blocco (`epilogo-riflessione-01=298 words`, ...).
- Il trim deterministico all'ultima frase completa era già in
  `trimSegmentTextToMax` per `max_words`; il test 132→130 lo fissa.
- Test: `qa_word_budget_explicit_total_test.go` (1.787 parole rifiutate, 800
  accettate, 499 rifiutate, errore con blocchi, trim 132/130).

Il conteggio per blocco è nel messaggio d'errore del job; il `script.json`
continua a essere la fonte dei conteggi per i job riusciti.
