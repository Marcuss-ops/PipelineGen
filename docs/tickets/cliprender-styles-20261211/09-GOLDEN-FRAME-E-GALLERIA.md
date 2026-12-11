# 09 — Golden frame e galleria dei sei stili

**Stato:** APERTO
**Priorità:** P2

## Obiettivo

Produrre una galleria reale dei sei stili sulla **stessa** sorgente e
trasformarla in test visivi, senza duplicare trascrizione, download o
certificazione.

## Flusso richiesto

```text
1 sorgente certificata di 8–10 s (es. clip 09 Albano/Romina)
1 transcript canonico condiviso (mode=reuse)
6 richieste: solo style_id diverso
POST /api/clips/render/batch          ← endpoint esistente
6 artifact + 6 plan_sha256
preview + golden frame
```

Il batch esistente deduplica per fingerprint e limita il fan-out a 50. Le sei
richieste condividono sorgente, transcript e contratto; cambia solo lo stile,
quindi il lavoro riutilizzabile è già condiviso.

**Non usare `execution.force` come default**: la cache deve riconoscere da sola
il cambio di stile o di epoca del renderer.

## Passi operativi

1. Creare `refactored/ops/jobs/cliprender-styles-20261211/` con:
   - `source.json` (asset id, revision, durata);
   - `styles.batch.json` (sei item, `style_id` + eventuale override);
   - `README.md` con la ricetta.
2. Eseguire il batch e registrare per ogni item: `fingerprint`, `job_id`,
   `asset_id`, `plan_sha256`, `artifact_sha256`.
3. Scaricare un frame rappresentativo (es. 50% della durata) per ogni stile:
   ```bash
   ffmpeg -ss 4 -i artifact.mp4 -frames:v 1 style.png
   ```
4. Salvare i golden in `refactored/testdata/cliprender/styles/<id>.png` con
   SHA-256 nel manifest.
5. Aggiungere un test Go che, **se** gli artifact sono presenti, confronta i
   frame con tolleranza per-pixel; altrimenti `t.Skip` motivato (i golden non
   sono nel CI senza media).

## Criteri di accettazione

| Criterio | Verifica |
|---|---|
| Sei stili, una sorgente | sei artifact, stesso `source_sha256` |
| Transcript condiviso | una sola chiamata ASR / un solo text track READY |
| Nessun re-render inutile | due POST identici → cache hit |
| Stile diverso → render diverso | sei `plan_sha256` distinti |
| Golden stabili | due run consecutive → frame identici (tolleranza GPU) |

## Agganci

- `handler_batch.go` / `handler_batch_fanout.go` — fan-out e dedup.
- `render_cache.go` — cache per fingerprint.
- `internal/platform/renderinggen/clip_executor_test.go` — pattern di test
  esecutore.
- `docs/tickets/cliprender-demo-20261210/00-INDEX.md` — sorgente già
  certificata.

## Nota

Gli schemi della proposta iniziale sono illustrativi: qui si parla di frame
realmente prodotti da Chronon3d, con digest verificabile. Se un golden non è
riproducibile, il test va marcato instabile e il frame va rigenerato, mai
"accettato a occhio".
