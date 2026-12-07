# 16 — Un canale non pubblicabile si scopre alla consegna, non al preflight

**Data:** 2026-12-07
**Priorità:** P1 (spreco di un render completo per un errore deterministico di stato)
**Area:** `POST /api/script/preflight` + catalogo social del Master (`veloxsocial`)
**Impatto:** un `channel_name` che risolve su un canale bloccato/inattivo passa
tutto il preflight e fallisce in `PUBLISHING_DOCUMENTS`, dopo TTS, NLP e render.
**Stato:** COMMITTATO E PUSHATO (2026-12-07, `622e0a873` su `origin/main`) —
test verdi; mancano deploy e verifica live sul Master. Per questo non è chiuso.
**Piano:** [PIANO-COMPLETAMENTO.md](PIANO-COMPLETAMENTO.md) — sezione 07.
**Evidenza:** `go test -count=1 ./internal/platform/veloxsocial ./internal/capabilities/script ./internal/app/wiring/scriptpreflight ./internal/app/modules/script` verde.

## Sintomo

Il preflight validava payload, stock pool e durate, ma non risolveva i
`publishing_targets` che nominano un canale. Il nome veniva risolto solo
all'handoff, contro il catalogo del Master:

```
GET /api/v1/social/channels?workspace_id=N&platform=youtube
→ channels[]: destination_id, channel_name, status, can_publish, block_reason
```

Il risultato è che un canale con `can_publish=false` (o `status != active`, o
senza destinazione) era indistinguibile da un canale buono fino alla fase che
consegna. È la stessa classe del ticket 07: un errore deterministico pagato a
fine pipeline.

## Causa

Due cataloghi diversi:

- l'handoff usava il catalogo del Master (`internal/platform/veloxsocial`);
- il preflight non aveva nessuna porta verso quel catalogo, e con
  `VELOX_FINAL_JOB_SOCIAL_CATALOG=instaedit` la vista legacy
  `/api/v1/publishing/targets` **accetta** canali che il Master poi blocca.

La decisione presa: la pubblicabilità è un **fatto del catalogo Master**, non un
verdetto del preflight. Se il catalogo non è collegato il preflight non deve
inventare né un errore né un ok.

## Fix (implementato)

1. **Catalogo Master espone la pubblicabilità**
   `internal/platform/veloxsocial/client.go`: `Channel` (con `Publishable`,
   `BlockReason`), `ResolveChannel`, matching condiviso `matchChannel`,
   `publishBlock` per `status`/`can_publish=false`/destinazione assente.
   `ResolveDestinationID` ora ci gira sopra con i messaggi invariati.
2. **Porta stretta nel dominio script**
   `internal/capabilities/script/handler_preflight.go`:
   `PublishingTargetPreflightFact`, `PublishingTargetPreflightReader`,
   `SetPublishingPreflight`, `collectPreflightPublishing`; campo
   `preflightPublishing` in `HandlerGenerate`, wiring in `handler_deps.go`
   (`PreflightDeps.Publishing`).
3. **Gate di processo**
   `internal/app/wiring/scriptpreflight/publishing_gate.go`:
   `PublishingChannelReader` → `scriptapi.PublishingTargetPreflightReader`
   (nil se il reader è nil).
4. **Un solo catalogo, scelto una volta**
   `internal/app/modules/script/remote_final_job_catalog.go`:
   `MasterSocialCatalogFromEnvironment`, `newMasterSocialCatalog`,
   `finalJobSocialCatalogSource`; knob `VELOX_FINAL_JOB_SOCIAL_CATALOG`
   (default = Master) registrato in `internal/app/knobs/registry.go`
   (`config/velox-knobs.generated.yaml`, `docs/operations/VELOX-KNOBS.md`
   rigenerati). La credenziale M2M è letta da `masterHandoffCredential()` in
   `remote_final_job_config.go`, la stessa dell'handoff.
5. **Wiring**
   `internal/app/wiring/wire_script.go`: `scriptFlowRuntime.preflightPublishing`
   costruito in `buildScriptFlowRuntime`, passato a `PreflightDeps.Publishing`;
   log `Info` quando il catalogo non è disponibile.
