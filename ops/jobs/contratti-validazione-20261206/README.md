# Validazione dei contratti 2026-12-06

Payload minimale per verificare con una run reale i contratti introdotti dai
ticket 05–15: tre segmenti, due clip, circa 43 secondi di video.

| File | Scopo |
|---|---|
| `payload.generate.json` | Copre anche il pool stock di sola cartella (`folder_id`, senza `stock_pool_slot`). Fermo al preflight API: il Master non risolve ancora `stockpool:` (ticket 03). |
| `payload.run.json` | Stessa run con un asset stock concreto già indicizzato; è la variante usata per la run end-to-end. |

## Copertura

| Contratto | Campo nel payload | Esito verificato |
|---|---|---|
| Totale parole (06) | `min_total_words: 80`, `max_total_words: 140` | `word_count` = 117, dentro la finestra. |
| Range durata (07) | `min_duration_ms: 40000`, `max_duration_ms: 100000` | `canonical_timeline.duration_us` = 43.176.000 (43,176 s), dentro il range. |
| Verbatim senza durata (11) | `contesto-02` ed `epilogo-01` senza `duration_ms` | `contesto-02` = 7.200 ms stimati, con durata fisica clip 58 s; `epilogo-01` = 34.000 ms di narrazione. |
| Finestra clip (10) | `contesto-01.duration_ms: 20000` su clip da 46.000 ms | Preflight e render accettano; nessun overrun. |
| Pool di sola cartella (12) | `payload.generate.json`: `folder_id` senza `stock_pool_slot` | Preflight ok e routing Producer al pool; il Master fallisce su `stockpool:` (ticket 03). |
| Timestamp TTS (15) | `audio.timing.mode: required` | Tutte le scene hanno `tts_started_at`/`tts_completed_at` non nulli, `completed > started`, nessun `0001-01-01`. |

## Run di validazione

Job `job_1796559598165946832_97023ffa` (`payload.run.json`, chiave
`contratti-validazione-20261206-r7`): **SUCCEEDED**, 2/2 render, Drive
`published`, final job remoto `job_bebd356286a39be2` **SUCCEEDED**.

Valori osservati nel risultato:

- `word_count`: 117.
- `canonical_timeline.duration_us`: 43.176.000.
- `contesto-01`: 20.000 ms, clip 46.000 ms.
- `contesto-02`: 7.200 ms stimati, clip 58.000 ms.
- `epilogo-01`: 34.000 ms di narrazione, finestra stock 4.000 ms.
- TTS: tre scene con timestamp reali, nessun valore zero.

## Difetti trovati e corretti dalla run

1. **Round-trip del binding stock** — `StockBindingInput` senza `index` veniva
   riserializzato con `"index":0`, quindi il decode successivo lo trattava come
   posizione esplicita e lo rifiutava contro la posizione della scena.
   `MarshalJSON` ora omette il campo quando non è stato dichiarato.
2. **Durata fisica della clip** — il resolver conosceva la durata ma non la
   proiettava sul `ClipReference`; `PrepareClipAudioAssets` ora la riempie e
   cappa solo la finestra stimata, lasciando fallire chiuso un taglio esplicito
   fuori sorgente.
3. **Routing del pool** — `finalJobStockPoolFolder` guardava solo il flag
   esplicito; ora usa `StockBindingInput.IsPool()`, quindi il binding di sola
   cartella arriva al ramo stock pool del final job.
4. **Narrazione contro finestra stock** — una scena verbatim con binding stock
   prendeva i 4 s della finestra invece dei 34 s di parlato; ora la narrazione
   dimensiona la scena e la finestra resta il per-placement.

## Verifiche offline

```bash
go run ./cmd/velox preflight --payload ops/jobs/contratti-validazione-20261206/payload.generate.json --offline
go run ./cmd/velox preflight --payload ops/jobs/contratti-validazione-20261206/payload.run.json --offline
go test ./internal/capabilities/scripts -run TestContrattiValidazionePayloadHonoursNewContracts -count=1
```

## Comandi usati per la run

```bash
VELOX_PREFLIGHT_ONLY=1 scripts/submit-and-poll.sh \
  ops/jobs/contratti-validazione-20261206/payload.generate.json \
  contratti-validazione contratti-validazione-20261206-preflight

scripts/submit-and-poll.sh \
  ops/jobs/contratti-validazione-20261206/payload.run.json \
  contratti-validazione contratti-validazione-20261206-r7
```
