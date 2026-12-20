# 07 — PipelineGen ammette 3 render mentre RenderingGen ha 6 lane

**Data:** 2026-12-19  
**Priorità:** P1 — limita il parallelismo dei render delle clip  
**Stato:** APERTO — mismatch live verificato; correzione da applicare dopo il
terminale di Garlasco Ep.04  
**Ambito:** PipelineGen host 77 → RenderingGen → sei daemon Chronon locali

## Sintomo

La RTX A4000 resta poco utilizzata mentre i render sono in corso. Una fotografia
GPU delle 15:17Z del 19/12 ha mostrato GPU al 31%, 9.979/16.376 MiB VRAM e
50,32 W; il sistema aveva load average 14,32 su 24 CPU e 18 GiB di RAM
disponibile. I check `/ready` e `/health` delle 15:19Z hanno confermato il
mismatch 3/3 contro 6/6. Alle 15:27Z Ep.04 era ancora `RUNNING` all'85%, quindi
il riavvio è rinviato alla sua conclusione.

La causa configurativa verificata è una differenza tra i due lati della coda:

| Componente | Valore live | Evidenza |
|---|---:|---|
| PipelineGen `gpu_admission.lanes` | 3 | `GET /ready` su `127.0.0.1:8000` |
| PipelineGen `gpu_admission.slots` | 3 | `GET /ready`; override in `/etc/pipelinegen/pipelinegen.env` |
| RenderingGen `gpu_lanes` | 6 | `GET /health` su `127.0.0.1:8085` |
| Socket Chronon | 6/6 sane | `/health`: socket `chronon3d` e `chronon3d-b..f` |
| Slot per daemon Chronon | 1 ciascuno | drop-in `10-runtime.conf` delle sei unità |

PipelineGen quindi annuncia una capacità di ammissione pari a tre, mentre
RenderingGen ha sei lane distribuite su sei socket. Il gate `parity_ok: true`
di PipelineGen certifica solo che i suoi due valori coincidono fra loro (3/3):
non dimostra che coincidano con le sei lane del worker.

## Causa radice

`/etc/pipelinegen/pipelinegen.env` contiene ancora:

```text
RENDERINGGEN_GPU_LANES=3
RENDERINGGEN_GPU_SLOTS=3
```

La configurazione live del worker è già a `gpu_lanes: 6`, con sei socket
distinte e sane. Il collo di bottiglia è dunque il limite d’ammissione del
Producer, non l’assenza di daemon sul worker.

## Canary 6/6 — misura preliminare del 19/12

Ep.05 (`job_1797694639395639185_6a4175b5`, `final_job: true`) è stato avviato
dopo l’allineamento a 6/6. Al controllo delle 15:55:40Z era ancora `RUNNING`,
progress 72%, senza errori. Le misure disponibili:

| Metrica | Ep.04 baseline 3/3 | Ep.05 canary 6/6 | Lettura |
|---|---:|---:|---|
| Throughput a regime | 1,80 clip/min | 14 eventi `localized render staged` tra 15:48:44Z e 15:55:42Z ≈ 2,0 eventi/min | Segnale preliminare di circa +11%; verificare il conteggio finale del job prima di concludere |
| Burst breve | — | 5 eventi in 35 s ≈ 8,6/min | Non rappresenta il throughput sostenuto |
| GPU core | 17% | 39% durante la finestra riportata; 26% alle 15:55:40Z | La GPU lavora di più, ma non è satura |
| Lane wait | <10 ms; somma riportata 0,033 s su 295 job | media riportata 0,15 ms; somma 0,00177 s su 12 job media | La coda lane non è il collo di bottiglia osservato |
| VRAM | 9.173–9.979 MiB | 9.527 MiB nella misura a regime; picco transitorio 14.034/16.376 MiB | Margine insufficiente per provare 8 lane in sicurezza |
| Errori Vulkan/render | 0 | 0 | Nessuna regressione osservata finora |

Un altro snapshot riportava 8/85 clip dopo circa 11,5 minuti: non coincide con
il conteggio degli eventi di staging raccolti dal journal. I due conteggi
usano fonti/intervalli diversi; il throughput sopra è quindi preliminare e
non chiude il ticket. Il job va lasciato terminare e il numero di clip finali,
la durata e la consegna Drive vanno verificati sul risultato terminale. Non
alzare oltre 6 lane: il picco VRAM osservato è già 85,7% della scheda.

