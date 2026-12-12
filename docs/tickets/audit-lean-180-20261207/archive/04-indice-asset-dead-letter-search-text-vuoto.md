
> **ARCHIVIATO 2026-12-12** — chiuso con prova; registro: [CHIUSURA-20261210.md](../../CHIUSURA-20261210.md).
# 04 — 450 eventi `asset.index.requested` in dead letter: 441 asset fuori dall'indice semantico

**Data:** 2026-12-07 (UTC)
**Priorità:** P1 — la libreria non è interrogabile per contenuto
**Area:** `refactored/internal/platform/postgres/media/visual_embedding.go:388`
(errore terminale), outbox PostgreSQL `outbox_events`, repair
`cmd/admin/internal/audit/repair_stock_metadata.go`
**Spreco:** Difetti + Inventario (eventi e asset che restano indietro)
**Stato:** CHIUSO — riparato ed eseguito live il 2026-12-07 18:43–19:05 UTC
**Impatto misurato:** 450 eventi terminali su 441 asset distinti; **155 asset
ancora `DISCOVERED`** (nessun embedding); 217 immagini con `search_text` vuoto.

## Scheda Lean

| Campo | Valore |
|---|---|
| Categoria | Difetti + Inventario |
| Frequenza | 450 eventi su 441 asset; 217 immagini e 293 video con testo vuoto |
| Tempo cumulato | nessuna latenza di run; 155 asset restano fuori indice a tempo indefinito |
| Impatto critical path | indiretto: la ricerca semantica non trova la libreria e riapre la ricerca Internet |
| Eliminabile completamente? | sì l'errore, riparando `search_text` alla fonte e in backfill |
| Riutilizzabile? | sì: repair già pronto, replay da aggiungere |
| Parallelizzabile? | sì, replay/repair in batch fuori dalla run |
| Dipendenze | committer canonico, outbox PG, comando repair |
| Sforzo | M (comando replay + esecuzione repair + alert) |
| Risparmio atteso | 155 asset indicizzati, 217 immagini ricercabili, 450 righe morte in meno |

## Sintomo

L'outbox media PostgreSQL ha 456 eventi `dead_letter` (19.373 `completed`,
0 `pending`):

```
event_type                         status        count
asset.index.requested              dead_letter     450
clip.render.drive_delivery…v1      dead_letter       6
```

Tutti i 450 eventi di indicizzazione riportano la stessa causa:

```
media index worker: embed asset "…": search_text is empty
```

che il codice tratta come **terminale** apposta:

```go
// visual_embedding.go:385-389
if strings.TrimSpace(text) == "" {
    // Empty source data cannot be repaired by retrying the provider.
    return nil, event.NewTerminalError(fmt.Errorf("embed asset %q: search_text is empty", assetID))
}
```

Nessun retry può ripararlo, ma nessun percorso riemette l'evento dopo che il
testo è stato ricostruito.

## Evidenza misurata

```sql
-- PostgreSQL pipelinegen_media
select count(*) from outbox_events where status='dead_letter'
  and event_type='asset.index.requested';           -- 450
select count(distinct aggregate_id) from outbox_events
  where status='dead_letter' and event_type='asset.index.requested'; -- 441
```

Stato attuale dei 441 asset:

| `index_state` | asset |
|---|---|
| `INDEXED` | 286 (eventi ormai superati) |
| `DISCOVERED` | **155** |

Distribuzione dei 441 per sorgente: `stock/video` 249, `image` 134,
`generated_image` 29, `youtube/video` 16, `music/audio` 8, `manual/video` 4,
`ai-generated/image` 1.

Testo mancante nel catalogo:

| `media_type` | totale | `search_text = ''` |
|---|---|---|
| image | 13.259 | **217** (131 `source=image`, 85 `internet_images`, 1 benchmark) |
| video | 8.368 | **293** |
| audio | 16.479 | 74 |
| text | 1.450 | 132 |

Le 217 immagini con `search_text` vuoto su 13.259 non spiegano l'intero catalogo:
13.040 immagini **sono** indicizzate. Il difetto è concentrato: (a) 155 asset mai
indicizzati, (b) 217 immagini che, avendo `search_text` vuoto, non potranno mai
esserlo senza repair.

## Causa radice

1. **L'errore terminale è corretto, il recupero no.** `search_text` vuoto è un
   difetto del produttore, non del provider di embedding. Il worker fa bene a non
   ritentare, ma l'evento va in dead letter e **non esiste un comando di replay**
   per l'outbox PostgreSQL: `RequeueExpiredLeases` recupera solo i lease scaduti.
2. **Il repair non è nel ciclo.** `repair-stock-metadata` (`--apply`) ricostruisce
   `search_text` e ri-accoda l'indicizzazione, ma è un comando manuale, non un
   job periodico né un gate. Non risulta eseguito: 155 asset sono ancora
   `DISCOVERED`.
3. **Il produttore può ancora scrivere righe senza testo.** Il finalizer compone
   `search_text` da titolo/descrizione/tag/URL/categoria
   (`asset_finalizer_committer.go:299`); un artefatto senza questi campi passa e
   finisce in dead letter. Per le immagini `internet_images` (85) manca anche il
   titolo.

