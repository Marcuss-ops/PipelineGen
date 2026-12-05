# Stock pool: il fallimento arriva solo in `PUBLISHING_DOCUMENTS` dopo l'85%

**Status:** OPEN — il preflight non valida la risolvibilità del pool
**Priority:** P1 (spreco di render e tempo operativo)
**Area:** Preflight / final job / stock pool
**Observed:** 2026-12-04T20:30Z
**Job:** `job_1796415375126587576_d1e0a41e`
**Payload:** `ops/jobs/de_gennaro_contorno_20261204/saviano-reazione-20261204/saviano-reagisce-contorno-de-gennaro-20261204.generate.json`

## Evidenza

Il job ha completato script, voiceover e render fino all'85% e poi è fallito in
`PUBLISHING_DOCUMENTS`:

```text
remote final job: remote job job_c602904879fe386d ended FAILED:
preparation task ...-source-discovery-... ended FAILED:
compiled_plan_asset_resolution_failed video.source.certify.v1:
resolve source: common asset resolver: assets[0].uri:
failed to download velox asset stockpool:1xQU-B3REu_iv8hQ8OzwsER4PiqvEO9CJ:
asset not found (source=master_asset_bridge)
```

Il preflight era verde (`ok:true`, `clips:22`): controlla la lista clip e i
riferimenti stock dichiarati, ma non risolve i candidati che il pool potrebbe
scegliere. Il file specifico è nel ticket 50.

## Impatto

- Circa 8 minuti di render e TTS sprecati per un errore che si poteva
  rilevare prima dell'invio.
- L'operatore scopre il problema solo alla fine, quando il video è già
  costoso.
- Lo stesso rischio vale per ogni cartella stock con file non indicizzati
  (archivi vecchi, copie manuali, sottocartelle).

## Causa

- `stock_pool` viene espanso dal Master al momento del piano del final job,
  non dal Producer nel preflight.
- `master_asset_bridge` non risolve un Drive file senza riga asset nel
  catalogo.
- `PlanStockPool` con `selection: shuffle` non filtra `ACTIVE/READY`.
- Il preflight non ha un passaggio «risolvi i primi N candidati del pool».

## Correzione proposta

1. **Filtro nel resolver** (priorità): `PlanStockPool` considera solo asset
   catalogo `ACTIVE/READY`, risolvendo per `drive_file_id` o `asset_id`.
2. **Validazione anticipata**: preflight (o un nuovo check `stock_pool`)
   risolve un campione rappresentativo del pool e fallisce con un errore
   tipizzato che elenca i file non indicizzati, prima del submit.
3. **Test di contratto**: un pool con un file non indicizzato deve fallire
   prima del render, non in `PUBLISHING_DOCUMENTS`.
4. **Fallback operativo**: finché 1–2 non sono implementati, usare binding
   concreti `asset_id` (mitigazione del ticket 50).

## Raccomandazione

Implementare prima il filtro (1), poi la validazione anticipata (2). Il ticket
50 è il file specifico; questo ticket è il buco di rilevamento che ha reso il
fallimento tardivo e costoso.
