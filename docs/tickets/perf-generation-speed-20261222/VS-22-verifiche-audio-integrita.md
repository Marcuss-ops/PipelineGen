# VS-22 · Consolidamento verifiche audio e integrità

**Stato:** PRONTO — codice/test completati; chiusura live bloccata
**Priorità:** P1
**Area:** `scripts/watch_local_job.py` (legacy), `internal/capabilities/finalization/local/` (VS-17), `internal/capabilities/scripts/audio/final_audio_cache.go`, `internal/capabilities/scripts/finaljob/final_job_objectstore.go`
**Evidenza:** il watcher verifica l'audio tre volte (nuovo M4A, match per SHA, MP4 assemblato), legge più volte gli stessi file per SHA/copia/MD5/SHA256 e usa `assert` Python per controlli critici. Misura `delta_ms` e intervalli di silenzio ma non applica tutte le soglie in automatico.

[Indice della wave](00-INDEX.md) · Correlati: [VS-17](VS-17-finalizzatore-locale-ufficiale.md), [VS-21](VS-21-download-concorrente-asset.md), [VS-19](VS-19-consegna-drive-ricevuta.md)

## Problema ed evidenza verificata

Dal watcher reale:

- `hashlib.sha256(pathlib.Path(cand).read_bytes())` per trovare l'audio per SHA;
- `assert matched and hashlib.sha256(audio_path.read_bytes()).hexdigest() == a_sha`;
- `ffmpeg -af silencedetect` sull'audio, poi di nuovo sull'MP4;
- `md5sum` e `sha256sum` come due processi separati;
- `assert len(audio_assets) == 1`, `assert ok`, `assert sha_bad == 0`, `assert tot_sil < 10.0`.

Gli `assert` possono essere disattivati con `python -O`: non sono controlli di produzione. Inoltre `delta_ms` e `final_silence_intervals` vengono solo registrati nel JSON finale.

## Soluzione passo per passo

1. **Definire un `IntegrityVerifier` nel finalizzatore** con un solo passaggio per file:
   - apre il file una volta;
   - calcola SHA256 e MD5 in streaming nello stesso loop (se MD5 serve per compatibilità con sistemi esterni);
   - restituisce size, durata e hash.
   Eliminare `md5sum`/`sha256sum` come processi separati.
2. **Condividere il risultato verificato**: VS-21 verifica gli asset in streaming durante il download; VS-17 riutilizza quel certificato per l'assemblaggio; VS-19 lo mette nella ricevuta. Nessun terzo/quieto ricalcolo.
3. **Mantenere tre controlli audio distinti ma non tre scansioni**:
   - (a) audio master sorgente: SHA + durata (una volta);
   - (b) audio nel MP4 assemblato: durata, `delta_ms` video/audio, silenze finali (obbligatorio);
   - (c) coerenza con il piano: `audio.sha256` dell'evento VS-18.
   La scansione (a) non va ripetuta sullo stesso path.
4. **Trasformare gli assert in errori typed**:
   - `ASSET_SHA_MISMATCH`, `AUDIO_SILENCE_EXCEEDED`, `AV_DURATION_DELTA_EXCEEDED`, `FINAL_VIDEO_HASH_MISMATCH`, `ASSET_INDEX_AMBIGUOUS`.
   Ogni errore include run ID, asset ID e valore misurato. Il job deve restare `FAILED` con ricevuta, non proseguire.
5. **Applicare le soglie automaticamente**: `delta_ms` ≤ soglia configurata, silenze finali ≤ soglia, durata video/audio coerente, frame count atteso. I valori misurati oggi (delta 0–0,67 ms, silence 0 s) diventano la baseline dei test, non una scusa per non controllare.
6. **Non abbassare i criteri**: la verifica finale sull'MP4 consegnato resta obbligatoria anche se tutti gli input sono certificati: controlla il risultato reale dell'assemblaggio.
7. **Unificare il report**: un solo JSON di verifica con `asset_checks`, `audio_checks`, `video_checks`, `delivery_checks`, collegato alla ricevuta VS-19. Sostituisce il dizionario stampato a mano dal watcher.
8. **Legacy**: se lo script Python resta usato in `mode=remote`, sostituire gli `assert` con `raise FinalizationError(...)` e usare un unico hash helper; non deve però diventare il percorso ufficiale.

