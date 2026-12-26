# Wave PA — Audit prestazioni 2026-12-26 · verifica e soluzioni strutturali

**Stato:** SOLUZIONI IMPLEMENTATE IN REPOSITORY (§2 budget, §4 osservabilità code, §5 breaker render, §6 single-scale BrainRust, §8 metriche render, §10 reason_code). BLOCCATI fuori repository: §3 misura live TP-15, §7 certificazione NVENC end-to-end, §11 deploy embedding, §12 benchmark. Nessun job/config attivo modificato.
**Priorità:** P0 (4), P1 (5), P2 (3)
**Scopo:** prendere l'audit prestazioni consegnato il 26/12, verificarlo riga per riga contro il codice versionato e le metriche live, e trasformare ogni voce in una soluzione strutturale file-per-file con criteri di chiusura misurabili.
**Fonti:** audit fornito dall'operatore; ticket [TP-15](../tempo-pipeline-20261223/TP-15-certifica-una-volta-sola.md), [RP-01](../perf-render-20261224/RP-01-render-localizzato-cpu-nvenc-concurrency.md), wave [VS](../perf-generation-speed-20261222/00-INDEX.md), [LF](../lean-audit-20261224/00-INDEX.md), [perf-forensic](../perf-forensic-20261218/README.md); codice in `refactored/`, `BrainRust/`, `RenderingGen/`; `/health`, `/metrics`, `/api/jobs` del servizio attivo il 26/12.

[Indice generale](../00-INDEX.md) · [Documento di soluzione](AUDIT-20261226-soluzioni-strutturali.md)

## Indice delle voci

| # | Voce dell'audit | Verdetto della verifica | Soluzione |
|---|---|---|---|
| 1 | Budget CPU/FFmpeg globale | **Parzialmente vero**: esistono tre livelli di concorrenza ma nessun budget condiviso | [§2](AUDIT-20261226-soluzioni-strutturali.md#2-p0--budget-cpu--media-globale) |
| 2 | Certificare una volta | **Già implementato e deployato** (`907a68445` + `1d7d3812e`) | [§3](AUDIT-20261226-soluzioni-strutturali.md#3-p0--certificare-una-volta-sola-già-implementato) |
| 3 | Separazione delle code | **Già implementata** (`lanes.go`), resta la misura dell'attesa | [§4](AUDIT-20261226-soluzioni-strutturali.md#4-p0--code-separate-misurare-e-governare-lattesa) |
| 4 | FFmpeg: doppio scale, Lanczos, noise, audio | **Vero** in `pipelinegen-muscles/src/config.rs` | [§6](AUDIT-20261226-soluzioni-strutturali.md#6-p1--brainrust-ridurre-il-costo-del-filtro-senza-rompere-il-fingerprint) |
| 5 | NVENC rifiutato dalla normalizzazione | **Vero in due punti**, ma esiste già una seconda identità NVENC certificata | [§7](AUDIT-20261226-soluzioni-strutturali.md#7-p1--nvenc-end-to-end-senza-flippare-il-codec-globale) |
| 6 | Render in stallo su `yt_qHb2Oeo_g6A_43_137_v1` | **Vero**: telemetria di fase presente, breaker per piano assente | [§5](AUDIT-20261226-soluzioni-strutturali.md#5-p0--render-in-stallo-phase-telemetry-breaker-e-reuse) |
| 7 | Cache/dedup render | **Già implementata** (wave VS), da misurare | [§8](AUDIT-20261226-soluzioni-strutturali.md#8-p1--cache-e-deduplicazione-dei-render-misurare-non-ricreare) |
| 8 | Traduzioni solo richieste | **Già configurato** (`materialize_languages: [it]`) | [§9](AUDIT-20261226-soluzioni-strutturali.md#9-p1--traduzioni-solo-su-richiesta) |
| 9 | Embedding su CPU | **Vero a runtime** (`PIPELINEGEN_EMBEDDING_DEVICE=cpu`), non nel file di servizio versionato | [§11](AUDIT-20261226-soluzioni-strutturali.md#11-p2--embedding-gpu-solo-dopo-la-cpu) |
| 10 | Assemblaggio locale / Drive asincrono | **Parziale**: `finalization.mode=auto` e local clip-only già chiusi (LF-01); l'assemblaggio locale totale è **escluso per decisione esplicita** (perf-forensic #141) | [§10](AUDIT-20261226-soluzioni-strutturali.md#10-p1--finalizzazione-locale-e-consegna-asincrona) |
| 11 | Render unico per episodio | **Non verificato**: richiede benchmark comparativo | [§12](AUDIT-20261226-soluzioni-strutturali.md#12-p2--render-unico-per-episodio-e-chronon3d) |
| 12 | Chronon3d zero-copy | Già tracciato in ticket dedicati, non bloccante | [§12](AUDIT-20261226-soluzioni-strutturali.md#12-p2--render-unico-per-episodio-e-chronon3d) |

## Regola di chiusura di questa wave

Una voce si chiude solo con: (1) il commit che contiene la modifica **oppure** la prova che la modifica è già presente, (2) il comando/test che la verifica, (3) l'evidenza live con job ID e metrica. I target numerici dell'audit (`15–20 s/clip`, `p50 coda < 60 s`, `zero retry identici`) restano **obiettivi da misurare**, non risultati acquisiti.
