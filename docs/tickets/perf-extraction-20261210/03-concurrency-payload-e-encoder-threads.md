# 03 — Concurrency dei payload e `encoder_threads` in `CutAndNormalize`

**Data:** 2026-12-10
**Priorità:** **P0** — zero cambi di contratto bitstream, sblocca subito le 6
corsie già configurate
**Area:** `ops/jobs/sauce_walka_federal_case_20261210/build_payload.py`,
`internal/platform/media/rustexec/video_processor.go`,
`internal/platform/config/video.go`, `config.yaml`
**Stato:** APERTO

---

## 1. Il problema

Il servizio è configurato per 6 estrazioni concorrenti:

```text
systemctl show pipelinegen -p Environment
  VELOX_CONCURRENT_VIDEO_EXTRACTS=6
```

Ma il payload del run Sauce dichiara `"concurrency": 3`
(`ops/jobs/sauce_walka_federal_case_20261210/build_payload.py:115`). In
`fanOutConcurrency` la richiesta **può solo restringere**, mai allargare:

```go
limit := s.maxConcurrentVideos
if req != nil && req.Concurrency > 0 && req.Concurrency < limit {
    limit = req.Concurrency
}
```

Quindi si pagano 6 corsie e se ne usano 3. OTF e gli altri payload hanno lo
stesso pattern (la speed-wave 05 lo ha già rimosso da 26 payload, ma questo è
stato creato dopo).

Il secondo problema è l'oversubscription x264. `Cut` passa
`EncoderThreads` al Rust (`video_processor_cut.go:56-62`), ma
`CutAndNormalize` **non lo passa** (`video_processor.go:248-275`): il campo
`request.EncoderThreads` resta 0, quindi FFmpeg usa il suo default (circa
1,5× i core per processo). Con 5–6 encode concorrenti su 24 vCPU questo
significa decine di thread in contesa.

## 2. Evidenza verificata

| Fatto | File / riga |
|---|---|
| Il servizio legge `VELOX_CONCURRENT_VIDEO_EXTRACTS` (default 5) | `internal/platform/config/types.go:16-17` |
| Il live è a 6 | `systemctl show pipelinegen` |
| Il payload pinna 3 | `build_payload.py:115` |
| La richiesta restringe ma non allarga | `extraction_fanout.go:157-172` |
| `CutAndNormalize` non passa `EncoderThreads` | `video_processor.go:248-275` |
| `Cut` lo passa | `video_processor_cut.go:56-62` |
| Il Rust emette `-threads` solo per encoder software | `encoder.rs`, blocco `policy.threads` |
| `config.yaml` non ha `encoder_threads` né `max_parallel_cuts` sotto `video:` | `config.yaml` sezione `video` |
| I default sono `encoder_threads: 0`, `max_parallel_cuts: 3` | `internal/platform/config/video.go:145-158` |

## 3. Soluzione

### Passo 1 — Togliere il pin dal payload

In `ops/jobs/sauce_walka_federal_case_20261210/build_payload.py` eliminare la
riga:

```python
"concurrency": 3,
```

Non sostituirla con 6: un payload che non dichiara `concurrency` eredita il
cap del servizio, e la prossima taratura non richiede di toccare N file. Se si
vuole essere espliciti per riproducibilità, usare 6 **solo** dopo aver
verificato il cap live.

Poi rigenerare i JSON:

```bash
cd refactored
python3 ops/jobs/sauce_walka_federal_case_20261210/build_payload.py
grep -R '"concurrency"' ops/jobs/sauce_walka_federal_case_20261210/*.json
```

