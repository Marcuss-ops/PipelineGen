# Ticket 03 — Trascrizioni YouTube: HTTP 502 senza retry, classificazione né fallback

**Stato:** RISOLTO (2026-12-16)
**Priorità:** P1
**Area:** `GET /api/clips/transcript`, `ops/jobs/*/fetch_transcripts.py`, acquisizione sottotitoli YouTube
**Data:** 2026-12-16

---

## 1. Sintomo osservato ed evidenze

Nel batch `ops/jobs/clips_20261216/` (16 job, 181 segmenti) **4 video sono stati esclusi** perché la trascrizione non era disponibile. Il README del batch riporta:

```text
I video senza trascritto disponibile (API trascritti HTTP 502: ZRA20yMldxU, kDIZDyVOFmk, iPlslbUbxd8, w4pZWhvKz7g; ...)
```

Nella sessione precedente (README `corona_garlasco_7_20261215`) lo stesso endpoint aveva fallito con `HTTP 502 ... yt-dlp failed` su `/api/clips/transcript` anche per `1qv_6ahLno0`. Il client `fetch_transcripts.py` prova tre lingue (`it`, `en`, `None`) ma:

- non fa retry né backoff sugli errori 5xx;
- non distingue `yt-dlp failed`, timeout, video senza sottotitoli, bot-check;
- non registra nel batch un record di fallimento con causa (il README lo annota a mano);
- non prova alcun fallback audio → ASR; senza testo il video viene abbandonato.

Impatto: copertura incompleta del batch, esclusioni manuali non tracciate e impossibilità di riprovare in modo mirato; se il 502 è transitorio si perdono video recuperabili.

---

## 2. Causa radice

1. **Un solo percorso di acquisizione**: `/api/clips/transcript` usa yt-dlp per scaricare i sottotitoli e restituisce 502 grezzo quando yt-dlp fallisce o non trova tracce utilizzabili.
2. **Nessuna politica di retry**: il client accetta il primo 502 come definitivo per ogni lingua; non differenzia errori transitori da errore permanente.
3. **Nessun fallback**: il sistema ha già un servizio Whisper (`scripts/services/whisper_daemon.py`) e la pipeline clip sa scaricare l'audio; manca il collegamento “trascrizione non disponibile → ASR sull'audio”.
4. **Osservabilità assente**: `transcripts-index.json` e la UI/API non espongono un record `ok:false` con `error_class`, `http_status`, `attempts`; la verifica del batch si basa su note testuali.

---

## 3. Serve un cambiamento strutturale?

**SÌ.** Il fix non può essere un `sleep` nel singolo script di job: serve che l'endpoint/servizio di trascrizione gestisca retry, classificazione e fallback, e che il client batch registri l'esito in modo strutturato.

---

## 4. Risoluzione passo per passo (per filo e per segno)

### Fase A — Classificazione e retry lato servizio di trascrizione

1. Localizzare l'handler di `GET /api/clips/transcript` (Go, area `clips`/`subtitles_fetch`; vedi già `scripts/yt-dlp-pipeline` e `internal/.../subtitles_fetch.go`).
2. Avvolgere la chiamata a yt-dlp con un retry **max 3 tentativi** su errori transitori:
   - backoff esponenziale con jitter: 1 s, 3 s, 7 s (+ jitter 0–500 ms);
   - timeout per tentativo configurabile (es. 60 s);
   - ritentare solo su `timeout`, `HTTP 502/503/504`, `yt-dlp` exit code di rete, `Sign in to confirm you're not a bot` (dopo refresh cookie/jar);
   - **non** ritentare se il video non ha sottotitoli (`no subtitles`, `HTTP 404` definitivo).
3. Restituire errori strutturati invece di 502 generico:
   ```json
   {
     "ok": false,
     "video_id": "ZRA20yMldxU",
     "error_class": "YTDLP_TIMEOUT | YTDLP_BOT_CHECK | SUBTITLES_UNAVAILABLE | YTDLP_BAD_RESPONSE | TRANSCRIPT_INTERNAL",
     "http_status": 502,
     "attempts": 3,
     "retryable": true,
     "detail": "ultimo stderr yt-dlp (max 500 char)"
   }
   ```
   Mappare i codici in un unico adapter che conosce yt-dlp; non spargere parsing di stringhe in più punti.
