# 09 — Il piano Chronon compilato sparisce con il job: diagnosi non riproducibile

**Data:** 2026-12-10
**Priorità:** P2 (non rompe il render, ma rende ogni indagine sul renderer un
lavoro di reverse engineering)
**Area:** RenderingGen — workspace dei job, artefatti di diagnosi
**Stato:** aperto.

---

## 1. Sintomo

Per capire se `clip_radius_px` arrivava davvero al renderer (ticket 07) serve
il `plan.json` **Chronon v2** che RenderingGen ha compilato e passato al
daemon. Quel file non esiste più:

```bash
ls /tmp/renderinggen/jobs        # vuota
ls /var/lib/renderinggen/jobs    # non esiste
```

Il job è interrogabile via `GET http://127.0.0.1:8081/jobs/<id>`, ma quella
risposta contiene il `render_plan` **RenderingGen** (semantico), non il piano
Chronon compilato: il campo `radius: 30` del piano Chronon va ri-derivato
compilando di nuovo il piano semantico con `overlay.CompileSemantic`.

Conseguenza: la prova "il lowering non perde il campo" richiede di rieseguire
il compilatore, e non è possibile vedere esattamente cosa il daemon ha
eseguito in produzione.

## 2. Causa

`/etc/renderinggen/renderinggen.yaml`:

```yaml
workspace:
  root: /tmp/renderinggen/jobs
```

`/tmp` viene svuotato al reboot (e da qualunque pulizia). Il workspace è
l'unico posto dove vengono scritti `plan.json`, i log del daemon e i comandi
esatti del job. Il record persistente del job (`GET /jobs/<id>`) non include
il piano compilato né il path del workspace.

## 3. Impatto

- Ogni diagnosi di un difetto del renderer (maschere, shadow, colori) parte
  senza l'input reale del renderer: si può solo ricostruirlo per ipotesi.
- Non è possibile confrontare "il piano che credo di aver inviato" con "il
  piano che il daemon ha eseguito" a posteriori.
- La telemetria (`artifact.chronon_telemetry`) sopravvive, ma non contiene il
  piano: dice `execution_path=full_graph_native` senza poter dire quali nodi
  componevano il grafo.

## 4. Fix completo, passo per passo

### Passo 1 — Workspace persistente

Spostare `workspace.root` in `/var/lib/renderinggen/jobs` (già esistente e
gestito da systemd, con `StateDirectory=`). Aggiungere una retention
(`workspace.retain_hours: 168`) e una pulizia periodica, così i job restano
una settimana invece di sparire al primo reboot.

### Passo 2 — Persistere il piano compilato come artefatto

Dopo `CompileSemantic`, RenderingGen scrive già `plan.json` nel workspace.
Aggiungere al record del job (quello che `GET /jobs/<id>` restituisce):

```json
"diagnostics": {
  "chronon_plan_sha256": "...",
  "chronon_plan_path": "/var/lib/renderinggen/jobs/<id>/plan.json",
  "chronon_command": "chronon3d_cli render --plan plan.json ...",
  "chronon_log_path": "/var/lib/renderinggen/jobs/<id>/chronon.log"
}
```

Il piano è piccolo (decine di KB): può anche essere copiato nell'ObjectStore
come artefatto `plan/<job_id>.json`, così sopravvive alla retention del
workspace.

### Passo 3 — Salvare la telemetria dei nodi eseguiti

Con `CHRONON3D_DIAG_EXEC_LOG=1` e `CHRONON3D_DIAG_EXEC_FRAMES=0-2` il daemon
stampa un nodo per riga. Per i job `execution_policy: gpu_only` conviene
attivarlo di default sui primi 3 frame e salvare l'output come
`exec_nodes.log` nel workspace: è l'unica prova di "quale nodo ha disegnato
cosa" quando un attributo del payload sparisce.

### Passo 4 — Guardia di regressione

Aggiungere un test di integrazione RenderingGen che, per un piano con
`source_frame.clip_radius_px > 0`, verifichi **dopo la compilazione** che il
piano Chronon contenga un layer video con `radius > 0`. È il controllo che
avrebbe reso immediata la diagnosi del ticket 07 (il campo c'era, ma nessuno
lo verificava a valle).

## 5. Criteri di accettazione

1. `workspace.root` non è sotto `/tmp` e sopravvive a un reboot.
2. `GET /jobs/<id>` espone il path e lo SHA-256 del piano Chronon compilato.
3. Il piano compilato è recuperabile per almeno 7 giorni dopo il job.
4. Un test di integrazione fallisce se `clip_radius_px` non arriva nel piano
   Chronon come `radius` del layer video.

## 6. Riferimenti

- `/etc/renderinggen/renderinggen.yaml` → `workspace.root`
- `RenderingGen/renderinggen/internal/workspace/workspace.go`
- `RenderingGen/renderinggen/internal/processor/record_artifact.go`
- `RenderingGen/renderinggen/internal/overlay/compiler.go`
- `Chronon3d/src/render_graph/executor/diag_frame_window.hpp`
