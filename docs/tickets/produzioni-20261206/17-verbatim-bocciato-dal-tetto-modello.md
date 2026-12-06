# Verbatim con scene da 500 parole bocciato dal tetto di comfort del modello

**Status:** RESOLVED (2026-12-06)
**Priority:** P1 (rend unico formato di narrazione lunga non inviabile)
**Area:** `payloadcheck` / `/api/script/preflight` / `source_text_verbatim`
**Observed:** 2026-12-06, preflight del payload Albano/Romina
**Payload:** `ops/jobs/albano_romina_20261206/albano-romina-20261206-5scene-epilogo.generate.json`

## Errore

```json
{"error":{"code":"INVALID_PAYLOAD","message":"… SEGMENT_TARGET_TOO_LARGE:
segment \"scene-1-incontro\" target=478 exceeds the small-model comfort ceiling 220 …"}}
```

Sei errori, uno per scena (478, 451, 487, 475, 488, 465 parole) più l'epilogo,
su un payload dove il modello locale non viene mai chiamato.

## Perché è successo

`segmentBudgetFindings` (`internal/capabilities/scripts/payloadcheck`) misura
ogni segmento contro il tetto di 220 parole dei modelli piccoli locali
(`gemma*e2b/e4b`). Il tetto esiste per una ragione reale: sopra le ~220 parole
il modello perde coerenza e riempie. Ma con `script_params.source_text_verbatim`
il generatore è **spento**: `engine_generate` restituisce il testo fornito con
`cache_status=source_text_verbatim`, nessuna chiamata a Ollama. Il gate
misurava quindi un budget che la run non ha.

Il controllo aveva già un precedente di esenzione per lo stesso motivo: nella
banda di submission salta i segmenti `no_voiceover` e `kind=intro` («own no
narration budget at all»). Il verbatim è la terza forma di testo che non ha un
budget di generazione.

## Impatto

- L'unica forma di narrazione lunga e deterministica — 5 scene + epilogo da
  ~500 parole — non è inviabile, e il messaggio non dice che la causa è il
  modello acceso per contratto.
- L'alternativa forzata era spezzare le scene in blocchi da ≤220 parole, che
  cambia il prodotto (12–15 micro-scene invece di 6 scene editoriali).

## Criteri di accettazione

1. Con `source_text_verbatim=true` il tetto di 220 parole non produce errori né
   warning.
2. Senza verbatim lo stesso target resta rifiutato con
   `SEGMENT_TARGET_TOO_LARGE`.
3. Il controllo min/target resta attivo anche in verbatim: il verdetto di
   conteggio parole si applica ancora al testo fornito.

## Implementazione

- `segmentBudgetFindings(ref, model, segments, verbatim, submission)` propaga
  `item.ScriptParams.SourceTextVerbatim`; il solo tetto `target > 220` è saltato
  quando `verbatim` è vero, mentre la finestra min/target continua a essere
  valutata.
- Test: `TestSubmissionErrorsExemptsVerbatimScenesFromTheTargetCeiling` fissa i
  tre casi (verbatim senza errori né warning; stesso target generato rifiutato;
  min/target ancora applicato).
- `go test ./internal/capabilities/scripts/payloadcheck/` verde; preflight del
  payload Albano/Romina verde dopo il riavvio del binario.

## Note

Il tetto per modello resta invariato: nessun payload generato guadagna margine.
Il ticket non tocca `SEGMENT_BOUNDS_TOO_TIGHT`, che continua a descrivere un
rischio reale anche in verbatim.
