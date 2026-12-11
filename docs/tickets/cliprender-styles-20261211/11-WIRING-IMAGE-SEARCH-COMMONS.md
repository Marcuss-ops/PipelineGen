# 11 — Test preesistente rosso: routing immagini vs Commons

**Stato:** APERTO — **preesistente, non causato da questa wave**
**Priorità:** P3 (non blocca ClipRender)

## Sintomo

```bash
cd refactored
go test ./internal/app/wiring/ -run TestInternetImageSearchRoutesPeopleAwayFromCommons -count=1
--- FAIL: TestInternetImageSearchRoutesPeopleAwayFromCommons
    wire_script_adapters_routing_test.go:80: person query reached Commons 1 times
```

Il test si aspetta che una query `QueryClass: "person"` non interroghi
Wikimedia Commons e che DuckDuckGo riceva due chiamate (primaria + ritratto).
Osserva una chiamata a Commons.

## Perché è qui

È stato incontrato durante la verifica della wave stili. Non riguarda
ClipRender, non è stato modificato in questa wave, e va tracciato per non
lasciare un rosso "misterioso" nella suite.

## Come indagare (passi)

1. Aprire `internal/app/modules/script/internet_image_search.go` e seguire
   `SearchImages` per `QueryClass == "person"`.
2. Verificare se il ramo "person" consulta Commons come fallback quando
   DuckDuckGo restituisce risultati con `PreviewURL` non scaricabile (il fake
   del test usa `https://ddg.invalid/...`).
3. Confrontare con
   `internal/app/modules/script/internet_image_search_person_fallback_test.go`:
   il comportamento atteso è documentato lì.
4. Se il fallback è voluto, aggiornare il test e la sua motivazione; se non lo
   è, correggere il ramo e aggiungere un test che pinna "nessuna chiamata
   Commons per person" anche con risultati non scaricabili.
5. Verificare che la correzione non reintroduca il bug opposto: le classi
   editoriali devono ancora preferire Commons
   (`TestInternetImageSearchPrefersCommonsForEditorialClasses`).

## Criterio di chiusura

Entrambi i test verdi:

```bash
go test ./internal/app/wiring/ -run 'InternetImageSearch' -count=1
```

## Nota di scope

Questa correzione è indipendente dal sistema stili e va trattata in un cambio
separato, con la sua prova.
