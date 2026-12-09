# 19 — `GET /api/clips/transcript`: 404 “no captions” anche quando i sottotitoli esistono

**Data:** 2026-12-09
**Priorità:** **P1** (diagnosi fuorviante; blocca la selezione editoriale e
nasconde un errore di acquisizione)
**Area:** `internal/capabilities/assets/youtube/youtube_transcript.go`,
`internal/capabilities/youtube/usecase/text_track_resolver.go`,
adapter `yt-dlp-pipeline`
**Stato:** **CHIUSO LATO CODICE E LIVE** — gli errori yt-dlp non vengono più
scartati: auth/bot-check → 503 `auth_required`, errori transitori → 502
`acquisition_failed`, 404 solo per assenza reale; `?language=` va in testa e
`en-orig` viene risolto. Verifica live: transcript `en`, 19 cue, HTTP 200.

---

## 1. Sintomo

Per `RbqkMSu2Si4` l'endpoint rispondeva **404** con un messaggio generico:

```json
{"ok":false,"error":"no transcript available for this video (no captions on the configured languages)"}
```

Nessun campo `reason`, nessun `available_subtitle_languages`, nessuna
distinzione tra:

- video senza sottotitoli,
- sottotitoli esistenti ma non in lingua configurata,
- yt-dlp bloccato dal bot-check,
- file VTT scaricato ma vuoto.

Lo stesso video, con yt-dlp nightly e cookie validi, ha **sottotitoli
automatici inglesi**:

```text
[info] Available automatic captions for RbqkMSu2Si4:
en       English              vtt, srt, ttml, srv3, srv2, srv1, json3
en-orig  English (Original)   vtt, srt, ttml, srv3, srv2, srv1, json3
```

File prodotti: `RbqkMSu2Si4.en.vtt` e `RbqkMSu2Si4.en-orig.vtt`, 345.508 byte
ciascuno, **2.053 cue**, durata **00:31:21**.

---

## 2. Evidenza

### 2.1 La lingua richiesta viene ignorata

Tutte queste richieste hanno restituito lo stesso 404:

```bash
for L in en en-US en-orig it; do
  curl -sS -G "$VELOX_BASE_URL/api/clips/transcript" \
    --data-urlencode "url=https://www.youtube.com/watch?v=RbqkMSu2Si4" \
    --data-urlencode "language=$L" \
    -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN"
done
```

Il body non conteneva `reason` né `available_subtitle_languages`, quindi la
risposta proveniva da un binario precedente al fix diagnostico descritto in
`transcriptNotFound` (il codice nel repository ha già i campi, il processo
live no).

### 2.2 Il codice attuale distingue i casi, ma non gli errori di acquisizione

`youtube_transcript.go` mappa:

- `bundle == nil || bundle.IsEmpty()` → `transcriptNotFound` (404);
- errore del fetcher → `InternalError` (500).

Il problema è che un'acquisizione fallita **a monte** può essere trasformata
in bundle vuoto e quindi in 404 “no captions”. Inoltre il 404 non include
mai la lingua richiesta se il lister non è disponibile.

### 2.3 Il download diretto funziona

Con il fix del ticket 18:

```bash
yt-dlp --cookies /etc/pipelinegen/secrets/youtube.cookies.txt \
  --js-runtimes node --skip-download --write-auto-subs \
  --sub-langs 'en.*,en,en-orig' --sub-format vtt \
  -o 'vtt/%(id)s.%(ext)s' \
  'https://www.youtube.com/watch?v=RbqkMSu2Si4'
```

---

## 3. Causa

1. **Binario live non aggiornato** rispetto al codice che espone
   `reason` / `available_subtitle_languages`.
2. **Errore di acquisizione collassato in “niente sottotitoli”.** Il
   resolver restituisce un bundle vuoto anche quando yt-dlp è fallito; il
   chiamante non può distinguere 404 semantico da 502 di pipeline.
3. **Nessun fallback di lingua.** Se `en` non è disponibile ma `en-orig` sì,
   il resolver non prova la variante originale.
4. **Logging insufficiente.** Non vengono registrati video id, comando
   yt-dlp, exit code, byte del VTT e numero di cue; la diagnosi richiede di
   riprodurre a mano.

---

## 4. Soluzione completa, passo per passo

### Passo 1 — Deploy del binario aggiornato

