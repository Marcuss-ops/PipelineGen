# Mappe false in polacco (`Media`, `Można`) e categoria mappe disabilitata su `ru`, `tr`, `id`

**Data:** 2026-12-02
**Priorità:** P0 — qualità mappe non conforme su `pl`, `ru`, `tr`, `id`
**Stato:** QUASI CHIUSO — PL R7 pulita/pubblicata; DE R8 pulita e riuscita, in attesa di pubblicazione Drive

## Evidenza

1. I commit `2cb9d47b7` e `1e081c4de` hanno ripulito le mappe spurie in spagnolo (`ES r2` `job_1796166797117246838_15931c7a`: `Stadio Olimpico`, `Roma`, `Curva Sud`) e portoghese (`pt-BR r5` `job_1796162012162469919_ab08a8fd`: `Roma` ×2).
2. Dopo i fix Unicode, cue locativi e normalizzazione polacca/russa, `RU R5` e `TR R4` hanno renderizzato mappe Roma valide; `pt-BR R6` è pulito. Le run ID recenti hanno mappe, ma `ID R5` non ha superato il gate visuale.
3. Resta aperto il falso positivo polacco: `PL R6` geocodifica `Derby` a `45.724, 7.090` (Valle d'Aosta). Il resto del set mappa PL include Roma normalizzata (`Rzymie/Rzymem`).
4. **ID R6** (`job_1796210282121182876_503ee55c`) ha eseguito con mappe enabled e strict: `overlay_audit.planned_by_kind.map = 1`; i log del map renderer mostrano la località `Roma` alle coordinate `41.8933203, 12.4829321`. Nessun falso pin segnalato nel run.
5. **DE R4** (`job_1796211038012588171_95f7ff76`) ha emesso `Roma` a `26.4094075, -99.0144578` (Roma, Texas) insieme a `Rom` e `Curva Sud` italiani. Run non conforme.
6. Il fix tedesco (`Roma` → esonimo `Rom`) è deployato nel commit `f14e26475` e ha risolto l'omonimia live: DE R6 ha incluso `Rom` e `Curva Sud` italiani. DE R5 è escluso perché fallito al gate audio `max_gap`.
7. **DE R6** (`job_1796212045820788517_12625b0e`) è `SUCCEEDED` e pubblicato su Drive, con 2.642 parole e tutte le scene nel budget; tuttavia ha pianificato 3 mappe e una è il falso positivo `Dauer` (località in Germania, non pertinente alla storia). Il run non è certificabile finché questa mappa non viene esclusa.
8. Le esclusioni sorgente `pl: derby` e `de: dauer` sono state aggiunte ai lessici e committate in BrainRust (`bfabb9e`); il profilo Go è buildato e live sul servizio (`41d743f20`).
9. **PL R7** (`job_1796213118825707318_4c99b86c`) è `SUCCEEDED` e pubblicata su Drive (`13x4ESpQd0hGxhzB4UJBx29_Y0MFwrNJJ`). Scene: `429/427/412/436/420` parole; mappe pianificate `Rzymem`, `Curva Sud`, `Rzymie`; `Derby` assente. Intro PL localizzata.
10. **DE R7** (`job_1796213880585586564_48476c9c`) è `SUCCEEDED` lato render remoto, TTS `473/476/490/527/454` e intro `de` presente. La mappa `Rom` è corretta (`41.8933203,12.4829321`), `Dauer` è sparita, ma un nuovo falso pin `Sportarena` è stato geocodificato in Alto Adige (`46.8161771,11.2408519`). Drive publication è pending e non è certificata. Run non conforme.
11. BrainRust `78be68d` aggiunge `sportarena` al blocklist tedesco; `profiles.generated.json` è stato rigenerato e buildato/deployato nel commit `13a26f91b`.
12. **DE R8** (`job_1796214734393528033_5dd1ef99`), sul build `13a26f91b`, è `SUCCEEDED` remoto; TTS `523/489/489/524/509`, intro `de` presente. Mappe pianificate: `Rom`/Roma, `Curva Sud` e una seconda Roma; `Dauer` e `Sportarena` assenti. Drive publication è ancora `pending`; certificazione finale subordinata alla comparsa del file Drive.

Evidenza storica dei primi run:
   - **Polacco (`pl` r5, `job_1796164209432360833_1a786249`)**: il piano conteneva 2 mappe false (`Media`, `Można`), con 0 mappe reali su Roma / Curva Sud. Le voci `media` e `można` sono state aggiunte alla blocklist; il falso pin successivo `Derby` è un caso distinto ancora aperto.
   - **Russo (`ru`), Turco (`tr`), Indonesiano (`id`)**: `ru` r1 (`job_1796164694648724879_74d8e36d`) è fallito al gate con `editorial quality gate failed: category_population: maps`; nei run successivi (`ru-r2` `11dfab7c`, `tr-r1` `1ce85f2b`, `id-r2` `ebed47f0`) la categoria è stata disabilitata nel payload (`overlay_categories.maps: "disabled"`), producendo **0 mappe** nonostante la presenza di entità `GPE`/`LOCATION` nel testo (`ru`: 2 GPE; `tr`: 4 GPE + 1 LOCATION; `id`: 12 LOCATION).

## Correzione richiesta

- Aggiornare `internal/capabilities/linguistics/profiles.generated.json` (e sorgente generatore profili) per aggiungere una stoplist multilingua coerente per il polacco (almeno parole comuni/modali a inizio frase come `media`, `można`, ecc.) e verificare `tr`/`id`/`ru` contro falsi positivi analoghi.
- Diagnosticare perché `ru` (`Рим`, `Стадио Олимпико`, `Курва Суд`), `tr` (`Roma`, `Curva Sud`) e `id` (`Roma`, `Curva Sud`) non superavano l'ammissione/geocoding mappe in `internal/capabilities/scripts/geography/{admission,enrichment}.go` (es. matching alfabeto cirillico, normalizzazione toponimi o cue spaziali nei profili linguistici) e correggere il filtro in modo strutturale.
- Aggiungere regression test di geocoding/admission per `pl`, `ru`, `tr`, `id` su toponimi reali (`Roma`/`Рим`/`Rzym`/`Curva Sud`) e falsi positivi (`Media`, `Można`).

## Criteri di accettazione

- `pl`, `ru`, `tr`, `id` girano con `overlay_categories.maps: "enabled"` e `editorial_gate_policy: "strict"`.
- Ogni lingua produce almeno 1–3 mappe geografiche coerenti (Roma / Stadio Olimpico / Curva Sud / Genova) e **zero** mappe generate da parole comuni/avverbi/modali.

### Residuo operativo

- PL è chiusa con R7. DE R8 ha superato budget/mappe/intro; resta solo confermare Drive. RU, TR, ID e pt-BR hanno mappe Roma verificate.
- Si rilanciano solo PL e DE dopo la correzione; non serve ripetere le altre lingue.
