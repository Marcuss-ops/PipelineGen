# Saggezza — canonicalizzazione e reindicizzazione (2026-12-09)

Stato di partenza misurato sul catalogo (2286 video, 41,5 GB):

| stato | clip | peso |
|---|---:|---:|
| assembly-ready e indicizzate | 181 | 1,1 GB |
| indicizzate ma senza fatti di bitstream (non verificabili) | 2041 | 39,5 GB |
| non presenti in catalogo (sezioni De Gennaro / Galimbe) | 64 | 0,9 GB |

`run_all.sh` percorre le 134 sottocartelle top-level del root Saggezza
(`1zXTzVAzeveuzDJvwRL5lDQSDtlxmXiK4`) con `admin ingest-stock-folder`:

- sonda ogni video; ricodifica solo quelli fuori `VELOX_ASSEMBLY_READY_V1`
  e li sostituisce su Drive in place (stesso file ID);
- indicizza i byte serviti, quindi il catalogo porta i fatti misurati;
- `--reuse-yt-identity` (default) fa sì che un file
  `yt_<video>_<start>_<end>_vN_<slug>.mp4` aggiorni la riga YouTube che già
  possiede, invece di creare un secondo asset con il Drive ID;
- il mirror locale viene cancellato a ogni cartella e il runner si ferma se
  il disco scende sotto `MIN_FREE_GB` (default 12).

Log: `run.log` (una riga `START`/`DONE`/`FAIL` per cartella, più una riga
`OK`/`FAIL` per file). Un `FAIL` può essere una cartella senza video:
il comando lo dichiara con `contains no video files`.

Riprendere: rilanciare `run_all.sh` è sicuro (idempotente: i file già
canonici vengono solo riletti e reindicizzati). Inventario di controllo:
`./scripts/with-velox-auth python3 ops/jobs/saggezza_canonical_20261209/inventory.py`
(scrive `/tmp/saggezza_status_v2.jsonl`).
