# 12 — Canary Belén: ordine di esecuzione, contesa stock e criteri di chiusura

**Data:** 2026-12-11
**Priorità:** P0 (è la prova che chiude la wave; senza canary i ticket restano `CHIUSO-CODICE`)
**Area:** `ops/jobs/belen_stefano_20261211/01-*.generate.json`,
`scripts/submit-and-poll.sh`, `docs/operations/script-generate-payload-schema.md`,
`docs/tickets/belen-stefano-postmortem-20261211/01-stock-pts-videofacts.md`
**Stato:** `APERTO — non eseguito`
**Evidenza:** nessun run con i fix 06/07/09; i cinque payload sono in
`ops/jobs/belen_stefano_20261211/`; il preflight del 2026-12-11 era bloccato
da 21 errori PTS (ticket postmortem 01).

## 1. Scopo

Questo ticket è il runbook operativo, non un altro fix di codice. Serve a:

1. mettere in fila i fix P0 (06, 07, 09, 11 minimo) e il pool (08) senza
   mescolarli;
2. eseguire **un solo** canary, con i cinque payload corretti ma una sola
   storia;
3. raccogliere le prove che chiudono i ticket: job ID, conteggi, SHA,
   provider, durata, Drive, CAS;
4. evitare la contesa con `media.stock` che ha già causato il timeout di
   `render_audio_plan` (`4e9b1ba7`).

## 2. Precondizioni (non negoziabili)

- [ ] `06` applicato: `entityImageSurfaceEnabled` tiene accesa la lane in
      `explicit_only`; payloadcheck rifiuta `images=disabled` + entity.
- [ ] `07` applicato: `Domenica In`/`L'ambiente di Amici` non producono
      portrait; Belén/Stefano sì.
- [ ] `09` mergiato: `bb7bd4e49` è antenato dello SHA distribuito e
      `isCASContentAddressPath` è corretto.
- [ ] `11` minimo: `Selected=0` con `required=true` fallisce; i contatori
      `entity_image_trace` sono presenti.
- [ ] `08` applicato o, se non pronto, il canary usa il catalogo caldo e
      `max_per_entity=5` allineato.
- [ ] Nessun job `media.stock` in esecuzione; `/ready` con 0 job attivi.
- [ ] Il preflight dei 21 PTS è risolto (ticket postmortem 01). Se non lo è,
      **fermarsi**: nessun fix immagini può superare il preflight.

## 3. Ordine di esecuzione

### 3.1 Build e test mirati

```bash
cd refactored
git rev-parse HEAD
git merge-base --is-ancestor bb7bd4e49 HEAD && echo "CAS fix in HEAD"
go test ./internal/capabilities/scripts/vidrush -run \
  'EntityImage|ExplicitOnly|CAS|Canonical|Pool' -count=1
go test ./internal/capabilities/scripts/payloadcheck -count=1
go test ./internal/capabilities/scripts/finaljob -count=1
go build ./cmd/...
```

Registrare SHA e output nel ticket. Se un test fallisce, non si parte.

### 3.2 Payload

Un solo file: `01-belen-stefano-storia-completa.generate.json`.

```bash
f=ops/jobs/belen_stefano_20261211/01-belen-stefano-storia-completa.generate.json
jq -e '
  .items[0].overlay_categories.images == "enabled"
  and .items[0].media_plan.extraction.entity_images.enabled == true
  and .items[0].media_plan.extraction.entity_images.scope == "per_scene"
  and .items[0].media_plan.extraction.entity_images.max_per_entity == 5
  and .items[0].media_plan.provider_policy.internet_images == "enabled"
' "$f" >/dev/null
```

Se `explicit_only` resta, il fix 06 deve essere nel binario. Se si vuole
misurare anche la lane contestuale, usare un secondo payload con
`image_search_mode="automatic"` e `overlay_categories.images="enabled"`:
non è il canary P0 (ticket 10).

