# Gerry Scotti — stock pool 10 × 12 × 5 s (2026-12-13)

Ricostruzione dello stock perso (vedi `../saggezza_stock_audit_20261213/`): la
cartella `Clips/Saggezza/Gerry Scotti` era vuota e conteneva solo
`20261213-stock`, creata oggi.

- Sorgenti: 10 interviste, le stesse URL del payload del 2026-12-11
  (`../gerry_scotti_stock_20261211/gerry-scotti.stock-run.json`), senza
  `wDnRrkCJXy0` (Deejay 110 min) e senza `gCgvYxCLYWc` (157 s, aveva prodotto
  una run parziale).
- Contratto: `clips_per_source: 12`, `clip_duration_seconds: 5`,
  `target_duration_per_source_seconds: 60`, `target_total_duration_seconds: 600`,
  `total_minutes: 10`, `download_mode: sections_only`.
- Destinazione: `Clips/Saggezza/Gerry Scotti/20261213-stock`
  (`1IHkf4boRj3ZMQnDaixxz2zZV87eSuBsg`). Sottocartella datata di proposito:
  il reconcile della run rimuove dalla **propria** destinazione gli artefatti
  fuori dal piano nuovo, quindi non va mai pubblicata in una cartella con clip
  preesistenti.
- Nessun `copyright`: il contratto stock non ha il campo.

## Esito

| Job | Stato | Clip | Drive |
|---|---|---|---|
| `job_1797172952139898824_87fe2b44` | SUCCEEDED | 120 | 120 (`clip_001` … `clip_120`) + 2 metadata |

`drive-ls` sulla sottocartella: **122 file**, di cui **120 `clip_*.mp4`**.
Artifact del job: `total_chunks: 120`, `total_clips: 120`.

Idempotency-Key: `gerry-scotti-stock-20261213`.

Non verificato: aspetto e durata misurata delle singole clip, indicizzazione
delle 120 righe nel catalogo.
