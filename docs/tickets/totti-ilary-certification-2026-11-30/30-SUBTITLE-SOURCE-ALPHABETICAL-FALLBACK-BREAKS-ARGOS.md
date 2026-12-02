# Fallback alfabetico su lingua sorgente sottotitoli rompe Argos (`de -> pt-BR/pl/ru/tr/id`)

**Data:** 2026-12-02
**Priorità:** P0 — blocca i sottotitoli bruciati sull'intro per `pt-BR`, `pl`, `ru`, `tr`, `id`
**Stato:** APERTO — causa radice isolata nel codice

## Evidenza

1. Fino al checkpoint a 5 lingue (`EN`, `ES`, `IT`, `FR`, `DE`), la materializzazione on-demand dei sottotitoli intro su `yt_J7GpwFrGsiU_0_13_v1` ha funzionato (`it`, `en`, `es`, `fr`, `de` tutti `READY` in `asset_subtitle_artifacts`).
2. Subito dopo che il run `DE` ha materializzato la traccia `de` (`2026-12-01T20:04:38Z`), il tentativo `pt-BR` (`job_1796158474074141140_eb540782`, `20:54:34Z`) è fallito in `RENDERING_VIDEO` con:
   ```text
   texttracks.materialize.start asset_id="yt_J7GpwFrGsiU_0_13_v1" source_language="de" candidate_count=1
   translation: primary provider failed, falling back source="de" target="pt-BR" reason="argos: bridge error: argos translate(de->pt) failed: 'NoneType' object has no attribute 'translate'"
   ```
3. Per aggirare l'errore, i payload successivi (`pt-BR` r4/r5, `pl` r1..r5, `ru` r1/r2, `tr` r1, `id` r1/r2) hanno impostato `render.subtitles.enabled = false`, producendo 5 master **senza `localized_renders` e senza sottotitoli bruciati sull'intro** (`asset_subtitle_artifacts` contiene tuttora solo `it, en, es, fr, de`).

## Causa radice

In `refactored/internal/app/wiring/localizedrender/localized_render_enqueuer.go:369-391`, `resolveExistingSubtitleLanguage` chiama `a.tracks.ListReadyLanguages(ctx, assetID, detail.TextTrackTranscript)` e restituisce la **prima lingua valida restituita dalla query** (ordinata alfabeticamente: `de, en, es, fr, it`).

- Prima del run `DE`, la prima lingua in elenco era `"en"`, per cui esistono tutti i pacchetti Argos (`translate-en_fr`, `translate-en_de`, `translate-en_pt`, `translate-en_pl`, `translate-en_ru`, `translate-en_tr`, `translate-en_id`).
- Appena `"de"` è stata aggiunta al DB, `"de"` ha preceduto alfabeticamente `"en"` e `"it"`, diventando la sorgente di traduzione per ogni nuova lingua — ma Argos non dispone di pacchetti `de -> *` né `de -> en`.

## Correzione richiesta

- Aggiornare `resolveExistingSubtitleLanguage` in `internal/app/wiring/localizedrender/localized_render_enqueuer.go` affinché scelga con priorità deterministica:
  1. la traccia marcata `is_original = true` (o lingua originale dell'asset, qui `it`, con pivot `it -> en -> target`), oppure
  2. la traccia pivot `"en"` quando disponibile e traducibile da Argos,
  3. mai una traduzione derivata arbitraria solo perché prima in ordine alfabetico (`de`).
- Aggiungere regression test con tracce READY `["de", "en", "it"]` verificando che la sorgente scelta per `pt-BR`/`pl`/`ru`/`tr`/`id` sia `it` (originale) o `en` (pivot) e mai `de`.
- Pre-materializzare o verificare on-demand `asset_subtitle_artifacts` su `yt_J7GpwFrGsiU_0_13_v1` per tutte e 5 le lingue (`pt-BR`, `pl`, `ru`, `tr`, `id`).

## Criteri di accettazione

- `asset_subtitle_artifacts` contiene tutte e 10 le lingue `READY` (5 cue, 13.000 ms) per `yt_J7GpwFrGsiU_0_13_v1`.
- I rilanci di `pt-BR`, `pl`, `ru`, `tr`, `id` girano con `render.subtitles.enabled = true`, producono `localized_renders` per `scene-intro` e mostrano sottotitoli bruciati e leggibili nei frame estratti (incluso cirillico `ru` con `Montserrat`).