Nessun output atteso (o `"concurrency": 6` se si sceglie l'esplicito).
Controllare anche gli altri template riusabili:

```bash
grep -R -l '"concurrency": 3' ops/jobs/*/build_payload.py ops/jobs/*/*.generate.json
```

Non toccare gli artefatti storici delle run già eseguite.

### Passo 2 — Passare `encoder_threads` anche in `CutAndNormalize`

In `video_processor.go`, nel `request{...}` di `CutAndNormalize`, aggiungere:

```go
EncoderThreads: uint32(p.encoderThreads),
```

accanto a `Codec`, `Preset`, `CRF`. Il campo esiste già in `protocol.go:83`
(`json:"encoder_threads,omitempty"`) e il Rust lo legge in
`config.rs`/`encoder.rs`. Il default 0 continua a omettere il campo, quindi
nulla cambia finché non si configura.

Aggiungere un test in `protocol_test.go` che chiama `CutAndNormalize` con
`encoderThreads=4` e verifica `encoder_threads: 4` nel payload; e un test che
con 0 verifica l'assenza del campo.

### Passo 3 — Configurare il budget

In `config.yaml` (e `config.example.yaml`) sotto `video:`:

```yaml
  # Budget thread per encode. 6 corsie × 4 thread = 24 vCPU; senza questo
  # x264 usa ~1,5× i core per processo e con 6 encode va in oversubscription.
  # 0 mantiene il default FFmpeg (bit-reproducibility storica).
  encoder_threads: 4
```

**Attenzione al significato di "bit-reproducibility":** `-threads` non cambia
SPS/PPS (quindi l'`avcC` canonico resta `7201ce80…`), ma può cambiare le
decisioni di rate control e quindi i byte del clip. Il contratto di
assemblaggio è l'`avcC`, non lo SHA-256 del file; le cache useranno un hash
diverso e i clip precedenti non saranno riusati. È accettabile, ma va misurato:
se `verifyCanonicalVideoOutput` fallisce, tornare a 0 e chiudere il ticket
come WONTFIX.

Non alzare `max_parallel_cuts` nello stesso cambio. Oggi vale 3 per sorgente,
con `max_concurrent_stock_cuts: 3`: al massimo 9 FFmpeg insieme. Portarlo a 6
per sorgente darebbe 18 processi; se serve più throughput, alzare prima
`max_concurrent_stock_cuts` e ridurre `encoder_threads` a 2, misurando.

### Passo 4 — Misurare

Prima/dopo su un run da 28 clip con cache fredda:

```bash
# durante il run
nvidia-smi --query-gpu=utilization.gpu,memory.used --format=csv -l 5
pidstat -u -p $(pgrep -f 'pipelinegen.*worker') 5
```

Raccogliere dai log/receipt:

- larghezza effettiva del fan-out (`concurrency` nel payload di risposta o
  `lane_wait` per clip);
- `ffmpeg_encode_ms` per clip;
- CPU media e picco;
- `avcC` di ogni clip (deve restare `7201ce80…`).

## 4. Test

1. `go test ./internal/platform/media/rustexec/ -run 'Test.*CutAndNormalize.*EncoderThreads|TestProtocol.*'`.
2. `go test ./internal/capabilities/youtube/usecase/ -run 'TestFanOutConcurrency'`
   — la richiesta a 3 deve ancora restringere; senza `concurrency` deve usare 6.
3. `go test ./internal/capabilities/scripts/payloadcheck/...` — il lint non
   deve segnalare il payload senza pin.
4. Rust: `cargo test` in `BrainRust/pipelinegen-muscles` (il test
   `encoder_threads_are_emitted_for_software_encoders_only` esiste già).

## 5. Criteri di accettazione

- [ ] Il payload Sauce non contiene `concurrency` (o contiene 6) e il run
      mostra 6 lane attive.
- [ ] `CutAndNormalize` invia `encoder_threads=4`; il log/receipt Rust mostra
      `-threads 4`.
- [ ] Su 28 clip, il tempo di estrazione scende nella forbice misurata
      (~5 m 30 s cold, ~3 m warm) senza `lane_wait` anomalo.
- [ ] Nessun clip con `CANONICAL_VIDEO_EXTRADATA_MISMATCH`; `avcC` resta
      `7201ce80a2b2b32a…`.
- [ ] CPU media < 90% e nessun `OOM`/timeout; se il carico satura, ridurre a
      3 thread o a 5 corsie e annotare la misura.

## 6. Rollback

- Payload: rimettere `"concurrency": 3` (solo il file, nessun rebuild).
- Thread: `encoder_threads: 0` in `config.yaml` + restart; il campo viene
  omesso e si torna al default FFmpeg.

## 7. Rischi

- **Contesa con NVENC.** Se il ticket 05 attiva NVENC, il budget thread
  riguarda solo la lane libx264; NVENC ignora `-threads` (`encoder.rs` lo
  omette per gli encoder hardware). Non contare i 4 thread per i clip NVENC.
- **Cache.** Il cambio di thread invalida i byte dei clip stock; la prima run
  dopo il deploy è a cache fredda. Non confrontare i tempi con una run calda.
- **Determinismo del testo.** La concorrenza schedula l'ordine di
  completamento: se un test di script generation mostra testo diverso a
  parità di seed, il problema è nell'uso condiviso dello stato, non in questo
  ticket; va bloccato prima di alzare la larghezza.
