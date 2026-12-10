# 01 — Whisper daemon in crash-loop: 3.778 restart e trascrizione a freddo

**Stato:** RISOLTO e verificato live (2026-12-10).

## Sintomo misurato

`velox-whisper-daemon.service` era `activating (auto-restart)` con
`restart counter is at 3778`. Ogni tentativo usciva con:

```
python3: can't open file '.../refactored/scripts/services/whisper_daemon.py':
[Errno 2] No such file or directory
status=2/INVALIDARGUMENT
```

Il client Go (`internal/platform/youtube/whisper_transcriber.go`) prova prima
il socket `/run/velox-whisper/whisper.sock`; senza daemon cade sul bridge
`scripts/bridges/whisper_transcriber.py`, che avvia un processo Python e carica
il modello CTranslate2 a ogni clip. Sui 28 clip Sauce Walka la trascrizione
assorbiva ~610 lane-secondi su ~1.524 (≈40%); su OTF ~406 su ~876 (≈46%),
con 15–24 s per clip.

## Causa

L'unit systemd era installata e abilitata, ma lo script del daemon non è mai
stato aggiunto al repository. Il percorso `scripts/services/` conteneva solo
`embedding_server/`, `device_policy.py`, `model_registry_generated.py` e
`reranker_server.py`.

## Soluzione applicata

Nuovo `scripts/services/whisper_daemon.py`:

- socket Unix `VELOX_WHISPER_DAEMON_SOCKET` (default
  `/run/velox-whisper/whisper.sock`), un messaggio NDJSON per connessione;
- richiesta `{"op":"transcribe","path":"...","language":"en"}`;
- risposta con la **stessa forma del bridge**: `text`, `language`,
  `detected_language`, `language_forced`, `confidence`,
  `language_probability`, `duration_ms`, `cues`;
- modello caricato una sola volta (`warm_model`) e tenuto in VRAM;
- `prepare_cuda_runtime()` prima dell'import di faster-whisper (re-exec con
  `LD_LIBRARY_PATH` corretto);
- VAD e clamping cue ereditati da `scripts/tools/transcribe_detect_lang.py`;
- video decodificati a WAV 16 kHz mono temporaneo, come il bridge, così un hit
  del daemon e un fallback producono lo stesso transcript;
- `VELOX_WHISPER_DAEMON_PARALLEL` limita le inferenze concorrenti (default 1,
  coerente con l'unit: una GPU saturata da un solo stream);
- errori sempre come `{"error":"..."}`, mai connessione muta.

Test: `scripts/services/tests/test_whisper_daemon.py` (6 casi: protocollo,
lingua vuota, op sconosciuta, JSON invalido, lingua non valida, forma bridge).

## Verifica eseguita

```bash
.venv-whisper/bin/python3 -m unittest scripts.services.tests.test_whisper_daemon -v
# Ran 6 tests ... OK

sudo systemctl restart velox-whisper-daemon
systemctl is-active velox-whisper-daemon           # active
# log: model 'openai/whisper-small' resident in 3.1s
# log: listening on /run/velox-whisper/whisper.sock
```

Due richieste reali sullo stesso clip 1080p:

```
call1: 3.57s  lang=en cues=7 text_len=312
call2: 2.01s  lang=en cues=7 text_len=312
```

Rispetto ai 15–24 s del cold-start, il risparmio è ~90% sulla trascrizione.

## Procedura riproducibile da zero

1. Verificare il venv:
   `refactored/.venv-whisper/bin/python3 -c 'import faster_whisper; print(faster_whisper.__version__)'`
   (atteso 1.2.1).
2. Installare l'unit versionata:
   ```bash
   sudo install -m 0644 scripts/systemd/velox-whisper-daemon.service \
     /etc/systemd/system/velox-whisper-daemon.service
   sudo systemctl daemon-reload
   sudo systemctl enable --now velox-whisper-daemon
   ```
3. Attendere il socket:
   `until [ -S /run/velox-whisper/whisper.sock ]; do sleep 1; done`
4. Test live:
   ```bash
   python3 - <<'PY'
   import json, socket
   s=socket.socket(socket.AF_UNIX); s.connect('/run/velox-whisper/whisper.sock')
   s.sendall((json.dumps({"op":"transcribe","path":"/abs/clip.mp4"})+"\n").encode())
   print(s.recv(1<<20).decode())
   PY
   ```

## Note e limiti

- Il modello canonico attuale è `openai/whisper-small` (registry generato),
  non `large-v3-turbo` come suggerisce il commento dell'unit. Il daemon usa il
  registry, quindi non introduce un'identità diversa.
- Con `VELOX_WHISPER_DAEMON_PARALLEL=1` le richieste si accodano: è voluto, la
  GPU è già satura con un stream. Alzarlo non riduce il wall time.
- Il daemon è un acceleratore puro: se muore, il client torna al bridge.

## Rollback

`sudo systemctl stop velox-whisper-daemon`. Nessun dato o contratto cambia;
si perde solo la velocità.
