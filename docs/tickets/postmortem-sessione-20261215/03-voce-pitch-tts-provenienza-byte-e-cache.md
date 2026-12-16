# Ticket 03 — Voce e pitch TTS non certificati sui byte finali, percorsi di riuso asimmetrici e `force_refresh` globale

**Stato:** CODICE COMPLETATO E PUSHATO su `main` — guardie di fingerprint/SHA e `invalidation_scope` selettivo (`tts`, `render`, `audio_master`, `final_assembly`, `assets`) implementati e testati; **resta solo la certificazione live sui byte del canarino** (deploy, misura F0, ascolto).
**Priorità:** P0 (difetto uditivo diretto sul prodotto consegnato)
**Area:** Voiceover / TTS Cache / Checkpoint Resume / Audio Master (`internal/capabilities/scripts`, `internal/capabilities/voiceover`, `internal/capabilities/scripts/audio`)

---

## 1. Sintomo osservato ed evidenze

Dalla sessione (`codex-session-01a2756f-930b-7c51-8eb8-f7ef31a0ef74.md`, righe 28459–45274):
1. Sui 10 video consegnati, l'utente percepisce **cambi di voce/pitch del narratore** all'interno dello stesso episodio.
2. L'agente ha inizialmente negato il difetto per ore perché i log delle richieste TTS mostravano `it-IT-GiuseppeMultilingualNeural` e `-12Hz`.
3. L'ispezione del codice ha confermato **tre lacune strutturali reali**:
   - **Bypass sul resume da checkpoint:** `runner_phase_voiceover.go` controllava `if existing, ok := scene.Voiceover[item.Lang]; ok && existing.ID != "" { continue }`, riutilizzando un `AudioReference` già agganciato alla scena **senza verificare** che voce, pitch, rate o fingerprint corrispondessero al profilo richiesto!
   - **Chiave master audio cieca ai byte TTS:** la chiave del master audio includeva gli ID delle tracce ma non lo SHA-256 dei byte effettivi di ciascun chunk TTS; un artifact rigenerato o sostituito sotto lo stesso ID poteva collidere con un vecchio master cached.
   - **Assenza di manifest verificabile sui byte:** `contract.AudioReference` non esponeva in modo completo il legame `TTSRequestProfile -> RawTTSSHA256 -> PostProcessedSHA256 -> MasterAudioSHA256 -> FinalMP4AudioStream`.
4. **Effetto collaterale:** per aggirare la paura di pescare vecchi audio `-18Hz`, l'operatore/agente usava `force_refresh: true` globale, rigenerando inutilmente tutti i TTS, i render di scena e il final job anche quando era cambiato un solo layer.

---

## 2. Causa radice

Esistevano **due percorsi di riuso paralleli con contratti diversi**:
- **Percorso 1 (Cache TTS `process_segment_fingerprint.go`):** calcola correttamente il fingerprint su `(testo, lingua, provider, voce, pitch, rate, silence_policy)`.
- **Percorso 2 (Scena materializzata / checkpoint resume in `scripts`):** si fidava della presenza di `existing.ID != ""`, aggirando il fingerprint del Percorso 1.
- **Percorso 3 (Master audio cache):** non legava i digest fisici (`SHA-256`) dei file TTS assemblati.

Inoltre, nessun controllo automatizzato verificava **i byte audio realmente assemblati** (né crittograficamente via manifest né acusticamente via stima F0/pitch medio per scena), lasciando l'agente a dedurre lo stato dai soli log di richiesta.

---

## 3. Serve un cambiamento strutturale?

**SÌ — obbligatorio.**
I log di richiesta non sono una prova di conformità. Serve una **catena di provenienza crittografica end-to-end** (un solo profilo TTS tipizzato + fingerprint + SHA-256) e una **invalidazione selettiva per fase** (`invalidation_scopes`) che sostituisca l'abuso di `force_refresh: true`.

---

## 4. Risoluzione passo per passo (per filo e per segno)

### Fase A — Unica identità del profilo vocale end-to-end (verifica e chiusura del fix)
1. **Contratto `AudioReference` (`internal/capabilities/scripts/contract/model_values.go`):** assicurare che ogni `AudioReference` persista:
   - `VoiceProfileFingerprint` (stesso fingerprint V4 calcolato da `voiceover/service/process_segment_fingerprint.go`);
   - `Provider`, `Voice`, `Pitch`, `Rate`;
   - `RawSHA256` (byte usciti dal provider TTS) e `SHA256` (byte post-processati consegnati al mixer).
2. **Guardia su checkpoint resume (`internal/capabilities/scripts/artifact_checkpoint_resume.go` e `runner_phase_voiceover_phase.go`):**
   - Rifiutare il riuso se `existing.VoiceProfileFingerprint != expectedFingerprint` oppure se `existing.VoiceProfileFingerprint == ""` (record legacy senza provenienza).
   - Verificare lo `SHA-256` del file locale rispetto a quello registrato; se il file manca o differisce, rigenerare il solo segmento.
   - Distinguere gli artifact appena prodotti nello stesso run (per evitare doppia sintesi durante il fan-out quando `force_refresh` o invalidazione `voiceover` è attiva).
3. **Chiave del master audio (`internal/capabilities/scripts/runner_phase_audio.go` / `audio/canonical_timeline.go`):**
   - Includere nella chiave del piano e del master audio la sequenza ordinata di `(scene.ID, voiceover.VoiceProfileFingerprint, voiceover.SHA256, clip.AssetID, clip.SHA256)` oltre ai parametri di mix.
   - Se cambia un solo byte di un chunk TTS, la cache del master **deve** fare miss automaticamente senza bisogno di `force_refresh`.

