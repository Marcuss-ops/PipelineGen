# 04 — Durata container usata al posto dello stream video

**Data:** 2026-12-11
**Priorità:** P0 (rifiuta il packet-copy dopo il render)
**Area:** `cmd/admin/internal/drive/index_drive_clip.go`,
`internal/capabilities/scripts/finaljob/final_job_compiled_plan_assets.go`
**Stato:** codice in `d177b02c1`; re-index della clip storica, sostituzione dei
file troncati e deploy ancora aperti.

## 1. Sintomo

`clip_012.mp4` era fisicamente **3.333 s** (80 frame a 24 fps), ma il catalogo
dichiarava **4.021 s** (durata del container, che include la coda audio). Il
Producer chiedeva 91 frame (3.792 s) e il Master rifiutava:

```text
video.assemble.copy.v1: invalid compiled render plan:
video_tracks[0].segments[29]: source_range_out_of_bounds
(expected source_in_us + source_duration_us <= 3333334, observed 0 + 3791666)
```

Quattro job della wave sono morti così (`run_0021e023…`, `run_b41784ce…`,
`run_c26646cc…`, `run_f971539c…`).

## 2. Evidenza verificata

- DB: errore `source_range_out_of_bounds` con `3333334` vs `3791666`.
- `index_drive_clip.go` ora usa `facts.StreamDuration` (non
  `ProbeSoundEffectDuration`/`format=duration`) e registra
  `container_duration_ms`, `video_duration_mismatch`.
- `reconcileFinalJobPlanAssetDurations` limita la durata runtime con
  `asset.DurationUS = duration` solo se `duration < asset.DurationUS`; non
  allarga mai la finestra.
- Il Producer live è ancora `73329a0e0`: il fix non è in esecuzione.
- La riga storica `1s5HoXBktuFJbQJ9e5Wyi_E_0XQib-gcZ` può essere ancora
  `ACTIVE` con 4.021 ms (re-index incompleto della sessione).

## 3. Causa

1. L'indicizzazione usava `ffprobe format=duration` (container) invece di
   `v:0` stream duration.
2. Il primo fix della sessione (`d6a65079d`) aveva il verso sbagliato:
   sovrascriveva la durata fisica con quella del piano, allargando la
   finestra invece di limitarla.
3. Il re-index aveva coperto la nuova copia di `clip_012` e i due
   `clip_001`, ma non la vecchia riga `1s5…`, lasciando un asset attivo con
   la durata sbagliata.
4. Il preflight non segnalava lo scarto container/stream.

## 4. Procedura completa

### Passo 1 — Re-index completo della riga storica

```bash
cd refactored
go run ./cmd/admin index-drive-clip \
  --asset-id 1s5HoXBktuFJbQJ9e5Wyi_E_0XQib-gcZ
```

`--asset-id` riusa il Drive ID e il manifest della riga esistente e
preserva ID e campi editoriali (`index_drive_clip.go:70-130`). Se il file
Drive è stato sostituito, passare anche `--drive-file-id <nuovo-id>` solo
dopo aver verificato il binding (`validateReindexBinding`).

Verificare nel catalogo:

```sql
SELECT id,
       metadata_json->>'video_stream_duration_ms' AS stream_ms,
       metadata_json->>'container_duration_ms' AS container_ms,
       metadata_json->>'video_duration_mismatch' AS mismatch,
       metadata_json->>'video_probe' AS probe
FROM media_assets
WHERE id = '1s5HoXBktuFJbQJ9e5Wyi_E_0XQib-gcZ';
-- atteso: stream_ms=3333, container_ms=4021, mismatch=true, probe=ffprobe
```

Se l'asset è su Drive e il file è troncato, riscaricare la sezione dalla
sorgente e pubblicare un nuovo SHA (ticket 02); non correggere il metadata a
mano.

### Passo 2 — Sostituire i 3 MP4 troncati

- `clip_012.mp4` (3.333 s invece di 4.021 s);
- i due `clip_001.mp4` da 1.167 s.

Per ciascuno: nuovo cut dalla sorgente, probe, pubblicazione con nuova
identità, `reconcile-drive-identities --apply`, aggiornamento dei payload.

### Passo 3 — Deploy del Producer

```bash
cd refactored
go build ./cmd/... ./internal/... ./pkg/...
# build isolata secondo il runbook
curl -fsS localhost:8000/ready | jq '{git_sha,git_dirty,build_time}'
# atteso: git_sha = c9a57c133 o successivo, dirty=false
```

Solo dopo il restart la riga `d177b02c1` è autoritativa.

### Passo 4 — Impedire il ritorno del widen

In `final_job_compiled_plan_assets.go`:

- la riconciliazione è un **bound**, non un override:
  `if duration > 0 && (asset.DurationUS <= 0 || duration < asset.DurationUS) { asset.DurationUS = duration }`;
- se due runtime asset concordano sullo SHA ma non sulla durata → errore, non
  scelta arbitraria;
- se `source_in + source_duration > asset.DurationUS` → errore tipizzato
  `FINAL_JOB_SOURCE_WINDOW_EXCEEDS_ASSET`, con asset ID e durata.

Test obbligatori:

```bash
go test ./internal/capabilities/scripts/finaljob/ -run 'Duration|Window|Reconcile' -count=1
```

Casi: 80 frame @24 fps + container 4.021 s → piano 3.333 s; runtime 4.021 +
catalogo 3.333 → resta 3.333; runtime 3.333 + catalogo 4.021 → resta 3.333;
due runtime discordanti → errore.

### Passo 5 — Preflight

Aggiungere un warning bloccante quando
`container_duration - stream_duration > 250 ms`:

```text
FRAME_ALIGNMENT: clip <id> container=4021ms stream=3333ms (delta=688ms);
usa la durata dello stream o ri-taglia la sorgente
```

Il warning non deve impedire un asset già certificato, ma deve comparire nel
payload report e nel preflight HTTP prima del submit.

## 5. Verifica

```bash
cd refactored
go test ./internal/kernel/media/ -count=1
go test ./internal/capabilities/scripts/ -count=1
go test ./internal/capabilities/scripts/finaljob/... -count=1
go test ./internal/platform/postgres/media/ -run Drive -count=1
```

Live: un payload con `clip_012` deve arrivare a `SUCCEEDED` senza
`source_range_out_of_bounds`; il result deve riportare la durata 3.333 s.

## 6. Criteri di accettazione

- [ ] La riga `1s5…` ha `video_stream_duration_ms=3333` e
      `video_duration_mismatch=true`.
- [ ] I 3 MP4 troncati sono sostituiti e i vecchi SHA sono superseded.
- [ ] Il Producer live contiene `d177b02c1` o successivo.
- [ ] Il reconcile non allarga mai una finestra; il test anti-widen è verde.
- [ ] Zero `source_range_out_of_bounds` nella run di verifica.
- [ ] La prova live è nel ticket.

## 7. Rollback e rischi

- Il re-index non distruttivo può essere annullato ripristinando il backup
  della riga; non cancellare l'asset.
- Non usare `format=duration` come fallback: se lo stream non è misurabile,
  l'asset non è packet-copy e deve fallire, non indovinare.
- Un clamp silenzioso nasconde un asset sbagliato: registrare sempre
  `duration_mismatch` e l'ID nel result.
