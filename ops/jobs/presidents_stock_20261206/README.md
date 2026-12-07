# Presidents — stock sintetico (2026-12-06)

Clip MP4 da 5 s generate da foto Wikimedia Commons per ogni soggetto di
`Stock/Presidents` (15 presidenti + 65 familiari), caricate nelle rispettive cartelle Drive.

## Profilo tecnico

| Voce | Valore |
|---|---|
| Durata | 5,000 s (120 frame @ 24 fps) |
| Video | H.264 High 4.0, `libx264` veryfast, CRF 23, refs 1, `bf=0`, closed GOP |
| GOP | 48 (`keyint_min` 48, `scenecut=0`), 3 keyframe (0/48/96) |
| Geometria | 1920×1080, yuv420p, SAR 1:1 |
| Colore | bt709 / tv, timescale 90000 |
| Audio | AAC LC 48 kHz stereo (silenzio) |
| Container | MP4 con faststart |
| Zoom | push-in ease-in-out 1,00× → 1,05× |
| Anti-tremolio | canvas 7680×4320 (4× supersampling) prima di `zoompan` |

## Risultato

- Soggetti: **80** su 80
- Clip caricate: **1078**
- Duplicati: **0**
- Cartelle vuote: **0**

| Soggetto | Relazione | Presidente | Clip |
|---|---|---|---:|
| Donald Trump | presidente | Trump | 20 |
| Barron Trump | familiare | Trump | 11 |
| Donald Trump Jr | familiare | Trump | 20 |
| Eric Trump | familiare | Trump | 11 |
| Ivana Trump | familiare | Trump | 3 |
| Ivanka Trump | familiare | Trump | 20 |
| Marla Maples | familiare | Trump | 2 |
| Melania Trump | familiare | Trump | 20 |
| Tiffany Trump | familiare | Trump | 7 |
| Joe Biden | presidente | Biden | 20 |
| Ashley Biden | familiare | Biden | 10 |
| Beau Biden | familiare | Biden | 14 |
| Hunter Biden | familiare | Biden | 16 |
| Jill Biden | familiare | Biden | 15 |
| Naomi Biden | familiare | Biden | 3 |
| Barack Obama | presidente | Obama | 20 |
| Malia Obama | familiare | Obama | 3 |
| Michelle Obama | familiare | Obama | 20 |
| Sasha Obama | familiare | Obama | 3 |
| George W Bush | presidente | Bush | 20 |
| Barbara Bush | familiare | Bush | 19 |
| Jenna Bush Hager | familiare | Bush | 7 |
| Laura Bush | familiare | Bush | 14 |
| Bill Clinton | presidente | Clinton | 20 |
| Chelsea Clinton | familiare | Clinton | 13 |
| Hillary Clinton | familiare | Clinton | 20 |
| George H W Bush | presidente | Bush Sr | 20 |
| Barbara Bush | familiare | Bush Sr | 20 |
| Dorothy Bush Koch | familiare | Bush Sr | 12 |
| George W Bush | familiare | Bush Sr | 20 |
| Jeb Bush | familiare | Bush Sr | 15 |
| Marvin Bush | familiare | Bush Sr | 13 |
| Neil Bush | familiare | Bush Sr | 16 |
| Robin Bush | familiare | Bush Sr | 3 |
| Ronald Reagan | presidente | Reagan | 20 |
| Jane Wyman | familiare | Reagan | 17 |
| Maureen Reagan | familiare | Reagan | 20 |
| Michael Reagan | familiare | Reagan | 14 |
| Nancy Reagan | familiare | Reagan | 20 |
| Patti Davis | familiare | Reagan | 20 |
| Ron Reagan | familiare | Reagan | 20 |
| Jimmy Carter | presidente | Carter | 20 |
| Amy Carter | familiare | Carter | 10 |
| Chip Carter | familiare | Carter | 3 |
| Jack Carter | familiare | Carter | 3 |
| Jeff Carter | familiare | Carter | 6 |
| Rosalynn Carter | familiare | Carter | 13 |
| Gerald Ford | presidente | Ford | 13 |
| Betty Ford | familiare | Ford | 14 |
| Jack Ford | familiare | Ford | 10 |
| Michael Ford | familiare | Ford | 3 |
| Steven Ford | familiare | Ford | 7 |
| Susan Ford Bales | familiare | Ford | 7 |
| Richard Nixon | presidente | Nixon | 20 |
| Julie Nixon Eisenhower | familiare | Nixon | 14 |
| Pat Nixon | familiare | Nixon | 16 |
| Tricia Nixon Cox | familiare | Nixon | 3 |
| Lyndon B Johnson | presidente | Johnson | 20 |
| Lady Bird Johnson | familiare | Johnson | 14 |
| Luci Baines Johnson | familiare | Johnson | 11 |
| Lynda Bird Johnson Robb | familiare | Johnson | 3 |
| John F Kennedy | presidente | Kennedy | 20 |
| Caroline Kennedy | familiare | Kennedy | 20 |
| Jacqueline Kennedy Onassis | familiare | Kennedy | 10 |
| John F Kennedy Jr | familiare | Kennedy | 6 |
| Patrick Bouvier Kennedy | familiare | Kennedy | 12 |
| Dwight D Eisenhower | presidente | Eisenhower | 20 |
| Doud Dwight Eisenhower | familiare | Eisenhower | 3 |
| John Eisenhower | familiare | Eisenhower | 10 |
| Mamie Eisenhower | familiare | Eisenhower | 8 |
| Harry S Truman | presidente | Truman | 20 |
| Bess Truman | familiare | Truman | 11 |
| Margaret Truman | familiare | Truman | 18 |
| Franklin D Roosevelt | presidente | Roosevelt | 20 |
| Anna Roosevelt | familiare | Roosevelt | 8 |
| Eleanor Roosevelt | familiare | Roosevelt | 17 |
| Elliott Roosevelt | familiare | Roosevelt | 20 |
| Franklin D Roosevelt Jr | familiare | Roosevelt | 17 |
| James Roosevelt | familiare | Roosevelt | 19 |
| John Roosevelt | familiare | Roosevelt | 8 |

## Note

- I clip sono stati ri-renderizzati una volta: la prima tornata usava un canvas 3840×2160 e risultava tremolante; tutti i file interessati sono stati cestinati da Drive e ricaricati a 7680×4320.
- `Bush` (George W.) conteneva una subdir chiamata erroneamente `Bush Sr`: rinominata in `Bush Jr`.
- Marla Maples ha solo 2 foto utilizzabili su Commons (2 clip); Dorothy Bush Koch 12.
- Il soggetto `Donald Trump Jr` usa i 20 clip del batch pilota in `../presidents_family_20261206/trump_jr_stock_20261206` (stessa cartella Drive).

## Script

| File | Ruolo |
|---|---|
| `build_subjects.py` | genera `subjects.json` da `../presidents_family_20261206/ids.tsv` |
| `collect_loose.py` | raccolta di fallback senza OpenCV |
| `render_only.py` | render+verify+upload idempotente (`--purge` sostituisce su Drive) |
| `run_subject.py` | pipeline completa originale (raccolta+render+upload) |
