# 03 — I fix Master/Worker sono nel working tree, non committati né distribuiti

**Data:** 2026-12-07
**Priorità:** P0 (rischio di regressione immediata)
**Area:** VeloxEditiingg (Master 51 + Worker 57), RenderingGen
**Impatto:** i ticket #03 e #26 sono marcati RISOLTI, ma il codice che li chiude
esiste solo come modifica locale. Un `git clean`/`checkout` o un redeploy da
commit cancellano il fix.
**Stato:** APERTO — BLOCKED: push e deploy richiedono autorizzazione esplicita e accesso ai servizi; il fix è ancora nel working tree.
**Piano:** [PIANO-COMPLETAMENTO.md](PIANO-COMPLETAMENTO.md) — come risolverlo e come completarlo.

## Sintomo

```
$ git -C VeloxEditiingg status --porcelain | wc -l
16
$ git -C VeloxEditiingg rev-list --left-right --count origin/main...HEAD
0       0
$ git -C RenderingGen rev-list --left-right --count origin/main...HEAD
0       3
```

File modificati non committati in VeloxEditiingg, tra cui i due fix chiave:

- `DataServer/internal/assets/service.go` — `stockPoolDriveFileID()` scarta il
  prefisso `stockpool:` prima di risolvere il Drive file (ticket #03);
- `RemoteCodex/native/worker-agent-go/internal/worker/compiled_plan_assets.go`
  e `source_locators.go` — locatore `source_uri` per task e fail-closed
  (ticket #26).

In RenderingGen ci sono 3 commit locali non pusha­ti:

```
6438536 fix(queue): keep the object store public in compose
695d5bd fix(overlay): lower the two clip looks the Vulkan lane cannot run
1b5ef32 feat(overlay): lower the cinematic clip effects and caption plates
```

Il binario di produzione `pipelinegen` è pulito su `2dbea5e60`
(`git_dirty=false`, avviato 08:35:36Z), ma questo non copre Master/Worker:
quei servizi girano da un altro checkout e da un'altra build.

## Causa

Il flusso di lavoro è "modifica, verifica con una run, chiudi il ticket"
senza lo step "committa, pusha, distribuisci". La chiusura documentale è
avvenuta in `refactored/docs/tickets/`, ma il codice vive in un repository
diverso e non è stato salvato. Non è un problema di codice: è un problema di
rilascio.

## Fix

1. **Commit atomici in VeloxEditiingg**, separando:
   - `fix(master): unwrap stockpool: before Drive resolution` (service.go);
   - `fix(worker): pin source_uri per task and fail closed`
     (compiled_plan_assets.go, source_locators.go, relativi test);
   - le modifiche di telemetria/queue (`queue_telemetry.go`,
     `response.go`) come commit a sé, perché sono grosse e non collegate.
2. **Test prima del commit**: `go test ./DataServer/...` e
   `go test ./RemoteCodex/native/worker-agent-go/...`; nessun test può restare
   rosso per il commit.
3. **Push** di VeloxEditiingg e dei 3 commit RenderingGen (o revert esplicito
   se sono superati).
4. **Deploy** Master 51 e Worker 57, poi registrare nel ticket:
   - SHA distribuito per ciascun servizio;
   - output di una run reale (r17b-like) con `delivery_status: SUCCEEDED`.
5. **Guardia**: `/health` di ogni servizio deve esporre `git_commit`; un
   check di deploy fallisce se il commit atteso non è quello in esecuzione.

## Criteri di accettazione

- `git status --porcelain` vuoto in VeloxEditiingg e RenderingGen.
- Push su `origin/main`; `rev-list --count origin/main...HEAD` = `0 0`.
- Master 51 e Worker 57 espongono lo SHA dei fix e una run di produzione
  completa con consegna Drive.

## Verifica

```bash
git -C VeloxEditiingg status --porcelain
git -C VeloxEditiingg log origin/main..HEAD --oneline
git -C RenderingGen log origin/main..HEAD --oneline
# poi, sui servizi:
curl -sS "$MASTER/health" | jq '.build.git_commit'
curl -sS "$WORKER/health" | jq '.build.git_commit'
```