### Fase B — Delivery Manifest e certificazione sui byte (eliminare la cecità da soli log)
1. **`DeliveryManifest` (`internal/capabilities/scripts/contract/delivery_manifest.go` e `artifacts_persistence.go`):**
   - Per ogni run terminale, scrivere un manifest JSON persistito che elenchi per ogni scena narrata:
     - `scene_id`, `text_sha256`, `provider`, `voice`, `pitch`, `rate`, `profile_fingerprint`, `cache_hit`, `raw_sha256`, `post_sha256`, `duration_ms`;
     - e a livello globale: `master_audio_sha256`, `final_mp4_sha256`, `unique_voice_profiles` (deve avere lunghezza **1** per una voce unica!).
2. **Fail-closed pre-pubblicazione:**
   - Se `len(unique_voice_profiles) > 1` in un job configurato con narratore singolo, **bloccare la pubblicazione** con errore deterministico `VOICE_PROFILE_DRIFT_DETECTED` prima di caricare l'MP4 su Drive.
3. **Verifica acustica oggettiva sul canarino (F0 + ascolto):**
   - Aggiungere uno script di audit post-canarino (es. `scripts/audit-voice-consistency.py` o comando `velox`) che, dato il manifest e l'MP4 consegnato:
     1. estrae la traccia audio dall'MP4 (`ffmpeg -i final.mp4 -vn -ac 1 -ar 24000 ...`);
     2. ritaglia le finestre delle scene narrate (`voiceover_only`) secondo i timestamp del piano canonico;
     3. misura il pitch mediano (F0 in Hz) e lo spettro per ciascuna scena narrata, segnalando qualsiasi outlier (> 15–20 Hz di scarto dalla mediana del narratore) — così si distingue **oggettivamente** un vero salto di pitch TTS (es. -12Hz vs 0Hz vs -18Hz, o drift di Edge TTS fra chiamate lunghe vs brevi) da una voce di clip originale.
   - **Nota importante su Edge TTS:** se dopo aver certificato che tutti i byte hanno `Giuseppe -12Hz` e `SHA-256` coerenti si rilevasse ancora uno scarto acustico fra raccordi da 20 parole e un epilogo da 1.810 parole, la causa sarebbe il prosody drift di Edge TTS su chunk molto brevi vs chunk lunghi (o chunking interno al provider): in quel caso va normalizzata la dimensione dei chunk TTS (es. 120–250 parole con contesto uniforme e nessuna variazione di `rate`/SSML) e verificata la differenza grezzo vs post-processato (`silenceremove`/`atempo`/`aresample` in `audio_post`).

### Fase C — Invalidazione selettiva al posto di `force_refresh: true` globale
1. Usare esplicitamente `invalidation_scopes` (`["voiceover"]`, `["audio_master"]`, `["final_assembly"]`) nei payload di retry invece di `force_refresh: true`.
2. Assicurarsi che cambiare solo il profilo voce invalidi `voiceover` → `audio_master` → `final_assembly`, mantenendo intatti i render video delle clip `no_voiceover` che non dipendono dalla durata del TTS.

---

## 5. Criteri di accettazione e prove di chiusura

- [x] Test `runner_checkpoint_voiceover_test.go` verifica rigetto di checkpoint legacy (senza fingerprint), rigetto di profilo diverso (`-18Hz` vs `-12Hz`), e riuso solo con fingerprint + SHA-256 validi. (`TestValidateCheckpointVoiceoversRequiresMatchingProfileAndBytes`; verifica anche SHA alterato, `force_refresh` e `invalidation_scope: tts`.)
- [x] Test `invalidation_scope_test.go` e `builder_force_refresh_test.go` provano che invalidare `tts`/`voiceover` o `final_assembly` non rigenera le clip sorgente né gli asset non dipendenti. (`TestBuildGenerateRequest_TargetedScopesKeepNonDependentCachesWarm` copre `tts`, `render`, `audio_master`, `final_assembly`; `TestBuildGenerateRequest_InvalidationScopeStaysTargeted` e `...AssetsRefreshesOnlyAssets`.)
- [x] Test `delivery_manifest_test.go` e `artifacts_persistence_delivery_manifest_test.go` confermano emissione del manifest completo; il manifest include anche le misure certificate e `manifest_sha256`/`final_mp4_sha256`.
- [x] `process_segment_fingerprint.go` include `Voice` nel fingerprint post-policy; `voiceoverPostPolicy` normalizza F0 a 163 Hz solo per Giuseppe e lascia intatto Brian (`en-US-BrianMultilingualNeural`, `-8Hz`, `1.1x`). Test: `TestVoiceoverPostPolicyNormalizesOnlyGiuseppe`, `internal/platform/audio/pitch_normalize_test.go`.
- [ ] Sul canarino Ep.01 rilasciato:
  - `unique_voice_profiles` nel manifest == `["it-IT-GiuseppeMultilingualNeural|-12Hz|..."]` (cardinalità 1);
  - SHA-256 di ogni chunk TTS coincide tra disco, manifest e input del master;
  - verifica acustica (F0 per scena narrata + ascolto diretto dell'MP4 estratto) conferma assenza di cambi di voce/pitch del narratore lungo tutto il video.
