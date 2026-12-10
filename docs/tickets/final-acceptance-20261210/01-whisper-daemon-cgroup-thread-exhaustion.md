# 01 — Daemon Whisper: esaurimento thread della cgroup (ffmpeg exit 245 / -22)

**Data:** 2026-12-10
**Priorità:** **P0** — ogni trascrizione falliva con errore tipizzato e il client
Go ricadeva sul bridge a freddo (14–24 s/clip)
**Area:** `scripts/systemd/velox-whisper-daemon.service`,
`scripts/tools/transcribe_detect_lang.py`, `scripts/services/whisper_daemon.py`
**Stato:** **CHIUSO** — corretto nel repo, distribuito e verificato

---

## 1. Sintomo

Dopo il passaggio a `openai/whisper-large-v3-turbo` il daemon era `active`,
il socket esisteva e la prima trascrizione riusciva (5,89 s, 815 caratteri,
11 cue). Le tre richieste successive fallivano **in 0,07–0,17 s** con:

```text
[whisper-daemon] transcription failed for .../yt_Q3FOSF662C0_42_105_...mp4:
  Command '['ffmpeg', '-y', '-hide_banner', '-loglevel', 'warning',
  '-i', '...mp4', '-vn', '-c:a', 'pcm_s16le', '-ar', '16000', '-ac', '1',
  '/tmp/whisper_5jvzx2ny.wav']' returned non-zero exit status 245.
```

Nel journal, sopra il traceback:

```text
[aost#0:0/pcm_s16le @ ...] Could not open encoder before EOF
[aost#0:0/pcm_s16le @ ...] Task finished with error code: -22 (Invalid argument)
[aost#0:0/pcm_s16le @ ...] Terminating thread with return code -22 (Invalid argument)
```

Il client Go tratta `{"error": ...}` come errore di trascrizione **tipizzato**
e non ritenta dal daemon: per quel clip si torna al bridge cold, quindi il
costo pieno che il daemon doveva eliminare.

## 2. Diagnosi (nell'ordine in cui è stata fatta)

1. **Il comando è corretto.** Eseguito a mano nella stessa directory:
   `ffmpeg ... -vn -c:a pcm_s16le ...` → `exit=0`, WAV da 2.016.676 byte.
2. **Non è `LD_LIBRARY_PATH`.** Rieseguito con l'intero environment del
   processo (`tr '\0' '\n' < /proc/$PID/environ`):
   `env LD_LIBRARY_PATH="$EV" ffmpeg ...` → `exit=0`.
3. **È la cgroup.** Il confronto decisivo:

```bash
systemctl show velox-whisper-daemon -p TasksCurrent -p TasksMax
# TasksCurrent=59
# TasksMax=64
ls /proc/$(systemctl show velox-whisper-daemon -p MainPID --value)/task | wc -l
# 59
cat /sys/fs/cgroup/system.slice/velox-whisper-daemon.service/pids.current
# 59
cat /sys/fs/cgroup/system.slice/velox-whisper-daemon.service/pids.max
# 64
```

Il processo caldo (`large-v3-turbo`, CUDA, CTranslate2, server) possiede già
**59 thread**. Restavano 5 slot: FFmpeg ne chiede alcuni in più (decoder,
filtri, encoder) e `pthread_create` fallisce con `EAGAIN`; FFmpeg riporta
`-22` e termina con 245.

**Perché la prima chiamata riusciva:** al primo avvio il processo non aveva
ancora creato tutti i thread del runtime CUDA; dopo il warm-up la cgroup era
saturo. Non è un comportamento casuale: è una soglia.

## 3. Causa

`TasksMax=64` era stato introdotto nell'hardening del ticket
`perf-extraction-20261210/01` per limitare i thread di connessione. Il numero
era corretto per un daemon `whisper-small` senza estrazione audio FFmpeg, ma
non per `large-v3-turbo` + estrazione: 59 thread di base non lasciano spazio
al figlio.

## 4. Correzione applicata

### 4.1 Unit — alzare il limite con margine

In `scripts/systemd/velox-whisper-daemon.service`:

```ini
# 2026-12-10: 64 era troppo basso. Il processo large-v3-turbo caldo possiede
# ~59 thread; FFmpeg non riusciva ad aprire l'encoder (-22). 256 lascia
# headroom a inferenza + estrazione senza togliere il bound.
TasksMax=256
```

Il bound resta: non è un `infinity`, quindi un client che apre connessioni a
raffica resta limitato.

### 4.2 Estrazione audio — budget thread esplicito

In `scripts/tools/transcribe_detect_lang.py`, `extract_audio()`:

```python
subprocess.run([
    "ffmpeg", "-y", "-hide_banner", "-loglevel", "warning",
    "-threads", "2", "-filter_threads", "1",
    "-i", video_path,
    "-vn", "-c:a", "pcm_s16le", "-ar", "16000", "-ac", "1",
    out_path
], check=True)
```

Due thread sono ampi per un downmix mono 16 kHz; `-filter_threads 1` evita
che il grafo filtri ne apra altri. Le opzioni sono **prima di `-i`**, quindi
valgono per decode e filtri, non solo per l'encoder.

### 4.3 Test di regressione

`scripts/services/tests/test_transcribe_extract_audio.py` verifica che il
comando contenga `-threads 2` e `-filter_threads 1` **prima** di `-i`, che
`-vn`/`pcm_s16le` siano presenti e che `check=True` sia impostato.

## 5. Deploy eseguito

```bash
ROOT=/home/pierone/src/go-master/projects/Pyt/VeloxEditing
sed -e "s|@VELOX_ROOT@|$ROOT|g" -e "s|@VELOX_HOME@|/home/pierone|g" \
    -e "s|@VELOX_USER@|pierone|g" \
    scripts/systemd/velox-whisper-daemon.service > /tmp/velox-whisper-daemon.service
sudo install -m 0644 /tmp/velox-whisper-daemon.service \
    /etc/systemd/system/velox-whisper-daemon.service
sudo systemctl daemon-reload
sudo systemctl restart velox-whisper-daemon
```

Esito:

```text
TasksMax=256  TasksCurrent=30  NRestarts=0
[whisper-daemon] model 'openai/whisper-large-v3-turbo' resident in 10.3s
[whisper-daemon] listening on /run/velox-whisper/whisper.sock
```

## 6. Verifica

Tre richieste consecutive sulla stessa clip reale da 63 s:

| Run | wall | cue | caratteri | errori |
|---|---|---|---|---|
| 1 | 5,70 s | 11 | 815 | 0 |
| 2 | 3,79 s | 11 | 815 | 0 |
| 3 | 3,94 s | 11 | 815 | 0 |

Mediana **3,94 s**, zero errori, testo identico fra le run. Prima della
correzione: 3/3 fallite. Il primo run dopo un restart paga il caricamento del
modello (~10 s da cache; 158,7 s al primo download).

## 7. Criteri di accettazione

- [x] `TasksMax >= 128` e `TasksCurrent < TasksMax` a modello caldo.
- [x] 3/3 trascrizioni via socket senza `{"error": ...}`.
- [x] Test `test_transcribe_extract_audio` verde.
- [x] `NRestarts=0` dopo il restart.
- [ ] Un job reale da N clip non produce `whisper daemon miss`
      (bloccato: vedi ticket 02, il binario live non è ancora ridistribuito).

## 8. Rollback

`TasksMax=64` + rimozione di `-threads`/`-filter_threads`: si torna al
fallimento deterministico, quindi **non** è un rollback praticabile. Se il
limite fosse troppo alto per altri motivi, scendere a 128 (59 + margine) e
misurare `TasksCurrent` a modello caldo.

## 9. Rischi residui

- **VRAM.** `large-v3-turbo` occupa ~1,6–2 GB in float16; con Ollama e
  Chronon3d la A4000 (16 GB) va monitorata con `nvidia-smi` durante un run a
  6 corsie.
- **Un solo slot di inferenza.** `VELOX_WHISPER_DAEMON_PARALLEL=1` è
  deliberato; il watchdog risponde `timeout` ma non interrompe CTranslate2.
- **Primo avvio lento.** Se i pesi non sono in cache, il download blocca il
  socket per minuti. Il preflight non scarica: è un limite noto.
