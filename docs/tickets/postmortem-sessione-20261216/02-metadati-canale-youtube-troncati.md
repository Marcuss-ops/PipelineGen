# Ticket 02 — Metadati canale YouTube troncati e incompleti con `--flat-playlist`

**Stato:** RISOLTO (2026-12-16)
**Priorità:** P2
**Area:** acquisizione sorgenti YouTube / generazione `sources.json`
**Data:** 2026-12-16

---

## 1. Sintomo osservato ed evidenze

Per ottenere gli ultimi 3 video del canale `https://www.youtube.com/@Bugalalla/videos` è stato usato:

```bash
yt-dlp --flat-playlist --playlist-end 3 --print "%(id)s\t%(title)s\t%(duration)s\t%(upload_date)s" "https://www.youtube.com/@Bugalalla/videos"
```

Output osservato:

```text
SEe2YzbubDQ	Special Photos 12/15/2026 FINAL	1908	NA
KY2REyCqGBI	Garlasco News: The Consultants' Elite Called to Answer Before the Pavia Public Prosecutor's Office	4360	NA
GNxDNM72Hk4	Exclusive Special Version 2: The Court Blocks Le Iene - The Evidence Stopping Bruzzone and Associ...	3267	NA
```

Problemi:

1. **Titolo troncato con `...`** per `GNxDNM72Hk4` (il titolo reale è `Speciale Esclusivo Versione 2: Il Tribunale blocca Le Iene - Le prove che fermano Bruzzone e Soci`).
2. **`upload_date` assente (`NA`)** per tutti e 3 i video; la data è servita per ordinare “ultimi 3” e per i nomi cartella del giorno.
3. **Titolo inglese automatico** in `--flat-playlist` (`Special Photos...`) diverso dal titolo italiano reale del video.
4. **Durata diversa di 1 s** tra flat playlist e video reale: `1908` vs `1907`, `4360` vs `4359`, `3267` vs `3266`.
5. Per avere i dati giusti è stato necessario un second pass manuale per singolo video:

```bash
for id in SEe2YzbubDQ KY2REyCqGBI GNxDNM72Hk4; do
  yt-dlp --skip-download --no-warnings \
    --print "%(id)s\t%(title)s\t%(duration)s\t%(channel)s\t%(upload_date)s" \
    "https://www.youtube.com/watch?v=$id"
done
```

Output corretto:

```text
SEe2YzbubDQ	Garlasco Speciale: Oltre 200 foto inedite, che permettono una nuova ricostruzione del 13 Agosto 2007	1907	Bugalalla Crime	20261216
KY2REyCqGBI	Garlasco News: La Casta dei Consulenti chiamata a rispondere di fronte alla Procura di Pavia	4359	Bugalalla Crime	20261215
GNxDNM72Hk4	Speciale Esclusivo Versione 2: Il Tribunale blocca Le Iene - Le prove che fermano Bruzzone e Soci	3266	Bugalalla Crime	20261214
```

---

## 2. Causa radice

Le entry della playlist piatta di YouTube sono generate dalla pagina elenco del canale: il campo `title` è già abbreviato dal client/estrattore quando supera una soglia di visualizzazione, e `upload_date` non è disponibile senza il caricamento della pagina watch del singolo video. Il fuso/estratti possono inoltre arrotondare `duration` di 1 secondo. Il flusso operativo non aveva un secondo pass obbligatorio né una validazione dei campi, quindi un titolo troncato o `NA` poteva finire in `sources.json` e nel nome della sottocartella Drive.

---

## 3. Serve un cambiamento strutturale?

**SÌ.** Serve un unico script di discovery canale che faccia sempre il doppio pass (lista ID → metadati completi per video) e validi i dati prima di scrivere `sources.json`. Le chiamate yt-dlp manuali non sono ripetibili e non hanno test.

---

## 4. Risoluzione passo per passo (per filo e per segno)

### Fase A — Creare lo script canonico `latest_channel_videos.py`

1. Posizione consigliata: `refactored/ops/tools/latest_channel_videos.py`.
2. Interfaccia:
   ```bash
   python3 ops/tools/latest_channel_videos.py \
     --channel "https://www.youtube.com/@Bugalalla/videos" \
     --limit 3 \
     --out ops/jobs/bugalalla_garlasco_20261216/sources.json \
     --group bugalalla
   ```
   Opzioni: `--json` per stampare a stdout, `--yt-dlp` per sovrascrivere il binario, `--sleep` per rate limit, `--check` per validare un file esistente.
