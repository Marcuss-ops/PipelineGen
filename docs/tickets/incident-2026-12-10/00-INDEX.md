# Incidenti 2026-12-10

| Ticket | Priorità | Sintomo | Stato |
|---|---|---|---|
| [01](01-player-client-forzato-e-ffmpeg-segv.md) | P1 | `player_client` forzato senza formati + ffmpeg 4.4.2 SIGSEGV sulle sezioni | **CHIUSO** (fix+test+live) |
| [02](02-asset-identita-in-conflitto.md) | P1 | asset `04fc1e33…` con size/kind diversi a `PUBLISHING_DOCUMENTS`, scena 34 | **conflitto superato** dal retry Codex (`2ce20dc0b`/`7c8998e03`); nessuna riparazione dati necessaria per questo asset |
| [03](03-remote-final-job-cancelled-asset.md) | P1 | due remote job (`job_9837d78746558c1a`, `job_5c5f58e00c4f4d49`) `CANCELLED` con errore vuoto durante `asset_preparation` sul Worker 57; secondo job con asset diverso ancora `DOWNLOADING` | **DIAGNOSI COMPLETA; FIX BLOCCATO**: la causa è la sessione/lease del Worker 57; il retry è già fallito; serve l'accesso SSH a Master 51/Worker 57 ([ticket 34](../perf-audit-20261210/34-master51-worker57-deploy-ssh.md)) |
