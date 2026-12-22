# CP-09 · Discovery con transcript preflight integrato

**Stato:** APERTO · P1 · proposto il 2026-12-22
**Area:** `ops/tools/youtube_search_videos.py`, `ops/tools/latest_channel_videos.py`, `ops/tools/clips_fetch_transcripts.py`, `ops/tools/clips_preflight.py` (nuovo)
**Evidenza:** Malanga 14 candidati → 11 utilizzabili, 1 `TRANSCRIPT_EMPTY`, 2 `YTDLP_BAD_RESPONSE` (21,4% esclusi).

[Indice della wave](00-INDEX.md) · Correlati: [CP-08](08-P1-generatore-editoriale-configurabile.md), [CP-11](11-P1-orchestratore-unico-resume.md)

## Problema

La discovery restituisce candidati che il generatore non può usare. Il controllo
delle trascrizioni avviene dopo, durante la costruzione dei payload, e costringe
a ricominciare parte del lavoro.

## Causa radice

Non esiste un contratto unico fra ricerca YouTube e generatore editoriale. Ogni
candidato dovrebbe arrivare a `sources.json` già classificato, con lingua,
provenienza e validity delle cue.

## Flusso target

```text
Ricerca YouTube
   ↓
Esclusione sorgenti note
   ↓
Verifica metadati
   ↓
Verifica disponibilità transcript
   ↓
Fetch con cache e timeout per sorgente
   ↓
Validazione cue e lingua
   ↓
sources.json utilizzabile dal generatore
```

## Stati espliciti per candidato

| Stato | Azione |
|---|---|
| `USABLE_ORIGINAL` | Accetta |
| `USABLE_TRANSLATED` | Accetta solo se `require_original_transcript=false` |
| `TRANSCRIPT_EMPTY` | Escludi e salva il motivo |
| `TRANSCRIPT_NO_TIMED_CUES` | Escludi e salva il motivo |
| `BAD_RESPONSE` | Retry limitato (max 3), poi escludi |
| `TIMEOUT` | Retry limitato o rinvio; mai errore fatale per l'intero batch |
| `ALREADY_INDEXED` | Escludi per idempotenza |
| `DUPLICATE` | Escludi per identità video già presente |

## Soluzione passo per passo

### 1. Creare `clips_preflight.py`

Interfaccia:

```text
python3 ops/tools/clips_preflight.py \
  --candidates candidates.json \
  --known known.json \
  --config batch.json \
  --output sources.json \
  [--resume state.json]
```

Per ogni candidato produce un record:

```json
{
  "video_id": "0tibYn3xXHM",
  "status": "TRANSCRIPT_EMPTY",
  "reason": "yt-dlp returned no usable cues",
  "attempts": 3,
  "language_detected": null,
  "checked_at": "2026-12-22T10:00:00Z"
}
```

### 2. Riusare i tool esistenti

- Ricerca: `youtube_search_videos.py`, `latest_channel_videos.py`.
- Fetch transcript: `clips_fetch_transcripts.py`.
- Cue: `clip_cues.py`.
- Audit: `clips_audit_coverage.py`.

Non copiare la logica: importare funzioni o invocare i tool con un contratto
JSON stabile.

### 3. Cache e timeout per sorgente

- Cache su `video_id + transcript source + fetch revision`.
- Timeout per singolo fetch, non solo globale.
- Un `BAD_RESPONSE` non annulla gli altri candidati.
- Salvataggi incrementali in `sources.json` dopo ogni candidato.

### 4. Rispettare `require_original_transcript`

Se `true`, una trascrizione tradotta è `USABLE_TRANSLATED` ma non viene accettata
dal generatore. Il record resta nel file con il motivo, così l'operatore vede
perché è stato escluso.

### 5. Idempotenza rispetto al catalogo

`ALREADY_INDEXED` usa lo stesso controllo di `exclude_known` già usato nei batch
Malanga/Garlasco. La chiave è `yt_<video_id>_<start>_<end>_<policy>`, non il solo
video ID, per non bloccare nuove finestre su video già parzialmente processati.

### 6. Report finale

Il finalizzatore di job dir deve poter scrivere in `REPORT.md`:

```text
Candidati: 14 · Usabili: 11 · Esclusi: 3
TRANSCRIPT_EMPTY 1 · BAD_RESPONSE 2
```

I numeri derivano da `sources.json`, non da conteggi a mano.

## Test obbligatori

`ops/tools/tests/test_clips_preflight.py`:

1. 3 candidati, uno vuoto → due `USABLE_*`, uno `TRANSCRIPT_EMPTY`.
2. `BAD_RESPONSE` per 3 tentativi → esclusione, batch continua.
3. Tradotto con `require_original_transcript=true` → non accettato.
4. Resume after timeout → nessun refetch dei candidati già salvati.
5. `sources.json` conforme a quanto CP-08 si aspetta.

```bash
python3 -m pytest ops/tools/tests/test_clips_preflight.py -q
```

## Criteri di chiusura

- [ ] Ogni candidato ha uno stato esplicito.
- [ ] Nessun timeout globale obbliga a ricominciare la discovery.
- [ ] `sources.json` è direttamente consumabile dal generatore.
- [ ] Nessun batch storico modificato.

## Aggiornamento implementativo — 22/12/2026

**Stato: IMPLEMENTATO nel repository.** Serve l'esecuzione con transcript
reali.

- `ops/tools/clips_preflight.py` emette stati espliciti per candidato,
  classifica le trascrizioni, applica la policy originale/tradotto, gestisce
  retry, duplicati e resume incrementale.
- `sources.json` è direttamente consumabile dal generatore CP-08.
- Verifica: `python3 -m pytest ops/tools/tests/test_clips_preflight.py -q`
  → **passato** (focus CP: 28 test verdi in totale).

**Rimane da fare:** rieseguire la discovery sui 14 candidati Malanga con le
fonti transcript reali; i 3 candidati inutilizzabili devono restare
classificati, non silenziosamente scartati.

---

## Verifica chiusura — 22/12 16:20 UTC

**Stato al controllo:** APERTO · P1 · proposto il 2026-12-22 — **non chiuso**.

**Manca per la chiusura:** Serve l'esecuzione con transcript reali.

**Evidenza disponibile:** test Go e `pytest ops/tools/tests` verdi (134 passed) e hash dei sei batch storici invariati; restano le prove operative/canary fuori dal repository. Riepilogo in `00-INDEX.md`.
