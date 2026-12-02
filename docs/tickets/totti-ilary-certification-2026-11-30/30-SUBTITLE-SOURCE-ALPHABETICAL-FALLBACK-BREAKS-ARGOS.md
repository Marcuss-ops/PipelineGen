# Fallback alfabetico su lingua sorgente sottotitoli rompe Argos (`de -> pt-BR/pl/ru/tr/id`)

**Data:** 2026-12-02
**Priorità:** P0 — blocca i sottotitoli bruciati sull'intro per `pt-BR`, `pl`, `ru`, `tr`, `id`
**Stato:** FIX DEPLOYATO — test regressione verde; 10/10 tracce intro `READY`

## Evidenza

1. Fino al checkpoint a 5 lingue (`EN`, `ES`, `IT`, `FR`, `DE`), la materializzazione on-demand dei sottotitoli intro su `yt_J7GpwFrGsiU_0_13_v1` ha funzionato (`it`, `en`, `es`, `fr`, `de` tutti `READY` in `asset_subtitle_artifacts`).
2. Subito dopo che il run `DE` ha materializzato la traccia `de` (`2026-12-01T20:04:38Z`), il tentativo `pt-BR` (`job_1796158474074141140_eb540782`, `20:54:34Z`) è fallito in `RENDERING_VIDEO` con:
   ```text
   texttracks.materialize.start asset_id="yt_J7GpwFrGsiU_0_13_v1" source_language="de" candidate_count=1
   translation: primary provider failed, falling back source="de" target="pt-BR" reason="argos: bridge error: argos translate(de->pt) failed: 'NoneType' object has no attribute 'translate'"
   ```
3. Il fix è nel commit PipelineGen `9485234aa`: la risoluzione enumera le tracce e preferisce quella originale autorevole, senza usare l'ordine alfabetico. Il test `TestLocalizedRenderEnqueuer_UsesOriginalTranscriptInsteadOfAlphabeticalTranslation` copre le tracce `de/en/es/fr/it` e tutti i target `pt/pl/ru/tr/id`; è passato anche nel checkout live.
4. Stato live al 2026-12-02 10:50 UTC: tutti i sottotitoli intro `it/en/es/fr/de/pt-BR/pl/ru/tr/id` sono `READY`. I frame intro PL/RU/TR mostrano testo localizzato leggibile; la verifica del frame ID resta parte del rilancio finale e del ticket 34.

## Causa radice

In `refactored/internal/app/wiring/localizedrender/localized_render_enqueuer.go:369-391`, `resolveExistingSubtitleLanguage` chiama `a.tracks.ListReadyLanguages(ctx, assetID, detail.TextTrackTranscript)` e restituisce la **prima lingua valida restituita dalla query** (ordinata alfabeticamente: `de, en, es, fr, it`).

- Prima del run `DE`, la prima lingua in elenco era `"en"`, per cui esistono tutti i pacchetti Argos (`translate-en_fr`, `translate-en_de`, `translate-en_pt`, `translate-en_pl`, `translate-en_ru`, `translate-en_tr`, `translate-en_id`).
- Appena `"de"` è stata aggiunta al DB, `"de"` ha preceduto alfabeticamente `"en"` e `"it"`, diventando la sorgente di traduzione per ogni nuova lingua — ma Argos non dispone di pacchetti `de -> *` né `de -> en`.

## Correzione consegnata

- `resolveExistingSubtitleLanguage` in `internal/app/wiring/localizedrender/localized_render_enqueuer.go` sceglie con priorità deterministica:
  1. la traccia marcata `is_original = true` (o lingua originale dell'asset, qui `it`, con pivot `it -> en -> target`), oppure
  2. la traccia pivot `"en"` quando disponibile e traducibile da Argos,
  3. mai una traduzione derivata arbitraria solo perché prima in ordine alfabetico (`de`).
- La regression test verifica che la sorgente sia `it` (originale) e mai `de` per `pt/pl/ru/tr/id`.
- Tutte e cinque le tracce mancanti sono state materializzate; l'asset intro ha ora 10 lingue `READY`.

## Criteri di accettazione

- `asset_subtitle_artifacts` contiene le 10 lingue `READY` per `yt_J7GpwFrGsiU_0_13_v1` — **soddisfatto**.
- La selezione sorgente non dipende più dall'ordine alfabetico — **soddisfatto e testato**.
- La certificazione video finale dell'ID e il frame intro ID restano nel ticket 34; non riaprono il fix del selettore.
