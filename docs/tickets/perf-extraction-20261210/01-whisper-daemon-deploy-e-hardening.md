# 01 — Daemon Whisper: committare, versionare, irrobustire e verificare

**Data:** 2026-12-10
**Priorità:** **P0** — il cold start ASR è ~40% del tempo di estrazione quando
il daemon non risponde
**Area:** `scripts/services/whisper_daemon.py`, `scripts/systemd/`,
`internal/platform/youtube/whisper_transcriber.go`
**Stato:** **PARZIALE** — lo script esiste nel working tree ed è già attivo
sull'host, ma non è committato, non ha un'unit versionata e non ha hardening.

---

## 1. Cosa è successo

L'analisi del 2026-12-10 riporta `velox-whisper-daemon.service` in crash-loop
con **3.678 restart**: l'unit era installata e abilitata, ma
`scripts/services/whisper_daemon.py` non esisteva. Ogni clip pagava quindi due
processi Python e un caricamento CUDA a freddo (14–24 s/clip). Su Sauce
(28 clip) erano ~610 lane-s su 1.524, cioè ~40% dell'estrazione; su OTF ~46%.

Alle 10:02 UTC di oggi lo script è stato creato e il daemon è partito:

```text
velox-whisper-daemon.service - Velox resident Whisper ASR daemon (RTX A4000)
     Active: active (running) since Thu 2026-12-10 10:02:48 UTC
     Memory: 573.7M
[whisper-daemon] model 'openai/whisper-small' resident in 3.1s
```

Quindi il difetto "script mancante" è risolto **solo nella working tree**: il
file è `??` in `git status`, l'unit esiste solo in
`/etc/systemd/system/velox-whisper-daemon.service` e non c'è nessun file
corrispondente in `scripts/systemd/`. Un rebuild pulito o un altro host
riproducono lo stesso crash-loop.

## 2. Evidenza verificata

| Fatto | Prova |
|---|---|
| Lo script esiste ed è completo | `scripts/services/whisper_daemon.py` (10.810 byte, 10:02) |
| I test passano | `python3 -m unittest scripts.services.tests.test_whisper_daemon` → 6/6 OK |
| Il client Go è pronto | `internal/platform/youtube/whisper_transcriber.go:324-403` — preferisce il socket, fallback al bridge |
| Protocollo | una richiesta NDJSON per connessione: `{"op":"transcribe","path":...,"language":...}` → una riga JSON con la stessa forma del bridge |
| L'unit è attiva ma non versionata | `systemctl cat velox-whisper-daemon`; `ls scripts/systemd | grep whisper` → nessun file |
| L'unit ha `Restart=always` + `RestartSec=3` | `systemctl cat`, sezione `[Service]` |
| Il modello caldo è `openai/whisper-small` | journal del daemon; cfr. ticket 08 |

## 3. Difetti residui nello script

1. **Log illeggibile.** In `_Handler.handle` la riga:

   ```python
   f"{os.path.basename(str(reply.get('language', 'und')))}"
   ```

   stampa `it`/`en` come se fosse un path. Va sostituita con il path richiesto
   e la durata.
2. **`Restart=always` senza limite.** Se `ExecStart` punta a un file assente
   (il caso dei 3.678 restart), systemd riprova per sempre. Serve
   `Restart=on-failure` + `StartLimitIntervalSec`/`StartLimitBurst`, oppure un
   `ExecStartPre` che fallisca con un messaggio chiaro.
3. **Nessun timeout di richiesta lato daemon.** Il client Go ha un deadline di
   5 minuti, ma un'inferenza bloccata occupa l'unico slot e le richieste
   successive restano in coda. Va aggiunto un watchdog opzionale
   (`VELOX_WHISPER_DAEMON_REQUEST_TIMEOUT`, default 300 s) che risponde
   `{"error":"timeout"}` e libera la connessione; il thread di inferenza può
   restare bloccato, ma il daemon non accumula client.