Ricostruire e riavviare il processo che serve `/api/clips/transcript`
(vedi ticket 08 per il drift del release tree). Verificare che il body 404
contenga i campi nuovi:

```bash
curl -sS -G "$VELOX_BASE_URL/api/clips/transcript" \
  --data-urlencode "url=https://www.youtube.com/watch?v=RbqkMSu2Si4" \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" | jq .
```

Atteso in caso di assenza reale:

```json
{
  "ok": false,
  "error": "no transcript available for this video",
  "reason": "no_captions_on_video",
  "available_subtitle_languages": ["en", "en-orig"]
}
```

### Passo 2 — Propagare l'errore di acquisizione

Nel resolver/adapters, introdurre un errore tipizzato:

```go
type TranscriptAcquisitionError struct {
    VideoID string
    Command string
    ExitCode int
    StderrTail string
}
```

Regole:

- exit code ≠ 0 di yt-dlp → **502** `reason=acquisition_failed`, con
  `retryable=true` e `stderr_tail` sanificato (max 500 caratteri, niente
  cookie/token);
- bot-check (`Sign in to confirm`) → **503** `reason=auth_required`,
  `retryable=false` finché il jar non viene aggiornato;
- VTT presente ma 0 cue → **422** `reason=empty_subtitles`;
- nessuna track → **404** `reason=no_captions_on_video`.

Il 404 deve restare solo per il caso semanticamente vero.

### Passo 3 — Fallback di lingua deterministico

Ordine da implementare nel resolver:

```text
lingua richiesta
→ en-orig (se richiesta en)
→ en
→ lingue configurate
→ prima lingua disponibile (solo se il chiamante ha passato `language=*`)
```

Per ogni tentativo loggare `video_id`, `language`, `bytes`, `cue_count`.
Non restituire un bundle vuoto se un tentativo successivo ha prodotto cue.

### Passo 4 — Diagnostica sempre presente

Anche nel 404 includere:

```json
{
  "video_id": "...",
  "requested_language": "en",
  "available_subtitle_languages": ["en", "en-orig"],
  "checked_languages": ["en", "en-orig"],
  "yt_dlp_version": "2026.12.08.232658"
}
```

Se il lister non è disponibile, restituire `available_subtitle_languages: []`
esplicitamente, non omettere il campo.

### Passo 5 — Cache e osservabilità

- Salvare il VTT normalizzato in cache per `(video_id, language, format)` con
  TTL e hash; un secondo 404 non deve rilanciare yt-dlp se il file esiste.
- Metriche: `transcript_requests_total{result}`, `transcript_acquisition_ms`,
  `transcript_cues`, `transcript_bytes`.
- Alert su `auth_required` e su `acquisition_failed` ripetuti.

---

## 5. Test

### 5.1 Unit test

- fetcher che restituisce errore → handler 502 con `reason=acquisition_failed`;
- fetcher che restituisce bundle vuoto + lister `["en","en-orig"]` → 404 con
  `reason=no_captions_on_video` e lingue elencate;
- `language=it` su video solo `en` → 404 `requested_language_missing`;
- `language=en` con solo `en-orig` → 200 e cue.

### 5.2 Live

```bash
# video con auto-caption inglesi
curl -sS -G "$VELOX_BASE_URL/api/clips/transcript" \
  --data-urlencode "url=https://www.youtube.com/watch?v=RbqkMSu2Si4" \
  --data-urlencode "language=en" \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" \
  | jq '{ok,language,cue_count,chars:(.text|length)}'
# atteso: ok=true, cue_count=2053, chars≈37330

# video senza sottotitoli (controllare un caso noto)
# atteso: 404 reason=no_captions_on_video, available_subtitle_languages=[]
```

---

## 6. Criteri di accettazione

- [ ] Il 404 non viene più usato per errori di rete/autenticazione.
- [ ] `language=en` su `RbqkMSu2Si4` restituisce 2.053 cue.
- [ ] Il body 404 contiene sempre `reason` e
      `available_subtitle_languages`.
- [ ] Un errore yt-dlp produce 502/503 con `retryable` corretto e stderr
      sanificato.
- [ ] I log permettono di ricostruire comando, versione, lingua e byte senza
      rieseguire il download.

---

## 7. Note

- Il ticket 18 è prerequisito: senza un'acquisizione funzionante questo
  endpoint non può restituire cue.
- La cache VTT non deve mai restituire un 200 con testo vuoto: un VTT con 0
  cue è un errore, non un successo.
