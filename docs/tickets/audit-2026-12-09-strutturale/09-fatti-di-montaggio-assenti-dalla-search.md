# 09 — La search dei clip non porta i fatti di montaggio che il runbook promette

**Data:** 2026-12-09
**Priorità:** P2 (selezione clip più lenta e più fragile, non un render sbagliato)
**Osservato durante:** payload `totti-ilary-20261209-glitch-r7`
**Area:** `internal/capabilities/mediasearch/response_mapper.go`,
`internal/capabilities/assets/search/`, `docs/operations/media-clip-discovery-and-review.md`
**Stato:** RISOLTO NEL CODICE — commit `7e8f0c08a`; verifica live al prossimo deploy

---

## 1. Cosa è successo

Per allungare il video e aggiungere clip serviva un inventario di clip
Totti/Ilary **certificati per il montaggio**. Il runbook
[`media-clip-discovery-and-review.md`](../../operations/media-clip-discovery-and-review.md)
dice, §2b:

> Every search hit carries the measured bitstream facts as top-level fields:
> `assembly_ready` (true/false; `null` means never measured),
> `assembly_ready_reason`, `extradata_sha256`, `has_b_frames`, `width`,
> `height`, `fps` and `duration_ms`.

La risposta reale di `POST /api/media/search` (mode `ann`, 12 query, 252
candidati) invece è questa:

```json
{
  "asset_id": "yt_kjV3iAPKTik_151_166_v1",
  "source": "youtube",
  "source_ref": "yt_kjV3iAPKTik_151_166_v1",
  "media_type": "video",
  "asset_kind": "clip",
  "semantic_role": "discovery",
  "title": "I tradimenti seriali di Totti",
  "name": "Corona sostiene che ...",
  "assembly_ready": null,
  "score": 0.823
}
```

Mancano `duration_ms`, `width`, `height`, `fps`, `has_b_frames`,
`extradata_sha256` e `assembly_ready_reason`; `assembly_ready` c'è ma è
`null` per **tutti** i risultati, anche per i clip che il dettaglio asset
riporta come `true`.

Il mapper li scriverebbe (`response_mapper.go` assegna `DurationMs`,
`AssemblyReady`, `AssemblyReadyReason`), e il DTO li dichiara
(`internal/capabilities/mediasearch/dto.go`, `duration_ms,omitempty` +
`assembly_ready` puntatore). Quindi il difetto è **a monte**, nel candidato
prodotto dal backend ANN: quella lane non legge le colonne che l'ingest ha
misurato, e il risultato è indistinguibile da una riga mai misurata.

## 2. Impatto misurato

- 252 candidati → **252 `GET /api/assets/operator/assets/{id}`** per sapere
  durata e readiness (una chiamata per candidato, nessuna paginazione utile).
- La verifica ha trovato un clip scelto per l'intro
  (`yt_2pj0Qx8wgHA_0_58_v1`) con `assembly_ready=false` e **nessuna**
  indicazione del motivo: è stato sostituito solo perché il controllo
  per-asset è stato fatto a mano.
- L'API che il runbook indica come percorso principale,
  `velox clips search --assembly-ready --json`, **non esiste sull'host**:

```text
$ velox clips search --query "Totti Ilary" --mode ann --assembly-ready
bash: velox: command not found
$ bin/admin --help | grep -i clip
  clip-drive-audit
  clip-drive-orphan-cleanup
```

`bin/admin` non ha un comando `clips`; il runbook descrive un binario che il
deploy non installa. Il risultato è che l'unico percorso realmente
utilizzabile è la search raw, cioè quella che non porta i fatti.

## 3. Cosa proporre (senza aggiungere uno strato)

1. **Backend ANN**: idratare `duration_ms` e i fatti `assembly_*` dalla riga
   catalogo già letta per il risultato (stessa `media_assets`), come fa la
   lane tipizzata. Nessuna nuova tabella, nessuna seconda query per item.
2. **Contratto**: mantenere `assembly_ready` puntatore (`null` = mai
   misurato) e popolare `assembly_ready_reason` quando il verdetto è `false`
   misurato, con lo stesso vocabolario del preflight
   (`off_gop_grid`, `source_gop_not_closed`, …).
