# Roma rifiutata e “Hall of Fame” geocodificata come Hall, New York

**Data:** 2026-12-01  
**Priorità:** P0 — mappa finale geograficamente falsa  
**Stato:** FIX CODICE APPLICATO — verifica live R16 pendente

## Evidenza R14

Il final job `job_1796113993287651006_47416242` è riuscito e ha pubblicato un master, ma il suo unico overlay mappa puntava a Hall, Town of Seneca, Ontario County, New York (42.7939562, -77.066359). Il nome arrivava dalla frase “Hall of Fame giallorossa”. Roma, citata in più scene, era stata invece rifiutata come ambigua.

## Cause

1. Il selettore Nominatim pesava poco i segnali di prominenza del provider; senza paese o regione espliciti, il capitale Roma poteva perdere contro omonimi minori.
2. Le span maiuscole venivano recuperate come candidati mappa senza distinguere un frammento di espressione fissa da un luogo. “Hall of Fame” diventava il candidato autonomo `Hall`.
3. `capitalizedNameFragment` azzerava la geo di ogni candidato incluso in un nome multi-parola. L’eccezione richiedeva un ID canonico, ma l’estrattore aveva prodotto Roma come `GPE` senza Wikidata ID; così “AS Roma” faceva scartare Roma.
4. La cache riutilizzava no-result prodotti dal vecchio algoritmo.

## Correzione

- Il parser accetta `place_rank`; prominenza/importanza ora aiutano a scegliere un capitale rispetto a località minori, mantenendo il rifiuto quando i candidati sono pari.
- La cache usa una chiave versionata `nominatim-disambiguation-v2`, separando positivi e negativi precedenti.
- Il recupero delle span esclude il frammento iniziale della locuzione non geografica “Hall of Fame”.
- Ogni annotazione semanticamente tipizzata `GPE` prevale sull’euristica dei frammenti, anche senza ID canonico, sia durante l’ammissione al geocoder sia al filtro finale.
- La regressione `TestSemanticGPEIsNotDroppedAsPartOfACapitalizedName` verifica che Roma raggiunga il geocoder e conservi le coordinate; un `LOCATION` debole che è solo un frammento resta escluso.

## Esito R15 e verifica richiesta su R16

R15 ha escluso Hall ma ha prodotto zero mappe: `geocoded_places=0`, `matched_map_candidates=0`, `map_items=0`. Il report NLP conserva Roma come GPE; il filtro “AS Roma” è la causa residua verificata. Il pacchetto `internal/capabilities/scripts/geography` passa con la regressione aggiunta.

- Roma, se ammessa, deve avere coordinate e display name in Italia; `Hall` non deve comparire fra candidati, item mappa o pin renderizzati.
- Ogni candidato scartato deve avere una decisione tracciabile. Se Roma resta ambigua, il job non deve trasformare un omonimo arbitrario in mappa.
- Esaminare piano sealed, metadata del map asset e frame effettivi del master.

## Esito

R14 resta non consegnabile per la mappa falsa. R15 ha un master consegnato senza mappe e non chiude il requisito geografico. Ticket aperto fino alla revisione di un master R16 con mappa di Roma verificata e nessun pin falso.
