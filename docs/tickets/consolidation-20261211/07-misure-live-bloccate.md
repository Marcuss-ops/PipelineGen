# 07 — Misure live ancora bloccate (canary 3/3, asset, backfill, resolve)

**Data:** 2026-12-11
**Priorità:** P0 di chiusura
**Area:** Producer 77, Master 51, Worker 57
**Stato:** `BLOCCATO` — richiede deploy, DB raggiungibile e accesso SSH

## 1. Misure mancanti

| Misura | Criterio | Blocco |
|---|---|---|
| Canary enforce blob promotion | 3/3 video validi | serve 1–2 video e il deploy Master |
| Asset locali mancanti | 8/8 riconciliati | 7 file, accesso alle sorgenti |
| Backfill VideoFacts | 6.965 righe misurate | DB media raggiungibile |
| `handoff_resolve_ms` | < 5 s su 113 asset | Producer con `ec003941c` distribuito |
| 3 longform | ≤ 7 min, 0 restart | finestra senza job e lock |
| Preflight immagini pre-TTS | 4 forme rifiutate | prova HTTP sul binario nuovo |
| Durata stimata vs reale | errore < 10% su 10 run | run reali |

## 2. Procedura per ciascuna

### 2.1 Canary enforce 3/3

```bash
curl -fsS https://<master>/api/v1/health | jq '.build.git_commit'
# servono 3 job con blob_promotion=enforce e delivery SUCCEEDED
python3 scripts/wave-audit.py --wave <wave>
```

Chiude quando tre job enforce consecutivi hanno `delivery_status=SUCCEEDED` e
`drive_file_id` presente.

### 2.2 Sette asset locali mancanti

1. Dal report `perf-audit-20261210`, estrarre i sette `asset_id`.
2. Verificare che nessun artifact li referenzia:

```sql
SELECT COUNT(*) FROM job_asset_relations WHERE asset_id = ANY($1);
```

3. Ricostruire dall'ingest originale (`index-drive-clip --asset-id` o
   `ingest-stock-folder`), senza cancellazioni massive.
4. `check-asset-identity.sh <drive_id>` per ognuno.

### 2.3 Backfill PTS/VideoFacts

Vedi `belen-stefano-postmortem/01` Passo 3. In sintesi: blocchi da 200,
`index-drive-clip`, misura prima/dopo del conteggio `video_probe`, fuori dalle
finestre di render.

### 2.4 `handoff_resolve_ms`

Dopo il deploy di `ec003941c`:

```bash
grep 'final_job handoff resolve_ms' <log del Producer> | tail -5
```

Atteso:

```text
resolve_ms < 5000 stock_size_catalog=113 stock_size_drive_calls=0
```

Se `stock_size_drive_calls > 0`, la size del catalogo non è stata scritta
dall'ingest: aprire un ticket sul produttore della riga, non riattivare il loop.

### 2.5 Tre longform

Applicare `docs/operations/longform-wave-checklist.md`: 1 canary → verifica →
altri 2. Misurare job totali, restart, durata e interventi manuali.

## 3. Criteri di accettazione

- [ ] Ogni riga della tabella ha un output incollato.
- [ ] Nessuna misura è "presunta".
- [ ] I ticket Belén/Stefano corrispondenti passano a `RISOLTO` solo dopo.

## 4. Nota

Queste prove non si possono produrre da una shell che non vede il DB media né
gli host 51/57. Il codice è pronto in `ec003941c`; manca il contesto.
