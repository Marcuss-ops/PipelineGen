# 03 — “Render duplicati”: 35 clip unici, 65 unità distinte, e il coalescing spento dai sottotitoli

**Data:** 2026-12-09
**Priorità:** P1 — decisione di prodotto, non un bug di pipeline
**Area:** `refactored/internal/capabilities/scripts/runner_localized_render_coalesce.go`,
`runner_localized_render.go`, payload
`ops/jobs/garlasco_gM_7UnW1YZw_20261209/garlasco-ris-longform-20261209-v2.generate.json`
**Spreco:** Sovra-elaborazione (solo se l'edit è ridondante) + Inventario
**Stato:** CHIUSO — riconciliato (24 piani unici, 22 doppi) e corretto il sigillo della durata; test di regressione verde

## Sintomo

Nel payload ci sono **35 clip unici** e **65 riferimenti** a `clip_ids`: i 30
clip del corpo compaiono due volte, come `voce-ponte-N` (`kind: "narration"`) e
come `clip-corpo-N` (`kind: "clip"`, `no_voiceover: true`). Nei log gli stessi
`clip_id` vengono committati a pochi millisecondi di distanza (es.
`yt_dW8uI3LhrMg_439_456_v1` alle 12:16:15.942 e 12:16:15.943).

La prima analisi ha letto questi riferimenti come “render duplicati da
coalescere” e ha proposto di ammettere il coalescing sui sottotitoli bruciati.
**Questa lettura non regge al codice:** sono unità di render diverse.

## Evidenza verificata

| Fatto | Dove | Valore |
|---|---|---|
| Segmenti | payload | 71: 30 `narration` con clip, 35 `clip` (`no_voiceover`), 6 `epilogo` senza clip |
| Clip unici | payload | 35 |
| Riferimenti | payload | 65 (30 clip usati due volte + 5 hook una volta) |
| Unità di render attese | 30 ponte + 35 cutaway = **65** | ogni scena con visuals è un'unità |
| Il coalescing è ammesso solo senza sottotitoli | `runner_localized_render_coalesce.go:405-425` | `if in.Render.Subtitles == nil \|\| in.Render.Subtitles.Enabled { return false }` |
| La chiave esclude scena e finestra | `runner_localized_render_coalesce.go:427-470` | `(run, clip, clip_sha, language, render, overlays, final_job, ...)` |
| La finestra di raccolta è 1 s | `runner_localized_render_coalesce.go:47-51` | `defaultLocalizedRenderCoalesceWindow = time.Second` |
| I render dei narrati passano dal coalescer | `runner_localized_render.go:20-46` | `localizedRenderCoalescable(input)` |
| I cutaway `no_voiceover` diventano fixed media con testo vuoto | `workunits/scene_fixed_sections.go:119-195` | `scene.Text = {source: ""}`, `ExecutionMode = FixedMedia` |
| Un cutaway fixed-media non eredita il testo sorgente | `renderunits/render_units.go:279-285` | il fallback a `req.Source.SourceText` vale solo se **non** fixed media |
| I sottotitoli restano accesi per footage `yt_` | `renderunits/render_units.go:152-207` | `SceneRenderSpec` / `SceneClipOwnsCaption` |
| Il run live ha riportato **35/35** render | trascrizione 2026-12-09 | non combacia con le 65 unità attese dal payload: da riconciliare (cache? ponte non dispatchato? conteggio per clip unico?) |

## Cosa sono davvero i 65 riferimenti

| Scena | Finestra | Testo bruciato | Audio | Chi la renderizza |
|---|---|---|---|---|
| `voce-ponte-N` (narration) | ~12 s (voce arrotondata al GOP) | la voce fuori campo (28 parole) | voiceover TTS | `sceneReadyCoordinator.dispatchSceneLocalizedRender` |
| `clip-corpo-N` (clip, no_voiceover) | 52–58 s (`duration_ms` del segmento) | transcript del clip (testo editoriale vuoto) | audio originale | `renderNoAudioLocalizedBatch` (cutaway) |

Sono **due deliverable diversi sullo stesso footage**: finestra, caption, audio
e durata cambiano. Il coalescer, anche ammesso sui burn-in, dovrebbe includere
nella chiave l'hash dell'ASS e la finestra; i due hash sarebbero diversi. Quindi:

- **il “−30/−50% di render” non esiste** su questo payload;
- il coalescing burn-in è una capacitazione utile per **altri** casi (due scene
  con la stessa narrazione, stesso clip, stessa finestra e stesso stile), non
  per questo;
- l'unico modo di ridurre le 65 unità è cambiare l'edit, non il coalescer.

Il commit doppio a 1 ms di distanza merita comunque una verifica: può essere un
doppio callback (`OnRenderReady` + `OnRendered`) o due scene che condividono lo
stesso asset. Non è un costo di 15 s, ma è un segnale di idempotenza.

### Verifica del commit doppio

```bash
# quante righe OperationRender per (run, scene, clip, language)?
sqlite3 -readonly data/observability/api_requests.db.sqlite \
 "select scene_id, language, asset_id, count(*)
  from run_operation_observations
  where operation='render' and run_id='<run del job v2>'
  group by scene_id, language, asset_id having count(*) > 1;"

journalctl -u pipelinegen --since '2026-12-09 11:50:00' --no-pager -o cat \
 | grep 'asset committer: asset committed' | grep 'yt_dW8uI3LhrMg_439_456_v1'
```

Se le righe sono 2 per la **stessa** scena/clip/lingua, è un doppio callback:
aprire un sotto-ticket sul recorder (`recordLocalizedRender`,
`runner_localized_render.go:150-215`) e renderlo idempotente per
`(scene, clip, language, asset_id)`. Se sono 2 perché le scene sono 2, è
l'edit e non un bug.

## Soluzione

### Parte 1 — decisione editoriale (è qui il guadagno, se c'è)

Tre direzioni, in ordine di impatto:

1. **Ponte su un visual che non passa da Chronon** (stock o still). Le scene
   stock sono escluse dal render locale (`SceneRenderSpec` azzera i sottotitoli
   per `scene.Stock != nil` e `RenderUnitsForScene` non produce unità Chronon):
   il ponte costa 0 render invece di ~12 s di GPU + canonicalizzazione. È
   l'unico modo per togliere davvero 30 unità. Costo: il ponte non mostra più il
   footage del corpo.
2. **Fondere ponte e corpo in una scena sola**: narrazione sui primi ~12 s del
   clip, poi il clip continua con l'audio originale. Una unità invece di due, ma
   cambia il contratto audio (`COMBINED_TIMELINE` + audio originale nello stesso
   segmento) e va verificato sull'assemblaggio. Solo se il prodotto lo accetta.
3. **Accettare le 65 unità** e aggredire il costo per unità (ticket 01 e 02).
   È la scelta corretta se il ponte sul footage è voluto: 65 scene visuali
   costano 65 render, non è spreco.

Non esiste una quarta via “gratis”: il payload non può fondere due scene con
testo, durata e audio diversi.

### Parte 2 — codice: rendere coalescabili i burn-in quando l'ASS è identico

Utile per altri payload (es. due scene con la stessa narrazione sullo stesso
clip, stesso stile, stessa finestra). Il punto è che la chiave attuale esclude
il testo: ammettere i burn-in senza includere l'ASS servirebbe la caption di una
scena a un'altra. Quindi:

1. **Calcolare l'hash dell'ASS dopo averlo costruito.** Oggi il coalescer vive
   nel runner, dove esiste `LocalizedRenderInput.Text` ma non il file ASS:
   l'ASS è costruito nell'enqueuer (`internal/app/wiring/localizedrender/`).
   La chiave sicura è `(clip, clip_sha, language, render_spec,
   ass_content_sha256, window_ms)`.
2. **Portare l'hash nel punto di coalescing**: l'adapter calcola l'hash e lo
   mette in `LocalizedRenderInput`; il runner lo include nella chiave (meno
   invasivo dello spostare il coalescer nell'adapter).
3. **Non fondere finestre diverse** quando c'è un ASS: le cue sono temporizzate
   sulla finestra, quindi due window producono ASS diversi e hash diversi. La
   regola “vince la finestra più lunga” resta valida solo per i render senza
   testo.
4. **Test obbligatori:**
   - due scene, stesso clip, stesso testo, stessa finestra, burn ON → **un**
     render, due callback (`TestLocalizedRenderCoalescerMergesBurnInWithSameASS`);
   - due scene, stesso clip, testi diversi, burn ON → **due** render
     (`TestLocalizedRenderCoalescerKeepsDistinctBurnInTextSeparate`);
   - due scene, stesso testo, finestre diverse → **due** render;
   - il test esistente `TestLocalizedRenderCoalescerKeepsBurnInSeparate`
     (`runner_localized_render_coalesce_test.go:222`) va riscritto: oggi pinna
     il comportamento “sempre separati”, che è il limite da correggere.
5. **Finestra di raccolta:** 1 s può essere stretta per fratelli che arrivano da
   TTS completati in momenti diversi. Se si implementa il punto 2, misurare
   quanti gruppi si formano con 1 s e con 5 s; non allargarla senza dati.

**Aspettativa onesta:** su un run come questo (65 scene con testo/finestra
diversi) il punto 2 produce **zero** unioni. Va fatto solo se un altro job
mostra render byte-identici, altrimenti è codice non esercitato.

## Criteri di accettazione

- [ ] Decisione editoriale scritta (una delle tre direzioni) e applicata al
      payload successivo.
- [ ] Riconciliato il conteggio: il payload dichiara 65 unità (30 ponte + 35
      cutaway), il run live ha mostrato 35/35. Determinare quale delle due fonti
      è corretta (`ExpectedRenderCount` nel run, `RenderUnitCount` sul result) e
      scriverlo nel ticket.
- [ ] Misura su un run nuovo: numero di `clip.render.localization.completed`
      uguale al numero di scene visuali realmente dispatchate (65 se i ponti
      passano da Chronon; 35 se non ci passano — la riconciliazione sopra lo
      decide).
- [ ] Se si implementa il coalescing burn-in: chiave con `ass_content_sha256`;
      i quattro test sopra verdi; nessun render servito con caption di un'altra
      scena; e una prova che su questo payload il numero di render **non**
      cambia (atteso 0 unioni).
- [ ] La verifica del commit doppio è stata eseguita e l'esito è scritto nel
      ticket (bug di idempotenza oppure due scene legittime).

## Verifica

```bash
# conteggio render per run: deve combaciare con le scene visuali
journalctl -u pipelinegen --since '<inizio run>' --no-pager -o cat \
 | grep 'clip.render.localization.completed' \
 | python3 -c 'import sys,json
seen=set()
for l in sys.stdin:
    i=l.find("{")
    try: o=json.loads(l[i:])
    except Exception: continue
    seen.add((o.get("plan_revision"), o.get("scene_id"), o.get("language")))
print("render unici:", len(seen))'

# render per clip: quanti per lo stesso clip_id (atteso 2 per i 30 del corpo)
journalctl -u pipelinegen --since '<inizio run>' --no-pager -o cat \
 | grep 'localized render staged' | grep -o 'clip_id=[^ ]*' | sort | uniq -c | sort -rn | head
```

## Rischi

- **Coalescing burn-in fatto male**: servire a una scena la caption di un'altra
  è un difetto visibile e non recuperabile a valle. La chiave deve includere
  l'hash dei byte ASS, non il testo “equivalente”.
- **Edit che dipende dalla ripetizione**: se il ponte sul footage è una scelta
  registica, “ottimizzarlo” cambia il video. La Parte 1 è una decisione
  editoriale, non tecnica.
- **Fusione ponte+corpo**: cambia il contratto audio e l'assemblaggio; non
  trattarla come un refactor innocuo.

## Stato

CHIUSO il 2026-12-09: la Parte 2 non serve più perché la causa dei render
byte-identici era il sigillo tardivo della durata, ora corretto. Vedi Esito.

## Esito 2026-12-09 (riconciliazione + fix)

**Riconciliazione eseguita sui log del run v2:**

- 46 righe `clip.render.localization.completed` nella finestra 11:53–12:40;
- **24 `plan_revision` uniche** → **22 revisioni duplicate** (46 − 24), tutte
  con lo stesso `sha256` e due `render_start` a pochi secondi di distanza
  (esempio `yt_-B-la8C38wQ_1874_1934_v1` alle 11:55:52.612 e 11:55:57.362,
  stesso `plan_sha256=8c8620…`).

Quindi i "65 render" non erano 65 unità distinte: ponte e cutaway producevano
**lo stesso piano**. Prova diretta: `ffprobe` dell'output
`/var/tmp/pipelinegen/localization/yt_-B-la8C38wQ_1874_1934_v1.it.mp4` =
**60,000 s**, cioè il clip intero, non la finestra voce da ~12 s.

**Causa:** `applySceneVoiceovers` chiamava
`dispatchSceneLocalizedRender` dentro il loop e solo dopo il loop eseguiva
`sealedSceneDurationMS`. Al dispatch `DurationMS` era ancora 0, quindi
`narratedRenderWindowMS` tornava 0 → clip intero. Il commento in
`dispatchSceneLocalizedRender` ("the voiceover is already sealed here") era
falso.

**Fix:** la durata viene sigillata **prima** del fan-out; regressione coperta da
`TestApplySceneVoiceoversSealsDurationBeforeDispatch` (verde). Dopo il fix il
ponte usa la finestra voiceover arrotondata al GOP e i due deliverable tornano
piani distinti. Il coalescing burn-in non serve più per questo payload: i due
piani non sono più byte-identici.
