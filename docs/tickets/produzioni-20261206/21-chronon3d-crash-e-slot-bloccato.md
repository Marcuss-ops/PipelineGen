# 21 — chronon3d: SIGSEGV in EGL NVIDIA, render abortito ma slot ancora `running`

**Data:** 2026-12-06
**Area:** daemon `chronon3d_cli` (RenderingGen/Chronon3d, fuori da `refactored/`)
**Impatto:** bloccante per i job con render locale — un crash o un abort lascia il
job attivo registrato, e il retry viene rifiutato
**Stato:** risolto in Chronon3d (`913f189e1`, `2a0e2fda4`, `d15292090`); la
chiusura strutturale del 2026-12-07 aggiunge l'invalidazione della device
session, la generazione del backend nella chiave delle superfici e l'attach
idempotente di `RENDER_JOB`. **Verificato live il 2026-12-07**: binario
`9d3db8485` installato e riavviato, due render reali con sessione calda
riusata e nessun crash.

## Sintomo 1 — SIGSEGV ricorrente

Sette crash nella giornata, sempre con la stessa firma (`dmesg`):

```
chronon3d_cli[..]: segfault at 111 ip 00007f..a81a sp .. error 4
  in libnvidia-eglcore.so.595.112.07[..+c93000]
```

Il registro del daemon si interrompe subito dopo
`[video] Exporting via Arena-backed SIMD pipeline`, al frame 0-1, mentre
ricicla la warm session (`[warm-session] reused persistent render state;
skipped per-job renderer/pool/slot warm-up`, con `[slot-surface] rebuild ...
backend_valid=false`). Stesso offset in tutti i crash: non è un input
specifico: la libreria EGL NVIDIA dereferenzia un handle di interop nullo
(`VK_NULL_HANDLE`) passato dal submit quando la sessione persistente viene
riusata (causa reale in `913f189e1`, vedi aggiornamento 2026-12-07).

Effetto collaterale: il job `clip.render` in volo muore in dead letter
(`processor: render: ipc dial /run/chronon3d/chronon.sock: connect: connection
refused`, visto alle 15:31:03).

## Sintomo 2 — abort senza rilascio dello slot

Il job r6 (`job_1796573728601211661_07310aba`) è fallito in `RENDERING_VIDEO`:

```
[2026-12-06 16:19:32] [error] [video] render frame queue made no progress for 180s; aborting the render
...
localized render scene "scene-intro" clip "1T7a…" failed:
  RENDER_JOB duplicate active job_id '1T7a…:it:overlay-v7:6d468cafa0f4a3d6:ass:fc69a4cb10cf89f2'
  (state=running); wait for it or retry after it fails
```

Il daemon ha abortito il render ma ha continuato a riportare lo stesso
`job_id` come `running`: ogni nuovo tentativo dello stesso clip viene
respinto come duplicato, quindi il retry del Producer non può mai riuscire
finché il daemon non viene riavviato. Il render di altri clip intanto
prosegue, perché lo slot non viene liberato ma il processo resta vivo.

## Fix proposto

1. **Rilascio dello slot su abort:** quando la guardia `render frame queue
   made no progress` scatta, rimuovere il `job_id` dalla tabella dei job
   attivi prima di rispondere, così un retry è ammesso.
2. **Duplicato idempotente:** un `RENDER_JOB` con lo stesso `job_id` già in
   `running` dovrebbe restituire lo stato corrente invece di `BadRequest`
   (o il client dovrebbe attendere il job esistente, come il messaggio
   suggerisce).
3. **SIGSEGV EGL:** la warm session non deve riusare lo stato quando il
   backend riporta `backend_valid=false`; in alternativa, isolare il crash
   (`fork` per job) o riaprire il contesto EGL dopo un rebuild di superficie,
   così un difetto nativo non porta giù il daemon.

## Fix applicato (2026-12-06)

