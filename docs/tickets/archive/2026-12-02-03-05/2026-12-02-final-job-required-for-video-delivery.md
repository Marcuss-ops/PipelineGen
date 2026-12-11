# Make final video delivery explicit in script generation

> **ARCHIVIATO 2026-12-10** — chiuso con prova; registro: [CHIUSURA-20261210.md](../../CHIUSURA-20261210.md).

**Stato:** CHIUSO (2026-12-10) — preflight e risultato distinguono scene-only da final video.
**Evidenza:** `go test ./internal/capabilities/jobs/ ./internal/capabilities/script/ -run 'ExtractDeliveryVisibility|GenerateResponse_DeliveryVisibility' -count=1` → 14 PASS, 0 FAIL.

**Type:** API and operator workflow  
**Observed:** 2026-12-02  
**Job:** `job_1796221772340512500_6ca9b0cd`

## Problem

With `output.render.enabled=true` but envelope-level `final_job` omitted, the
script job returned `SUCCEEDED` and `render_status=rendered` after rendering
42 scene assets. Its artifact manifest contained `script.json` and
`final_audio.m4a`, but no final MP4. This is easy to mistake for a completed
video when reading the success status alone.

The final longform required envelope-level `final_job=true`; that produced and
published the final MP4.

## Requested change

Make the distinction between scene rendering and final video composition
obvious at preflight and completion. When a caller requests rendered video but
omits `final_job`, return a prominent warning or fail preflight unless the
caller explicitly selects scene-only output.

## Acceptance criteria

- A successful scene-only render is clearly labeled as not containing a final
  video.
- A requested final video is not reported as complete until the final MP4 is
  present and published.
- Preflight reports the exact top-level `final_job=true` requirement.

## Stato implementazione

Il preflight ora restituisce `delivery_mode` e avvisa quando `output.render`
richiede solo render di scene: per la composizione finale indica il requisito
top-level `final_job=true`. Nei job, `render_status` distingue
`rendered_scenes_only` e `rendered_pending_delivery`; `rendered` e
`final_video_delivered=true` richiedono un MP4 certificato (SHA-256 e dimensione)
e la ricevuta Drive del video. Se il payload omette `final_job` ma il risultato
contiene un MP4 finale certificato e pubblicato, l'evidenza del risultato vince
e il job resta `rendered`: il flag descrive la richiesta, la ricevuta descrive
ciò che è stato consegnato.