### 3.3 Preflight (senza submit)

```bash
VELOX_PREFLIGHT_ONLY=1 scripts/submit-and-poll.sh \
  ops/jobs/belen_stefano_20261211/01-belen-stefano-storia-completa.generate.json \
  <project>
```

Deve uscire 0. Se esce 1:

- errori PTS/assembly-ready → fermarsi e chiudere il ticket postmortem 01;
- errori payload → correggere il payload, non usare `force`;
- errori CAS/Drive → ticket 09.

### 3.4 Admission: niente stock concorrenti

Il timeout di `render_audio_plan` in `4e9b1ba7` è stato attribuito a tre job
`media.stock` in parallelo sulla stessa CPU. Non alzare i timeout: usa
l'admission esistente.

```bash
# jobs attivi (sostituire con il comando del progetto)
curl -sS "$VELOX_BASE_URL/api/v1/jobs?status=RUNNING" -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" |
  jq '[.jobs[] | select(.kind|test("stock";"i"))] | length'
```

Atteso: `0`. Se non è 0, attendere o accodare lo stock a priorità inferiore.
Non serializzare permanentemente tutta la piattaforma: è una regola del
canary, non una policy globale.

### 3.5 Submit e polling

```bash
scripts/submit-and-poll.sh \
  ops/jobs/belen_stefano_20261211/01-belen-stefano-storia-completa.generate.json \
  <project> belen-entityimages-r1 3600
```

Registrare:

- `job_id`;
- `submitted_at`, `finished_at`, durata;
- stato finale (`SUCCEEDED`/`FAILED`);
- `drive_file_id` e link;
- SHA del binario/Worker.

### 3.6 Verifica del risultato

```bash
jq '{
  detected: .overlay_audit.detected_entity_count,
  pipeline: .overlay_audit.entity_images.pipeline,
  coverage: .overlay_audit.entity_images.coverage,
  missing: .overlay_audit.entity_images.missing_entities,
  trace: [.segments[] | {scene: .scene_id, trace: .entity_image_trace}],
  planned_images: [.overlay_audit.planned_overlays[]? | select(.kind|test("image";"i"))] | length,
  image_items: [.overlay_plan.items[]? | select(.kind|test("image";"i"))] | length,
  refs: [.overlay_plan.items[]? | select(.kind|test("image";"i")) | (.asset_refs|length)]
}' /tmp/canary-result.json
```

Soglie minime:

| Metrica | Soglia | Se fallisce |
|---|---|---|
| `detected_entity_count` | `> 0` | ticket 01 (cache/estrazione) |
| `pipeline.retrieved` | `>= 15` | ticket 02/06 |
| `pipeline.verified` | `>= 12` | gate identità/materializer |
| `pipeline.bound` | `>= 10` | planner/binder |
| provider distinti | `>= 2` | ticket 02 |
| SHA distinti | `>= 10` | deduplica/3× stesso file |
| scene con `bound > 0` | `>= 12/13` | ticket 08 |
| `image_items` | `> 0` | overlay compiler |
| `asset_refs` non vuoti | tutti gli image item | binder/plan |
| `coverage.primary_missing` | `0` | ticket 11 |
| durata | `>= 30 min` | durata/contratto |
| CAS corrotti | `0` | ticket 09 |

Comando per i provider:

```bash
jq '[.segments[].assets.candidates[]
     | select(.provider|test("searxng|wikimedia_commons|wikipedia|duckduckgo"))
     | .provider] | group_by(.) | map({provider: .[0], n: length})' \
  /tmp/canary-result.json
```

Comando per gli SHA:

```bash
jq '[.overlay_plan.items[]? | select(.kind|test("image";"i"))
     | .asset_refs[]?.sha256] | unique | length' /tmp/canary-result.json
```

### 3.7 Verifica CAS

Prima e dopo la verifica di un asset già pubblicato:

```bash
sha256sum data/cas/5a/50/<sha>
stat -c '%Y %s' data/cas/5a/50/<sha>
# eseguire la verifica/lettura
sha256sum data/cas/5a/50/<sha>
stat -c '%Y %s' data/cas/5a/50/<sha>
```

Atteso: identici. Se cambiano, il fix 09 non è nel binario o il path check è
ancora invertito.

### 3.8 Revisione visiva

Non basta `SUCCEEDED` e `bound > 0`. Il primo video Belén è risultato
riuscito pur non avendo immagini. Controllare:

- l'immagine è presente nel piano **e** nel video renderizzato;
- il soggetto è la persona giusta (Belén/Stefano), non un gruppo, una
  nazionale di pallamano o un paesaggio;
- le immagini non sono tutte la stessa foto;
- le scene 4–13 hanno immagini;
- la card persona e l'overlay di scena non si sovrappongono.

Campionare almeno 2 scene per ogni terzo del video e annotare timestamp.

## 4. Criteri di chiusura dei ticket

| Ticket | Prova minima per `CHIUSO` |
|---|---|
| 06 | test `explicit_only` verde + canary con `retrieved > 0`, `bound > 0` |
| 07 | test `Domenica In`/`Leonardo` verdi + canary senza `SEARCH_EMPTY` su non-persone |
| 08 | 12/13 scene con `bound > 0`, 10 SHA distinti, nessun re-download a caldo |
| 09 | `bb7bd4e49` antenato dello SHA live, SHA/mtime CAS invariati, 0 corrotti |
| 10 | test due lane + un secondo canary con `automatic` (P1) |
| 11 | test gate + `entity_image_trace` nel risultato + `primary_missing=0` |
| 12 | job ID, metriche, Drive, revisione visiva nel ticket |

Un ticket senza questi dati resta `CHIUSO-CODICE` o `APERTO`, non `RISOLTO`.

## 5. Matrice di accettazione (dal report, sezione 14)

| Test | Risultato atteso | Dove si misura |
|---|---|---|
| `Domenica In` | nessuna query portrait | test 07 + trace |
| `Stefano De Martino` | nessun falso rifiuto da preposizioni | test 07 |
| Belén in più scene | riuso dell'identità canonica | `pipeline.bound`, trace |
| Pool verificato disponibile | zero download non necessari | contatore provider |
| Immagine contestuale | non sostituisce il ritratto | test 10 |
| Scena senza entità | nessuna immagine forzata | trace `NO_QUERY` |
| Entità secondaria senza foto | degrado secondo policy | audit `optional_missing` |
| Entità primaria senza foto | fallimento anticipato | test 11 + pre-TTS |
| Overlay disabilitati | nessuna acquisizione inutile | payloadcheck |
| Verifica CAS | zero mutazioni | SHA/mtime |
| Video finale | immagini coerenti | revisione visiva |
| Retry delivery | nessuna ripetizione del render | log/checkpoint |

## 6. Abort e rollback

Abortire il canary, senza toccare gli altri job, se:

- il preflight fallisce per PTS (non è un problema immagini);
- `render_audio_plan` va in timeout con stock concorrenti (riprogrammare,
  non alzare i timeout);
- un primary missing fa fallire il gate (correggere il payload o il
  linking, non disattivare il gate);
- la CAS cambia SHA (fermarsi e ripristinare il binario precedente).

Rollback del payload: `git diff` inverso sul solo file 01. Rollback del
binario: ridistribuire lo SHA precedente; i job sono idempotenti per
`idempotency_key`, non riusare la stessa chiave per un payload cambiato.

## 7. Dipendenze

- **06, 07, 09, 11**: bloccanti.
- **08**: raccomandato; senza pool il canary può passare ma non scalare alle
  13 scene.
- **10**: fuori dal canary P0; secondo giro.
- **Postmortem 01**: il preflight PTS è un prerequisito esterno a questa
  wave.
