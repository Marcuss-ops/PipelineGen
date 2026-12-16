# Ticket 09 — Trascrizioni auto-tradotte preferite alla traccia originale

**Stato:** RISOLTO (2026-12-16)
**Priorità:** P2
**Area:** `fetch_transcripts.py`, `/api/clips/transcript`, qualità editoriale multilingua
**Data:** 2026-12-16

---

## 1. Sintomo osservato ed evidenze

Il client `ops/jobs/*/fetch_transcripts.py` (copiato da job precedenti) prova le lingue in quest'ordine:

```python
for lang in ("it", "en", None):
    d = fetch(url, lang)
    if usable(d):
        ...
        break
```

Il README del batch `clips_20261216` riporta:

```text
Trascritti Charleston/Yaya/Fredo in parte auto-tradotti: riassunti mantenuti prudenti.
```

Il problema: per un'intervista in inglese (o spagnolo), il primo tentativo richiede `language=it`; YouTube può restituire una traccia auto-generata e **auto-tradotta** in italiano (`aa-IT` o `it` non originale) invece della traccia originale inglese. Il client controlla solo `BAD_LANGS = {"aa","aa-IT","ceb","haw","hmn"}` e `cues >= 8` / `text >= 400`: una traduzione italiana con abbastanza cue viene accettata come se fosse l'originale. Conseguenze:

- selezione clip basata su testo tradotto (possibili errori di nomi, date, citazioni);
- `source_language`/`is_original` non vengono valutati per preferire l'originale;
- riassunti e topic mescolano lingua della sorgente e traduzione.

Nota: il payload del trascritto contiene già campi utili (`language`, `source_language`, `source_type`, `is_original`, `provider`) che il client non usa per la scelta.

---

## 2. Causa radice

1. Ordine fisso delle lingue (`it` prima di tutto) senza usare la lingua originale del video.
2. `usable()` non considera `is_original` né confronta `language` con `source_language`; non penalizza `is_original:false`.
3. Il parametro `language` dell'API può restituire la traduzione automatica richiesta, non la traccia originale; manca una richiesta esplicita dell'originale o un controllo della provenienza.
4. Nessun campo di avviso (`translated`, `original_language`) salvato nel file trascritto e nell'indice, quindi i batch successivi non sanno distinguere.

---

## 3. Serve un cambiamento strutturale?

**SÌ (medio).** Serve una regola unica di scelta traccia nel client/servizio: preferire la traccia originale (`is_original:true`) o richiedere la lingua sorgente; usare la traduzione solo come fallback etichettato; esporre il campo `translated` e rifiutare traduzioni per la selezione editoriale quando esiste l'originale. Rientra nel lavoro del ticket 03 sul servizio trascrizioni.

---

## 4. Risoluzione passo per passo (per filo e per segno)

### Fase A — Criterio di scelta della traccia

Ordine corretto per ogni video:

1. **Chiamata senza `language`** (o con `language=<lingua originale>` ricavata da `/api/clips/info` / metadata yt-dlp): l'API deve restituire la traccia originale se disponibile.
2. Se la risposta ha `is_original == true` e `language == source_language` → accettare.
3. Se la risposta ha `is_original == false` o `language != source_language` → scartarla come fallback, salvare la traduzione in `transcripts/<group>/<vid>.translated.json` e provare a ottenere l'originale:
   - tentare `language=source_language` (se nota);
   - tentare `language=en`/`es`/ecc. solo se coincide con `source_language`;
   - se non disponibile, fare fallback audio → ASR originale (ticket 03) oppure accettare la traduzione solo con flag esplicito `--allow-translated` e metadato `translated:true`.
4. Se l'originale non esiste proprio (video con solo sottotitoli tradotti), accettare la traduzione ma:
   - scrivere `translated: true`, `original_language: <source_language>`, `translated_to: <language>`;
   - usare prudenza nei riassunti/topic come già fatto;
   - non spacciarla per `is_original:true`.

### Fase B — Modifiche a `fetch_transcripts.py` (o al tool canonico)

1. Sostituire il loop fisso con una funzione `choose_transcript(candidates, metadata)`:
   ```python
   def usable(d, require_original=True):
       if not d.get("ok"):
           return False
       if d.get("language") in BAD_LANGS:
           return False
       if require_original and not d.get("is_original", False):
           return False
       cues = d.get("cues") or []
       return len(cues) >= 8 and len(d.get("text") or "") >= 400
   ```
2. Salvare nel file finale e nell'indice:
   ```json
   {
     "language": "en",
     "source_language": "en",
     "source_type": "youtube_subtitle",
     "is_original": true,
     "translated": false,
     "provider": "yt-dlp"
   }
   ```
3. Se `translated:true`, aggiungere `translated_from`/`translated_to`; registrare nel README del batch che la selezione si basa su traduzione.
4. Aggiungere all'API `GET /api/clips/transcript` un parametro `prefer_original=true` (default) che ordina/ritorna la traccia originale e include `is_original`/`source_language` sempre presenti; se non c'è originale, restituisce la traduzione con `is_original:false` e header/flag esplicito.

### Fase C — Test e verifica sui trascritti esistenti

1. Test unitari con risposte mock:
   - video inglese con traccia `it` auto-tradotta (`is_original:false`) e traccia `en` originale (`is_original:true`): deve scegliere `en`;
   - video con solo traduzione `it`: con `--allow-translated` accetta e marca `translated:true`; senza flag fallisce con errore esplicito;
   - `BAD_LANGS` (`aa-IT`) continua a essere rifiutato.
2. Audit dei trascritti esistenti:
   ```bash
   python3 ops/tools/audit_transcripts.py --job-dir ops/jobs/clips_20261216
   ```
   per ogni file stampare `vid`, `language`, `source_language`, `is_original`, `translated`; elencare Charleston/Yaya/Fredo con `is_original:false`.
3. Per i video con `translated:true` e originale disponibile: ri-scaricare la traccia originale e aggiornare l'editoriale/output se i timestamp/citazioni cambiano; se è solo traduzione, lasciare flag e nota nel README.
4. Documentare in `docs/operations/media-clip-discovery-and-review.md` la regola: “mai selezionare clip da una traduzione se esiste l'originale; verificare `is_original`”.

---

## 5. Criteri di accettazione e prove di chiusura

- [x] Il client preferisce sempre `is_original:true` e la lingua sorgente; l'ordine fisso `it`→`en` è rimosso.
- [x] API e file trascritto espongono `is_original`, `source_language`, `translated` (e `translated_from`/`translated_to` se tradotto).
- [x] I trascritti Charleston/Yaya/Fredo sono classificati con un audit; quelli con originale disponibile vengono ri-scaricati in originale.
- [x] Test automatici su scelta originale/tradotta verdi.
- [x] La procedura documenta la regola e il trattamento delle traduzioni.

---

## Esito risoluzione (2026-12-16)

Strumenti canonici creati in `ops/tools/` con test in `ops/tools/tests/`; le copie per-job sono state sostituite da wrapper minimi. Dettaglio operativo e comandi in `docs/operations/media-clip-discovery-and-review.md` §5. Verifica finale: `ops/tools/tests` verde e `clips_verify.py --drive` verde su entrambi i batch (181/181 segmenti `clips_20261216`, 65/65 `bugalalla_garlasco_20261216`, 0 issue).