4. **Thread per connessione non limitati.** `ThreadingMixIn` + coda 64: un
   client che apre molte connessioni può creare molti thread. Impostare
   `TasksMax=64` nell'unit e documentare che il semaforo di inferenza è la
   vera larghezza.
5. **`ffmpeg` da PATH.** `runtime.extract_audio()` invoca `ffmpeg` senza path
   assoluto. L'unit deve avere un `PATH` che contenga un build funzionante
   (oggi `/usr/local/bin` 7.0.2 va bene per estrarre WAV; il build 8.1.4 è
   solo per NVENC). Se `ffmpeg` non è nel PATH, il daemon risponde con errore
   tipizzato e il client **non** ricade sul bridge (errore di trascrizione, non
   di trasporto): è corretto, ma va reso esplicito nel log.
6. **Nessun test di trasporto.** I 6 test coprono `handle_line` e
   `_bridge_reply`, non il server Unix. Serve un test che avvii `_Server` su
   un socket temporaneo, invii una riga e verifichi la risposta.
7. **Modello scelto dal registry.** Il daemon usa `runtime.WHISPER_MODEL_NAME`
   (oggi `openai/whisper-small`, ticket 08). Non è un difetto del daemon, ma
   va deciso prima di dichiarare la latenza "ottimizzata".

## 4. Soluzione passo-passo

### Passo 1 — Pulire lo script e aggiungere il watchdog

In `scripts/services/whisper_daemon.py`:

1. Sostituire il log di `_Handler.handle` con:

   ```python
   _log(f"transcribed {request_path} in {time.time() - started:.2f}s")
   ```

   dove `request_path` è letto dalla richiesta (o `"?"` se il parsing fallisce).
2. Aggiungere un timeout per richiesta senza uccidere il modello:

   ```python
   _REQUEST_TIMEOUT = float(os.environ.get("VELOX_WHISPER_DAEMON_REQUEST_TIMEOUT", "300"))
   ```

   Nel handler, avviare un `threading.Timer` che scrive
   `{"error":"timeout after Ns"}` se la trascrizione non è finita; annullarlo
   nel `finally`. Il timer non può interrompere CTranslate2, ma evita che il
   client resti appeso e rende il timeout osservabile.
3. Aggiungere un test di trasporto in
   `scripts/services/tests/test_whisper_daemon_transport.py`:

   ```python
   import json, os, socket, tempfile, threading
   from scripts.services import whisper_daemon as daemon

   def test_unix_socket_round_trip():
       path = os.path.join(tempfile.mkdtemp(), "whisper.sock")
       daemon.transcribe_request = lambda p, l: {"text": "ok", "language": "it"}
       server = daemon._Server(path, daemon._Handler)
       t = threading.Thread(target=server.serve_forever, daemon=True); t.start()
       sock = socket.socket(socket.AF_UNIX); sock.connect(path)
       sock.sendall(b'{"op":"transcribe","path":"/tmp/x.mp4"}\n')
       reply = json.loads(sock.makefile().readline())
       assert reply["text"] == "ok"
       server.shutdown(); server.server_close(); os.unlink(path)
   ```

   Il test non carica il modello: sostituisce `transcribe_request` prima di
   creare il server (il handler usa il default risolto a runtime; se non basta,
   iniettare una factory).

### Passo 2 — Versionare l'unit

Creare `scripts/systemd/velox-whisper-daemon.service` con gli stessi contenuti
dell'unit live, ma con i placeholder già usati dagli altri file
(`@VELOX_ROOT@`, `@VELOX_USER@`, `@VELOX_HOME@`). Differenze obbligatorie
rispetto all'unit live:

```ini
[Unit]
Description=Velox resident Whisper ASR daemon (RTX A4000)
After=network.target
Before=pipelinegen.service
StartLimitIntervalSec=300
StartLimitBurst=5

[Service]
Type=simple
User=@VELOX_USER@
Group=@VELOX_USER@
WorkingDirectory=@VELOX_ROOT@/refactored
RuntimeDirectory=velox-whisper
RuntimeDirectoryMode=0755
EnvironmentFile=-/etc/pipelinegen/pipelinegen.env
Environment="PATH=@VELOX_ROOT@/refactored/.venv-whisper/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin"
Environment="VELOX_WHISPER_DEVICE=cuda"
Environment="VELOX_WHISPER_DAEMON_SOCKET=/run/velox-whisper/whisper.sock"
Environment="VELOX_WHISPER_DAEMON_PARALLEL=1"
Environment="VELOX_WHISPER_DAEMON_REQUEST_TIMEOUT=300"
Environment="HF_HOME=@VELOX_HOME@/AI_MODELS/huggingface"
Environment="VELOX_WHISPER_CUDA_LIB_DIR=@VELOX_ROOT@/refactored/.venv-whisper/lib/python3.10/site-packages/nvidia/cublas/lib"
Environment="LD_LIBRARY_PATH=@VELOX_ROOT@/refactored/.venv-whisper/lib/python3.10/site-packages/nvidia/cublas/lib:@VELOX_ROOT@/refactored/.venv-whisper/lib/python3.10/site-packages/nvidia/cuda_nvrtc/lib:@VELOX_ROOT@/refactored/.venv-whisper/lib/python3.10/site-packages/nvidia/cudnn/lib:/usr/local/lib/ollama/cuda_v12"
ExecStartPre=@VELOX_ROOT@/refactored/.venv-whisper/bin/python3 @VELOX_ROOT@/refactored/scripts/tools/whisper_preflight.py
ExecStart=@VELOX_ROOT@/refactored/.venv-whisper/bin/python3 @VELOX_ROOT@/refactored/scripts/services/whisper_daemon.py
Restart=on-failure
RestartSec=10
TasksMax=64
Nice=-5
OOMScoreAdjust=-200

[Install]
WantedBy=multi-user.target
```

Perché `Restart=on-failure`: un errore di configurazione (script assente,
modello non scaricato) deve fermarsi dopo 5 tentativi in 5 minuti, non
generare 3.678 restart. Perché `ExecStartPre`: `whisper_preflight.py` verifica
modello, CUDA e directory prima di caricare la VRAM; un fallimento è leggibile
in `journalctl` invece di un loop.

### Passo 3 — Installer e documentazione

1. Aggiungere l'installazione dell'unit a `scripts/systemd/install.sh`
   (sostituzione placeholder + `daemon-reload` + `enable --now`).
2. Aggiornare `scripts/systemd/README.md` con la riga del nuovo servizio e la
   nota che il socket è `0660` e richiede lo stesso utente di `pipelinegen`.
3. Aggiungere in `scripts/systemd/pipelinegen.service.d/whisper.conf`:

   ```ini
   Environment="VELOX_WHISPER_DAEMON_SOCKET=/run/velox-whisper/whisper.sock"
   ```

   Il default è già compilato nel Go, ma esplicitarlo rende l'accoppiamento
   visibile e impedisce che un cambio futuro del default rompa l'host.

### Passo 4 — Deploy e verifica

```bash
cd refactored
git add scripts/services/whisper_daemon.py scripts/services/tests/
git commit -m "perf(whisper): resident ASR daemon + wire tests"

sudo install -m 0644 -o root -g root \
  scripts/systemd/velox-whisper-daemon.service \
  /etc/systemd/system/velox-whisper-daemon.service
sudo systemctl daemon-reload
sudo systemctl enable --now velox-whisper-daemon
systemctl status velox-whisper-daemon --no-pager
journalctl -u velox-whisper-daemon --since '2 minutes ago' --no-pager -o cat
```