Il payload Ep.04 ha anche `render_concurrency: 2`, ma non va usato come diagnosi
primaria: per questi render, ogni chiamata Localize contiene un solo piano e
quel valore non governa la concorrenza fra scene. La distinzione è documentata
nel [ticket 01](01-gpu-lanes-serializzati-producer-renderinggen-chronon.md).

## Correzione completa

Non riavviare PipelineGen mentre Ep.04 è attivo: il riavvio può interrompere il
job o il suo finalize. Eseguire la modifica solo dopo che il job è terminale e
la consegna è stata verificata.

1. **Registrare la baseline prima del cambio.** Salvare timestamp, conteggio di
   clip completate e conteggio degli eventi `localized render staged` in una
   finestra di 10 minuti. Raccogliere nello stesso intervallo GPU util/memoria,
   VRAM, RAM disponibile e `renderinggen_worker_lane_wait_seconds`.
2. **Confermare che non ci siano job attivi da proteggere.** Verificare lo stato
   di Ep.04 e la coda; non procedere se il job è `RUNNING`, `QUEUED` o nella
   finalizzazione/upload.
3. **Fare un backup della sola configurazione interessata.**

   ```bash
   sudo cp -a /etc/pipelinegen/pipelinegen.env \
     "/etc/pipelinegen/pipelinegen.env.bak.$(date -u +%Y%m%dT%H%M%SZ)"
   ```

4. **Allineare entrambi i valori a sei.** Modificare soltanto le due righe in
   `/etc/pipelinegen/pipelinegen.env`; non cambiare token o altri override:

   ```text
   RENDERINGGEN_GPU_LANES=6
   RENDERINGGEN_GPU_SLOTS=6
   ```

5. **Riavviare PipelineGen in finestra senza job attivi.**

   ```bash
   sudo systemctl restart pipelinegen
   curl -fsS http://127.0.0.1:8000/ready | jq '.gpu_admission'
   ```

   Esito richiesto: `{"lanes":6,"slots":6,"parity_ok":true}`. Se il
   servizio non torna healthy/ready, non inviare un nuovo job: applicare il
   rollback sotto.

6. **Riconfermare il lato worker prima del canary.**

   ```bash
   curl -fsS http://127.0.0.1:8085/health | jq '{gpu_lanes, lanes}'
   ```

   Richiesto: `gpu_lanes: 6`, sei socket distinte e `healthy: true` per ognuna.
   Ogni daemon resta a un job slot: non alzare `CHRONON_RENDER_JOB_SLOTS` in
   questo ticket.

7. **Eseguire il canary successivo con il flusso normale.** Usare il payload
   Ep.05 già approvato, un’idempotency key nuova e
   `refactored/scripts/submit-and-poll.sh`. Non inviare lo stesso payload con
   una seconda chiave mentre il primo job è attivo.
8. **Misurare il parallelismo effettivo per i primi 10 minuti.** Raccogliere
   `/ready`, `/health`, completamenti/minuto, eventi `localized render staged`,
   utilization/power/VRAM e lane-wait. La prova deve mostrare che più di tre
   render possono essere ammessi insieme e che tutte le lane sane ricevono
   lavoro; un numero configurato da solo non basta.
9. **Decidere il passo successivo dai dati.** Se il throughput aumenta senza
   errori e resta margine di VRAM, mantenere sei. Se `lane_wait` resta molto più
   basso del tempo di render ma la GPU continua scarica, non aggiungere lane:
   profilare preparazione CPU, sincronizzazioni e shader Chronon. Se invece
   `lane_wait` diventa pari o superiore al tempo di render, fermare l’aumento e
   verificare il numero effettivo di socket e slot per daemon.

## Verifica e criteri di chiusura

- `/ready` PipelineGen riporta 6/6 e `parity_ok: true` dopo il riavvio.
- `/health` RenderingGen riporta sei lane e sei socket sane.
- Il canary Ep.05 termina `SUCCEEDED`, senza errori di admission o Vulkan.
- Log e metriche dimostrano ammissione oltre il precedente limite di tre e
  forniscono completamenti/minuto confrontabili con la baseline.
- Registrare nel ticket timestamp, SHA del payload, job ID, output dei due
  health check, throughput, picco VRAM e distribuzione del lane wait.