6. **Documentazione**
   `docs/operations/script-generate-payload-schema.md`, sezione
   "Preflight (`POST /api/script/preflight`)": tabella dei verdetti e
   comportamento del knob `instaedit`.

### Verdetti

| caso | verdetto | perché |
|---|---|---|
| nome sconosciuto, ambiguo, `workspace_id` sbagliato, `platform` non supportata, catalogo illeggibile | **errore 422** con la frase con cui l'handoff rifiuterebbe | nessun cambio di stato può renderlo usabile: un preflight verde sarebbe una bugia |
| canale risolto ma non pubblicabile (`can_publish=false`, `status != active`, nessuna destinazione) | **warning** con destinazione e `block_reason` | la destinazione è giusta, il blocco è uno stato che si può togliere; l'handoff resta bloccante |
| solo `destination_id` | **niente** (nessun lookup) | l'id opaco è autorevole |
| target nominato e nessun catalogo collegato | `unverified` (HTTP 200, `ok` assente) | il contratto è stato controllato, il catalogo no |
| `VELOX_FINAL_JOB_SOCIAL_CATALOG=instaedit` | `unverified` | quella vista non sa rispondere sulla pubblicabilità: leggerla sarebbe la divergenza da eliminare |

## Criteri di accettazione

- [x] Il preflight non blocca ma **avvisa**, con destinazione e `block_reason`.
- [x] Il matching unknown/ambiguo resta errore (422), con la frase dell'handoff.
- [x] Nessuna chiamata al catalogo quando il target ha solo `destination_id`.
- [x] Un solo catalogo: preflight e handoff condividono knob e credenziale.
- [x] Test: `handler_preflight_publishing_test.go` (5), `client_test.go` (11 in
      totale), `publishing_gate_test.go` (3), `remote_final_job_catalog_test.go`
      (7). `gofmt`, `go build ./...`, `go vet`, `go test -count=1` verdi sui
      pacchetti toccati.
- [x] Commit in `refactored/` e push su `origin/main` (`622e0a873`) — la
      distribuzione resta nel ticket 03.
- [ ] Deploy del binario che contiene il check, con SHA registrato.
- [ ] Verifica live: la credenziale M2M ha `social.channels.read` e il Master
      restituisce `channels[]` (403 = scope mancante, non "canale assente").
- [ ] Prova end-to-end del warning con un payload che nomina un canale bloccato
      (vedi Verifica).

## Verifica

```bash
# 1. catalogo vero, sola lettura, con la stessa credenziale dell'handoff
#    (`masterHandoffCredential()` in remote_final_job_config.go):
#    workspace_id e platform reali, poi jq '.channels[] | {channel_name, status, can_publish, block_reason}'
#    Un 403 qui = scope `social.channels.read` mancante, non "canale assente".

# 2. warning end-to-end, senza render né submit
VELOX_PREFLIGHT_ONLY=1 refactored/scripts/submit-and-poll.sh PAYLOAD.json PROGETTO

# 3. regressione locale
cd refactored && go test -count=1 ./internal/platform/veloxsocial \
  ./internal/capabilities/script ./internal/app/wiring/scriptpreflight \
  ./internal/app/modules/script
```

Nota: uno script con `final_job=true` deve avere `output.render.enabled=true`,
altrimenti il preflight risponde 400 prima di arrivare ai canali. Un payload con
nomi e senza catalogo risulta `unverified` e `submit-and-poll.sh` non lo invia
(coerente: l'handoff fallirebbe).

## Cosa resta

1. ~~Commit + push~~ (fatto: `622e0a873`). La distribuzione resta nel ticket 03.
2. **Deploy** e registrazione dello SHA distribuito.
3. **Verifica live** dello scope `social.channels.read` e del warning su un
   canale realmente bloccato.
4. **Dry-run del compilatore** (ticket 07): resta aperto e separato. Questo
   ticket copre solo la pubblicabilità, non asset, binding, griglia frame,
   `avcC` o sottocartella Drive.
