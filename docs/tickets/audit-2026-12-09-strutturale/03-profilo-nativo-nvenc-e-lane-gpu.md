# 03 — Profilo nativo NVENC e lane GPU: certificare, non indovinare

**Data:** 2026-12-09
**Priorità:** P0 (secondo costo misurato dopo i fallimenti: `+15,7 s` di x264 per clip)
**Copre:** B3 (encoding single-session e fast-path), B4 (benchmark 2/3 lane)
**Repository coinvolte:** `RenderingGen` (`canonical_encode.go`),
`Chronon3d` (lane GPU/daemon), `refactored` (contratto di assemblaggio),
worker 57 (`VeloxEditiingg`).
**Stato:** la misura live non è eseguibile in questo workspace: qui c'è il
protocollo, non un risultato.

---

## 1. Dato misurato (dal job v2, 2026-12-09)

| Voce | Valore |
|---|---|
| render per clip (46 s di footage) | 48,6 s ≈ 22,7 fps |
| canonicalizzazione post-render | **15,7 s** per clip |
| `native_avcc_sha256` | `[]` (nessun profilo nativo accettato) |
| GPU | 19% util, 2,4 / 16 GB VRAM, 43 / 140 W |
| `lane_wait_ms` per clip | 48.459 ms ≈ tempo di render |

Due letture sbagliate da evitare:

1. **`render_concurrency` non è la leva.** Il collo di bottiglia è la lane GPU
   (`gpu_lanes=1`, `CHRONON_RENDER_JOB_SLOTS=1`), non il numero di richieste
   accettate dal Producer.
2. **`-max_alloc`/`-threads` non sono la leva.** Con la GPU al 19% il limite è
   la serializzazione, non la CPU.

---

## 2. B3 — Percorso nativo: cosa deve essere vero

`RenderingGen/canonical_encode.go` ha già tre esiti:

| Esito | Quando | Costo |
|---|---|---|
| output renderer nativo | receipt valido, profilo certificato | 0 |
| remux packet-copy | stream compatibili | ~0 |
| libx264 | incompatibilità | ~13,6 s / 720 frame |

Il terzo percorso non va eliminato: è il fallback. L'obiettivo è **spostare la
maggioranza degli asset sul primo**, senza rompere il packet-copy del worker.

### 2.1 Perché non basta aggiungere l'hash NVENC alla allowlist

Due H.264 con la stessa risoluzione e fps possono avere SPS/PPS diversi (diverso
profilo/level, `avcC` diverso). Il worker assembla con packet-copy: se i segmenti
non condividono il `avcC`, l'output non è valido e il job muore a metà.

Quindi la certificazione deve essere **un'unica specifica condivisa** da:

```text
PipelineGen (contratto payload/assembly)
      ↓
RenderingGen (encode/canonicalize)
      ↓
Chronon3d (output grezzo)
      ↓
worker 57 (packet-copy + mux)
```

### 2.2 Profilo canonico nativo — specifica minima

```yaml
profile_id: nvenc_h264_fixed_gop_v1
codec: h264
profile: high
level: 4.2                 # >= risoluzione/fps richiesti, non "auto"
pix_fmt: yuv420p
gop:
  mode: fixed
  frames: 48               # multiplo del GOP usato dal compilatore
  closed: true
  idr: true                # keyframe all'inizio di ogni segmento
fps: 30000/1001 | 25 | 24  # fps frazionari ammessi, sempre dichiarati
bframes: 0                 # packet-copy: niente B-frame su taglio
sps_pps: identical-per-output
color: bt709 / tv range
```

Regola operativa: **nessuna ricodifica CPU automatica** per nascondere un piano
incompatibile. Se un asset non rientra nel profilo, si normalizza **una volta
all'ingestione**, non una volta per video.

### 2.3 Procedura

1. Congelare la specifica in un file condiviso (versionato in PipelineGen sotto
   `docs/operations/canonical-video-profile.md`, già esistente: va esteso con la
   sezione `nvenc_h264_fixed_gop_v1`).
2. In `RenderingGen`, abilitare il probe `avcC` **solo** per il profilo
   dichiarato; se il probe non è stabile su 12 render consecutivi, resta il
   percorso x264 (fail-closed, nessuna allowlist "sperimentale").
3. Nel worker, rifiutare un segmento il cui `avcC` non coincide con quello
   dichiarato dal piano, **prima** dell'assemblaggio, con errore che nomina
   clip e `avcC`.
