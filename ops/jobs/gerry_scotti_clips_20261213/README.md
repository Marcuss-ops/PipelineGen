# Gerry Scotti — clip interviste con copyright attivo (2026-12-13)

Destinazione: `Clips/Saggezza/Gerry Scotti`
(`1VdNvTotwE6QqjzI54IIZSgDWDzXbGHwE`), piatta (`create_subfolder: false`).
Wire shape: `internal/capabilities/youtube/dto/types.go`.

## Copyright nel payload

`copyright` non è un booleano: è `CopyrightTransform`
(`zoom_percent`, `mirror`, `old_tv_audio`). Il payload usa i valori dei job
precedenti:

```json
"copyright": {"zoom_percent": 5, "mirror": true, "old_tv_audio": true}
```

Il blocco non è accettato dalla run stock (`internal/capabilities/assets/stock/contract.go`
non ha il campo: verrebbe rifiutato come `UNKNOWN_FIELD`).

## Video e finestre

`selection.mode=important` **non è utilizzabile su questa istanza**: il job
fallisce chiuso con `segment selection: analyzer unavailable: analyzer backend
not yet wired` (job `job_1797172869135776402_62d120e9`). Le finestre qui sotto
vengono quindi dalla trascrizione del video (`GET /api/clips/transcript`, cue con
timestamp in ms), lette a mano.

| Video | Trascrizione | Esito |
|---|---|---|
| `vz1t3makAz0` — intervista al Festival di Sanremo 2025 (189 s) | disponibile | **7 clip** (3 intervista, 2 hook, 2 micro) |
| `_CUbxC34vj4` — World Radio Day 2026 (992 s) | auto-generata tradotta in lingua `aa-IT` (afar), inutilizzabile | non processato |
| `s-PvGKWskQI` — Radio Norba (798 s) | `acquisition_failed` (yt-dlp exit 1) | non processato |
| `kPTV2szTnNA` — Che tempo che fa (1521 s) | `no_captions_on_video` | non processato |

Job: `job_1797173069482049882_5b7aadc8` — SUCCEEDED, Drive 7/7, catalogo 7/7,
`delivery.terminal: true`. Idempotency-Key: `gerry-vz1t3makAz0-explicit-20261213`.

Payload rigenerabili con `python3 ops/jobs/gerry_scotti_clips_20261213/build_payloads.py`.

Nota: `scripts/validate-clips-destination.sh` risponde
`DESTINATION_OUTSIDE_CANONICAL_ROOT` perché l'albero `Clips/Saggezza` non sta
sotto la radice `Rap` (`1CsceU2THbcXuZ0w4wz7pveHtBPbT7Gyx`).

Non verificato: aspetto visivo delle clip (zoom e specchio) e `ffprobe` sui file.
