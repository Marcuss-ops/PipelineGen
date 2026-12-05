# Rigenerazione transcript delle clip De Gennaro in quarantena

**Data:** 2026-12-04
**Database:** `pipelinegen_media` (Postgres, container `pipelinegen-postgres-test`)
**Ticket collegati:** [`44-backfill-lingua-rilevata`](../../../docs/tickets/de_gennaro_contorno_20261204/44-backfill-lingua-rilevata.md),
[`45-backfill-lingua-forzata-e-nil-source`](../../../docs/tickets/de_gennaro_contorno_20261204/45-backfill-lingua-forzata-e-nil-source.md)
**Bonifica di partenza:** [`../de_gennaro_contorno_20261204/db-cleanup-20261204/README.md`](../de_gennaro_contorno_20261204/db-cleanup-20261204/README.md)
**Stato:** APPLICATO E VERIFICATO

## Perché

La bonifica del 2026-12-04 aveva messo in quarantena (`is_current = 0`) le
tracce ASR inaffidabili di 26 asset. Il filtro di confidenza del renderer non
bastava, perché il testo era plausibile ma falso e alcune righe avevano
confidenza 0,75–0,95.

Questo lotto rigenera il transcript delle **25 clip De Gennaro** di quel
perimetro (Qjvt-waE_go 7, h3DQGJ1AfR0 9, kInoApibnOw 7, pR91fQFxIy8 2),
lasciando fuori:

- `yt_jdr5-Qx479g_189_204_v1` (15 s, asset Drive legacy, non nel corpus clip);
- `yt_Qjvt-waE_go_16_20_v1` (la sorgente italiana era già valida: era in
  quarantena solo la traduzione `id`).

## Come

Il comando canonico è `text-tracks-backfill` con la lingua sorgente forzata:
le righe in quarantena non sono `is_current = 1`, quindi il backfill non le
trova e riacquisisce il testo dal file Drive con
`TranscribeAudioWithLanguage(..., "it")` (fix del ticket 45).

```bash
scripts/with-velox-media-env ./bin/admin text-tracks-backfill \
  --source youtube --languages it,en \
  --asset-ids "$(paste -sd, ids.txt)" --all --apply --json
```