1. **Abort pubblicato dal watchdog.** `VideoJobExecutionContext` espone
   `on_render_abort`; il writer che rileva 180 s senza frame marca
   `render_aborted` e invoca l'hook. Il daemon aggiorna subito l'attempt a
   `Failed` e sveglia l'admission, senza aspettare il ritorno del dispatcher
   (che può essere bloccato nel backend nativo).
2. **Attempt esplicito.** Ogni `job_id` ha un contatore `attempt`; un update
   terminale del vecchio tentativo non può sovrascrivere il retry. Il retry
   dello stesso `job_id` viene ammesso appena lo stato è `Failed`.
3. **Stato caldo scartato su fallimento/abort.** Il daemon non conserva più
   `persistent_render_state` (renderer, slot, superfici EGL/Vulkan) di un job
   fallito o abortito: il job successivo riparte freddo.
4. **SIGSEGV EGL.** ~~Il crash avviene dentro `libnvidia-eglcore`, prima che il
   processo possa gestirlo: nessun hook in-process può sopravvivere.~~ La
   diagnosi «difetto del driver non riparabile» era incompleta: alle 17:59 UTC
   Chronon3d ha corretto la causa reale (vedi sotto). La unit
   `deploy/chronon3d-daemon.service` mantiene `Restart=on-failure` e
   `RestartSec=2` come rete di sicurezza, non come rimedio.

Il test `daemon admits a retry after the stall watchdog aborts a running job`
(`tests/cli/test_daemon_ipc_exception_boundary.cpp`) copre abort → `Failed` →
retry ammesso → il vecchio attempt non sovrascrive il nuovo.

## Aggiornamento 2026-12-07 — causa reale e chiusura strutturale

**Il SIGSEGV non era del driver.** `913f189e1` (17:59 UTC, 26 minuti dopo la
prima diagnosi) ha trovato il difetto in `make_image()`: i descrittori del
registry mantenevano `residency.exportable=true`, ma solo
`create_cuda_external_surface` creava la coppia di semafori esterni. Una
superficie ricostruita da `ensure()/make_image()` restava quindi esportabile ma
con semafori nulli; il job successivo la marcava export-ready e
`submit_batch` passava `VK_NULL_HANDLE` a `vkQueueSubmit` (SEGV a `0x111` in
`libnvidia-eglcore`). Il fix crea la coppia in `make_image()`, trattiene gli
slot export-ready nel prune e scarta una entry pending quando l'immagine non è
più esportabile. Verifica: **12/12 render warm misti consecutivi**, stesso PID,
zero guard trip, zero SEGV. `d15292090` aveva già rimosso lo stato CUDA interop
stantio al confine di job.

**Cosa è stato chiuso il 2026-12-07.**

1. **Device session invalidata su failure/abort.** `drop_device_session()`
   rimuove il `SoftwareRenderer` per-device da `m_device_sessions` (oltre a
   `m_video_render_states`): il renderer possiede gli handle EGL/Vulkan/CUDA, e
   lasciarlo vivo era l'altra metà del problema. Il distruttore gira fuori dal
   lock della mappa; il job successivo riparte da una sessione fredda. Il drop
   scatta per abort o failure di device/render (inclusa l'eccezione del
   dispatcher, ora classificata in `export_failure`), **non** per un rifiuto
   `UnsupportedCapability`: quello non ha toccato la GPU e conserva la sessione
   calda, altrimenti il prefetch immagini del job successivo perde il renderer
   esistente (regressione coperta dal test esistente sul job rifiutato). Il test
   `daemon admits a retry after the stall watchdog aborts a running job`
   asserisce che il retry riceve un renderer diverso.
2. **Backend generation nella chiave delle superfici.**
   `make_surface_contract_key()` include `gen=<backend_generation>`; il valore
   è monotono per `SoftwareRenderer` e cambia quando la device session viene
   ricostruita. Una pool di superfici non può quindi essere adottata da un
   backend con la stessa geometria/codec ma con handle ormai smontati. Test
   `surface contract key changes when the backend generation changes`.
