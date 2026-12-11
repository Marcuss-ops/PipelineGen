# 08 — Build ID automatico, archivio prove e fine del workspace `/tmp`

**Stato:** APERTO
**Priorità:** P2
**Assorbe:** ticket demo 08 (build tree/deploy non riproducibile) e 09
(workspace `/tmp` cancellato).

## Problema 1 — l'epoca del renderer dipende da un export manuale

`RendererEpoch()` include `CHRONON3D_BUILD_SHA256`. Se il deploy non esporta la
variabile, l'epoca non cambia e la cache può servire un artifact prodotto dal
binario precedente (ticket demo 11).

**Soluzione richiesta**

1. La build di Chronon scrive il digest del binario in
   `dist/chronon3d.build.json`:
   ```json
   {"sha256": "…", "commit": "…", "built_at": "…", "lowering": "…"}
   ```
2. Il servizio systemd usa `EnvironmentFile=/etc/chronon3d/build.env` generato
   dall'installer, con `CHRONON3D_BUILD_SHA256=<sha256>`.
3. `pipelinegen-admin doctor` verifica che `/api/health.renderer_epoch`
   contenga il digest installato: se no, `exit 1`.
4. `deploy_selftest.sh` esegue il check prima di dichiarare il deploy riuscito.

Non serve che l'agente ricordi l'export: la build è l'unica fonte.

## Problema 2 — le prove finiscono in `/tmp`

`refactored/ops/jobs/...` conserva i payload, ma il piano compilato e
l'artifact vivono in `/tmp/renderinggen/jobs/<id>` e vengono cancellati a fine
job. Un job già chiuso non è più ricostruibile.

**Soluzione richiesta**

Per ogni render certificato, scrivere in
`refactored/ops/jobs/<wave>/<job>.evidence.json`:

```json
{
  "pipelinegen_commit": "…",
  "renderinggen_commit": "…",
  "chronon3d_build_sha256": "…",
  "font_manifest_digest": "…",
  "style_id": "clean-blur",
  "style_version": 1,
  "resolved_style_digest": "…",
  "source_sha256": "…",
  "transcript_digest": "…",
  "plan_sha256": "…",
  "artifact_sha256": "…",
  "artifact_size_bytes": 2362418
}
```

Il piano completo (JSON) va scritto accanto, non in `/tmp`. L'artifact resta
nell'object store (content-addressed), non nel repository.

Punti di aggancio:

- `internal/capabilities/cliprender/worker_result.go` — risultato del job.
- `internal/capabilities/cliprender/worker_completion.go` — pubblicazione.
- `internal/capabilities/cliprender/certify.go` — fatti certificati.
- `internal/platform/renderinggen/overlay_artifact_publisher.go` — artifact.

## Problema 3 — conservazione senza accumulo

Non conservare intere build. Conservare:

- il manifesto della build (`chronon3d.build.json`);
- il piano sigillato e il payload risolto per i job **accettati**;
- l'artifact nell'object store con retention già configurata.

Il workspace di lavoro può restare effimero: ciò che conta è che il piano e i
digest siano stati copiati **prima** della pulizia.

## Criterio di chiusura

1. `pipelinegen-admin doctor` fallisce se l'epoca non corrisponde al binario.
2. Un job concluso ha il suo `*.evidence.json` e il piano in `ops/jobs/`.
3. Cancellare `/tmp/renderinggen/jobs/<id>` non impedisce di verificare
   `plan_sha256` e `artifact_sha256`.
