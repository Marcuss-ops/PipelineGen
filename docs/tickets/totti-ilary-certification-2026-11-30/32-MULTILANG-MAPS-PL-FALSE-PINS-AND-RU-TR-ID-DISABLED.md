# Mappe false in polacco (`Media`, `Można`) e categoria mappe disabilitata su `ru`, `tr`, `id`

**Data:** 2026-12-02
**Priorità:** P0 — qualità mappe non conforme su `pl`, `ru`, `tr`, `id`
**Stato:** APERTO — `es` e `pt-BR` risolti (`2cb9d47b7`, `1e081c4de`); mancano `pl`, `ru`, `tr`, `id`

## Evidenza

1. I commit `2cb9d47b7` e `1e081c4de` hanno ripulito le mappe spurie in spagnolo (`ES r2` `job_1796166797117246838_15931c7a`: `Stadio Olimpico`, `Roma`, `Curva Sud`) e portoghese (`pt-BR r5` `job_1796162012162469919_ab08a8fd`: `Roma` ×2).
2. Tuttavia sulle ultime 4 lingue rimangono due problemi aperti:
   - **Polacco (`pl` r5, `job_1796164209432360833_1a786249`)**: il piano contiene 2 mappe e sono **entrambe falsi positivi**: `static__media__map__01` (`Media`) e `static__mozna__map__01` (`Można`, "si può"), con 0 mappe reali su Roma / Curva Sud.
   - **Russo (`ru`), Turco (`tr`), Indonesiano (`id`)**: `ru` r1 (`job_1796164694648724879_74d8e36d`) è fallito al gate con `editorial quality gate failed: category_population: maps`; nei run successivi (`ru-r2` `11dfab7c`, `tr-r1` `1ce85f2b`, `id-r2` `ebed47f0`) la categoria è stata disabilitata nel payload (`overlay_categories.maps: "disabled"`), producendo **0 mappe** nonostante la presenza di entità `GPE`/`LOCATION` nel testo (`ru`: 2 GPE; `tr`: 4 GPE + 1 LOCATION; `id`: 12 LOCATION).

## Correzione richiesta

- Aggiornare `internal/capabilities/linguistics/profiles.generated.json` (e sorgente generatore profili) per aggiungere una stoplist multilingua coerente per il polacco (almeno parole comuni/modali a inizio frase come `media`, `można`, ecc.) e verificare `tr`/`id`/`ru` contro falsi positivi analoghi.
- Diagnosticare perché `ru` (`Рим`, `Стадио Олимпико`, `Курва Суд`), `tr` (`Roma`, `Curva Sud`) e `id` (`Roma`, `Curva Sud`) non superavano l'ammissione/geocoding mappe in `internal/capabilities/scripts/geography/{admission,enrichment}.go` (es. matching alfabeto cirillico, normalizzazione toponimi o cue spaziali nei profili linguistici) e correggere il filtro in modo strutturale.
- Aggiungere regression test di geocoding/admission per `pl`, `ru`, `tr`, `id` su toponimi reali (`Roma`/`Рим`/`Rzym`/`Curva Sud`) e falsi positivi (`Media`, `Można`).

## Criteri di accettazione

- `pl`, `ru`, `tr`, `id` girano con `overlay_categories.maps: "enabled"` e `editorial_gate_policy: "strict"`.
- Ogni lingua produce almeno 1–3 mappe geografiche coerenti (Roma / Stadio Olimpico / Curva Sud / Genova) e **zero** mappe generate da parole comuni/avverbi/modali.
