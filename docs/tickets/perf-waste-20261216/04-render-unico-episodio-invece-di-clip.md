# 04 — Render unico per episodio invece di 83 clip + concat

**Data:** 2026-12-16
**Priorità:** P1 — cambio di paradigma: una sola passata per episodio e lingua
**Area:** `refactored/internal/capabilities/localization/compiler.go`
(`LocalizedClipPlan` → `render.RenderPlan`),
`internal/app/wiring/localizedrender/localized_render_request.go`,
`internal/capabilities/scripts/runner_localized_render.go`,
`internal/capabilities/scripts/finaljob/*` (assemblaggio `video.assemble.copy.v1`),
`RenderingGen` (pipeline render canonico)
**Spreco:** 83 render separati per episodio, 83 passate x264 canoniche,
1 concat
**Stato:** APERTO — proposta architetturale con percorso graduale

## Sintomo misurato (2026-12-16)

| Voce | Valore |
|---|---:|
| Render per episodio (malanga) | **83** = 40 narrazione + 44 clip − 1 |
| Render totali oggi | 974 |
| Tempo medio per render | 44,1 s → ~3.660 s-corsia per episodio (~30 min su 2 corsie) |
| Passata canonica x264 per clip | ~**3.050 ms** (`canonical output emitted ... wall=3050ms`) |
| Costo canonico per episodio | 83 × 3,05 s ≈ **254 s CPU** |
| Concat finale | `concat -c copy` con un solo `avcC` (contratto assembly) |
| Episodi serie malanga | 5, 84 segmenti, 83 clip uniche per episodio |

Ogni clip è un render completo: apertura Chronon, risoluzione sorgente,
piano sigillato, NVENC, ricevuta, canonicalizzazione x264, commit.
Moltiplicato per 83 è lavoro di setup e di ricodifica che non dipende dal
contenuto.

## Cosa dice il codice (verificato)

- `internal/capabilities/localization/compiler.go:94-190`: compila un
  `LocalizedClipPlan` in un `render.RenderPlan` con **una sola clip**:
  commento a riga 116 — «one timeline segment covering the plan duration,
  one video source».
- Il tipo `audio.CanonicalTimeline` ha già `Segments []audio.TimelineSegment`:
  la struttura multi-segmento esiste già nel contratto timeline.
- `internal/capabilities/localization/renderer.go:322-342`: la chiave di
  cache del render è `revision + ":ass:" + ass_sha256` (per-clip, con hash
  dei sottotitoli).
- `internal/capabilities/scripts/finaljob/final_job_compiled_plan.go:561`:
  l'assemblaggio `video.assemble.copy.v1` accetta finestre frame-exact e fa
  `concat -c copy`.
- `internal/app/wiring/localizedrender/localized_render_request.go:109`:
  una `LocalizationRequest` per chiamata con una sola lingua.

## Idea

Costruire **un piano per episodio e lingua**:

1. la timeline dell'episodio ha N segmenti (uno per clip/ponte), con offset
   assoluti;
2. gli overlay e i sottotitoli sono espressi su finestre assolute
   dell'episodio (un solo ASS, un solo elenco overlay);
3. Chronon esegue **un solo render** di tutti i frame dell'episodio;
4. RenderingGen fa **una sola** canonicalizzazione (o un remux con `avcC`
   NVENC in allowlist, vedi ticket 02 del 2026-12-09);
5. niente concat e niente 83 ricevute.

Il guadagno non è il tempo GPU per frame (che resta quello del ticket 01):
è l'azzeramento di 83 aperture piano/receipt, 82 canonicalizzazioni x264,
82 commit di artefatto e del concat. Inoltre abilita il ticket 05: se la
clip non passa più da un render canonico per-segmento, l'estrazione non ha
bisogno di produrre un canonico x264 intermedio.

## Passo 0 — misura e piano di fattibilità (obbligatorio)

1. Contare i costi di setup per clip da un render reale: differenza tra
   `render_ms` (frame) e il tempo di parete per clip
   (`clip.render.localization.completed` con coda esclusa usando i log
   RenderingGen); schedulare il conteggio delle passate canoniche di oggi.
