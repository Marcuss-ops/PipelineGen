# 09 — [P2] Valutazione architetturale: render per capitolo / episodio unico vs cache clip cross-episodio

**Data:** 2026-12-16
**Stato:** APERTO (2026-12-16): prerequisiti 01 (Release) e 02 (native avcC) sono ora deployati, ma il Passo 0 (misura di un episodio reale post-deploy e calcolo di `overhead_ratio`) non è stato eseguito: nessun episodio completo è stato renderizzato dopo il deploy. Nessun `LocalizedMultiSegmentPlan` implementato; decisione numerica ancora pendente. **Aggiornamento 19:20Z:** base numerica pre-deploy misurata (vedi [10](10-stato-live-e-analisi-job-garlasco-malanga-20261216.md)): il 98% del `VOICEOVER` di malanga 05 è render (2221 s su 2 corsie) + canonico (276 s); dopo i Ticket 01+02+04 l'overhead residuo atteso è ~5–8%. Il Passo 0 vero va fatto sul primo episodio post-deploy.
**Priorità:** P2 (declassato da P1 dopo l'audit forense: i Ticket 01 + 02 + 04 ottengono >80% del guadagno senza rompere la cache cross-episodio!)
**Area:** `refactored/internal/capabilities/localization/compiler.go`, `refactored/internal/capabilities/scripts/runner_localized_render.go`, `refactored/internal/capabilities/scripts/finaljob/*`, `RenderingGen`
**Verdetto rispetto a `perf-waste-20261216/04`:** Il ticket 04 sovrastima i benefici del render monolitico per episodio perché:
1. contava dentro il risparmio **6,45 s/clip di x264 canonico**, che in realtà si eliminano in poche ore col **Ticket 02** (`pipeline.native_avcc_sha256` già pronto nel codice!);
2. contava 232 ms/clip di sidecar JSON, che si eliminano col **Ticket 01** (`chronon.report: false`);
3. **non ha valutato il danno alla cache cross-episodio:** nei 5 episodi Malanga ci sono **830 riferimenti a clip ma solo 188 clip uniche** (20–38 clip condivise per coppia di episodi). Fondere un intero episodio in 1 solo render da 55.000–72.000 frame **distrugge il 100% del riuso cross-episodio** e impedisce di parallelizzare un singolo episodio su 3–4 corsie GPU!

---

## 1. Conti reali dell'overhead per clip (prima vs dopo Ticket 01 + 02 + 04)

Dalle misure live di `chronon3d-b` e `renderinggen-worker` del 2026-12-16:

| Voce per singolo render clip | Oggi (prima di 01+02) | Dopo Ticket 01 + 02 | Eliminabile con render unico? |
|---|---:|---:|---|
| `canonical x264` CPU | **6.445 ms** | **~120 ms** (`remuxCanonicalV3`) | Già azzerato dal Ticket 02! |
| `sidecar_write_ms` (`.timing.json`) | **232 ms** | **0 ms** (`report: false`) | Già azzerato dal Ticket 01! |
| `startup-profile` Chronon (`plan_decode` + `compile`) | 155 ms | ~50 ms (in `Release`!) | Sì (~4 s/episodio) |
| `prepare_ms` + `session_teardown_ms` + `post-lane sample` | 770 ms | ~500 ms | Sì (~41 s/episodio) |
| **Overhead totale su 83 clip** | **~630 s (~10,5 min)** | **~55 s (~0,9 min)** | **Risparmio residuo: ~45 s/episodio** |

**Confronto critico con la parallelizzazione e la cache:**
- **Con render per clip (o per blocco/capitolo) + 3 corsie GPU + cache cross-episodio (Ticket 04):**
  - Un singolo episodio da 83 clip usa **tutte e 3 le corsie GPU contemporaneamente** (speedup **3× sul wall time del singolo episodio**!).
  - Su una serie di 5 episodi (830 clip totali, 188 uniche), gli episodi 2–5 fanno **cache hit** sulle 20–38 clip già renderizzate!
  - Un guasto al minuto 38 fa ripetere **1 sola clip (10 s)**, non l'intero episodio!
- **Con 1 render monolitico per episodio (proposta originale Ticket 04):**
  - Un singolo episodio usa **1 sola corsia GPU** (3× più lento come wall-time del singolo episodio rispetto a 3 corsie!).
  - **0% di cache hit cross-episodio** sulle 642 clip ripetute della serie Malanga!
  - Un errore al frame 60.000/72.000 perde l'intero render se non si costruisce un sistema di checkpoint/chunking complesso.

---

## 2. Soluzione architetturale corretta (se dopo 01+02+04 l'overhead residuo > 5% del wall)

### Passo 0 — Rivalsutazione numerica dopo Ondata 1+2
1. Misurare il tempo parete completo di un episodio Malanga **dopo** aver chiuso i Ticket **01, 02, 04, 06, 07**.
2. Calcolare `overhead_ratio = (somma prepare + startup + post-lane + concat) / episode_wall`.
3. **Gate decisionale:** procedere col Passo 1 **solo se** `overhead_ratio > 10%`. Se `overhead_ratio <= 10%` (atteso: ~5–8%), chiudere il ticket come `NON NECESSARIO` e mantenere l'architettura per-clip con cache cross-episodio!

### Passo 1 — Se approvato: batching in **Macro-Capitoli (6–10 minuti)** invece di 1 monolito
Invece di 1 render da 50 minuti (che serializza la GPU) o 83 micro-render da 10–35 s:
1. Raggruppare in `LocalizedChapterPlan` **solo i segmenti non-riutilizzabili** (es. raccordi di narrazione consecutivi o capitoli da ~5–8 minuti, 6–8 capitoli per episodio):
   - Mantiene il **parallelismo pieno su 3–4 corsie GPU** anche con 1 solo episodio in coda.
   - Riduce il numero di job/receipt/concat da **83 → ~8** (taglia il 90% dell'overhead residuo!).
   - Mantiene le **clip integrali condivise** (`yt_...` a finestra intera) come unità cacheabili cross-episodio!
2. Estendere `internal/capabilities/localization/compiler.go` con `LocalizedMultiSegmentPlan`:
   - Riutilizza `audio.CanonicalTimeline` (`Segments []audio.TimelineSegment`) con offset assoluti e un solo `AssetManifestEntry` per sorgente.
   - Chiave cache: `sha256` canonico dell'elenco ordinato di segmenti + overlay + ASS.
   - Validazione fail-closed: zero gap non dichiarati, zero sovrapposizioni, `ManifestSHA256` deterministico.
3. Dietro feature flag `longform_chapter_render_enabled: false` in `refactored/config.yaml`.

### Passo 2 — Verifica di parità A/B
1. Testare `chronon3d_cli render` su un `plan.json` sintetico con 4 segmenti eterogenei (verificare zero drift PTS, chiusura GOP uniforme ogni 48 frame, nessun leak VRAM su 10.000+ frame).
2. A/B sullo stesso episodio: confrontare durata, `avcC`, `time_base=1/90000`, PSNR/SSIM su 3 frame/clip e wall-time end-to-end.

---

## 3. Criteri di accettazione

- [ ] Passo 0 eseguito dopo Ticket 01+02+04 con decisione numerica scritta nel ticket.
- [ ] (Se `overhead_ratio > 10%`) `LocalizedMultiSegmentPlan` implementato per capitoli da 5–8 min senza rompere il riuso cache delle clip condivise.
- [ ] Parità bitstream/visiva verificata, flag di rollback `longform_chapter_render_enabled` testato.

---

## 4. Rischi e rollback

- **Regressione cache cross-episodio:** mitigata tenendo fuori dal raggruppamento le clip integrali riutilizzabili tra episodi.
- **Rollback:** `longform_chapter_render_enabled: false` riporta immediatamente al fan-out per-clip senza migrazioni.
