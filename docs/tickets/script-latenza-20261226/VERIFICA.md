# Verifica riproducibile · 26 dicembre 2026

[Registro SL](00-INDEX.md) · PipelineGen a093b2156 con modifiche locali preesistenti, RenderingGen 7a6fec0. La revisione del checkout non certifica quella dei binari storici. Tutti gli orari sono UTC.

## Ripartizione dei 25 FAILED

| Evidenza primaria | Numero | Ticket |
|---|---:|---|
| Stallo a zero frame | 8 | SL-01, 02 |
| IPC prepared | 3 | SL-03 |
| Finalizzazione, recuperati dagli eventi | 2 | SL-08, 09 |
| Durata visiva non certificata | 4 | SL-10 |
| Finestra eccessiva in fase testo | 1 | SL-11 |
| Testo corto | 2 | SL-12 |
| Piano audio cambiato | 1 | SL-13 |
| Ricevuta, encoder, TTL, bridge, spool | 5 | SL-14…18, uno ciascuno |

Il campione va dal 23/12 21:37:18 al 26/12 00:29:12. Più righe condividono il secondo al limite inferiore. Il criterio rowid crescente riproduce il campione fornito. Ordinando per id decrescente a parità di secondo il totale FAILED diventa 380,21 minuti.

| Stato | Job | Durate a zero | Somma duration_ms in minuti | Minuti da avvio a terminale |
|---|---:|---:|---:|---:|
| SUCCEEDED | 54 | 0 | 921,30 | 921,32 |
| FAILED | 25 | 0 | 380,51 | 380,51 |
| CANCELLED | 21 | 15 | 113,71 | 444,33 |

**Riconciliazione 2026-12-26 (controllo della wave appena aperta).** La tabella riproducibile dice **380,51 min = 6,34 h** per i FAILED e **444,33 min = 7,41 h** da avvio a terminale per i CANCELLED. Le cifre «8,24 ore» e «13,75 ore» citate nel testo originario non corrispondono a nessuna colonna di questa tabella (8,24 h = 494 min; 13,75 h = 825 min) e vanno trattate come ipotesi di benchmark, non come misure. Inoltre la ripartizione per evidenza somma **26** incidenti (8+3+2+4+1+2+1+5) contro i **25 FAILED** del campione: una riga è sovrapposta o duplicata e va identificata prima di usare i conteggi per priorizzare. Nessuna delle due durate quantifica ore GPU recuperabili.

### Verifica incrociata con le wave già aperte