## Impatto

- **Ricerca semantica incompleta**: le immagini della libreria non indicizzate non
  compaiono in `mode=ann`; l'unico modo per trovarle è la ricerca per nome o il
  provider esterno. Questo alimenta direttamente il «perché ricerchiamo di nuovo
  immagini che abbiamo già» (domande 61–69 dell'audit).
- **Eventi e righe inutili**: 450 righe dead letter, 6 di `clip.render`, nessuna
  retention o replay.
- **Il dead letter non è un segnale**: nessun alert; il pile è cresciuto fino a
  456 senza che nessuno lo guardasse.

## Soluzione

1. **Replay esplicito e idempotente**: comando
   `admin outbox replay --event-type asset.index.requested --status dead_letter`
   che rimette `pending` gli eventi i cui asset ora hanno `search_text` non vuoto
   e lascia in dead letter gli altri (con un motivo aggiornato).
2. **Repair periodico**: schedulare `repair-stock-metadata --apply
   --skip-taxonomy` (o il suo equivalente) come job di manutenzione, con report
   `prima/dopo` dei conteggi `DISCOVERED` e dead letter.
3. **Fail-closed alla fonte**: il commit di un asset indicizzabile con
   `search_text` vuoto deve essere rifiutato (o produrre un warning strutturato
   con contatore), non accodato per poi morire in dead letter. Per le immagini
   `internet_images` senza titolo, usare la query/URL come testo minimo.
4. **Metrica e alert**: `media_outbox_dead_letter_total{event_type}` con soglia
   (es. > 10 nuovi/giorno) e dashboard del backlog `DISCOVERED`.

## Criteri di accettazione

- Dopo il replay: `dead_letter` per `asset.index.requested` = 0 oppure ogni riga
  residua ha un motivo non riparabile e un owner.
- `select count(*) from media_assets where media_type='image' and search_text=''`
  scende da 217 a 0 (o ai soli casi motivati).
- `DISCOVERED` scende da 155 a 0 per gli asset riparabili.
- Una ricerca ANN su un'entità nota restituisce l'immagine riparata.

## Verifica

```bash
# stato prima/dopo
docker exec -e PGPASSWORD=… pipelinegen-postgres-test \
  psql "$DSN" -A -t -c "
  select status, count(*) from outbox_events
   where event_type='asset.index.requested' group by status;"
go run ./cmd/admin repair-stock-metadata            # dry-run
go run ./cmd/admin repair-stock-metadata --apply    # applica
```

## Rischi

- Il repair scrive su `media_assets` tramite il committer canonico: va eseguito
  fuori da una run attiva o con il gate di claim già esistente.
- Reindicizzare 441 asset consuma embedding GPU/CPU: eseguire in finestra e in
  batch (il comando ha già `--limit`).

## Esecuzione (2026-12-07 18:43–19:05 UTC) — CHIUSO

Fix e comandi:

1. **Fallback immagini nel repair** — `composeRepairSearchText` usa
   `title`/`name`/`description`/`source_url` quando lo strategy `image`
   (prompt/caption) non produce testo. Prima il repair "matchava" 217 immagini
   e ne aggiornava **0**.
2. **Comando di replay** — `bin/admin outbox-replay [--apply] [--limit=N]
   [--enqueue-discovered-images]` in `cmd/admin/internal/outbox/replay_dead_letter.go`.
   Rimette `pending` solo i dead letter il cui asset ha ora `search_text` non
   vuoto; non resetta gli altri. `--enqueue-discovered-images` emette un evento
   canonico per le immagini `DISCOVERED` che non hanno mai avuto una richiesta.
3. **Repair eseguito** — `repair-stock-metadata --apply --skip-taxonomy
   --skip-embeddings`: 286 righe nel primo passaggio, 218 nel secondo.
4. **Replay eseguito** — 450 eventi riaccodati; 85 immagini `DISCOVERED`
   accodate via `pgmedia.ReindexRequester`.

Misure prima → dopo (PostgreSQL `pipelinegen_media`):

| Misura | Prima | Dopo |
|---|---|---|
| immagini con `search_text = ''` | 217 | **0** |
| `dead_letter` `asset.index.requested` | 450 | **0** |
| `pending`/`processing` `asset.index.requested` | 450 | **0** (19.689 `completed`) |
| immagini `DISCOVERED` | 219 | **0** |
| asset riparabili `DISCOVERED` (image/stock/music/manual) | 155 | **0** indicizzabili |

Restano 7 righe `DISCOVERED` non indicizzabili per taxonomy (5 stock
`media_type=metadata`, 2 music `folder`): non sono asset di ricerca.

Restano 6 dead letter `clip.render.drive_delivery…v1`: altro owner, non toccate.

Verifica ANN eseguita:

```bash
curl -X POST /api/media/search   # mode=ann, media_type=image, query "robot intelligenza artificiale"
```

Restituisce asset `internet_images` / `web_image` riparati (score 0.815), quindi le
immagini prima fuori indice sono ora ricercabili.

## Stato

CHIUSO. Riparazione, replay e verifica ANN eseguiti; nessun dead letter
`asset.index.requested` residuo.
