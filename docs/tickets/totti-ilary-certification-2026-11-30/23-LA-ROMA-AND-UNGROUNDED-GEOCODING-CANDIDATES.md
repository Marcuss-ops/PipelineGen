# Alias calcistico “La Roma” e span non-geografiche inviati a Nominatim

**Data:** 2026-12-01  
**Priorità:** P0 — rischio di pin in Abruzzo al posto della città di Roma  
**Stato:** FIX DEPLOYATO SU `8e4183bf2` — test di regressione superati

## Evidenza

Nei log di R17 il nome colloquiale del club `La Roma` è arrivato al geocoder. Nominatim lo ha risolto come Piano La Roma, Casoli, Chieti, Abruzzo (42.134884, 14.2660542). Il piano finale R17 ha selezionato per `static__la-roma__map__01` le coordinate corrette della città di Roma perché l'entità Roma era presente nella scena; una scena senza la menzione separata di Roma avrebbe potuto produrre il pin in Abruzzo.

Il recupero basato solo su maiuscole ha inoltre inviato titoli e nomi di programmi (fra cui Passaparola, Le Iene e Grande Fratello Vip) a Nominatim. Gli omonimi producevano candidati geografici falsi e consumavano quota/rate limit.

## Correzione

- Il recupero di span non annotate invia solo candidati geografici a un token con cue spaziale immediato (`a Roma`, `in London`, `da Torino`) oppure attestati da contesto geografico esplicito nel documento sorgente.
- I nomi multi-token senza annotazione semantica di luogo vengono ignorati dal recupero euristico.
- L'alias italiano esatto `La Roma` viene escluso sia dal recupero euristico sia dalla geocodifica delle annotazioni semanticamente errate.
- Regressioni: programmi TV non raggiungono il provider; `Roma` dopo `a` sì; `La Roma` non riceve coordinate.
- Test superati: `go test ./internal/capabilities/scripts/geography ./internal/platform/geocoding -count=1`.

La correzione è inclusa nel commit `8e4183bf2` e nel binario live con lo stesso commit, `git_dirty=false`, SHA-256 verificato nel ticket 22. R17 è corretto nelle coordinate e non mostra il pin abruzzese; i log del prossimo job certificheranno anche l'assenza dei lookup spuri.

## Regressione geocoding e recupero più ampio — 2026-12-01

La regola troppo stretta introdotta nel recupero euristico perdeva città coordinate (`Roma, Firenze e Milano`) e nomi multi-parola non annotati, pur potendo il geocoder classificarli. Il recupero ora consente nomi multi-parola solo attraverso il gate della richiesta mappe e la verifica geografica del provider; un cue locativo si propaga inoltre agli elementi coordinati della stessa lista. Rimangono i filtri per programmi/titoli, alias `La Roma` e nomi PERSON. Test aggiunti per la coordinazione e per `New York`; `go test ./internal/capabilities/scripts/geography/... -count=1` superato.

La regressione è corretta nel checkout locale; il nuovo comportamento non è ancora incluso in un deploy live.
