# Crime Today — rerun De Gennaro — 2026-11-30

Rilevazioni operative durante i rerun r2–r6. I tre master r6 sono pubblicati; i ticket 01–03 sui fallimenti storici restano aperti per analizzarne la causa e impedire ricorrenze. Il ticket 04 è chiuso dalla retention oggetti/scratch del 2026-12-02 ed è stato **archiviato il 2026-12-12**.

| Ticket | Stato | Problema |
|---|---|---|
| [01 — Clip consecutive dallo stesso sorgente](01-CLIP-DIVERSITY-AND-SOURCE-ROTATION.md) | Mitigato in r6; controllo sistemico aperto | Più estratti consecutivi dai medesimi video sorgente e clip ripetute fra episodi |
| [02 — ASS localizzato malformato](02-LOCALIZED-RENDER-INVALID-ASS.md) | Rerun riuscito; causa radice aperta | Rendering localizzato fallito per ASS senza `[Script Info]` |
| [03 — Conteggio render incompleto incoerente](03-INCOMPLETE-RENDER-SET-COUNTS.md) | Rerun riusciti; causa radice aperta | Job fallito con `successful=expected` e contemporaneamente `failed=2` |
| [04 — Margine disco sul volume di staging](archive/04-STAGING-DISK-CAPACITY.md) | **CHIUSO-ARCHIVIATO** (2026-12-02) — retention ObjectStore + scratch GC | Volume `/` al 93% con 23 GiB liberi dopo la trilogia; oggi 87 GiB liberi |

## Esito della trilogia r6

- Agenda Rossa / Carte: `job_1796070228928089906_25e86263`, 55/55 render, pubblicato.
- Borsa / Carte / Contorno: `job_1796070899770242666_50f893c0`, 49/49 render, pubblicato.
- Contorno / Intercettazioni: `job_1796071638610064355_61e27972`, 57/57 render, pubblicato.
- Ogni video include 10 nuovi segmenti clip rispetto a r5; i tre payload passano `/api/script/preflight`.
