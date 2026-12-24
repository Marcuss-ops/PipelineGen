# ST-04 · Coalescing render per fixed-media burn-in identici

**Stato:** PRONTO (codice + test offline) · chiusura live da certificare
**Priorità:** P1
**Area:** fan-out render localizzato (`runner_localized_render_coalesce.go`)

[Indice wave](00-INDEX.md) · Correlati: [VS-02](../perf-generation-speed-20261222/VS-02-deduplicazione-preventiva-piano.md), [VS-03](../perf-generation-speed-20261222/VS-03-singleflight-render-equivalenti.md)

## Problema ed evidenza

Nel job clip-only v3 il fan-out ha eseguito **188 render** (35 clip sorgente, 35% del wall in
`localized_render`, 591 s con concorrenza effettiva 4–6). Le code fixed-media (post-segmenti)
ripetono molto spesso lo **stesso clip con la stessa finestra e gli stessi sottotitoli
(trascrizione del clip)**. Il coalescer esisteva già
(`runner_localized_render_coalesce.go`) ma rifiutava ogni render con sottotitoli attivi:
`if in.Render.Subtitles == nil || in.Render.Subtitles.Enabled { return false }`.
Per le code fixed-media il testo del sottotitolo viene dalla trascrizione del clip (non dalla
narrazione della scena) e due placement identiche sono byte-identiche: venivano comunque
renderizzate due volte.

## Causa strutturale (file per file)

`internal/capabilities/scripts/runner_localized_render_coalesce.go`:
- `localizedRenderCoalescable` escludeva a priori ogni burn-in;
- `localizedRenderCoalesceKey` non includeva né il testo del sottotitolo né la finestra
  sorgente, perché il caso burn-in non era ammesso.

## Soluzione implementata

Sempre in `internal/capabilities/scripts/runner_localized_render_coalesce.go`:

1. **`localizedRenderCoalescable`**: il burn-in è ammesso **solo** quando
   `in.FixedMedia && strings.TrimSpace(in.Text) != ""`; i render burn-in delle scene narrate
   restano esclusi (il testo/timing è per-scena e non condivisibile).
2. **`localizedRenderCoalesceKey`**: per il caso fixed-media burn-in la chiave include anche
   `CaptionText`, `SourceInMS`, `SourceOutMS`, `MaxDurationMS` (campi aggiunti solo in quel
   ramo, quindi le chiavi storiche non cambiano). Due render sono coalescati solo se clip,
   lingua, spec di render, overlay, **testo** e **finestra esatta** coincidono: nessun rischio
   di condividere pixel o timing sottotitoli diversi.
3. Il coalescer già fan-outa `OnRenderReady`/`OnRendered` a ogni placement membro, quindi ogni
   scena continua a ricevere il proprio artefatto certificato con la propria identità.

**Perché risolve strutturalmente:** elimina il lavoro GPU ridondante alla radice (una sola
render per variante realmente identica) senza toccare l’identità delle render per-scena e senza
aprire il coalescing ai casi non sicuri (narrazione burn-in).

## Test aggiunti

`internal/capabilities/scripts/runner_localized_render_coalesce_test.go`:
- `TestLocalizedRenderCoalescerSharesExactFixedMediaBurnIn`:
  - due code fixed-media con stesso clip/window/testo → **1** esecuzione, 2 callback rendered;
  - testo diverso → chiave diversa, esecuzione separata;
  - finestra diversa → chiave diversa, esecuzione separata;
  - totale esecuzioni attese: 3 per 4 placement.

```bash
cd refactored
go test ./internal/capabilities/scripts -run 'TestLocalizedRenderCoalescerSharesExactFixedMediaBurnIn' -count=1 -timeout 120s
# ok github.com/Marcuss-ops/PipelineGen/internal/capabilities/scripts 0.045s
```

## Criteri di chiusura

- [x] Codice + test offline verdi.
- [x] Chiave di deduplica completa per il burn-in fixed-media (testo + finestra oltre a clip e
      spec).
- [x] I render burn-in delle scene narrate restano non coalescati.
- [ ] Evidenza live: un job con code fixed-media ripetute mostra meno render eseguite rispetto
      alle placement e `RenderMetrics.successful` invariato (una ricevuta per scene/placement).

## Note operative

- L’effetto dipende dalla varietà del piano: guadagna molto quando più code ripetono lo stesso
  clip con la stessa finestra (es. montaggi di repertorio), zero quando ogni placement è unica.
- La cache cross-run (VS-04) e il frammento remoto (segment_prep) restano invariati.


## Aggiornamento verifica — 2026-12-24 08:00 UTC

- Nessuna misura live specifica ancora disponibile: i canary del 24/12 sono piccoli e i log `localized render staged` non isolano il numero di render coalesced.
- Criterio live «meno render su code fixed-media ripetute» ancora da certificare con un job dedicato.

## Estensione 2026-12-24 — burn-in narrato + finestra di coalescing 250 ms

- `runner_localized_render_coalesce.go`: il coalescing burn-in è ora ammesso per **qualsiasi** render con sottotitoli attivi e testo non vuoto, non solo `FixedMedia`. La chiave include sempre `CaptionText`, `SourceInMS`, `SourceOutMS`, `MaxDurationMS` quando i sottotitoli sono attivi, quindi due placement condividono i byte solo se caption, finestra e spec di render coincidono esattamente.
- La finestra di attesa del primo membro scende da 1 s a **250 ms**, riducendo il wall time dei gruppi senza fratelli.
- Nuovo test `TestLocalizedRenderCoalescerSharesExactNarratedBurnIn` (stesso clip/caption/finestra → 1 render; caption o finestra diversa → chiave separata).

## Aggiornamento verifica — 2026-12-24 08:57 UTC

Canary `job_1798102611562933506_efcec988` (server `4a8555f99`): `job_inspect` mostra `render 9/9 (cache 0, fail 0)` su 9 placement, quindi nessun risparmio da coalescing in questo piano (placement non duplicate). La misura dedicata con code fixed-media identiche resta da eseguire; test offline verde.
