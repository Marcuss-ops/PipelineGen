# Incidenti 2026-12-10

| Ticket | Priorità | Sintomo | Stato |
|---|---|---|---|
| [01](01-player-client-forzato-e-ffmpeg-segv.md) | P1 | `player_client` forzato senza formati + ffmpeg 4.4.2 SIGSEGV sulle sezioni | **CHIUSO** (fix+test+live) |
| [02](02-asset-identita-in-conflitto.md) | P1 | asset `04fc1e33…` con size/kind diversi a `PUBLISHING_DOCUMENTS`, scena 34 | **conflitto superato** dal retry Codex (`2ce20dc0b`/`7c8998e03`); nessuna riparazione dati necessaria per questo asset |
| [03](03-remote-final-job-cancelled-asset.md) | P1 | remote job `job_9837d78746558c1a` `CANCELLED` con errore vuoto; asset `ef69d30a…` `FAILED` sul Worker 57 | **DIAGNOSI COMPLETA**; retry `job_1796930241306232240_b41784ce` in corso; fix Master+Producer da applicare |
