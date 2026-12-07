# Indice unico dei ticket — `refactored`

**Aggiornato:** 2026-12-07
**Fonte di verità:** questo file per lo stato; il ticket per l'evidenza.
**Regola di chiusura:** un ticket `RISOLTO` deve contenere uno SHA (o un
comando con output) che lo dimostri. Un ticket senza prova resta `APERTO`.

Gli snapshot (`.r15-build/`, `.pg-fixbuild/`, `.cache/`) non sono fonti:
contengono copie di ticket e non vanno citati.

## Aree

| Area | Indice | Stato |
|---|---|---|
| Audit Lean 2026-12-07 | [audit-lean-20261207/00-INDEX.md](audit-lean-20261207/00-INDEX.md) | 2 chiusi nel codice (02, 13 — il 13 con commit `9ef3f0231`, più 09 WONTFIX) + 2 committati non distribuiti (10 `f23690b83`, 16 `622e0a873`) + 2 nel working tree (01, 04), 3 parziali (07, 11, 12), 5 aperti e 15 in verifica |
| Produzioni 2026-12-06 | [produzioni-20261206/00-INDEX.md](produzioni-20261206/00-INDEX.md) | 03 e 05–27 chiusi nel repo; 21 chiuso lato Chronon3d |
| RenderingGen latenza | `../../../RenderingGen/docs/tickets/pipeline-latency-2026-12-05/` | RG-LAT-01/02/03 aperti nel repo RenderingGen |
| RenderingGen audit 2026-12-05 | `../../../RenderingGen/docs/tickets/audit-2026-12-05/` | tracciato in RenderingGen |
| BrainRust / Chronon3d / VeloxEditiingg | `../../../BrainRust/docs/tickets/`, `../../../Chronon3d/docs/tickets/`, `../../../VeloxEditiingg/docs/tickets/` | tracciati nei rispettivi repo |

**Piano operativo:** [audit-lean-20261207/PIANO-COMPLETAMENTO.md](audit-lean-20261207/PIANO-COMPLETAMENTO.md)
— per ogni ticket: come risolverlo, come completarlo, verifica, dipendenze e stima.

## Aperti e parziali (audit 2026-12-07)

| # | Ticket | Priorità | Stato | Prossimo passo |
|---|---|---|---|---|
| 01 | [build contention](audit-lean-20261207/01-build-contention-nodo-produzione.md) | P0 | installato sull'host | build sempre via `sudo scripts/build-isolated.sh`; resta la prova con payload live |
| 02 | [InstaEdit 429/409](audit-lean-20261207/02-youtube-upload-instaedit-429-409.md) | P0 | risolto nel codice | deploy e replay dei 60 job falliti |
| 03 | [fix non distribuiti](audit-lean-20261207/03-fix-non-committati-non-distribuiti.md) | P0 | aperto | commit/push/deploy Master 51 e Worker 57 |
| 04 | [cache scene_analysis](audit-lean-20261207/04-cache-scene-analysis.md) | P1 | fatto nel codice, non distribuito (verificato in produzione) | deploy + run reale con 6/6 `cache_hit` |
| 05 | [avcC canonico](audit-lean-20261207/05-avcc-profilo-canonico-unico.md) | P1 | aperto | profilo unico alla fonte + preflight |
| 06 | [checkpoint/resume](audit-lean-20261207/06-checkpoint-resume-per-fase.md) | P1 | aperto | attivare i flag e i checkpoint per fase |
| 07 | [preflight dry-run](audit-lean-20261207/07-preflight-dry-run-final-job.md) | P1 | parziale, committato (`622e0a873`) | riprovare r12–r16; decidere se la rotta deve compilare un piano dichiarato |
| 08 | [handoff pre-audio](audit-lean-20261207/08-prepare-pre-audio-e-upload-diretto.md) | P1 | aperto | separare PREPARE e trasferire una volta |
| 09 | [voce italiana](audit-lean-20261207/09-voce-italiana-nativa.md) | P1 | WONTFIX | voce fr-FR confermata; gate lingua resta |
| 10 | [retention/TTL](audit-lean-20261207/10-retention-ttl-database.md) | P1 | committato (`f23690b83`), non attivo in produzione (buco `job_registry_metrics` chiuso) | deploy del timer + `VACUUM` offline |
| 11 | [pulizia disco](audit-lean-20261207/11-pulizia-disco-artefatti.md) | P2 | parziale | decidere su build dir e `/var/tmp` |
| 12 | [payload/cartella Drive](audit-lean-20261207/12-template-payload-e-cartella-drive-unica.md) | P2 | parziale, committato (`622e0a873`) — unicità al preflight | template + generatore parametrico |
| 13 | [fonte unica ticket](audit-lean-20261207/13-fonte-unica-ticket.md) | P2 | fatto (`9ef3f0231`) | `make verify-tickets` attivo; snapshot fuori dalle ricerche |
| 14 | [immagini VLM off](audit-lean-20261207/14-verifica-immagini-vlm-off.md) | P2 | aperto | verifica offline + report |
| 15 | [Master 51](audit-lean-20261207/15-verifica-master51-remoto.md) | P3 | verifica | eseguire i controlli read-only sul Master |
| 16 | [canali non pubblicabili](audit-lean-20261207/16-preflight-canali-non-pubblicabili.md) | P1 | committato (`622e0a873`), non distribuito | deploy e verifica live dello scope `social.channels.read` |

