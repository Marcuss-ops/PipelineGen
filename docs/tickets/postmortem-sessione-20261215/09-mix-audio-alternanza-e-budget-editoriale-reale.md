# Ticket 09 — Mix audio (`voiceover_with_ducked_clip` vs `voiceover_only`) e budget editoriale reale (25–30m clip + 10–15m epilogo)

**Stato:** CODICE COMPLETATO E PUSHATO su `main` — guardie editoriali preflight + post-TTS sui secondi reali (`ValidateEditorialBudget`), separazione layer e test implementati; **resta solo la prova live su piano/MP4/ascolto del canarino**.
**Priorità:** P0 (impatto diretto sulla qualità editoriale e uditiva di tutta la serie)
**Area:** Editorial Budget / Audio Mix Policy / Preflight (`internal/capabilities/scripts/audio`, `internal/capabilities/scripts/payloadcheck`, `internal/capabilities/scripts/runner_phase_audio.go`)

---

## 1. Sintomo osservato ed evidenze

Dalla sessione (`codex-session-01a2756f-930b-7c51-8eb8-f7ef31a0ef74.md`, righe 12225, 18969, 27383, 29496, 41167, 46275, 47757, 52097):
1. **Doppia voce percepita nei raccordi:** i raccordi narrati usavano `voiceover_with_ducked_clip`, lasciando l'audio parlato di cronisti/intervistati sotto la voce di Giuseppe (che si sovrapponeva al narratore).
2. **Struttura sbilanciata dei 10 video consegnati:** epiloghi troppo lunghi (1.800–3.250 parole, ~20 minuti) e poche clip originali (~20 minuti o meno), mentre la specifica dell'utente è esplicita: **25–30 minuti di clip originali con audio protetto + 10–15 minuti di epilogo finale completo** (raccordi brevi tra una clip e l'altra, non lunghe descrizioni per ogni clip).
3. **Divergenza enorme tra conteggio parole e durata reale MP4 (riga 46275):** le durate persistite dei 10 MP4 andavano da **5:39 a 24:55**, contraddicendo completamente le stime basate sulle parole!
4. **Riuso improprio di clip tra episodi diversi (righe 12225, 18969):** i payload `clips` riciclavano le stesse clip dell'Impronta anche su Archiviazione e Pedali, con raccordi che descrivevano argomenti non presenti nelle clip.

---

## 2. Causa radice

1. **Default di mix sbagliato per il formato documentaristico con interviste:** `voiceover_with_ducked_clip` ha senso solo quando il fondo è rumore ambiente/B-roll muto, **non** quando la clip sorgente contiene parlato umano di giornalisti o testimoni. Parlato-su-parlato (anche duckato) distrugge l'intelligibilità e crea l'illusione di due narratori.
2. **Budget editoriale controllato solo su conteggio parole in ingresso, non sui secondi audio reali:** la velocità di lettura effettiva varia per profilo voce, punteggiatura, silenzi rimossi e numeri/date (`audio_post`), rendendo le stime solo-parole imprecise fino al 30–50%.
3. **Nessun controllo cross-episodio sul riuso delle clip in una serie:** mancava un controllo che segnalasse quando due episodi distinti di una stessa serie riusavano >X% delle stesse `clip_id` (o finestre sovrapposte).

---

## 3. Serve un cambiamento strutturale?

**SÌ — obbligatorio.**
Il contratto editoriale (alternanza pulita narratore/clip originali + quote temporali 25–30m clip / 10–15m epilogo) deve essere **fatto rispettare automaticamente dalla pipeline** in due punti (preflight + post-TTS), non affidato a calcoli manuali dell'agente.

---

## 4. Risoluzione passo per passo (per filo e per segno)

### Fase A — Separazione netta dei layer audio (zero sovrapposizione parlato-su-parlato)
1. **Regola contrattuale esplicita per ogni scena (`internal/capabilities/scripts/audio` & `payloadcheck`):**
   - **Scene clip originali (`no_voiceover: true` / `FixedPlaybackOriginalClip`):** `AudioMode = original_clip`, `ProtectedOriginalAudio = true`, zero TTS sovrapposto.
   - **Scene narrate di raccordo ed epilogo (`no_voiceover: false`):** default **`voiceover_only`** (audio della clip visiva mutato a $-\infty$ dB; eventuale solo BGM globale separato). Consentire `voiceover_with_ducked_clip` **solo** con opt-in esplicito `allow_speech_under_vo: true` (e mai di default su clip YouTube con traccia parlato!).
