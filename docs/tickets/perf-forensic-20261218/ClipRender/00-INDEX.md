# ClipRender — Light Leaks + SFX + sottotitoli corretti + font realmente diversi (18/12/2026)

**Stato:** backlog e certificazione, non produzione. Architettura Producer 77 → RenderingGen/Chronon3d; assembly principale continua su Master 51/Worker 57. Codice consultato: PipelineGen a5732619, RenderingGen 435b5f43 (config), Chronon3d f0afbaed (commit corrente); prove storiche 11–12/12, non nuove prove live.

## Evidenza
- Light leak: 12 motion registrate; tail 200–1000 ms, 900 ms default; 3 preset nel catalogo 43 stili; 32/32 render catalogo riportati il 11/12, non test combinato completo.
- SFX: audio-only M4A separato, audio.asset_refs, source SHA intatto; test cross-repo verdi con GPU E2E saltato, verificare reale rollout. Rischi concreti per fonte senza audio / audio corto (amix duration=first, [0:a], duration metadata non misurata).
- Subtitle: cue e ASS da canonical transcript, strict lingua, trim/rebase, revision cache; verificare provenienza track/audio, leggibilità e qualità umana nelle fixture, nessun double subtitle su sorgente già bruciata.
- Font: molte famiglie realmente registrate, ma Impact/Anton/Bebas/Roboto mappano su Montserrat e coverage guard proietta solo Poppins/Montserrat. Burn ha font_ref SHA, sidecar ha garanzie differenti; manifest/hash e font identity nel cache gate da chiudere. Non distribuire font senza licenza.
- Light leak + SFX + subtitle + font insieme: supporto nel piano, manca prova GPU reale end-to-end con checksum, timing, audio e visible glyph. Non dichiarare tutto certificato da SUCCEEDED.

## Ticket
| ID | Priorità | Problema | Issue | MD |
|---|---|---|---|---|
| 01 | P0 | ClipRender: font realmente distinti, manifest SHA e copertura glifi sul file effettivo | [PipelineGen #147](https://github.com/Marcuss-ops/PipelineGen/issues/147) | [MD](https://github.com/Marcuss-ops/PipelineGen/blob/docs/perf-forensic-20261218/docs/tickets/perf-forensic-20261218/ClipRender/01-font-identity-fleet-coverage.md) |
| 02 | P0 | ClipRender: SFX udibili e allineati al light leak, anche con audio sorgente corto/assente | [PipelineGen #148](https://github.com/Marcuss-ops/PipelineGen/issues/148) | [MD](https://github.com/Marcuss-ops/PipelineGen/blob/docs/perf-forensic-20261218/docs/tickets/perf-forensic-20261218/ClipRender/02-sfx-master-audio-window-sync.md) |
| 03 | P0 | ClipRender: sottotitoli corretti per sorgente, lingua, trim, leggibilità e revisione | [PipelineGen #149](https://github.com/Marcuss-ops/PipelineGen/issues/149) | [MD](https://github.com/Marcuss-ops/PipelineGen/blob/docs/perf-forensic-20261218/docs/tickets/perf-forensic-20261218/ClipRender/03-subtitle-content-timing-source-revision.md) |
| 04 | P1 | Certificazione GPU ClipRender combinata: light leak + SFX + subtitle + font e preset | [RenderingGen #6](https://github.com/Marcuss-ops/RenderingGen/issues/6) | [MD](https://github.com/Marcuss-ops/RenderingGen/blob/docs/perf-forensic-20261218/docs/tickets/perf-forensic-20261218/ClipRender/04-cliprender-composed-gpu-certification.md) |

| 05 | P0 | Massimo 2 righe reali in basso, segmentazione per glifi e cache versionata | [PipelineGen #150](https://github.com/Marcuss-ops/PipelineGen/issues/150) | [MD](https://github.com/Marcuss-ops/PipelineGen/blob/docs/perf-forensic-20261218/docs/tickets/perf-forensic-20261218/ClipRender/05-subtitle-two-lines-pixel-layout.md) |
| 06 | P0 | Gate worker per frame: 2 righe, 1 cue, safe area e no doppio burn | [RenderingGen #7](https://github.com/Marcuss-ops/RenderingGen/issues/7) | [MD](https://github.com/Marcuss-ops/RenderingGen/blob/docs/perf-forensic-20261218/docs/tickets/perf-forensic-20261218/ClipRender/06-subtitle-worker-frame-gate.md) |
| 07 | P1 | Stroke e shadow canonici: risoluzione preset/default, override e prova pixel | [PipelineGen #151](https://github.com/Marcuss-ops/PipelineGen/issues/151) | [MD](https://github.com/Marcuss-ops/PipelineGen/blob/docs/perf-forensic-20261218/docs/tickets/perf-forensic-20261218/ClipRender/07-subtitle-stroke-shadow-contract.md) |

## Ordine
0. **P0 immediato per sottotitoli:** CR-05 (normalizzazione/layout) + CR-06 (gate worker), con CR-07 (coerenza stroke/shadow); usare font effettivo CR-01 e fixture #149. Proof prima del render costoso e in cache. Il limite corrente di 2 righe logiche non certifica le righe visive, e i valori shadow variano fra fallback e preset. Nessuna prova del singolo caso segnalato senza clip/frame.
1. Font identity/coverage e manifest (01), SFX master e riconciliazione tempo (02), sottotitoli e cue proof (03): paralleli quando possibile.
2. Certificare compatibilità build e matrice reale 04. Su sorgenti grezze, stessi cue, test di singole funzioni e tutte insieme, almeno 4 font reali e 3 leak; stress warm e verifica audio/visiva e receipt.
3. Promuovere preset combinati solo dopo canary verde; test delivery Drive solo se richiesto e configurato. Non cambiare codifica stock o spostare assembly dal Worker 57.

Report precedenti: [catalogo 32 render](https://github.com/Marcuss-ops/PipelineGen/blob/main/ops/jobs/cliprender-style-catalog-20261211/README.md), [3 stili con subtitle, senza SFX](https://github.com/Marcuss-ops/PipelineGen/blob/main/ops/jobs/cliprender-styles-20261211/RESULT.md), [SFX external audio](https://github.com/Marcuss-ops/PipelineGen/blob/main/docs/tickets/cross-repo-waste-audit-20261211/08-cliprender-sfx-separate-audio-track.md), [backlog precedente stili](https://github.com/Marcuss-ops/PipelineGen/blob/main/docs/tickets/cliprender-styles-20261211/00-INDEX.md).
