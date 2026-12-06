# 21 — chronon3d: SIGSEGV in EGL NVIDIA, render abortito ma slot ancora `running`

**Data:** 2026-12-06
**Area:** daemon `chronon3d_cli` (RenderingGen/Chronon3d, fuori da `refactored/`)
**Impatto:** bloccante per i job con render locale — un crash o un abort lascia il
job attivo registrato, e il retry viene rifiutato
**Stato:** risolto lo slot bloccato in Chronon3d; il SIGSEGV dentro EGL resta
un difetto del driver, coperto dal `Restart=on-failure` della unit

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
specifico, è la libreria EGL NVIDIA che dereferenzia un puntatore non valido
quando la sessione persistente viene riusata.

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
   così un difetto del driver non porta giù il daemon.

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
4. **SIGSEGV EGL.** Il crash avviene dentro `libnvidia-eglcore`, prima che il
   processo possa gestirlo: nessun hook in-process può sopravvivere. La unit
   `deploy/chronon3d-daemon.service` ha già `Restart=on-failure` e
   `RestartSec=2`, quindi il daemon riparte e la tabella job (in memoria) è
   pulita. L'isolamento per processo (fork per job) resta il rimedio
   strutturale se il driver continuasse a crashare.

Il test `daemon admits a retry after the stall watchdog aborts a running job`
(`tests/cli/test_daemon_ipc_exception_boundary.cpp`) copre abort → `Failed` →
retry ammesso → il vecchio attempt non sovrascrive il nuovo.

## Verifica

- Evidenza crash: `journalctl -u chronon3d` 14:43–15:31 e `dmesg` (7 righe
  `segfault at 111 … libnvidia-eglcore.so.595.112.07`).
- Evidenza slot bloccato: log r6 16:19:32 + errore `duplicate active job_id`
  alle 16:28.
- Mitigazione provata: `systemctl restart chronon3d`, socket ricreato e
  `connect: OK`; job successivo (r7) riparte.