Le 25 clip non hanno più il file locale (pulito dopo l'upload), ma tutte hanno
`drive_file_id`: il ramo priority 2.5 scarica da Drive e trascrive. Nessun
sidecar `.vtt`/`.srt` esiste accanto ai clip, quindi la priority 2 non può
restituire il testo vecchio.

## Esito

| | valore |
|---|---|
| clip nel perimetro | 25 |
| sorgente `it` riacquisita | 24 |
| ripristinate correnti e indicizzate | **20** |
| rimesse in quarantena (testo falso invariato) | 4 |
| bloccate (nessun parlato italiano) | 1 |

Sulle 24 riacquisite:

- **4 testi sono cambiati davvero**: erano trascritti nella lingua sbagliata
  (`es`, `pt`, `en`) e il decode forzato li ha riportati in italiano.
- **16 testi sono identici** a quelli in quarantena: `whisper-small` è
  deterministico su finestre da 4 s. La rigenerazione non li migliora.

### Le 4 clip rimesse in quarantena

Il testo rigenerato è byte-identico alla trascrizione documentata come falsa,
quindi si applica di nuovo la regola 1 della bonifica (originale inaffidabile →
quarantena dell'intera famiglia). Le 8 righe nuove (`it` + `en`, `confidence`
NULL) sono state riportate a `is_current = 0`; backup in
`reknown_bad_before.csv`.

| asset | testo |
|---|---|
| `yt_Qjvt-waE_go_0_4_v1` | `Michela Greco, capocommissione.` |
| `yt_Qjvt-waE_go_20_24_v1` | `Ho ricordato pure la remanenza, tutto ci inserirlo.` |
| `yt_Qjvt-waE_go_24_28_v1` | `Lo sarò ricco buono, toduccio il caiglione.` |
| `yt_h3DQGJ1AfR0_1848_1852_v1` | `Di Michela Greco, i fratelli di Michela Greco, i figli di P. Duttonini.` |

### La clip bloccata

`yt_h3DQGJ1AfR0_1852_1856_v1` (00:30:52–00:30:56): il decode forzato `it` da
Drive restituisce testo vuoto (nessun parlato italiano intellegibile); i
sottotitoli YouTube esistono solo in `en` e il guard rifiuta una sorgente
`en` quando è richiesta `it`. Il testo precedente era comunque incomprensibile
in albanese (`sq`, confidenza 0,29), quindi resta in quarantena. Ritentato una
volta, stesso esito.

### La traduzione EN mancante

`yt_Qjvt-waE_go_12_16_v1` ha la sorgente `it` READY ma non la `en`: il testo è
`Benardo Provenzano`, un nome proprio, e Argos restituisce l'output identico
alla sorgente. Il materializer lo classifica come traduzione degenere e la
rifiuta (`translation: degenerate it→en translation`). È il comportamento
corretto: non viene salvata una finta traduzione. La clip resta indicizzata con
la sola traccia italiana.

## Verifica dell'indicizzazione

Per le 20 clip ripristinate (`verification.csv`):

- 20/20 traccia `it` `is_original=1`, `is_current=1`, `status=READY`;
- 20/20 cue temporizzati (`asset_text_track_segments`);
- 20/20 `search_text` ricostruito con il nuovo transcript;
- 20/20 `index_state = INDEXED` con `index_state_updated_at` aggiornato;
- 20/20 embedding testuale `intfloat/multilingual-e5-base` presente.

Prova end-to-end: la query ANN `"levato tutto da questo agente"` (frase che
esiste solo nel transcript rigenerato di `yt_h3DQGJ1AfR0_1248_1252_v1`)
restituisce la clip tra i risultati di `POST /api/media/search`.

## Ricostruzione di `search_text`

La quarantena agisce su `asset_text_tracks.is_current`, non su
`media_assets.search_text`: dopo la rigenerazione il testo falso restava nella
colonna e quindi nell'embedding pgvector. Il materializer non poteva ripararlo,
perché senza una sorgente corrente fallisce prima dello step di rebuild.

Aggiunto il tool ops `scripts/ops/rebuild_search_text` (stessa forma di
`scripts/ops/reindex_media_assets`): invoca il rebuilder canonico
`pgmedia.SearchTextRebuilder` — che compone solo dalle tracce `is_current=1` —
e accoda `asset.index.requested` con `pgmedia.ReindexRequester`, così il worker
ri-embedda il documento nuovo.

| asset | `search_text` prima → dopo |
|---|---|
| `yt_Qjvt-waE_go_0_4_v1` | 519 → 452 |
| `yt_Qjvt-waE_go_20_24_v1` | 546 → 441 |
| `yt_Qjvt-waE_go_24_28_v1` | 515 → 441 |
| `yt_h3DQGJ1AfR0_1848_1852_v1` | 613 → 453 |

Il nome falso sopravviveva anche in `metadata_json.mentioned_people`, che il
rebuilder include nel documento. Corretto su due asset (`Michela Greco` →
`Michele Greco`, rimosso `P. Duttonini`, entità non identificabile) e
ricostruito di nuovo; backup in `metadata_before.csv`.

Verifica: nessuno dei quattro `search_text` contiene più `Michela`,
`Duttonini`, `remanenza` o `caiglione`; le query ANN con le frasi senza senso
(`tduccio il caiglione`, `remanenza tutto ci inserirlo`, `P. Duttonini`) non
restituiscono nessuna delle quattro clip. La query `interrogatorio Totuccio
Contorno` le restituisce ancora tutte e quattro, quindi la rimozione non le ha
fatte uscire dal catalogo. `Michela Greco` continua a matchare i due clip
corretti per similarità con `Michele Greco`, che è l'entità reale.

## Avvertenza editoriale

Un decode forzato non è una detection: `confidence` è **NULL** su tutte le
tracce rigenerate, per progetto. Di conseguenza il filtro di confidenza 0,65
del renderer non si applica più a queste clip. Le 16 con testo invariato sono
la migliore resa di `whisper-small`, non un testo verificato: vanno rilette
prima dell'uso in script, in particolare i nomi propri
(`yt_Qjvt-waE_go_12_16_v1` → `Benardo Provenzano` invece di Bernardo).

## File

| file | contenuto |
|---|---|
| `verification.csv` | stato per asset: tracce, cue, `search_text`, indice, embedding |
| `manifest.json` | conteggi e stato sintetico |
| `pilot.json`, `pilot-b.json` | run di prova su 1 + 3 clip |
| `repair.json` | run sulle 21 clip restanti |
| `retry-1852.json` | retry della clip bloccata |
| `pilot.log`, `repair.log` | log completi (acquisizione, materialize, delivery Drive) |
| `old_originals.csv` | testo originale in quarantena delle 21 clip del batch |
| `reknown_bad_before.csv` | righe nuove delle 4 clip rimesse in quarantena |
| `metadata_before.csv` | `metadata_json` dei 2 asset con entità false, prima della correzione |
| `rebuild_search_text.log` | rebuild `search_text` + accodamento reindex |
| `entity-audit.md` | audit entità ASR su tutto il corpus De Gennaro (368 asset) |
| `entity-audit-variants.csv` | 23 varianti ASR con canonico, occorrenze e asset |
| `entity-audit.json` | classificazione per asset (entità, speakers, esito) |

## Comando di riparazione `search_text`

```bash
go build -o /tmp/rebuild_search_text ./scripts/ops/rebuild_search_text
scripts/with-velox-media-env /tmp/rebuild_search_text \
  --asset-ids <csv> --apply
```

Senza `--apply` stampa solo `search_text` corrente e numero di tracce correnti.
