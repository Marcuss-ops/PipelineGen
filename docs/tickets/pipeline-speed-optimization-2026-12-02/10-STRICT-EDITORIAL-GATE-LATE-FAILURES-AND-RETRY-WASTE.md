# Ticket 10 — Fallimenti tardivi dell'`editorial_gate_policy: strict` (58% failure rate dopo 3–8 minuti di lavoro)

**Data:** 2026-12-02  
**Priorità:** P2 — enorme moltiplicatore di tempo sprecato in retry end-to-end  
**Stato:** PARZIALE (2026-12-08) — il repair deterministico dei gap esiste
(`overlayplan/gap_repair.go`, `auto_repaired_gaps`) e la policy
`repair_then_warn` è stata aggiunta (commit `2ef6a2fe5`): esegue lo stesso
repair di strict e pubblica il residuo senza abortire. La policy è cablata
end-to-end (envelope → builder → canvas → freeze → gate) e documentata nello
schema del payload; un override per-job non può indebolire uno `strict`
dell'operatore. Restano la misura del first-attempt pass rate su un batch
multilingua e l'adozione della policy in un run reale. *(correlato ai ticket [`07-OVERLAY-DENSITY-GATE-FAILS-R5.md`](../totti-ilary-certification-2026-11-30/07-OVERLAY-DENSITY-GATE-FAILS-R5.md) e [`31-MULTILANG-WORD-BUDGET-AND-VRAM-TIMEOUT.md`](../totti-ilary-certification-2026-11-30/31-MULTILANG-WORD-BUDGET-AND-VRAM-TIMEOUT.md))*  
**Impatto stimato:** Elimina **ore di lavoro bruciato** (35 job falliti su ~60 in 36h, ognuno costato 3–8 minuti prima di abortire) e azzera la necessità di rigenerare testo+TTS da zero per un singolo buco visivo.

---

## 1. Problema ed Evidenza Reale

Analizzando tutti i job `script.generate` tra il 1 e il 2 dicembre 2026 in `jobs.db.sqlite`:
- **25 SUCCEEDED** vs **35 FAILED/CANCELLED** (**~58% di fallimenti!**).
- Il singolo cluster di fallimento più frequente (**13+ job in 24h**, ognuno fallito dopo **3–8 minuti** di `generate` + `editorial_enrichment` + `voiceover` + `scene_analysis` + `prepare_join` già pagati!) è l'**`editorial quality gate`** allo stage `COMPILING_AUDIO`:
  - `max_gap: value 28157.00, threshold 25000.00` (`de-r5-cert`, bruciati **3m 24s** per 3.1s di sforamento!)
  - `max_gap: value 36720.00, threshold 25000.00` (`ptbr-cert-r4`, bruciati **4m 59s**)
  - `max_gap: value 75367.00, threshold 25000.00` (`totti-ilary-ptbr-cert-final-r1`, bruciati **4m 37s**)
  - `max_gap: value 103150.00` / `visual_moments_per_scene: scene-04=7, scene-05=5` (`id-cert-final-r5`, bruciati **6m 07s**)
  - `max_gap: value 177419.00` (`id-cert-final-r4`, bruciati **8m 18s**!)
  - `category_population: maps` (`ru-cert-final-r4`, `pl-cert-r4`, `ru-r1`, bruciati **3m 30s – 4m 15s** ciascuno!)
- Altri fallimenti costosi:
  - **4 job** morti per `PROVIDER_TIMEOUT` su Ollama dopo **3–4 minuti** (correlati a Ticket 04 + Ticket 09).
  - **1 job** (`totti-ilary-pl-r4`) morto in `GENERATING_SCENE_TEXT` dopo 4m per `semantic-engine: age fact for "person_02" is ungrounded or invalid` (già tracciato nel Ticket 33).

**Impatto reale sulla velocità percepita:** anche se un singolo job riuscito dura 8 minuti, dover lanciare `r1 → r2 → r3 → r4 → r5 → r6 → r7 → r8` per ottenere un video certificato moltiplica il tempo reale di produzione da **8 minuti a 40–60 minuti per lingua**!

---

## 2. Causa Radice (verificata nel codice)

