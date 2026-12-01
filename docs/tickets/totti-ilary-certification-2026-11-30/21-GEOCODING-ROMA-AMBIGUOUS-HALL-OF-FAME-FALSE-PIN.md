# Roma rifiutata e “Hall of Fame” geocodificata come Hall, New York

**Data:** 2026-12-01  
**Priorità:** P0 — mappa finale geograficamente falsa  
**Stato:** CHIUSO SU R17 — mappa corretta renderizzata e master pubblicato

## Evidenza R14

Il final job `job_1796113993287651006_47416242` è riuscito e ha pubblicato un master, ma il suo unico overlay mappa puntava a Hall, Town of Seneca, Ontario County, New York (42.7939562, -77.066359). Il nome arrivava dalla frase “Hall of Fame giallorossa”. Roma, citata in più scene, era stata invece rifiutata come ambigua.

## Cause

1. Il selettore Nominatim pesava poco i segnali di prominenza del provider; senza paese o regione espliciti, il capitale Roma poteva perdere contro omonimi minori.
2. Le span maiuscole venivano recuperate come candidati mappa senza distinguere un frammento di espressione fissa da un luogo. “Hall of Fame” diventava il candidato autonomo `Hall`.
3. `capitalizedNameFragment` azzerava la geo di ogni candidato incluso in un nome multi-parola. L’eccezione richiedeva un ID canonico, ma l’estrattore aveva prodotto Roma come `GPE` senza Wikidata ID; così “AS Roma” faceva scartare Roma.
4. La cache riutilizzava no-result prodotti dal vecchio algoritmo.
5. Anche dopo aver corretto il filtro GPE, R16 è rimasto senza mappe. Il no-result live ha isolato una seconda causa: Nominatim restituiva Roma città (rank 15, importance 0,856) e Roma, Texas (rank 16, importance 0,482); i due rank cadevano nella stessa fascia e la differenza finale restava sotto `ambiguityMargin=0.08`.

## Correzione

- Il parser accetta `place_rank`; prominenza/importanza ora aiutano a scegliere un capitale rispetto a località minori, mantenendo il rifiuto quando i candidati sono pari.
- La cache usa una chiave versionata `nominatim-disambiguation-v2`, separando positivi e negativi precedenti.
- Il recupero delle span esclude il frammento iniziale della locuzione non geografica “Hall of Fame”.
- Ogni annotazione semanticamente tipizzata `GPE` prevale sull’euristica dei frammenti, anche senza ID canonico, sia durante l’ammissione al geocoder sia al filtro finale.
- La regressione `TestSemanticGPEIsNotDroppedAsPartOfACapitalizedName` verifica che Roma raggiunga il geocoder e conservi le coordinate; un `LOCATION` debole che è solo un frammento resta escluso.
- Le fasce di `place_rank` separano ora 15 (Roma capitale) da 16 (omonimo cittadino), mantenendo la soglia anti-ambiguità per risultati nella stessa fascia. `TestNominatimUsesActualRomaPlaceRanksToRejectTexasNamesake` riproduce tutti e tre i risultati Nominatim osservati (Roma città e provincia in Italia, Roma in Texas) e richiede il comune italiano.

## Esito R15 e verifica richiesta su R16

R15 e R16 hanno escluso Hall ma prodotto zero mappe: `geocoded_places=0`, `matched_map_candidates=0`, `map_items=0`. Il report NLP conserva Roma come GPE. R16 ha verificato che il filtro “AS Roma” non era l’unico blocco: la risposta reale Nominatim veniva rifiutata per margine insufficiente. I test `internal/platform/geocoding` e `internal/capabilities/scripts/geography` passano dopo la correzione di entrambe le cause.

- Roma, se ammessa, deve avere coordinate e display name in Italia; `Hall` non deve comparire fra candidati, item mappa o pin renderizzati.
- Ogni candidato scartato deve avere una decisione tracciabile. Se Roma resta ambigua, il job non deve trasformare un omonimo arbitrario in mappa.
- Esaminare piano sealed, metadata del map asset e frame effettivi del master.

## Esito

R14 resta non consegnabile per la mappa falsa. R15 e R16 hanno master consegnati senza mappe.

## Verifica conclusiva R17 — 2026-12-01

- Job `job_1796118418033239710_0b2e4cd3`: `SUCCEEDED`; pubblicazione Drive completata.
- Master MP4: [R17 — più immagini, Roma sulla mappa e quattro frasi per scena](https://drive.google.com/file/d/1kuo3s7EYHE40aZxp42rOIv8vhmDNbRFR/view?usp=drivesdk), 192.628.796 byte, SHA-256 `a9b9ca07ac0703e9ce7ca588e1ddba4216b9f2d625daed8e1a9ea8574e00efaf`.
- Il piano e la timeline finale contengono 3 mappe, tutte renderizzate; Hall/New York non compare.
- `static__la-roma__map__01`: pin finale `Roma`, 41.8933203, 12.4829321 (Roma, Lazio). Il frame a 26 s mostra il pin etichettato Roma.
- `static__curva-sud__map__01`: Curva Sud, 41.9329782, 12.4550214 (Stadio Olimpico).
- `static__roma__map__01`: Roma, 41.8933203, 12.4829321.
- L'alias `La Roma` che Nominatim può risolvere a Piano La Roma, Abruzzo è separato nel ticket 23; R17 non ha consegnato quel falso pin.

Il difetto bloccante di R14 è chiuso. I limiti residui di timing e palette sono nel ticket 25.
