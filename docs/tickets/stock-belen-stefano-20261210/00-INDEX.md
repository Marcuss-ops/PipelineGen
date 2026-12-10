# Stock Belén / Stefano De Martino — 2026-12-10

**Origine:** richiesta operatore di processare 18 interviste YouTube (10 Belén
Rodríguez, 8 Stefano De Martino) in clip da 4 s, 60 s per sorgente, dentro una
subdir della cartella Drive "Belén Rodríguez e Stefano De Martino".

**Regola:** ogni problema incontrato durante il run ha un ticket. Un ticket è
chiuso solo con codice in HEAD, test eseguito e prova live.

---

## 1. Risultato del run

| Gruppo | Job | Sorgenti | Clip | Esito |
|---|---|---|---|---|
| Belén | `job_1796887455296982462_acccafa2` | 9 | 135 | **SUCCEEDED** (07:24:15 → 07:38:51 UTC) |
| Stefano | `job_1796887455328492130_cd8b434e` | 8 | 0 | **FAILED** — timeout su 1 sorgente (ticket 01) |
| Stefano (retry) | `job_1796888125119430982_202a848a` | 8 | 120 | **SUCCEEDED** (07:35:25 → 07:44:00 UTC) |

Destinazione:

```text
parent  1TQT3K3fZwM1Fy6k4LhQe47mWGVRY0tuj  "Belén Rodríguez e Stefano De Martino"
subdir  1hqb3MCsWJxkm_HbWg6S7RKmsbtWtYCBQ  "20261210-belen-stefano-stock"
```

Parametri effettivi (`ops/jobs/belen_stefano_stock_20261210/*.stock-run.json`):

```json
{
  "target_total_duration_seconds": 540,   // 480 per Stefano
  "target_duration_per_source_seconds": 60,
  "clips_per_source": 15,
  "clip_duration_seconds": 4,
  "download_mode": "sections_only",
  "async": true,
  "persist": true
}
```

`e3aj0BGr4QE` è stata **esclusa**: YouTube la serve solo in Italia/San Marino/
Vaticano (ticket 03), quindi Belén ha 9 sorgenti e non 10.

## 2. Verifica

| Controllo | Esito |
|---|---|
| File nella cartella Drive | 255 (135 + 120), 0 errori di upload |
| Clip nel catalogo media | 15/15 per `IJo4-GdYRt0` e 15/15 per `TJ-XrM0tzzE`, tutte con `folder_id` = subdir |
| `index_state` | `INDEXED` |
| Durata clip | 4000 ms |
| Nomi file | 135 unici su 255 → 120 collisioni (ticket 06) |
| Metadata su Drive | assente (ticket 06) |

Comandi usati: `GET /api/drive/files?folder_id=…`,
`POST /api/media/search` con `filters.source_id`,
`GET /api/assets/operator/assets/{id}`.

## 3. Ticket

| # | Priorità | Problema | Stato |
|---|---|---|---|
| [01](01-una-sorgente-lenta-uccide-il-run.md) | P1 | Una sorgente lenta fa fallire l'intero run e butta 7/8 download | APERTO |
| [02](02-download-integrale-e-doppio-nonostante-sections-only.md) | P1 | `sections_only` scarica l'intero sorgente, due volte in parallelo | APERTO |
| [03](03-sorgente-geo-bloccata-senza-preflight.md) | P2 | Sorgente geo-bloccata: nessun preflight, il run muore al download | APERTO |
| [04](04-guardia-versione-ytdlp-inutilizzabile.md) | P2 | Guardia versione `yt-dlp`: blocca la CLI, non copre il servizio | APERTO |
| [05](05-ffmpeg-configurato-che-segfaulta.md) | P2 | `FFMPEG_PATH` del servizio punta al build che segfaulta | CHIUSO |
| [06](06-collisioni-nomi-clip-e-metadata-non-pubblicato.md) | P2 | Nomi `clip_NNN.mp4` duplicati tra run e metadata non pubblicato | APERTO |

## 4. Cosa non è un problema

- La cartella di destinazione **non** è sotto la radice canonica dei clip Rap
  (`1CsceU2THbcXuZ0w4wz7pveHtBPbT7Gyx`): `scripts/validate-clips-destination.sh`
  esce 3. La guardia vale per `clips.process` sul catalogo Rap; questa è una
  cartella editoriale dedicata Belén/Stefano, scelta dall'operatore, quindi la
  deviazione è accettata e non tracciata.
- `persist: true` in modalità async non è il flag dei media_assets (quello vale
  solo in sync): le righe di catalogo sono state scritte comunque dal commit
  canonico. Verificato: 15/15 clip presenti e indicizzate.