4. Test cross-repo (golden): lo stesso set di 5 clip deve produrre, nei quattro
   componenti, la stessa decisione `copy | encode`. Un golden per componente
   che diverge è un rilascio che non parte.

Criterio di accettazione B3: un job reale con `encode=0` e **tutti** i segmenti
in packet-copy, con `sha256` dell'output stabile fra due run. Il pacchetto
`perf-garlasco-longform-20261209/02-AVCC-RICERTIFICATION-PACKAGE.md` contiene
già la bozza; va applicato e chiuso con la prova end-to-end sul Master.

---

## 3. B4 — Benchmark lane GPU: matrice, non tuning

Configurazione misurata: RTX A4000, 16 GB, 19% util, 2,4 GB VRAM. Questo
**autorizza un esperimento**, non dimostra che 3 lane siano più veloci.

### 3.1 Matrice

| Test | GPU lanes | Chronon slots | Concorrenza Producer | Scopo |
|---|---|---|---|---|
| A | 1 | 1 | 1 | baseline riproducibile |
| B | 2 | 2 | 4 | primo tuning (già osservato: lane_wait 0,1 ms, GPU 46%) |
| C | 3 | 3 | 6 | saturazione utile? |
| D | 4 | 4 | 8 | stress: trovare il ginocchio |

Per ogni cella: **stesso batch, stessi asset, stessi effetti, stesso profilo**,
minimo 3 ripetizioni, cache fredda e calda separate.

### 3.2 Cosa misurare (e cosa no)

| Metrica | Perché |
|---|---|
| throughput aggregato (clip/min) | è l'unico numero che conta |
| `render_ms` p50 e p95 | la coda peggiora prima della media |
| `lane_wait_ms` p50/p95 | se cresce, le lane sono troppe |
| VRAM massima | OOM è un fallimento, non un numero |
| CPU totale (render + x264 + TTS + embedding) | la GPU può essere affamata |
| failure rate | una lane in più che produce errori non è un guadagno |

Non misurare: FPS istantanei, util% come metrica di successo, tempo di un
singolo clip.

### 3.3 Procedura

```bash
# 1) baseline: una lane, cache fredda
scripts/systemd/pipelinegenctl restart
nvidia-smi --query-gpu=utilization.gpu,memory.used --format=csv -l 2 \
  > /tmp/gpu-A.csv &
# submit di un batch identico per ogni cella
refactored/scripts/submit-and-poll.sh <payload-batch>.json <project> bench-A
# 2) B: gpu_lanes=2, CHRONON_RENDER_JOB_SLOTS=2, concurrency=4
# 3) C: 3/3/6   4) D: 4/4/8
# 5) estrarre i numeri dal DB, non dai log a occhio
sqlite3 -readonly data/observability/api_requests.db.sqlite \
 "select strategy, count(*), avg(duration_ms), max(duration_ms)
  from run_operation_observations
  where operation='render' and created_at > '<inizio batch>'
  group by strategy;"
```

### 3.4 Soglia di adozione

Una configurazione si adotta solo se **tutte** sono vere:

- throughput ≥ +25% rispetto alla precedente;
- p95 `render_ms` non peggiora oltre il 20%;
- VRAM massima < 80% (12,8 GB);
- failure rate invariato o migliore;
- nessun OOM, nessun restart del daemon, stesso PID per tutta la sessione.

Altrimenti si torna alla cella precedente. Il default resta 2 lane finché C non
dimostra il contrario su tre ripetizioni.

---

## 4. Criteri di accettazione

- [ ] Specifica `nvenc_h264_fixed_gop_v1` scritta in
      `docs/operations/canonical-video-profile.md` e citata da RenderingGen.
- [ ] Golden cross-repo: 5 clip, stessa decisione `copy|encode` nei 4 componenti.
- [ ] Job reale con `encode=0` e 100% segmenti in packet-copy.
- [ ] Matrice A/B/C/D eseguita con 3 ripetizioni e numeri allegati.
- [ ] Configurazione adottata solo se rispetta le cinque soglie sopra.
- [ ] Rollback documentato (una variabile per lane e una per slot).

## 5. Rischi

- **Lane troppo alte**: il p50 di attesa misurato il 2026-12-09 era 9,1 s contro
  4,8 s di render: aggiungere lane senza misura peggiora la latenza percepita.
- **Profilo nativo senza golden**: due componenti che accettano combinazioni
  diverse producono output non assemblabile scoperto tardi.
- **Ricodifica "temporanea"**: se il fallback x264 resta attivo per gli asset
  editoriali, il guadagno non arriva dove serve. Va misurato per classe di
  asset, non in aggregato.