## Chiusi il 2026-12-07

| # | Ticket | Prova |
|---|---|---|
| 02 | InstaEdit cache/retry/409 | `go test ./internal/platform/instaeditpublishing/...` verde; 4 test nuovi |
| 13 | fonte unica ticket | `make verify-tickets` → 19 file OK; script in `verify-foundation`; `.gitignore` di root esclude `.r15-build/`, `.pg-fixbuild/`, `.trash-cleanup-*/` (`git check-ignore -v`) |

## Parziali e WONTFIX

| # | Ticket | Stato | Prova |
|---|---|---|---|
| 12 | payload/cartella Drive | parziale | unicità della sottocartella al preflight (422 con il job precedente); manca il template parametrico |
| 09 | voce italiana | WONTFIX | decisione di prodotto: voce `fr-FR` invariata, l'operatore la trova migliore dell'italiana nativa; il gate lingua resta |
| 11 | pulizia disco | parziale | 84 MB di test binary rimossi; 2 DB orfani in quarantena; restano build dir e `/var/tmp` |

## Committati e pushati, non distribuiti (2026-12-07)

Il codice è su `origin/main`, quindi non è più a rischio di `git clean`, ma il
binario in esecuzione è ancora quello precedente: il ticket resta aperto finché
lo SHA distribuito non è registrato su `/health`. La tabella degli aperti sopra
resta la fonte dello stato; qui c'è solo la prova del commit.

| # | Ticket | Commit | Prova |
|---|---|---|---|
| 07 | preflight dry-run | `622e0a873` | `go test ./internal/capabilities/scripts/finaljob/ -run DryRun -count=1`, `go test ./internal/capabilities/script/ -run FinalJob -count=1` verdi |
| 10 | retention/TTL completo | `f23690b83` | `go test -count=1 ./internal/platform/sqlite/ ./internal/platform/jobs/local/ ./internal/capabilities/assets/maintenance/` verde; retention su `run_resource_*`/`monitor_enqueue_outbox`/`replay_bundles`, dedupe `coalesced_updates`, 18 tabelle vuote motivate senza `DROP` |
| 12 | payload/cartella Drive | `622e0a873` | `go test -count=1 ./internal/capabilities/script ./internal/platform/sqlite/jobs ./internal/app/wiring/scriptpreflight` verde |
| 16 | preflight canali non pubblicabili | `622e0a873` | `go test -count=1 ./internal/platform/veloxsocial ./internal/capabilities/script ./internal/app/wiring/scriptpreflight ./internal/app/modules/script` verde; 5 test sul preflight, 3 sul gate, 7 sul selettore |

Commit di riferimento: `622e0a873` (preflight/final_job), `f23690b83` (jobs),
`9ef3f0231` (indice + gate). Push verificato: `bb1ca5d45..9ef3f0231` su
`origin/main`, hook `verify-main` verde.

## Implementati nel working tree il 2026-12-07 (non chiusi)

Non compaiono tra i chiusi perché manca il commit: la regola di chiusura
richiede che il fix sia nel codice versionato.

| # | Ticket | Prova |
|---|---|---|
| 01 | build contention | slice installata e provata: build in `/velox.slice/velox-build.slice/run-…scope`, `exit=0` in 17,69 s; drop-in caricati (attivi al prossimo restart) |
| 04 | cache NER/phrase persistente | `go test ./internal/capabilities/scripts/vidrush/`, `.../semanticcache/`, `.../scripts/` verdi; migrazione 310 |

## Problemi incontrati durante l'esecuzione (2026-12-07)

| Problema | Risoluzione | Dove |
|---|---|---|
| Il 409 InstaEdit era descritto come "stessa chiave, stesso corpo" | Semantica corretta: stessa chiave + **corpo diverso**; recupero solo con titolo esatto, target corrispondente e post recente | ticket 02 |
| Due run concorrenti con lo stesso testo facevano stampede sulla cache (4 chiamate su 3 testi) | `singleflight` + double-check nella cache; il test pinna 3 chiamate | ticket 04 |
| Il test di concorrenza assumeva 6 chiamate all'enricher | Aggiornato a 3; l'isolamento per-run resta verificato dal test dedicato e dal completamento di entrambe le run | ticket 04 |
| `build-isolated.sh` usava `$@` della funzione di fallback | Array `CMD` catturato prima; fallback verificato con exit 0 | ticket 01 |
| `media.db` (0 B) e `pipelinegen.db.sqlite` (16 KB, fermo al 18/11) orfani | Quarantena in `/tmp/velox-audit-orphans-20261207/` e rimozione dal repo | ticket 11 |
| La voce italiana è `fr-FR-RemyMultilingualNeural` | WONTFIX: decisione dell'operatore (suona meglio della voce italiana), voce invariata | ticket 09 |

## Come si chiude un ticket

1. Il fix è nel codice committato, non solo nel working tree (il ticket 02 è
   il caso residuo: file modificati e non committati).
2. Il ticket riporta lo SHA del commit e il comando che lo verifica.
3. La stessa chiusura è riportata qui e, se esiste, sulla issue GitHub.
4. Se il fix richiede un deploy, il ticket resta `APERTO` finché lo SHA
   distribuito non è registrato.