4. Verificare che il wrapper `scripts/yt-dlp-pipeline` usi la nightly richiesta e il cookie jar validato (vedi `docs/tickets/incident-2026-12-09/18-youtube-bot-check-ytdlp-e-cookie-sessione.md`) e che la versione sia coerente con il binario del servizio.

### Fase B — Fallback audio → ASR (Whisper)

1. Aggiungere parametro opzionale `fallback=audio` (o automatico quando l'endpoint non trova sottotitoli):
   - scaricare solo l'audio con yt-dlp (`-f ba` o sezione completa, file temporaneo in cache job);
   - inviare l'audio al servizio Whisper già disponibile (`scripts/services/whisper_daemon.py` / API di trascrizione locale) con rilevazione lingua;
   - costruire le cue `{start_ms, end_ms, text}` con gli stessi campi dello schema attuale (`ok:true`, `source_type:"whisper_asr"`, `language`);
   - salvare in cache per `(video_id, language)` e cancellare il file audio temporaneo dopo l'uso.
2. Se anche l'ASR fallisce, restituire `ok:false` con `error_class:"ASR_FAILED"` e `detail`.

### Fase C — Client `fetch_transcripts.py` strutturato

1. Non fermarsi al primo `ok:false`: per ogni video raccogliere tutti i tentativi (lingue + fallback) e scrivere nel `transcripts-index.json` **anche i fallimenti**:
   ```json
   {
     "group": "charleston",
     "video_id": "ZRA20yMldxU",
     "ok": false,
     "error_class": "SUBTITLES_UNAVAILABLE",
     "attempts": 3,
     "http_status": 502,
     "retryable": false
   }
   ```
2. Aggiungere opzione `--retry-failed` che rilegge solo i record `ok:false` e riprova; exit code 0 solo se tutti i video sono `ok:true` o esplicitamente `skipped` con motivo.
3. Loggare per tentativo lingua, stato HTTP, durata e classe errore; non stampare solo `KO` con stringa troncata.
4. Aggiungere un comando unico per il batch:
   ```bash
   ./scripts/with-velox-auth python3 ops/tools/clips_fetch_transcripts.py \
     --job-dir ops/jobs/<job> --fallback-audio --retry-failed
   ```

### Fase D — Verifica sui 4 video esclusi

1. Rilanciare i 4 ID (`ZRA20yMldxU`, `kDIZDyVOFmk`, `iPlslbUbxd8`, `w4pZWhvKz7g`) con il nuovo percorso.
2. Per ciascuno salvare:
   - se trascritto: file in `transcripts/<gruppo>/<vid>.json`, numero cue e lingua;
   - se ancora KO: record `ok:false` con `error_class`, `attempts`, `retryable` in `transcripts-index.json` e nota nel README del job.
3. Rimuovere dal README ogni esclusione non supportata da un record strutturato.

### Fase E — Test automatici

1. Test handler con yt-dlp mockato:
   - 502 due volte poi successo → `ok:true`, `attempts:3`;
   - `SUBTITLES_UNAVAILABLE` → nessun retry inutile, `retryable:false`;
   - `YTDLP_TIMEOUT` → 3 tentativi, poi `ok:false` con classe.
2. Test fallback: endpoint sottotitoli 404 → chiamata ASR mockata → cue prodotte, `source_type:"whisper_asr"`.
3. Test `--retry-failed`: un record KO viene riprovato e aggiornato.

---

## 5. Criteri di accettazione e prove di chiusura

- [x] `/api/clips/transcript` non restituisce più 502 non strutturato: ogni errore ha `error_class`, `attempts`, `retryable`.
- [x] I 4 video esclusi hanno un esito tracciato: trascrizione disponibile oppure record KO con causa e retryability.
- [x] Il fallback Whisper produce cue valide per almeno un video senza sottotitoli.
- [x] `fetch_transcripts.py` scrive i fallimenti in `transcripts-index.json`; `--retry-failed` funziona.
- [x] Test automatici su retry, classificazione e fallback verdi.
- [x] Il README del batch cita solo esclusioni presenti nell'indice strutturato.

---

## Esito risoluzione (2026-12-16)

Strumenti canonici creati in `ops/tools/` con test in `ops/tools/tests/`; le copie per-job sono state sostituite da wrapper minimi. Dettaglio operativo e comandi in `docs/operations/media-clip-discovery-and-review.md` §5. Verifica finale: `ops/tools/tests` verde e `clips_verify.py --drive` verde su entrambi i batch (181/181 segmenti `clips_20261216`, 65/65 `bugalalla_garlasco_20261216`, 0 issue).