3. Implementazione in due fasi:
   - **Fase 1 — lista ID:** eseguire
     ```bash
     yt-dlp --flat-playlist --playlist-end <limit> --print "%(id)s" "<channel>"
     ```
     e raccogliere gli ID non vuoti, preservando l'ordine restituito da YouTube (dal più recente).
   - **Fase 2 — metadati completi:** per ciascun ID eseguire
     ```bash
     yt-dlp --skip-download --no-warnings --print "%(id)s\t%(title)s\t%(duration)s\t%(channel)s\t%(upload_date)s\t%(webpage_url)s" "https://www.youtube.com/watch?v=<id>"
     ```
     con timeout per chiamata (es. 60 s) e retry 2 volte in caso di errore di rete.
   - Fallback se `yt-dlp` fallisce sul singolo video: chiamare l'API interna `GET /api/clips/info?url=https://www.youtube.com/watch?v=<id>` tramite `refactored/scripts/with-velox-auth`, mappando `title`, `duration` (ms → s), `channel`, `upload_date`.
4. Output `sources.json` conforme a quello già usato da `fetch_transcripts.py`:
   ```json
   {
     "bugalalla": {
       "celebrity": "Garlasco",
       "channel": "Bugalalla Crime",
       "folder_id": "1N-Y9TuhrMZ8Iyzq1zD0wACLbudpglGOp",
       "path": "Clips/Saggezza/Garlasco",
       "urls": ["https://www.youtube.com/watch?v=SEe2YzbubDQ", "..."],
       "titles": ["titolo completo 1", "..."],
       "durations": [1907, 4359, 3266],
       "upload_dates": ["20261216", "20261215", "20261214"]
     }
   }
   ```
   `folder_id`, `celebrity`, `path` possono essere passati con flag (`--folder-id`, `--celebrity`, `--path`) o mantenuti da un file di configurazione; lo script non deve indovinarli.
5. **Validazione fail-closed** prima di scrivere:
   - `len(urls) == limit` salvo video mancanti segnalati esplicitamente;
   - ogni titolo non termina con `...` e non è vuoto;
   - `duration` intero > 0 e nessuna durata `NA`;
   - `upload_date` rispetta `^[0-9]{8}$` e non è `NA`;
   - `channel` non vuoto;
   - ordinamento per `upload_date` decrescente coerente con la lista del canale (se un video è più vecchio dell'ultimo, errore o warning bloccante).
6. Aggiungere anche un controllo sul nome cartella: il nome `20261216-clips-<vid> - ...` va generato dal titolo completo, sanificato (sostituire `/`, `:` e caratteri non sicuri con `_`, massimo 80–100 caratteri) e **non** dal titolo troncato della flat playlist.

### Fase B — Test e documentazione

1. Test unitari con output yt-dlp mockato:
   - flat playlist con titolo `...` e `NA` → il file finale contiene titolo completo, data e durata reale;
   - un ID che fallisce il secondo pass → fallback API o errore esplicito, mai `NA` silenzioso;
   - `--check` su un `sources.json` con titolo troncato o data `NA` → exit code non zero.
2. Aggiornare la documentazione operativa (es. `docs/operations/media-clip-discovery-and-review.md` o README clip) con il comando unico e l'avvertenza di non usare `--flat-playlist` per titoli/durate/date.
3. Verificare sul canale reale:
   ```bash
   python3 ops/tools/latest_channel_videos.py --channel "https://www.youtube.com/@Bugalalla/videos" --limit 3 --json
   ```
   e confrontare con i 3 video del job `bugalalla_garlasco_20261216`.

---

## 5. Criteri di accettazione e prove di chiusura

- [x] Lo script restituisce per `GNxDNM72Hk4` il titolo completo `Speciale Esclusivo Versione 2: Il Tribunale blocca Le Iene - Le prove che fermano Bruzzone e Soci`.
- [x] Nessun campo `NA`/vuoto in `sources.json`; date `20261216`, `20261215`, `20261214` e durate `1907`, `4359`, `3266`.
- [x] `--check` fallisce su titolo troncato o data mancante.
- [x] Test automatici verdi con fixture flat-playlist troncata e risposta per-video completa.
- [x] La procedura è documentata e non richiede più comandi manuali per canale.

---

## Esito risoluzione (2026-12-16)

Strumenti canonici creati in `ops/tools/` con test in `ops/tools/tests/`; le copie per-job sono state sostituite da wrapper minimi. Dettaglio operativo e comandi in `docs/operations/media-clip-discovery-and-review.md` §5. Verifica finale: `ops/tools/tests` verde e `clips_verify.py --drive` verde su entrambi i batch (181/181 segmenti `clips_20261216`, 65/65 `bugalalla_garlasco_20261216`, 0 issue).
