# Job lil_baby_news_20261220 — clip news Lil Baby (arresto Las Vegas)

Data: 2026-12-20 · Destinazione Drive: `Clips/Rap/Lil Baby` = `1sJKbg6lrLT5ChR-Jlmof7EbiJ09JdU2f` (creata dentro Rap A)

## Ciclo news coperto
Arresto di Lil Baby a Las Vegas (carica di arma), bodycam trapelata con meltdown, offerte di lavoro da $800K agli agenti, disses a Future, voci RICO su 4PF, beef con NBA YoungBoy, risposte di Lil Baby (All Urban Central, Joe & Jada, Breakfast Club).

## Fonti (13 video: news recap + podcast/interviste reali)
- Interviste reali: `7esiAoULFZ4` + `KeahaHnXJlg` (All Urban Central), `nUiaKH7lIrs` + `pIArdmqwqU8` (Joe and Jada), `Z0AMzcC_DYw` (Breakfast Club), `l3WchiZFZtQ` (Clueradio, 39m)
- News/recap: `xqZd850DDcg` (Hoodbabies), `rvZQrdZ43OE` (Really Rich Media), `NHECYlk3Ak0` + `HZvVth8K4GI` (District Trending), `Z9v9vnxoFQA` (Cam Capone News), `Za6bvNrgJ6s` (Inside Story), `6LvK5TYFc84` (Hookah Anonymous)

## Pipeline
1. Discovery "lil baby news" (date, limit 40) → selezione 13
2. Trascrizioni → 12/12 + 1 retry (Connection refused transiente) → **13/13 OK**
3. Editoriale `gen_editorials.py` (boost: baby/arrest/vegas/gun/rico/bodycam/meltdown/future/youngboy/feds/4pf/cancel culture/pharrell/800/leaked…)
4. Payload → **224 segmenti** (13 job), copyright ON
5. Submit `clips-lilbaby-20261220-*` (r1 13) → 8 SUCCEEDED + 5 CANCELLED (wait timeout) → r2 resubmit dei 5 con dedup → tutti SUCCEEDED
6. Verify → **ok: true, 13/13 job, 224 segmenti, 0 issues**

## Copertura richiesta
Target utente ≥50 clip: ampiamente superato (224 segmenti).
