# 05 — I 5 piani overlay reali violano le invarianti, ma il lint non li usa come prova

**Data:** 2026-12-12
**Priorità:** P1
**Area:** `refactored/` `internal/capabilities/overlays/planlint/`,
`internal/capabilities/scripts/finaljob/final_job_preflight_gate.go`,
`internal/capabilities/scripts/runner_overlay_plan_branch.go`,
`testdata/planlint/`
**Stato:** APERTO — il lint esiste ed è cablato, mancano le fixture negative e
due invarianti
**Evidenza:** 5 job finali del 2026-12-11 (`076f8363`, `ff66ce2a`,
`df390773`, `0a8a154d`, `d935e35d`).

## 1. Sintomo

Nei cinque video definitivi:

1. **Collisione center/center a 20,0 s** in tutti e 5: `IMAGE_OVERLAY`
   (center) sopra due `person_default` (center) per 1,4–2,5 s. In Video 03
   anche `METRIC_STAT_CARD` (center) sopra `person_default` a 1827,4 s.
2. **Template `short-phrase-*` su frasi da 15–29 parole**: 40 casi sui 5
   video. Il commento in `phrase_plan_reanchor.go:131` dice che quei template
   sono per ≤5 parole.
3. **Card `METRIC_STAT_CARD` da 0,65–0,87 s** su anni singoli (2020, 2023,
   2022, 2015, 2013), 16 casi: un lampeggio illeggibile.

Il lint (`planlint.LintOverlayPlan`) esiste ed è chiamato in
`final_job_preflight_gate.go:70` e `runner_overlay_plan_branch.go:262`. Ma:

- `CARD_TOO_SHORT` è **sempre warning**, anche per una card numerica;
- `LintOverlap` scatta solo se `w.hasMedia` (asset/immagini/SFX): due card
  testuali center/center non lo attivano;
- non esiste una fixture costruita dai piani reali: una regressione del
  planner può cambiare i codici senza che nessun test se ne accorga.

## 2. Perché è un ticket e non un duplicato

`semantic-benchmark-20261212/12` ha chiuso il **codice** del lint. Questo
ticket chiude la **prova**: i cinque piani reali devono diventare casi di test
negativi, e le due invarianti mancanti devono essere aggiunte. Senza questo,
il lint può essere verde su un piano sintetico e non vedere i difetti che
l'utente ha visto nel video.

## 3. Procedura completa

### Passo A — Estrarre i 5 piani reali

I risultati sono in `job_results.result_payload`, ma possono essere troncati a
4 MB. Provare prima gli artifact del job:

```bash
cd refactored
for id in 076f8363 ff66ce2a df390773 0a8a154d d935e35d; do
  echo "--- $id"
  find /var/tmp/pipelinegen/pipelinegen/jobs -maxdepth 2 -type d -name "*$id*" -print
  find /var/tmp/pipelinegen/pipelinegen/jobs -maxdepth 3 -path "*$id*" \
    \( -name '*overlay*' -o -name 'result.json' -o -name 'final_job*.json' \) -print
done
```

Se il piano non è persistito, aggiungere al final job un artifact
`overlay_plan.json` (piccolo, già in memoria) prima del render. Non ricostruire
il piano a mano: servono i difetti reali.

Salvare i file in:

```text
internal/capabilities/overlays/planlint/testdata/belen-20261211/
  01-storia-pubblica.json
  02-pause-ritorni.json
  03-carriere-famiglia.json
  04-vita-sotto-riflettori.json
  05-voci-e-fatti.json
```

Rimuovere i path assoluti e i dati personali non necessari; tenere `ID`,
`SceneID`, `Kind`, `StartUS`, `DurationUS`, `Position`, `Text`, `AssetRefs`,
`GroupID`, `SoundEffect`.

### Passo B — Aggiungere `POSITION_COLLISION`

In `plan_lint.go`, dopo il calcolo delle finestre:

```go
// Due card testuali nella stessa posizione non possono sovrapporsi senza
// essere nello stesso gruppo: è il caso IMAGE_OVERLAY + person_default a 20s.
```

Regola:

- normalizzare `Position` (es. `center`, `bottom_center`, `top_left`);
- per ogni coppia di item con la stessa posizione, finestre sovrapposte e
  `GroupID` diverso;
- se entrambi hanno testo e la sovrapposizione > 30% della durata del più
  corto → `POSITION_COLLISION`, severity `error` quando `StartUS > 0`
  (piano compilato), `warning` altrimenti;
- escludere il caso in cui uno dei due è un'immagine a tutto schermo
  dichiarata come sfondo (`Kind=IMAGE_OVERLAY` con `Position=full`).

La soglia va in `LintPolicy.MaxPositionCollisionShare` (default 0,30), non
hardcoded.

### Passo C — Rendere bloccante la card numerica troppo corta

Aggiungere `LintPolicy.MinDataCardSeconds` (default 1,5 s). In `lintItem`:

```go
if isDataCard(item) && seconds > 0 && seconds < policy.MinDataCardSeconds {
    severity := lintSeverityWarning
    if item.StartUS > 0 || item.DurationUS > 0 {
        severity = lintSeverityError
    }
    // CARD_TOO_SHORT con Detail "data card 0.72s, minimo 1.50s"
}
```

`isDataCard` copre `METRIC_STAT_CARD`, `TIMELINE_DATE_CARD`, `NUMBER` e i
kind che rappresentano un anno/importo. Non allargarlo alle card testuali
generiche: lì una card corta può essere voluta.

### Passo D — Test con i 5 piani

```go
func TestRealBelenPlansAreRejectedBeforeRender(t *testing.T) {
    for _, name := range []string{"01-storia-pubblica", ...} {
        plan := loadFixture(t, name)
        issues := LintOverlayPlan(plan, LintPolicy{}.WithDefaults())
        // Ogni piano deve produrre almeno:
        // - POSITION_COLLISION (20.0s)
        // - PHRASE_TEMPLATE_MISMATCH (short-phrase su >8 parole)
        // - CARD_TOO_SHORT (data card <1.5s), severity error
        // e deve essere rifiutato da FinalJobOverlayLint.
    }
}
```

Poi un test positivo: un piano corretto (senza collisioni, frasi ≤8 parole,
card ≥1,5 s) passa con zero `error`.

### Passo E — Verifica che il gate sia nel percorso giusto

```bash
go test ./internal/capabilities/overlays/planlint -count=1
go test ./internal/capabilities/scripts/finaljob -count=1
```

E un dry-run del payload 01 con il piano fixture: deve fallire **prima** di
qualsiasi download/render, con `OVERLAY_PLAN_LINT` e i primi 10 issue.

## 4. Criteri di accettazione

- [ ] I 5 piani reali sono in `testdata` e il test li carica.
- [ ] Ogni piano produce `POSITION_COLLISION`, `PHRASE_TEMPLATE_MISMATCH` e
      `CARD_TOO_SHORT` (error per data card).
- [ ] `FinalJobOverlayLint` rifiuta i 5 piani.
- [ ] Un piano corretto passa.
- [ ] Il lint costa <50 ms su un piano da 100 item (misurare).
- [ ] Nessun render viene avviato sui piani difettosi.

## 5. Rischi

- Le soglie possono bloccare un piano legittimo: per questo `POSITION_COLLISION`
  è `error` solo su piani compilati (`StartUS > 0`) e le card testuali generiche
  restano `warning`.
- I piani reali contengono dati editoriali: non pubblicarli fuori dal repo e
  non usare URL firmati.

## 6. Dipendenze

- `semantic-benchmark-20261212/12` (lint codice) — chiuso, non riscriverlo.
- Ticket 03: le frasi lunghe sono la causa a monte dei template sbagliati.
- Ticket 01: per il dry-run serve un server pronto, ma i test unitari no.
