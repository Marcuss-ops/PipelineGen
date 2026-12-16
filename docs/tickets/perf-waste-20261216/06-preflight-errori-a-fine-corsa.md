# 06 — Preflight: gli errori deterministici si scoprono a fine corsa

**Data:** 2026-12-16
**Priorità:** P2 — 6 job falliti oggi dopo lavoro già speso
**Area:** `refactored/internal/capabilities/scripts/mediapreflight/media_preflight.go`,
`internal/capabilities/scripts/clips/audio_prepare.go`,
`internal/capabilities/scripts/runner/execution.go`,
pubblicazione documenti/Drive (stage `PUBLISHING_DOCUMENTS`)
**Spreco:** Lavoro buttato: TTS e render prima di un errore prevedibile
**Stato:** APERTO

## Sintomo misurato (2026-12-16)

| Job | Esito | Tempo | Dove | Errore |
|---|---|---:|---|---|
| `job_1797404982683229227_58af8f47` | FAILED | 220 s | COMPILING_AUDIO | `source window [0,15000]ms exceeds original audio duration 1633ms` |
| `job_1797404965524142611_230abec9` | FAILED | 390 s | VOICEOVER (388 s) | errore tecnico dopo 388 s di TTS/render |
| `job_1797410316629625539_4c3d0a18` | FAILED | 1.157 s | PUBLISHING_DOCUMENTS | duplicato di un job poi riuscito |
| 1 job | FAILED | 33 s | PUBLISHING_DOCUMENTS | errore di pubblicazione |
| 2 job | FAILED | 5 s | — | `REMOTE_CAPABILITY_MISSING` |

Il primo caso è un dato d'ingresso che non torna (finestra video/audio più
lunga dell'audio originale). Il secondo va letto dal DB: la causa va scritta
nel ticket. Il terzo e il quarto sono pubblicazione non idempotente o non
validata prima. I due a 5 s sono capability non cablata.

## Evidenza nel codice (verificata)

- `internal/capabilities/scripts/clips/audio_prepare.go:360-385`:
  `source window [%d,%d]ms exceeds original audio duration %dms` — il
  controllo esiste, ma scatta in compilazione audio, non al submit.
- `internal/capabilities/scripts/mediapreflight/media_preflight.go:555-578`:
  `validateFixedClipAudio` contiene lo stesso controllo ma evidently non
  copre questa forma di payload (o gira con durata non ancora risolta).
- `internal/capabilities/scripts/runner/execution.go:222`:
  `REMOTE_CAPABILITY_MISSING: finaljob stock source certification capability
  preflight is not wired`.
- `internal/app/wiring/scriptpreflight/stock_gate.go:188` e
  `internal/kernel/script/stock_references.go`: precedenti di errori scoperti
  a `PUBLISHING_DOCUMENTS` dopo l'85% del lavoro.

## Passo 1 — finestra audio nel preflight

1. In `media_preflight.go`, estendere `validateFixedClipAudio` a tutte le
   sorgenti di finestra che arrivano nel payload (scene fixed, playback
   `SourceInMS`/`SourceOutMS`, clip con audio originale) e chiamarlo anche
   nel preflight dell'endpoint di generazione (`/api/script/preflight`) e
   al submit.
2. Se la durata dell'audio originale non è ancora nota, risolverla dal
   catalogo/probe prima di accettare il job (costo: una probe per asset,
   non un TTS).
3. Messaggio: includere `job`/`scene`/`clip`/finestra e durata reale.
4. Test: payload con `SourceInMS=0`, `SourceOutMS=15000` e audio 1.633 ms
   deve essere rifiutato in preflight con 422, prima di creare il job.

## Passo 2 — capability remota nel preflight

1. Per `FinalJobStockSourceCertificationCapability` (e ogni capability
   remota richiesta dal payload), verificare la presenza nel preflight:
   se manca, rispondere 422 con `REMOTE_CAPABILITY_MISSING` prima di
   accettare il job (non dopo 5 s di esecuzione).
2. I due job falliti a 5 s oggi vanno riletti per capire quale capability
   mancava; se è una capability che dovrebbe essere cablata, aprire il
   wiring mancante e chiudere il buco alla radice.

## Passo 3 — pubblicazione idempotente

1. Rivedere lo stage `PUBLISHING_DOCUMENTS` (i chiamanti in
   `internal/capabilities/scripts/runner_lifecycle.go:57`,
   `final_job_source.go:57-258`) e il publisher Drive/catalogo.
2. Rendere la pubblicazione idempotente per `(run_id, asset_id, content_hash)`:
   se il documento esiste già con lo stesso hash, restituire il receipt
   esistente (`drive_file_id`, `status=published`) invece di errore.
3. Se il job `job_1797410316629625539_4c3d0a18` era un duplicato
   (stesso contenuto di un altro job), il fix sopra lo chiude come
   `SUCCEEDED` con lo stesso artifact id; aggiungere test di doppia
   esecuzione concorrente.
4. Per il fallimento a 33 s di oggi: leggere `error_code` e `error_message`
   dal DB e aggiungere il controllo/validazione corrispondente in preflight
   se è deterministico; se è transitorio, verificare che il retry esista.

Query per estrarre gli errori esatti (da eseguire in sola lettura):

```bash
sqlite3 -readonly refactored/data/jobs/jobs.db.sqlite \
 "select id, status, error, created_at from jobs where created_at >= '2026-12-16' and status='FAILED' order by created_at;"
```

## Criteri di accettazione

- [ ] Payload con finestra audio impossibile: rifiutato in preflight in
      <1 s, 422 con dettaglio; test verde.
- [ ] Capability mancante: rifiutata in preflight, non dopo 5 s; test.
- [ ] Pubblicazione idempotente: doppia esecuzione sullo stesso contenuto
      produce un solo documento e due esiti positivi; test concorrente.
- [ ] I 6 fallimenti di oggi hanno ciascuno la causa scritta nel ticket e,
      quando deterministica, una regola di preflight che li intercetta.
- [ ] Nessuna modifica di tolleranza: i controlli restano fail-closed.

## Rischi e rollback

- **Preflight più lento** se risolve troppe durate: limitare alla cache
  catalogo e a una probe per asset, con timeout breve.
- **Idempotenza che maschera un contenuto cambiato**: la chiave include
  l'hash del contenuto; un hash diverso è un conflitto legittimo, non un
  successo.
- **Rollback**: le regole di preflight sono additive e configurabili; la
  pubblicazione idempotente si testa con flag se serve.
