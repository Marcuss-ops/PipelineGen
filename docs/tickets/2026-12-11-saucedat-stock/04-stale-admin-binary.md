# 04 — `bin/admin` stale: facts scritti senza `video_first_packet_pts_known`

## Sintomo

Dopo il primo repair dei clip (`admin index-drive-clip --asset-id`), il
metadata conteneva:

```json
{
  "video_first_packet_pts_time": "0.021000",
  "video_gop_aligned": "true",
  "video_extradata_sha256": "7201ce80..."
}
```

ma **non** `video_first_packet_pts_known`. Il calcolo di `assembly_ready`
richiede il flag `_known=true`; senza di esso il clip resta
`assembly_ready=false` anche se il PTS è stato misurato.

Dopo la ricompilazione:

```bash
go build -o bin/admin ./cmd/admin
```

lo stesso reindex scrive `video_first_packet_pts_known=true` e il clip diventa
pronto (quando il PTS è 0).

## Causa radice

`bin/admin` era stato compilato da un commit precedente all'aggiunta del campo
`FirstPacketPTSKnown` in `assemblyready.VideoFacts.Metadata()`. Il binario
vecchio:

- leggeva il PTS con ffprobe;
- scriveva `video_first_packet_pts_time`;
- non conosceva la chiave `_known` e quindi non la scriveva.

Il server era stato riavviato con un build nuovo alle 09:34, ma `bin/admin`
non era stato ricompilato: due artefatti diversi dello stesso repository
convivevano.

## Evidenza

1. Il server (`/api/...`) e `bin/admin` rispondevano con comportamenti diversi
   sugli stessi byte: il primo calcolava `assembly_ready` con il flag
   `_known`, il secondo scriveva solo `pts_time`.
2. Dopo `go build -o bin/admin ./cmd/admin`, lo stesso identico reindex ha
   scritto `video_first_packet_pts_known=true`; prima della ricompilazione la
   chiave non compariva nel metadata.
3. Il server era stato riavviato con un build nuovo, `bin/admin` no: due
   artefatti dello stesso repository ma di commit diversi.

## Impatto

- Diagnosi fuorviante: sembrava un bug del committer o del catalogo, mentre era
  un binario vecchio.
- Tutti i repair eseguiti con quel binario hanno lasciato i clip in
  `assembly_ready=false` pur avendo misurato il PTS.
- Rischio permanente: qualunque operatore che usa `bin/admin` da un checkout
  aggiornato ma con binario vecchio ripete l'errore.

## Fix completo

### Passo 1 — Ricompilare e verificare

```bash
cd refactored
go build -o bin/admin ./cmd/admin
./bin/admin --version   # se esiste; altrimenti go version -m bin/admin
go version -m bin/admin | grep -E 'vcs.revision|vcs.time'
```

Confrontare `vcs.revision` con `git rev-parse HEAD`. Devono coincidere.

### Passo 2 — Guardia nel comando

Aggiungere a `cmd/admin` un controllo di versione all'avvio:

- `debug.ReadBuildInfo()` per leggere `vcs.revision`/`vcs.modified`;
- se `vcs.modified=true` o la revisione non è nota, loggare un warning
  esplicito ("binary built from a dirty/unknown tree");
- opzionale: `--require-clean` che fallisce se il binario non è pulito.

Non bloccare i comandi di emergenza: warning + codice di uscita dedicato solo
con il flag.

### Passo 3 — Rendere impossibile l'errore in operatività

- Nel runbook (`docs/operations/media-clip-discovery-and-review.md` o runbook
  stock) sostituire `./bin/admin` con `go run ./cmd/admin` per i repair una
  tantum, oppure aggiungere `make admin` come prerequisito.
- Negli script `scripts/with-velox-media-env` aggiungere un check
  `git rev-parse HEAD` vs `go version -m bin/admin` e un warning se divergono.
- CI: pubblicare il binario come artifact dello stesso commit del server; il
  deploy deve usare quel binario, non uno locale.

## Verifica

```bash
scripts/with-velox-media-env ./bin/admin index-drive-clip \
  --asset-id planner:3030316537663739:3
curl -sS -G "$BASE/api/assets/operator/assets/planner:3030316537663739:3" \
  -H "X-Velox-Admin-Token: $TOKEN" | jq \
  '.metadata.video_first_packet_pts_known, .metadata.video_first_packet_pts_time'
# "true", "0.000000" (dopo normalizzazione) oppure "0.021000" (prima)
```

## Prevenzione

- Un solo modo documentato di eseguire admin: dal commit corrente.
- Il server e `bin/admin` devono esporre la stessa revisione in `/api/health`
  e in `admin version`; un test di smoke può confrontarle.

## Stato e chiusura residua (2026-12-11)

**Stato:** `CHIUSO-CODICE/TEST`, ma il binario live ha ancora revisione dirty/stale secondo [RUN-20261211](RUN-20261211.md). Per completare: (1) attendere `main` pushabile e checkout pulito; (2) ricostruire `bin/admin` dalla revisione pubblicata seguendo la procedura di release; (3) controllare `admin build-info` e `--require-clean` contro HEAD; (4) eseguire il reindex campione e accertare che il probe scriva `video_first_packet_pts_known`; (5) riportare PID/revisione/hash del binario e health check. Non riusare il binario dirty attuale come prova di chiusura.