2. Verificare che Chronon compili e validi una timeline con più segmenti
   alla stessa risoluzione/fps: prendere un `plan.json` di una clip e
   aggiungere un secondo segmento con lo stesso asset e offset; eseguire
   `chronon3d_cli render ... --benchmark-all --report`.
3. Scrivere nel ticket la stima: `(costo_setup_per_clip + canonical_ms) × 83`
   contro il costo atteso del piano unico.

## Passo 1 — compilatore episodio

In `internal/capabilities/localization/`:

1. definire `LocalizedEpisodePlan` (o estendere `LocalizedClipPlan`) con:
   `JobID`, `TargetLanguage`, `OutputProfileHash`, lista di segmenti
   (`ClipID`, `SourceAssetID`, `SourceSHA256`, `SourceInMS`,
   `DurationMS`, `TimelineOffsetUS`), testo/overlay su timeline assoluta,
   `SubtitleStyleHash`;
2. nuovi metodi `Validate()` e compilazione in `render.RenderPlan`:
   riusare `audio.CanonicalTimeline` con un segmento per clip e un solo
   `AssetManifestEntry` per asset; gli overlay vanno tradotti con
   `TimelineOffsetUS`;
3. chiave di revisione e cache: `sha256` del piano episodio (include ordine
   e offset di tutti i segmenti e ASS); `RenderJobID` non deve più usare
   solo `":ass:"` della clip;
4. test: piano di 2 segmenti deterministico, validazione fail-closed su
   sovrapposizioni/gap non dichiarati, `ManifestSHA256` stabile.

## Passo 2 — esecuzione e cablaggio

1. Nel runner localizzato: quando il payload ha `single_render` attivo,
   costruire il piano episodio al posto del fan-out per clip; il fan-out
   per clip resta disponibile dietro flag per preview/capitoli e come
   fallback.
2. RenderingGen: un solo job render per episodio; il percorso canonico è
   uno solo. Se l'episodio è lungo (35–50 min, ~50.000–72.000 frame),
   verificare i limiti di memoria e di timeout del worker e la ripresa in
   caso di guasto (chunk da 10 minuti o checkpoint per segmento; un guasto
   non deve perdere l'intero episodio).
3. Final job: quando il master è l'output del render unico, rimuovere il
   concat dei segmenti e l'assemblaggio `video.assemble.copy.v1` per questo
   percorso (o mantenerlo solo per i percorsi legacy). Il file master deve
   avere la stessa identità di bitstream attesa dal contratto.
4. Feature flag: `longform_single_render_enabled` (default false in
   `config.yaml`), con validazione di payload e test.

## Passo 3 — verifica di parità

Confrontare, sullo stesso episodio e lingua, il percorso attuale (83 clip +
concat) e il percorso nuovo:

- durata, fps, GOP, PTS 0, `codec_config_sha256` (stesso `avcC`), timebase
  90000;
- 3 frame campione per clip (inizio, metà, fine): PSNR/SSIM oltre soglia e
  nessuna differenza visibile su sottotitoli, overlay e audio;
- conteggio render: **1** `clip.render.localization.completed` per episodio
  e lingua, 1 ricevuta canonica;
- wall e uso VRAM/CPU nel batch.

## Criteri di accettazione

- [ ] Passo 0 con il costo di setup misurato e la fattibilità multi-segmento
      provata su Chronon reale.
- [ ] Piano episodio compilato e validato con test; chiave di cache unica.
- [ ] Un solo render e una sola canonicalizzazione per episodio+lingua;
      niente concat per questo percorso.
- [ ] Parità di bitstream/frame e audio sul confronto A/B.
- [ ] Flag `longform_single_render_enabled` documentato; rollback al fan-out
      per clip senza migrazioni dati.
- [ ] Il ticket 05 può togliere il canonico intermedio di estrazione.

## Rischi e rollback

- **Un guasto perde tutto l'episodio**: mitigare con chunk/checkpoint e con
  il flag che riporta al fan-out per clip.
- **Memoria/VRAM su 50k+ frame**: misurare nel Passo 0; restare nel budget
  hard di 12 GB.
- **Concorrenza deterministica**: due episodi in parallelo (ticket 03) non
  devono cambiare ordine o contenuto; verificare con lo stesso payload.
- **Rollback**: flag a false; il percorso per clip resta nel codice finché
  la parità non è stabile in produzione.
