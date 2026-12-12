# 04 — Intro: durata presa dal catalogo, ma nessun guardrail sull'override manuale

**Data:** 2026-12-12
**Priorità:** P2
**Area:** `refactored/` payload
`ops/jobs/belen_stefano_20261211/01-...generate.json`,
`internal/capabilities/scripts/builder.go`,
`internal/capabilities/script/handler_preflight_editorial.go`,
`docs/operations/script-generate-payload-schema.md`
**Stato:** APERTO — payload già corretto, guardia mancante
**Evidenza:** nella mattina del 2026-12-12 il payload 01 conteneva
`"duration_ms": 5000, "start_ms": 1`; dopo la correzione contiene solo
`"asset_id": "..."`.

## 1. Sintomo (e perché non era "hardcoded nel codice")

La durata dell'intro **non è hardcoded in Go**. Era scritta nel JSON:

```json
"intro": {
  "mode": "manual",
  "clips": [{ "asset_id": "1K4wzOjCG_Z3lQdVTDekKS451tz-S98Cs",
              "start_ms": 1, "duration_ms": 5000 }],
  "max_clips": 1
}
```

`builder.go:160-165` documenta già la regola corretta:

```go
// duration_ms == 0 means "the whole clip": the catalog duration fills
// SourceOutMS. start_ms and duration_ms are optional.
```

Con `duration_ms` omesso il builder usa la durata reale certificata della clip
(15 s, 17 s, 22 s…). Il problema è che **nessuno segnala** quando un payload
scrive una finestra esplicita molto più corta della clip: è una scelta
legittima per un test, ma non deve passare inosservata in un payload
definitivo.

## 2. Cosa è già corretto

- Il payload 01 ora ha solo `asset_id`; il builder userà la durata catalogo.
- `handler_preflight_editorial.go` valida già:
  - `media_plan.intro` vs envelope `item.Intro` (`INTRO_CONFLICT`);
  - finestre protette vs durate (`editorialWindowErrors`);
  - clip semantiche (`preflight_clip_semantic.go`).
- Quindi non serve un nuovo sistema: serve un **lint** nella validazione
  esistente.

## 3. Procedura completa

### Passo A — Aggiungere il codice di lint

In `handler_preflight_editorial.go`, dentro `validateEditorialClips` o nella
funzione che già itera `item.MediaPlan.Intro.Clips`:

```go
// Un'immagine di copertina non dura 5s: se l'operatore scrive una finestra
// esplicita, il preflight lo dice. Non è un errore: è una scelta visibile.
if clip.DurationMS > 0 && clip.DurationMS < minExplicitIntroMS {
    report.Warnings = append(report.Warnings, fmt.Sprintf(
        "%s: INTRO_EXPLICIT_WINDOW: intro clip %s dura %dms (soglia %dms); "+
        "ometti duration_ms per usare la durata certificata dal catalogo",
        label, clip.AssetID, clip.DurationMS, minExplicitIntroMS))
}
if clip.StartMS > 0 && clip.DurationMS == 0 {
    report.Warnings = append(report.Warnings, fmt.Sprintf(
        "%s: INTRO_EXPLICIT_START: intro clip %s parte da %dms; "+
        "ometti start_ms per usare l'inizio certificato",
        label, clip.AssetID, clip.StartMS))
}
```

`minExplicitIntroMS` default **8.000** (configurabile), perché sotto gli 8 s
una clip non ha respiro editoriale. Non trasformarlo in errore: un teaser da
5 s può essere voluto. Il warning finisce nel preflight e nel report del job.

### Passo B — Documentare nel contratto

In `docs/operations/script-generate-payload-schema.md`, sezione `intro`:

- `duration_ms` e `start_ms` sono **opzionali**;
- se omessi, la pipeline usa la durata/partenza certificata dal catalogo;
- se presenti e `duration_ms < 8000`, il preflight emette
  `INTRO_EXPLICIT_WINDOW`;
- non usare `duration_ms` per "accorciare il test": il test usa un payload
  separato, non quello di produzione.

### Passo C — Test

1. `TestPreflightWarnsExplicitShortIntro`: payload con `duration_ms: 5000` →
   un warning `INTRO_EXPLICIT_WINDOW`, nessun errore.
2. `TestPreflightNoWarningWhenIntroUsesCatalogDuration`: solo `asset_id` →
   zero warning.
3. `TestBuilderUsesCatalogDurationWhenZero`: `duration_ms: 0` →
   `SourceOutMS` = durata catalogo.
4. `TestPreflightWarnsExplicitStartWithoutDuration`: `start_ms: 1`,
   `duration_ms` assente → `INTRO_EXPLICIT_START`.

### Passo D — Verifica sul payload reale

```bash
jq -e '.items[0].media_plan.intro.clips[0]
       | has("duration_ms") or has("start_ms") | not' \
  ops/jobs/belen_stefano_20261211/01-belen-stefano-storia-completa.generate.json
```

Atteso: exit 0 (nessuna finestra esplicita). Poi:

```bash
VELOX_PREFLIGHT_ONLY=1 scripts/submit-and-poll.sh \
  ops/jobs/belen_stefano_20261211/01-...generate.json produzioni-20261212
```

Atteso: nessun `INTRO_EXPLICIT_*` nell'output.

## 4. Criteri di accettazione

- [ ] Il payload 01 non contiene `duration_ms`/`start_ms` nell'intro.
- [ ] Il preflight emette il warning solo quando la finestra è esplicita.
- [ ] Il warning non fallisce il job.
- [ ] Il contratto del payload è aggiornato.
- [ ] I 4 test sono verdi.

## 5. Rollback

Il lint è un warning: non può bloccare una produzione. Se disturba, si alza
`minExplicitIntroMS` nel payload; non si rimuove il codice.

## 6. Dipendenze

- Ticket 01: per eseguire il preflight serve `/ready` 200.
- `semantic-benchmark-20261212/12`: il lint del piano overlay è un'altra cosa;
  qui si parla solo della finestra intro.