| Ticket SL | Sovrapposizione | Stato del lavoro esistente |
|---|---|---|
| SL-01, SL-02 | [PA §5](../perf-audit-20261226/AUDIT-20261226-soluzioni-strutturali.md#5-p0--render-in-stallo-phase-telemetry-breaker-e-reuse) | In `refactored/` esiste `internal/capabilities/localization/adapters/render_breaker.go` (breaker lato producer). Il rinnovo lease/heartbeat è invece in `RenderingGen/`: non coperto. |
| SL-03 | PA §5 | Il breaker va verificato con `Allow/Record/Reset`; la quarantena dei socket IPC non è ancora implementata. |
| SL-04 | [PA §2](../perf-audit-20261226/AUDIT-20261226-soluzioni-strutturali.md#2-p0--budget-cpu--media-globale), [VS-07](../perf-generation-speed-20261222/VS-07-benchmark-lane-gpu.md) | Budget media globale aggiunto in `refactored/`; `requested/effective/observed lanes` non ancora misurati. Nessun aumento automatico a 6 lane. |
| SL-07 | [PA §4](../perf-audit-20261226/AUDIT-20261226-soluzioni-strutturali.md#4-p0--code-separate-misurare-e-governare-lattesa) | `job_inspect.py --queue-ages` e le metriche budget già presenti; manca `elapsed` distinto da `duration_ms`. |
| SL-08, SL-09, SL-16, SL-17, SL-18 | [LF](../lean-audit-20261224/00-INDEX.md), [PA §10](../perf-audit-20261226/AUDIT-20261226-soluzioni-strutturali.md#10-p1--finalizzazione-locale-e-consegna-asincrona) | `finalization.mode=auto`, `reason_code` e LF-01 chiusi; i cinque guasti di pubblicazione restano aperti. SL-18 richiede il servizio remoto proprietario dello spool. |
| SL-10, SL-11, SL-12, SL-13, SL-14, SL-15 | [TP](../tempo-pipeline-20261223/00-INDEX.md), [QT](../qualita-testi-20261226/00-INDEX.md), [QS](../qualita-scene-20261226/00-INDEX.md) | Validatori e gate già presenti in `refactored/`; le modifiche proposte sono rafforzamenti mirati, non riscritture. |
| SL-19, SL-20, SL-21 | [RP-01](../perf-render-20261224/RP-01-render-localizzato-cpu-nvenc-concurrency.md), [PA §12](../perf-audit-20261226/AUDIT-20261226-soluzioni-strutturali.md#12-p2--render-unico-per-episodio-e-chronon3d) | Sono benchmark/ottimizzazioni: da eseguire solo dopo SL-01/02 e su base stabile, come già stabilito per NVENC e per il render unico. |

**Punti verificati nel working tree ispezionato:** esistono `validateLocalizedRenderSourceWindow` (`localized_render_request.go:427`), `certifyVisualSourceDurationsBeforeTTS` (`visual_coverage.go:170`), `ffmpegSupportsNVENC` (`local_clip_submitter.go:69`), `VerifyFinalJobRuntimeAssetAvailability` (`final_job_objectstore.go:400`), `finalizeDrivePublicationDeferrable` (`broker_finalize_deferred.go:43`) e il freeze sotto `localizedRenderMu` (`runner_phase_voiceover_metrics.go:179`). I file RenderingGen/queue citati da SL-01, 02, 03, 04, 06 esistono nei checkout affiancati. Le revisioni dei binari storici restano non certificate: i link a riga di codice valgono per il working tree, non per i job del 23–26/12.

## Journal del worker dalle 11:56 del 24 alle 11:56 del 26

658 osservazioni waiting_gpu, massimo 301186,2 ms. Su 60 osservazioni di almeno 180000 ms ci sono 60 ID distinti con almeno un 409. Totale 78 ID con conflitto. Il join è per job_id nella finestra, senza garanzia di stessa generazione o ordine temporale. Per gli altri 18 verificare revoche, riavvii e rinnovi singolarmente. I contatori di messaggi sono 577 progress push, 481 heartbeat, 55 complete, 55 rendered e 22 fail. Questa finestra differisce dal campione dei 100 parent.

### Riprodurre la sequenza di SL-01

Da refactored eseguire in sola lettura. Il secondo comando mostra i motivi dei due FAILED con errore vuoto. Conservare solo estratti redatti quando si allegano i risultati.

```bash
journalctl -u pipelinegen -u renderinggen-worker --since '2026-12-26 00:22 UTC' --until '2026-12-26 00:29 UTC' -o cat |
  grep -F '1748200c6e621537:ass:3313a5ac3c3d9838:retry-4' |
  grep -E 'claimed|prepared|waiting_gpu|stalled in frames|HTTP 409'
python3 - <<'PY'
import sqlite3
db = sqlite3.connect('file:data/jobs/jobs.db.sqlite?mode=ro', uri=True)
for row in db.execute("""SELECT job_id,substr(message,1,320) FROM job_events
WHERE type='job_failed' AND job_id IN
('job_1798204283541686443_37217ef2','job_1798140328074626633_559c5ae1')"""):
    print(*row)
PY
```

### Ricalcolare tempi e correlazioni

```bash
python3 - <<'PY'
import collections, json, re, sqlite3, subprocess
import sqlite3
c=sqlite3.connect('file:data/jobs/jobs.db.sqlite?mode=ro',uri=True)

rows=c.execute("""select status,duration_ms,error,
(julianday(coalesce(cancelled_at,completed_at))-julianday(started_at))*1440
from jobs where type='script.generate' and created_at<='2026-12-26T00:29:12Z'
order by created_at desc,rowid asc limit 100""").fetchall()
for status in sorted(set(r[0] for r in rows)):
    group=[r for r in rows if r[0]==status]
    print(status,len(group),sum(not r[1] for r in group),
          round(sum(r[1] or 0 for r in group)/60000,2),
          round(sum(r[3] or 0 for r in group),2))
for key in ['stalled in frames','remained prepared','WINDOW_EXCEEDS_CLIP',
            'SCRIPT_SCENE_TEXT_INVALID','FROZEN_PLAN_CHANGED','VISUAL_SOURCE_DURATION_UNVERIFIED']:
    hits=[r for r in rows if r[0]=='FAILED' and key in (r[2] or '')]
    print(key,len(hits),round(sum(r[1] for r in hits)/60000,2))
waits=[]
conflicts=collections.Counter()
ids=set()
p=subprocess.Popen(['journalctl','-u','renderinggen-worker','--since','2026-12-24 11:56:00 UTC',
                    '--until','2026-12-26 11:56:00 UTC','-o','cat','--no-pager'],stdout=subprocess.PIPE,text=True)
for line in p.stdout:
    try: event=json.loads(line)
    except ValueError: continue
    msg=event.get('msg','')
    match=re.search(r'job_state=waiting_gpu lane_wait_ms=([0-9.]+)',msg)
    if match: waits.append((float(match[1]),event.get('job_id')))
    if 'HTTP 409' in msg:
        conflicts[msg.split(':')[0]]+=1
        ids.add(event.get('job_id'))
assert p.wait()==0
print(conflicts,len(ids-{None}))
for sub in [waits,[w for w in waits if w[0]>=180000]]:
    print(len(sub),len(set(i for _,i in sub if i in ids)),max(sub,default=(0,))[0])
PY
```

## Esito dell’attuazione locale (2026-12-26)

| Esito | Conteggio | Dettaglio |
|---|---:|---|
| CHIUSO-CODICE | 15 | SL-01/02/03/04/06/07/08/09/10/11/12/13/14/15/17 + test verdi |
| PARZIALE | 6 | SL-05, 16, 18, 19, 20, 21 — residui di codice/contratto. SL-07 non è parziale: le quattro checkbox tecniche sono `[x]` e la chiusura è registrata nel ticket. |
| DA CERTIFICARE | 14 | Tutti i ticket CHIUSO-CODICE con prova live/benchmark ancora pending: vedi tabella `Da fare — piano residuo` in `00-INDEX.md`. |

Il file size ratchet di RenderingGen ha richiesto lo spostamento della logica di handoff lease in `cmd/renderinggen/gpu_lease_handoff.go`: `worker_pools.go` è tornato a 536 righe (baseline 540) e `go test ./...` è verde.

I residui non sono stati mascherati come successi: SL-05 (checkpoint budget), SL-07 (`duration_ms` su cancellation), SL-16 (TTL Master esplicito), SL-18 (proprietario spool remoto), SL-19/20/21 (benchmark e osservazione live) restano aperti sui rispettivi sistemi.


## Da fare — residue (aggiornamento)

Le sezioni **Da fare — residue** aggiunte ai 21 ticket elencano azioni, prerequisiti e prova di chiusura. La tabella riepilogativa è in `00-INDEX.md`. Le azioni non eseguite restano esplicite: certificazioni live, benchmark A/B, migration schema, contratti remoti e cablamento gate SL-14.


### Chiusure senza lancio di job (ultima wave)

- SL-13 e SL-14 chiusi: test mirati verdi, `go test ./... -count=1` verde al secondo run (il primo aveva un flake noto in `internal/platform/drive`, ripetuto 3 volte verde).
- `go test -race` mirato su DAG join, render fanout e ORCH07 verde; i race preesistenti in `adapters/processor/voiceover` restano fuori dallo scope di questi due ticket.


### Chiusura SL-07 (ultima wave)

- `Cancel` aggiorna `duration_ms` con lo stesso timestamp della transazione, senza toccare la semantica storica del tempo attivo.
- Test dedicati: 30 s di wall su job avviato, 0 su job mai avviato, dual-read con `Job.ElapsedMS()`.
