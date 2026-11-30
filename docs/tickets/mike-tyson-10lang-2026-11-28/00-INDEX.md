# Mike Tyson 10 lingue — indice ticket

**Aggiornato:** 2026-11-30

| Ticket | Priorità | Stato | Titolo |
| --- | --- | --- | --- |
| [01](01-MIKE-TYSON-10LANG-PROGRESSIVE-CERTIFICATION.md) | P0 | PARTIAL | Certificazione progressiva EN/IT e rollout 10 lingue |
| [02](02-MIKE-TYSON-10LANG-TRANSLATION-AND-RENDER-QUALITY.md) | P0 | OPEN | Qualità traduzione e render nelle 10 lingue |
| [03](03-GO-PHRASE-HARD-LIMIT-TEST-DRIFT.md) | P1 | CLOSED | Disaccordo tra limite frasi e test Go |
| [04](04-GO-RUN-BUDGET-DATE-TAIL.md) | P1 | CLOSED | Tail della data finale troncato dal run budget |
| [05](05-CLEAN-WORKTREE-CROSS-REPO-FIXTURE.md) | P2 | CLOSED | Fixture RenderingGen non portabile tra worktree |
| [06](06-R15-DYNAMIC-MAP-RENDER-TIMEOUT.md) | P0 | OPEN | Dynamic map render oltre il timeout di 5 minuti |
| [07](07-R15-STRICT-GATE-POLICY-SERVER-ONLY.md) | P0 | OPEN | Policy strict configurabile solo sull'ambiente server |
| [08](08-R15-SHORT-SCENE-DENSITY.md) | P0 | OPEN | Short EN sotto i dieci momenti per scena |
| [09](09-BR-RES-05-CHAIN-CONFORMANCE-DRIFT.md) | P1 | CLOSED | Fixture chain disallineata dal producer e dal binario pulito |
| [10](10-RUSTEXEC-VERIFY-AGENT-COLD-STARTS.md) | P1 | CLOSED | verify-agent supera il timeout sui cold start di rustexec |
| [11](11-BACKFILL-SUBTITLE-SOURCE-LANGUAGE.md) | P1 | CLOSED | Propagare la lingua sorgente nella traduzione dei cue |
| [12](12-MUSCLES-LOUDNESS-METRIC-QUANTIZATION.md) | P1 | CLOSED | Cold loudness decode arrotondato a zero nel test E2E |
| [09](09-BR-RES-05-CHAIN-CONFORMANCE-DRIFT.md) | P1 | OPEN | Fixture chain disallineata dal producer e dal binario pulito |
| [10](10-RUSTEXEC-VERIFY-AGENT-COLD-STARTS.md) | P1 | OPEN | verify-agent supera il timeout sui cold start di rustexec |

I ticket 03–05 registrano i fallimenti riprodotti durante la preparazione e la
certificazione r15 del 2026-11-30. I ticket di qualità restano aperti finché i
run long EN e short EN non soddisfano i gate e la pubblicazione Drive.
I ticket 09–10 tracciano i mismatch e lo stallo aggiunti il 2026-11-30; il
ticket 03 è stato precisato con la correzione dei test basata sulla costante
runtime, mentre il ticket 04 ora distingue il trim delle metriche dal run budget.
I ticket 09–10 tracciano i mismatch e lo stallo aggiunti il 2026-11-30; il
ticket 03 è stato precisato con la correzione dei test basata sulla costante
runtime, mentre il ticket 04 ora distingue il trim delle metriche dal run budget.
