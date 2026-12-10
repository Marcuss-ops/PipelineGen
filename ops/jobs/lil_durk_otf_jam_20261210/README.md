# Lil Durk — OTF Jam Explains How They Bullied Atlanta Rappers (Q3FOSF662C0)

**Data:** 2026-12-10
**Video:** https://www.youtube.com/watch?v=Q3FOSF662C0
**Canale:** Trap Lore Ross (durata 995 s)
**Destinazione:** `1dpg3qWbpy7L5ZPGUQTkawOCt-eMj40xL` — `Clips/Rap/Lil Durk`
(cartella creata oggi sotto `Clips/Rap`; layout piatto, nessuna sottocartella
per video)

## Esito

- Job: `job_1796895208875211882_58d8d182` — **SUCCEEDED**
- Segmenti: **20/20 processati**, 0 saltati, 0 falliti
  - 9 momenti (`celebrity_interview`)
  - 6 hook (`hook`, max 15 s)
  - 5 micro (`micro_clip`, max 20 s)
- Delivery: **20 file caricati su Drive, 20 indicizzati**, 0 pending/failed
- Ricerca media `source_id=Q3FOSF662C0`: **20 hit**
- Nessuna collisione: 20 ID e 20 filename univoci.
- Spot-check durate: 63 s, 15 s, 7 s, 74 s (esatti rispetto al payload).

## Cartella creata

`Clips/Rap/Lil Durk` non esisteva: è stata creata con
`POST /api/drive/folders` sotto `Clips/Rap`
(`1CsceU2THbcXuZ0w4wz7pveHtBPbT7Gyx`). L'operazione è get-or-create, quindi
un replay non duplica la cartella.

## Avvisi editoriali

Sei momenti superano il target di 60 s e sono stati **mantenuti come forniti**:

| clip_id | finestra | durata |
|---|---|---|
| 1 | 00:42–01:45 | 63 s |
| 2 | 02:00–03:04 | 64 s |
| 3 | 03:58–05:01 | 63 s |
| 6 | 08:17–09:28 | 71 s |
| 8 | 13:02–14:14 | 72 s |
| 9 | 14:53–16:07 | 74 s |

## File del job

- `source.json` — JSON editoriale normalizzato (20 segmenti)
- `build_payload.py` — validazione e costruzione del payload
- `payloads/Q3FOSF662C0.json` — payload inviato a `POST /api/clips/process`
- `segments/Q3FOSF662C0.json` — soli segmenti API
- `output/Q3FOSF662C0.result.json` — risultato del job
- `job_final_raw.json` — risposta completa di `/api/jobs/{id}/full`
- `job_id.txt` — job id terminale
