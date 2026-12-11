# Script generation defaults to a slow TTS rate

> **ARCHIVIATO 2026-12-10** — chiuso con prova; registro: [CHIUSURA-20261210.md](../../CHIUSURA-20261210.md).

**Stato:** CHIUSO (2026-12-10) — default `+0%` SSOT e rate esplicito onorato.
**Evidenza:** `go test ./internal/kernel/audio/ ./internal/capabilities/script/ -run 'NormalizeTTSRate|ScriptPreflightReportsEffectiveTTSRate' -count=1` → 3 PASS. Residuo dichiarato: rigenerazione/ascolto del render r4 con `1.1x`.

**Type:** voiceover configuration / product default  
**Observed:** 2026-12-02  
**Affected render:** Gratteri longform, revision r4  
**Evidence:** the payload omitted `output.tts_rate`, so the adapter selected its
`-20%` default (0.8x). The rendered narration sounded substantially too slow.

## Problem

The script generation voiceover adapter silently applies a slow default when a
job omits its TTS rate. A caller can submit a longform request without noticing
that its audio will be rendered at 0.8x.

## Correction for this render

Set `output.tts_rate` explicitly to `1.1x` and regenerate the final video.

## Acceptance criteria

- The service validates and records the effective TTS rate in job metadata.
- The default rate is documented and appropriate for normal narration, or
  callers are required to specify it.
- A longform request with an explicit rate renders at that rate without falling
  back to the adapter default.

## Stato implementazione

Il default `script.generate` è `+0%` (velocità naturale) e vive in
`internal/kernel/audio/tts_rate.go` (`DefaultTTSRate`), condiviso da adapter,
runner e preflight. `/api/script/preflight` valida `output.tts_rate` e riporta
`effective_tts_rate` + `tts_rate_source` (`explicit`/`default`); il runner
registra gli stessi valori in `audio_metrics` del risultato del job. Un rate
esplicito (`1.1x`) arriva al sintetizzatore come `+10%` senza fallback al
default. Resta solo operativa la rigenerazione del render r4 con `1.1x` e
l'ascolto del campione, che richiede un nuovo submit.