1. In [`internal/capabilities/scripts/editorialgate/editorial_gate.go`](../../../internal/capabilities/scripts/editorialgate/editorial_gate.go) (`MaxGapMS = 25000`, `min_visual_moments_per_scene = 10`, `category_population: maps`):
   - Il gate gira **solo dopo** che testo (180s), TTS (15s), NLP/immagini (66s) e geocoding (33s) sono stati completati.
   - Con `editorial_gate_policy: "strict"`, **qualsiasi violazione anche minima** (es. un buco da 28.1s vs 25.0s in una scena da 4 minuti, o 0 mappe geocodificate in russo/indonesiano) **fa fallire l'intero job** senza tentare alcun **auto-repair / gap-filling deterministico**!
2. Anche quando un job fallisce sul gate di `overlay_plan`, l'operatore modifica il payload (creando un nuovo `idempotency_key` `r5` → `r6`), perdendo tutti i checkpoint di `generate` + `voiceover` + `scene_analysis` e ripagando altri 4–5 minuti da zero.

---

## 3. Piano di Risoluzione Dettagliato

### Passo 1 — Auto-repair deterministico dei gap (`max_gap`) prima di fallire il gate
Nel planner `internal/capabilities/scripts/overlayplan/` (immediatamente prima di `editorialgate.Evaluate`):
1. **Gap-filling automatico per buchi `> MaxGapMS` (25s):**
   - Quando l'algoritmo rileva un intervallo scoperto `> 25s` dentro una scena:
     - **Livello 1 (immagini di riserva):** controllare il pool di immagini già verificate della scena (es. su `de-r8-final` la scena-05 aveva `ready=24`, ma solo `emitted=10` — c'erano **14 immagini pronte scartate**!) e inserire un `image_overlay` centrato nel buco.
     - **Livello 2 (frasi estrattive di fallback):** se non restano immagini uniche, promuovere una frase breve/media grounded dalla trascrizione temporizzata (word-level timing già disponibile!) che cade esattamente dentro il buco.
     - **Livello 3 (ridistribuzione spaziale):** ridistribuire leggermente gli `start_us` degli `image_overlay` (che non hanno ancoraggio parola-esatta rigido come le frasi) all'interno della finestra della scena per azzerare i buchi `> 25s` prima ancora di dover aggiungere nuovi item!
2. Registrare nel report `overlay_audit` quanti gap sono stati riparati automaticamente (`auto_repaired_gaps`), mantenendo `editorial_gate` come rete di sicurezza reale solo per casi irrecuperabili.

### Passo 2 — Fail-fast per `category_population: maps` e gestione flessibile multilingua
1. Se il payload richiede `maps: enabled` con `editorial_gate_policy: strict`, verificare la presenza di almeno 1 luogo mappabile **prima** di `audio_compile` (o addirittura usando i luoghi noti nel `source_text` / gazetteer offline del Ticket 05 in preflight!).
2. Introdurre una policy esplicita **`editorial_gate_policy: "repair_then_warn"`** (o `"best_effort_maps"` per `category_population: maps`) per i run orientati alla velocità o su lingue dove il geocoding non garantisce un pin, evitando di buttare via 5 minuti di lavoro per una mappa mancante quando le immagini e le frasi coprono bene il video.

### Passo 3 — Riuso di testo + TTS tra revisioni del solo layout/overlay (`replay / resume` da run precedente)
- Per le iterazioni `r4 → r5 → r6` dove cambia solo la configurazione overlay/mappe (e non il testo o la lingua), consentire un parametro opzionale (es. `reuse_script_from_job_id` o `source_text_verbatim: true` + `voiceover cross-run cache` garantita):
  - Salta completamente `generate` (52–180s) e `voiceover` (15s), partendo direttamente dalla compilazione del piano overlay in **< 5s**!

---

## 4. Test e Criteri di Accettazione

1. **Unit test (`internal/capabilities/scripts/overlayplan/` + `editorialgate/`):**
   - Costruire una scena da 240s con 10 immagini concentrate nei primi 120s (buco da 120s) e 5 immagini di riserva pronte: verificare che il pass di ridistribuzione + gap-fill porti `max_gap` sotto `25.000ms` e faccia passare `editorial_gate_policy: strict` al primo tentativo.
   - Verificare che `editorial_gate_policy: "repair_then_warn"` registri la violazione residua nel report senza abortire il job.
2. **Verifica su batch multilingua (10 lingue Totti):**
   - Tasso di successo al primo tentativo (`first-attempt pass rate`) sale dal **~42%** attuale a **≥ 90%**.
   - Zero job abortiti dopo >3 minuti per un buco `max_gap` di pochi secondi (es. 28s vs 25s).
