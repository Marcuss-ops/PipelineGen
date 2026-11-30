# Backfill cue sottotitoli: lingua sorgente non propagata

**Stato:** CLOSED
**Priorità:** P1
**Rilevato:** 2026-11-30

## Evidenza

La compilazione di `internal/platform/media/rustexec` si fermava prima dei test:

```text
internal/capabilities/assets/texttracks/backfill_subtitles_delivery.go:158:69:
undefined: sourceLanguage
```

Una modifica locale aveva cambiato il translator da `Translate` a
`TranslateFrom`, ma `alignedCuesForLanguage` non riceveva la lingua sorgente.

## Correzione e verifica

La lingua sorgente viene ora propagata da `alignSubtitleCues` alla funzione che
traduce i cue. Verificato con:

```sh
go test ./internal/capabilities/assets/texttracks -count=1
```

Esito: PASS.