2. **Guardia automatica nel compilatore audio (`canonical_timeline.go`):**
   - Verificare a livello di piano canonico che nessuna finestra `[start_us, end_us]` con `ProtectedOriginalAudio == true` si sovrapponga a un segmento TTS, e che nessuna finestra `voiceover_only` attivi l'audio parlato della clip sottostante.

### Fase B — Gate editoriale a due stadi (preflight + post-TTS sui secondi reali)
1. **Stadio 1 — Preflight (`/api/script/preflight` + `payloadcheck`):**
   - Se il payload dichiara un budget strutturato `editorial_budget` (es. `min_original_clips_ms: 1500000`, `max_original_clips_ms: 1800000`, `min_epilogue_ms: 600000`, `max_epilogue_ms: 900000`, `max_bridge_words: 80`):
     - calcolare la somma esatta delle durate certificate delle clip `no_voiceover: true` (`sum_original_clips_ms`) e rifiutare subito se fuori banda;
     - verificare che i raccordi intermedi restino brevi (non descrizioni lunghe per ogni clip);
     - stimare la durata dell'epilogo usando il WPM calibrato storicamente sul profilo voce (`Giuseppe -12Hz` misurato sui run reali, non una costante arbitraria).
2. **Stadio 2 — Gate post-TTS / pre-render (`runner_phase_voiceover_phase.go`):**
   - Subito dopo la sintesi TTS (e **prima** dei 50 render video!), misurare la durata **reale in secondi** dell'epilogo (`epilogue_tts_ms`) e dei raccordi (`bridges_tts_ms`) dai file audio certificati:
     - se `epilogue_tts_ms` esce da `[min_epilogue_ms, max_epilogue_ms]` (es. `< 10 min` o `> 15 min`), fermare il run con `EDITORIAL_BUDGET_VIOLATION` riportando i secondi esatti e il fattore WPM misurato, così si aggiusta il testo in 30 secondi invece di scoprire il difetto dopo 40 minuti di render!

### Fase C — Controllo pertinenza e anti-riciclo clip tra episodi di una serie
1. Aggiungere un check operativo (in `cmd/velox` o preflight di serie) che, dato un insieme di payload di una serie (`garlasco_serie10`), calcola la matrice di overlap `clip_id + finestra` tra gli episodi e blocca (o evidenzia) qualsiasi episodio che riutilizza clip già assegnate a un altro episodio o non pertinenti al topic della scena (usando il check semantico già presente nel preflight `VELOX_CLIP_SEMANTIC_MIN_SIMILARITY`).

---

## 5. Criteri di accettazione e prove di chiusura

- [x] Nei raccordi e nell'epilogo, il piano audio usa `voiceover_only` (zero voci originali sovrapposte a Giuseppe); nelle 32 clip originali usa `original_clip` protetto senza TTS. (`ValidateAudioLayerSeparation`, `ValidateFixedMediaAudioCoverage` in `runner_phase_audio.go`; `payloadcheck.editorialBudgetErrors` richiede `MIX_POLICY_REQUIRED`; test `layer_separation_test.go`, `final_job_audio_projection_test.go`, `payloadcheck` verdi.)
- [x] Gate editoriale pre-render verifica sui **secondi TTS effettivi** (non solo parole): (`ValidateEditorialBudget` in `runner_phase_audio.go` misura gli eventi del piano compilato con le durate reali degli AudioReference prima del render finale; `audio/editorial_budget.go`)
  - clip originali: 25–30 minuti (`1500s–1800s`);
  - epilogo: 10–15 minuti (`600s–900s`);
  - raccordi brevi tra le clip.
- [x] Test unitari per `editorial_budget` (preflight + post-TTS) e per separazione layer audio tutti verdi. (`go test ./internal/capabilities/scripts/audio ./internal/capabilities/scripts/payloadcheck -count=1` verde; `editorial_budget_test.go` copre durata totale, clip audio, epilogo e placement sui secondi misurati.)
- [ ] Sul canarino Ep.01 consegnato: misurazione dal piano finale e dall'MP4 + ascolto diretto confermano alternanza netta e durate nel target prima di preparare gli altri 9 episodi.