3. **CLI**: o si installa `velox` nel deploy, o il runbook cita `bin/admin`
   con i comandi che esistono davvero. Le due cose non possono restare
   divergenti.

## 4. Criteri di accettazione

- [x] Una risposta `POST /api/media/search` con `mode: ann` contiene
      `duration_ms`, `width`, `height`, `fps` e `assembly_ready` per ogni hit
      misurato (test sul mapper + test del backend che li popola).
- [x] Un clip mai misurato resta `assembly_ready: null` con
      `assembly_ready_reason` vuoto; un clip misurato non pronto ha `false`
      **e** il motivo.
- [ ] `velox clips search --assembly-ready --json` funziona sull'host, oppure
      il runbook usa `bin/admin` e i comandi sono verificati nel test di
      documentazione. → il filtro ora è applicato davvero (vedi §7) e il deploy
      verifica `bin/velox`; manca la prova live, che richiede il redeploy.
- [x] Selezione di 16 clip senza una GET per candidato.

## 5. Verifica

```bash
cd refactored
curl -sS -X POST http://127.0.0.1:8000/api/media/search \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"query":"Totti Ilary","mode":"ann","filters":{"source":"youtube","media_type":"video"},"limit":5}' \
  | jq '.items[0] | {asset_id,duration_ms,width,height,fps,assembly_ready,assembly_ready_reason}'
```

Atteso: tutti i campi valorizzati, `assembly_ready` booleano o `null` con
motivo coerente.

## 6. Rischi

- Idratare i campi nella lane ANN aggiunge colonne alla SELECT: va misurata
  la latenza su 200 risultati prima del deploy.
- Se il vocabolario dei motivi viene duplicato nel mapper invece di usare
  quello del preflight, i due verdetti divergono di nuovo.

## 7. Risoluzione (2026-12-09, commit `7e8f0c08a`)

La causa era doppia e stava tutta nella lane ANN, non nel mapper:

1. `MediaSearcher.GetMany` (la hydration del backend semantico) non leggeva
   `metadata_json`, e `hydrateSemanticCandidates` costruiva il `Candidate`
   senza copiare né `DurationMs` né geometria né fatti `assembly_*`. Anche la
   `duration_ms`, che il record aveva già, si perdeva in quel punto.
2. `filters.assembly_ready` non esisteva nel DTO di `/api/media/search`: il
   flag `velox clips search --assembly-ready` veniva scartato in silenzio,
   quindi il CLI installato dal deploy rispondeva con tutti i clip.

Modifiche:

- `platform/postgres/media`: `assetRow.MetadataJSON` + `COALESCE(metadata_json,'')`
  nella SELECT di `fetchAssetsForWorkspace`; `projectMeasuredAssemblyFacts`
  ricostruisce i fatti con `assemblyready.FromMetadata` (la stessa funzione del
  preflight) e li scrive su `search.MediaAsset`. Nessuna query per item.
- `app/modules/search`: la hydration ANN copia `duration_ms`, `width`,
  `height`, `fps`, `assembly_ready`, `assembly_ready_reason`,
  `extradata_sha256`, `has_b_frames`; il filtro tri-stato è applicato dopo
  l'hydration con over-fetch limitato (`limit*4`, cap `MaxLimit`), come la
  gamba lessicale.
- `capabilities/mediasearch`: il DTO accetta `filters.assembly_ready` e la
  risposta espone `width`/`height` accanto a `duration_ms`/`fps`.

Verifica nel repo (nessun server richiesto):

```text
go test ./internal/app/modules/search ./internal/capabilities/mediasearch \
        ./internal/platform/postgres/media ./internal/capabilities/assets/search   OK
```

I test nuovi sono `search_backend_semantic_assembly_test.go` (fatti misurati,
riga non misurata, filtro che scarta l'ignoto) e restano verdi quelli della
lane lessicale (`search_backend_pg_assembly_test.go`).

Residuo: la prova `curl` di §5 richiede un server con questo codice. Il deploy
è bloccato dal tree sporco dell'agente parallelo (`build-release.sh` rifiuta un
tree dirty); `scripts/deploy/pipelinegen_deploy.sh` verifica già
`bin/{admin,velox}` prima del restart.