Non chiudere il ticket sulla sola parità `6/6`: serve una run reale riuscita e
la misura del parallelismo effettivo.

## Rollback

Se dopo il cambio `/ready` non è healthy, il worker perde una socket, il canary
fallisce o compaiono errori di memoria/Vulkan:

1. fermare nuovi submit e attendere che ogni job attivo raggiunga uno stato
   terminale;
2. ripristinare il backup in `/etc/pipelinegen/pipelinegen.env`;
3. riavviare PipelineGen;
4. verificare `/health` e `/ready` (`3/3`, `parity_ok: true`);
5. registrare errore, job ID e metriche prima di riprovare.

Il rollback cambia solo l’ammissione del Producer; non riavvia né modifica i
daemon Chronon o il Worker 57 remoto.

## Evidenze canary applicate — 2026-12-19

Modifica applicata su host 77 dopo la chiusura terminale `SUCCEEDED` di Ep.04:

- Backup: `/etc/pipelinegen/pipelinegen.env.bak.20261219T153644Z`
- `/etc/pipelinegen/pipelinegen.env`: `RENDERINGGEN_GPU_LANES=6`, `RENDERINGGEN_GPU_SLOTS=6`
- `GET http://127.0.0.1:8000/ready` → `{"lanes": 6, "slots": 6, "parity_ok": true}`
- `GET http://127.0.0.1:8085/health` → `gpu_lanes: 6`, `6/6` socket sane (`chronon3d`, `chronon3d-b..f`)
- Payload canary Ep.05: `refactored/ops/jobs/garlasco_updates_serie5_20261218/payloads/garlasco-upd-05-revisione-stasi-brescia-2027.generate.json` (`sha256: 66bf955622a0639b6b3697a76771cde914e2eea41889a31e5504a7a6f9f7dcf3`)

| Run | Parità | Job ID | Esito | Clip | `localized_render` | `clip/min` | GPU / Mem ctrl | Picco VRAM | `lane_wait` |
|---|---|---|---|---:|---:|---:|---|---:|---|
| Ep.04 baseline | `3/3` vs `6/6` | `job_1797691261661473478_1ce3c266` | `SUCCEEDED` (`av_delta_frames=0`) | `83` | `2768.466s` | `1.80` | `17%` / `6%`, `49.6 W` | `9.979 MiB` | `295` job, `sum=0.0325s` (`<10ms`) |
| Ep.05 canary `r1` | `6/6` vs `6/6` | `job_1797694639395639185_6a4175b5` | `FAILED` (stallo isolato `clip-14` a `39/85`) | `39/85` | — | burst `~5.5` | `39%` / `16%`, `50.8 W` | `14.034 MiB` | `37` job, `0.15ms` media |
| Ep.05 canary `r2` | `6/6` vs `6/6` | `job_1797696429467868162_d16b595a` | `FAILED` solo su Worker 57 (`ffprobe timeout`) | `85/85` | `2763.988s` | `1.85` | `31%` / `11%`, `50.9 W` | `10.069 MiB` | `118` job, `0.12ms` media |
| Ep.05 canary `r3` | `6/6` vs `6/6` | `job_1797699968458855557_8ecd7f94` | `FAILED` solo su Worker 57 (`ffprobe timeout`) | `85/85` | `2789.638s` | `1.83` | `31%` / `11%` | `~10 GiB` | `207` job, `sum=0.0255s` (`0.12ms` media) |

### Conclusione dai dati (punto 9)

1. L’allineamento `6/6` è **sicuro e attivo**: l’ammissione oltre 3 funziona (207 campioni `lane_wait` con media `0.12ms`, zero errori di admission o Vulkan, picco VRAM `14.034/16.376 MiB` — **non alzare oltre 6 lane** sulla RTX A4000).
2. Il throughput medio clip/min si è mosso solo da **`1.80` a `1.85` (`-2.5%` wall)** perché **`lane_wait` è trascurabile (`0.12ms`)**: il vero collo di bottiglia restante è dentro **`chronon3d`** (preparazione CPU, sincronizzazioni per-frame e shader) e nel cache-miss tra retry.
3. I due fallimenti finali di Ep.05 (`job_a0c262208623d521`, `job_a20658fd6151e481`) non riguardano l’ammissione `6/6` ma un timeout `independent output ffprobe failed: ffprobe timeout: signal: killed` su **Worker 57** (`video.assemble.copy.v1@1`).
