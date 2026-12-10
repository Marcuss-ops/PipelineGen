# 10 — Probe 20 clip: 3m31s contro il target di 2m, fanout CPU-bound

**Data:** 2026-12-10
**Priorità:** P1 — test di accettazione 3 non chiuso
**Area:** `youtube.segment_fanout`, `CutAndNormalize`, `encoder_threads`,
concorrenza 6
**Stato:** **APERTO** — 20/20 corrette, wall time fuori target

---

## 1. Evidenza

Job: `job_1796902408449722098_ec73c990`
Payload: `/tmp/otf_probe_fast.json` (20 segmenti, `probe=true`,
`register=false`, `local_only=true`, `concurrency=6`).
Binario: `42fa109a…` (deploy 11:33:02).

| Metrica | Valore |
|---|---:|
| Esito | **20/20 SUCCEEDED** |
| Wall totale | **207,5 s (3m27s)** |
| Target | ≤ 120 s |
| `youtube.section_staging` | 250 ms |
| `youtube.segment_fanout` | **207.188 ms (99,85%)** |
| Somma `youtube.cut` | 1.002.399 ms |
| Concorrenza effettiva media | 1.002.399 / 207.188 ≈ **4,8** |
| `run_mode` | `warm`, `force_refresh=false` |
| Baseline precedente | 4m52s |

Il risultato è **1,41× più veloce** della baseline, ma non raggiunge il
target. Il run è avvenuto mentre il job `sauce-walka-rappers-react-r5/r6`
occupava CPU/GPU (voiceover, LLM, render): `uptime` ha mostrato load average
**21–22** su 24 core.

## 2. Causa probabile

`config.yaml` ha `encoder_threads: 4` e la concorrenza è 6:

```text
6 encode x 4 thread = 24 thread x264 + staging + altri job
```

Su 24 core il sistema è saturo; x264 non scala linearmente e la media di
concorrenza effettiva (4,8) è inferiore a 6. Il collo non è lo staging
(250 ms) né il post-delivery: è il fanout dei cut.

## 3. Procedura completa

### Passo 1 — Misura pulita

Attendere `running_count = 0` e rilanciare lo stesso payload:

```bash
cd refactored
./scripts/with-velox-auth bash -c '
  curl -sS "$VELOX_BASE_URL/api/jobs?status=RUNNING&limit=5" \
    -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" | jq .count
'
# quando 0: inviare /tmp/otf_probe_fast.json e leggere timing.wall_ms
```

Se il wall scende sotto 120 s, il test 3 è PASS e questo ticket si chiude
come "contesa esterna". Se resta > 120 s, proseguire.

### Passo 2 — Matrice di tuning

Provare in ordine, una variabile alla volta, con la stessa cache calda:

| Prova | `encoder_threads` | `concurrency` | Thread totali |
|---|---:|---:|---:|
| A (attuale) | 4 | 6 | 24 |
| B | 2 | 6 | 12 |
| C | 3 | 5 | 15 |
| D | 4 | 5 | 20 |

Per ogni prova misurare:

```bash
# timing del job
jq '.timing | {wall_ms, bottleneck_stage, critical_path}' /tmp/probe.json
# carico durante il run
uptime
```

Non cambiare `preset`, `crf` o `x264-params`: l'`avcC` canonico deve restare
`7201ce80…`. Il cambio di `encoder_threads` può cambiare il bitstream (frame
threading), quindi dopo ogni prova rieseguire il Test 6 su 20 clip.

### Passo 3 — Verificare il budget CPU

```bash
systemctl show pipelinegen.service -p CPUQuotaPerSecUSec -p AllowedCPUs
nproc
ps -eo pid,pcpu,cmd --sort=-pcpu | head -15
```

Se `CPUQuota` limita il processo, alzarlo è più efficace del tuning x264.
Se Chronon/Ollama occupano core, il probe va misurato in una finestra idle:
il target di 2 min non è confrontabile con un host saturo.

### Passo 4 — Se il fanout resta il collo

Profilare un singolo cut:

```bash
cd refactored
time bin/pipelinegen-muscles < /tmp/cut-request.json
```

Controllare `EncoderThreads` nel wire (`video_processor.go`) e il numero di
thread FFmpeg. Un cut 1080p24 da 60 s non dovrebbe costare ~50 s su un core
libero; se lo fa, il problema è nel filtro o nel decoder, non nella
concorrenza.

### Passo 5 — Criterio di chiusura

- [ ] 20/20 clip SUCCEEDED.
- [ ] `timing.wall_ms` ≤ 120.000 su host idle.
- [ ] `timing.bottleneck_stage` non è più `youtube.segment_fanout` al 99%.
- [ ] Test 6: 20/20 con `avcC` `7201ce80…`.
- [ ] Nessun errore FFmpeg/x264 nei log.

## 4. Rollback

`encoder_threads` e `concurrency` sono knob di configurazione: riportarli ai
valori attuali (4 e 6) e riavviare. Nessun cambiamento di contratto
bitstream, purché il Test 6 resti verde.

---

## 5. Seconda misura indipendente (2026-12-10 11:29:54–11:32:50)

Stesso payload (20 segmenti, `probe=true`, `register=false`,
`local_only=true`, nessuna `concurrency` nel payload → cap 6), su un binario
diverso e con un `script.generate` concorrente:

```text
job:      job_1796902194711612917_5960e784
binario:  7b73a8ff… (deploy 11:27:35)
staging:  9 blocchi sorgente in ~1 s (cache calda)
esito:    20/20 processed, 0 skipped, 0 failed
wall:     176,1 s  (lease_duration_ms=176069)
```

Il wall è **1,7× la baseline** (4m52s) ma resta **1,47× il target** di 120 s.
La misura conferma che la latenza non dipende dal binario: entrambi i
candidati contengono i fix e il tempo è dominato da
`youtube.segment_fanout`, non dallo staging. Le misure sono state prese a
carico condiviso (load average 21–22 su 24 core): la matrice di tuning del
passo 2 va eseguita in una finestra idle.
