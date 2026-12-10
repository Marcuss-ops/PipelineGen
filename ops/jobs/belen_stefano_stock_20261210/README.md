# Stock Belén Rodríguez / Stefano De Martino — 2026-12-10

Stato dei due run stock e ripristino dei metadati editoriali sulle 35 clip
indicizzate il 5 dicembre.

## Run stock

| Gruppo | Job | Esito |
|---|---|---|
| Belén (9 sorgenti) | `job_1796887455296982462_acccafa2` | `SUCCEEDED` — 135 clip |
| Stefano (8 sorgenti) | `job_1796887455328492130_cd8b434e` | `FAILED` — timeout staging su `JBuQ7mfZ_-w` |
| Stefano retry | `job_1796888125119430982_202a848a` | `SUCCEEDED` — 120 clip |

Destinazione: subdir `20261210-belen-stefano-stock`
(`1hqb3MCsWJxkm_HbWg6S7RKmsbtWtYCBQ`) dentro `Belén Rodríguez e Stefano De Martino`
(`1TQT3K3fZwM1Fy6k4LhQe47mWGVRY0tuj`). Payload: `belen.stock-run.json`,
`stefano.stock-run.json`.

Il retry Stefano è passato con lo stesso payload: la differenza è la cache
sorgenti riscaldata dal primo tentativo. I difetti di fondo restano tracciati in
`docs/tickets/stock-belen-stefano-20261210/` (ticket 01–06).

## Ripristino metadati delle 35 clip del 2026-12-05

Le 35 clip Belén/Stefano caricate il 5 dicembre erano state reindicizzate dal
run canonico del 9 dicembre con nomi generici (`clip 01`, source `clip_drive`,
`group` e `tags` vuoti). I manifest editoriali originali sono in
`ops/jobs/saggezza_clips_20261205/manifests/belen-*.json` (35 file, 17 Belén +
18 Stefano) e coprono esattamente i 35 Drive file id.

Ripristino eseguito con il percorso canonico (`index-drive-clip` trova la riga
per Drive file id e riscrive i campi editoriali dal manifest):

```bash
cd refactored && set -a; . ./.env; set +a
for m in ops/jobs/saggezza_clips_20261205/manifests/belen-*.json; do
  ./bin/admin index-drive-clip --manifest "$m"
done
```

Esito: **35/35 OK, 0 fail** (`reindex/summary.log`, log per clip in `reindex/`).
Verifica campionaria su `1K4wzOjCG_Z3lQdVTDekKS451tz-S98Cs`,
`1LH-Fv8u6DQg-KTERdf5GBGEL0KJ_y9MX`, `1LZ3UK8JaJVs82z9Agj2tWkqsxOxHrzXw`,
`16uNE159th42S2WkJGQUoUoiQsvbLTedJ`:

- `name` = titolo editoriale del manifest (es. «La “cattiva” dietro le quinte»)
- `source` = `youtube`
- `index_state` = `INDEXED`
- ricerca ANN: `Belen cattiva dietro le quinte Belve` → primo risultato l'asset
  ripristinato (score 0,87)

Limite noto: il commit canonico (`persistence.CommitRequest`) non porta `group`
né `tags`; quei due campi restano vuoti sulla riga anche dopo il ripristino. La
ricerca funziona perché nome, description e search_text sono riallineati. La
copertura completa di `group`/`tags` richiede una modifica al committer (non
fatta in questo run).
