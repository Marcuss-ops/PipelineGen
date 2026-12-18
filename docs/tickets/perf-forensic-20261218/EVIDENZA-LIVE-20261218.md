# Evidenza live di `job-timings` — 2026-12-18

Eseguito in sola lettura contro i database locali correnti tramite `scripts/with-velox-auth`:

```bash
./bin/admin job-timings --last 5 --format text
```

Aggregato degli ultimi cinque job:

| Misura | Risultato |
| --- | ---: |
| Durata wall mediana | 380,45 s |
| Durata wall p95 (campione di 5) | 2.348,73 s |
| `rust_mix` mediana (3 job) | 118,82 s |
| `edge_tts` mediana (3 job) | 179,77 s |
| `script_gemma` | non misurata |
| `upload` / `render_enqueue` | 0 job misurati |
| Critical path mediana (4 job) | 288 ms; p95 32,11 s |

La distribuzione mostra che la telemetria disponibile non attribuisce ancora tutte le fasi: `script_gemma`, upload e render enqueue risultano non misurati. Il campione è piccolo, non contiene un confronto baseline/canary e non dimostra un miglioramento causale; non supporta quindi una promessa di accelerazione né la chiusura di #145. Non sono stati salvati ID job o payload.

## Materializzazioni sottotitoli (#143)

Query read-only sul database job, finestra 2026-12-13 00:00–2026-12-19 00:00 UTC, `type=asset.text.materialize`. La lingua sorgente è in `items[].source_language`; leggerla soltanto dal payload root classifica erroneamente i batch come sorgente vuota. Le coppie qui sotto sono deduplicate per job prima di sommare `duration_ms` (un job con più item non viene contato più volte nella stessa coppia).

| Coppia sorgente→target | Job riusciti | Runtime attribuito ai job |
| --- | ---: | ---: |
| it→en | 837 | 8,02 h |
| en→it | 139 | 3,55 h |

Questi sono runtime dei job associati alle coppie, non risparmio dimostrato: il payload non registra se EN è stato richiesto da un consumer o accodato eager. Quindi 8,02 h sono il limite osservato del runtime it→en nella finestra, non ore certamente evitabili. La query precedente basata sul campo top-level era errata e i suoi conteggi vuoto→en / it→en vanno scartati. Il conteggio può variare tra letture live perché la finestra contiene job attivi e il database continua a ricevere scritture.

La configurazione versionata in `config.yaml` limita la materializzazione post-commit a `[it]`; l'override effettivo del servizio live e l'uso di EN da parte dei consumer non sono stati certificati in questa misura. Per chiudere #143 servono il motivo di enqueue nei nuovi eventi, una lettura p95 della prima richiesta on-demand, e una canary che dimostri assenza di regressioni ai consumer EN.

## Disco e WAL (#136)

Misura filesystem in sola lettura sul checkout/runtime attivo: una sola root ext4 da 319 GB, 234 GB occupati (77%), 72 GB disponibili; inode 9% usati. `data/` occupa 27 GB. File SQLite osservati: `jobs.db.sqlite-wal` 0 B, `media.db.sqlite-wal` 1,15 MB, `api_requests.db.sqlite-wal` 94.792 B, `cache.db.sqlite-wal` 0 B. Il dato storico del 98% e WAL da gigabyte non corrisponde a questa lettura. Non è stato eseguito checkpoint, VACUUM, retention o cleanup; questa fotografia non sostituisce admission control, retention test e monitoraggio 72 ore.