Attesi: `active (running)`, una sola riga `model ... resident in ...s`,
`listening on /run/velox-whisper/whisper.sock`, nessun restart.

Verifica del protocollo senza job:

```bash
python3 - <<'PY'
import json, socket
s = socket.socket(socket.AF_UNIX)
s.connect("/run/velox-whisper/whisper.sock")
s.sendall(b'{"op":"transcribe","path":"/percorso/clip.mp4","language":"it"}\n')
print(json.loads(s.makefile().readline()))
PY
```

Verifica end-to-end: lanciare un job da 6 clip e controllare che i log di
`pipelinegen` **non** contengano `whisper daemon miss` né
`whisper: subprocess failed`, e che ogni clip riporti un tempo ASR di ~1–3 s
invece di 14–24 s.

### Passo 5 — Test Go del percorso daemon

In `internal/platform/youtube/whisper_transcriber_test.go` aggiungere:

1. `TestWhisperAdapterUsesDaemonWhenSocketAnswers`: server Unix fittizio che
   risponde con il payload bridge; verificare che il subprocess non venga
   invocato (usare un `pythonBin` inesistente e verificare che il risultato
   arrivi comunque).
2. `TestWhisperAdapterFallsBackOnTransportMiss`: socket assente →
   `transcribeRaw` usa il bridge; il test può usare uno script Python fittizio
   che stampa un JSON valido.
3. `TestWhisperAdapterDoesNotFallbackOnTypedDaemonError`: il daemon risponde
   `{"error":"..."}` → l'errore è propagato, non ritentato col bridge.

## 5. Criteri di accettazione

- [ ] `git ls-files scripts/services/whisper_daemon.py` restituisce il file
      (non è più `??`).
- [ ] `git ls-files scripts/systemd/velox-whisper-daemon.service` restituisce
      il file; `systemctl cat` e il file versionato differiscono solo per i
      placeholder.
- [ ] `systemctl is-active velox-whisper-daemon` → `active`; nessun restart in
      60 minuti di idle.
- [ ] Un job da 28 clip non ha nessun `whisper daemon miss` e la somma dei
      tempi ASR è ≤ 60 s (warm), contro ~610 s del run Sauce pre-fix.
- [ ] Con `VELOX_WHISPER_DAEMON_SOCKET=off` il job funziona ancora (fallback
      bridge), a velocità ridotta: la correctness non dipende dal daemon.
- [ ] I 6 test Python + i 3 test Go nuovi passano.

## 6. Rollback

Nessun rollback di codice necessario:

```bash
sudo systemctl disable --now velox-whisper-daemon
# nel drop-in di pipelinegen:
# Environment="VELOX_WHISPER_DAEMON_SOCKET=off"
sudo systemctl restart pipelinegen
```

Il client Go torna al bridge per-clip, che è il comportamento pre-daemon.

## 7. Rischi e limiti noti

- **VRAM.** Il modello residente convive con Ollama e Chronon3d sulla A4000
  (16 GB). Con `openai/whisper-small` sono ~0,6 GB; con `large-v3-turbo`
  float16 salgono a ~2–3 GB. Misurare `nvidia-smi` durante un run a 6 corsie.
- **Un solo slot.** `VELOX_WHISPER_DAEMON_PARALLEL=1` è deliberato: il test del
  2026-12-08 mostra 17,46 s con 4 richieste contro 17,15 s con una. Non alzarlo
  senza una misura nuova.
- **Re-exec CUDA.** `prepare_cuda_runtime()` può fare `os.execve`; sotto
  systemd il processo viene sostituito, non duplicato. `VELOX_WHISPER_CUDA_RUNTIME_READY=1`
  evita il re-exec al secondo avvio. Non spostare `warm_model()` dopo la
  creazione del socket, o il re-exec perderebbe il listener.
- **Modello.** La scelta small/large è il ticket 08: senza quella decisione la
  latenza "migliorata" può nascondere una regressione di qualità.