3. **`RENDER_JOB` idempotente su job_id già running.** Un duplicato non è più
   un `BadRequest`: `await_job_terminal()` lo aggancia all'attempt in corso,
   attende lo stato terminale e ripete lo stesso payload (successo o errore).
   Il test `daemon attaches a duplicate RENDER_JOB to the running attempt`
   verifica che il dispatcher esegua **una sola** volta e che le due risposte
   coincidano.

**Verifica eseguita (2026-12-07 10:14).** Binario `chronon3d_cli_tests`
ricompilato sul commit `9d3db8485` con il tree pulito:
`daemon socket survives a rejected render job and accepts the next one` → 1/1
casi, 51/51 assertions. Il filtro sui casi toccati
(`*surface contract*`, `daemon IPC*`, `daemon socket*`, `daemon attaches*`,
`daemon admits*`, `daemon runs the deferred*`, `daemon RENDER_BATCH*`) →
**10/10 casi, 164/164 assertions, SUCCESS**. Resta solo la verifica del
binario live.

**Cosa resta (live, non eseguibile dal checkout).** Verificare che il daemon in
produzione stia eseguendo il binario `913f189e1` (systemd `ExecStart`/hash) e
riavviare il servizio per caricare gate e fix; un eventuale ritorno di crash
nativi nel driver riaprirebbe l'isolamento per-processo (fork per job), che
resta fuori da questo intervento.

**Chiusura live (2026-12-07 11:55 UTC).** Binario ricostruito dal checkout
`Chronon3d` pulito al commit `9d3db8485`:

```bash
cmake --build build/chronon/linux-video-fast-dev --target chronon3d_cli -j 8
strip -o /tmp/chronon3d_cli.9d3db8485 \
  build/chronon/linux-video-fast-dev/apps/chronon3d_cli/chronon3d_cli
sudo install -m 0755 /tmp/chronon3d_cli.9d3db8485 /usr/local/bin/chronon3d_cli
sudo systemctl restart chronon3d
```

- Build `build_exit=0`; binario installato 122 MB, sha256
  `beea98a4ce2a62ca2ed5a4dd979e310ef4979589f8450fefcb8eb15ae9d0e162`.
- `chronon3d.service` attivo dalle **11:51:04 UTC**, PID **955389**, socket
  `/run/chronon3d/chronon.sock` ricreato; il log di avvio riporta il probe GPU
  (RTX A4000, CUDA/interop/NVDEC/NVENC) e i comandi IPC attesi.
- `STATUS` sul socket: frame `CHN3`, `status=0`, risposta
  `frames_rendered=0 total_ms=0` — protocollo e daemon vivi.
- **Render reale 1** (`live-smoke-native-9d3db8485`, frame 0–23, piano golden
  overlay, `require_gpu_native` + NVENC): risposta
  `{"status":"ok","output":"/tmp/chronon-daemon-smoke-native.mp4"}`; probe
  1280×720 H.264 High, 24 frame, `render_ms=1816.5`.
- **Render reale 2** (`live-smoke-warm-9d3db8485`, frame 24–47, stesso piano):
  risposta `ok`, 24 frame; il log riporta `[warm-session] reused persistent
  render state`, quindi la sessione calda è stata riusata senza il crash EGL e
  senza il rebuild per-job.

**Nota di rollback.** `/usr/local/bin/chronon3d_cli.bak-20261207` è stato
creato dopo che l'host aveva già aggiornato il percorso, quindi coincide col
nuovo binario (stesso sha256): il vecchio `913f189e1` non è più su disco. Per un
rollback va ricostruito da `913f189e1`; il fix `9d3db8485` è quello verificato
sopra.

## Verifica

- Evidenza crash: `journalctl -u chronon3d` 14:43–15:31 e `dmesg` (7 righe
  `segfault at 111 … libnvidia-eglcore.so.595.112.07`).
- Evidenza slot bloccato: log r6 16:19:32 + errore `duplicate active job_id`
  alle 16:28.
- Mitigazione provata: `systemctl restart chronon3d`, socket ricreato e
  `connect: OK`; job successivo (r7) riparte.