## Test da aggiungere

- `integrity_verifier_test.go`: un solo open/read per file; SHA e MD5 corretti; file grande (100 MB) senza doppia lettura (conteggio syscall o reader strumentato).
- `audio_gate_test.go`: silenzio 9,9 s passa, 10,1 s rifiuta; delta 0,67 ms passa, soglia oltre rifiuta.
- `no_assert_test.go`: grep/analisi statica che vieta `assert` nel percorso di finalizzazione.
- `receipt_integrity_test.go`: il report contiene tutti i controlli e la ricevuta li referenzia.

```bash
cd refactored
go test ./internal/capabilities/finalization ./internal/capabilities/scripts/audio -run 'Integrity|Audio|Verify' -count=1
grep -R "assert " -n scripts/ | head -20
```

## Criteri di chiusura

- [ ] Nessun `assert` nei controlli critici del percorso ufficiale.
- [ ] Un solo passaggio di hashing per file.
- [ ] Soglie applicate automaticamente con errori typed.
- [ ] Verifica finale sull'MP4 conservata.
- [ ] Report unico collegato alla ricevuta.

## Non fare

- Non rimuovere la verifica dell'MP4 finale perché "gli input sono già certificati": è il controllo che protegge dall'assemblaggio sbagliato.
- Non usare MD5 come identità di sicurezza: resta solo per compatibilità; SHA256 è l'identità.
- Non silenziare i controlli con flag di comodo: se una soglia è sbagliata, va cambiata con revisione e test.

## Stato operativo aggiornato — 22/12 15:10 UTC

**Completato:** `HashOnce` calcola SHA256+MD5 in un solo passaggio; `ErrAudioBelowThreshold` e `ErrIntegrity` tipizzati in `integrity.go`.

**Verifica eseguita:** `go test ./internal/capabilities/finalization -count=1` → OK.

**Resta per la chiusura:** MP4 finale verificato su disco con hash registrato e soglia audio esplicita, senza `assert` Python.

---

## Verifica chiusura — 22/12 16:20 UTC

**Stato al controllo:** PRONTO — codice/test completati; chiusura live bloccata — **non chiuso**.

**Manca per la chiusura:** MP4 finale verificato su disco con hash registrato e report unico collegato alla `DeliveryReceipt`; le soglie audio sono già applicate con errori typed.

**Nota di verifica:** il comando storico cita `internal/overlay`, non presente in questo checkout; quello corretto è `go test ./internal/capabilities/finalization ./internal/capabilities/scripts/audio -run 'Integrity|Audio|Verify' -count=1` → OK. `go test ./internal/capabilities/finalization -run TestHashOnceAndTypedGates -count=1` → PASS; `grep -R 'assert '` sui percorsi ufficiali → 0 risultati. I due errori hard sui digest sono corretti dal commit `4a36c384a` e `make verify-architecture` è PASS.

**Evidenza del controllo:** i comandi offline del ticket sono stati eseguiti il 22/12; non risulta l’evidenza live richiesta (job ID, metriche, deploy). Riepilogo e gate in `00-INDEX.md`.


## Canary `final_job=false` — 22/12 20:07 UTC

Job reale `job_1797970021225456422_11033cdf` (payload `ops/jobs/vs-canary-20261222/payloads/vs-canary-nofinal-v4.generate.json`, copia non storica con `final_job=false`): **SUCCEEDED**, `retry_count=0`, 17 fasi, `wall=1.061s`, `queue=0s`, bottleneck `audio_compile` (25,07%). `CERTIFIED_SUMMARY`: `duration_video_s=900.91`, `duration_audio_s=900.91`, `av_delta_frames=0`, `manifest_sha256=5b95f34d1a9675778340fd3f182a8cde913c6cd6d85f3e4ee401acc45dfc99b3`.

Il canary è tuttavia `scene_assets_only`: `localized_renders=0`, `overlay_render=0s`, `final_mp4_sha256` vuoto, nessuna ricevuta di consegna MP4. Dimostra deploy `c3d320e6e` e assenza di retry identici, ma **non soddisfa i criteri specifici di questo ticket** (replay mirati, hit GPU/cache, baseline, MP4 o ricevuta). Stato invariato: **PRONTO — non chiuso**.
