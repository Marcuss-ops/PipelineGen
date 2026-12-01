# Ricerca immagini contestuali restituisce risultati fuori tema

**Data:** 2026-12-01  
**Priorità:** P1 — qualità editoriale del master  
**Stato:** CHIUSO PER LE IMMAGINI CONTESTUALI SU R19 — identity-photo issue separato nel ticket 28

## Evidenza

Nel master Totti–Ilary R18 (`job_1796119866950837209_8a58fe3b`), i frame campionati nella scena-04, dedicata alla separazione, mostrano almeno tre immagini non pertinenti: soggetti storici e religiosi (un marchese, una chiesa e un affresco con frate). L'aumento del numero massimo di immagini non garantisce pertinenza semantica. Queste immagini rendono il video non consegnabile anche quando il conteggio overlay è sufficiente.

R18 è stato pubblicato su Drive: [master R18](https://drive.google.com/file/d/1B9gDoci39iNILrq1kfuVG4nEc9vRDwCp/view). La distribuzione overlay per scena è 13/14/10/7/11; il dettaglio di densità è nel ticket 24.

## Intervento preparato per R19

Il payload R19 usa `image_search_mode=explicit_only` e 20 query contestuali, quattro per scena. Le query fanno riferimento a eventi e soggetti documentati per la scena corrispondente, ad esempio matrimonio 2005, annuncio della separazione 2022 e documentario *Unica*. Il payload mantiene il tetto di quattro frasi per scena e alza il target immagini per raggiungere almeno dieci overlay visivi per scena.

## Criteri di chiusura

- Verificare nel piano sealed query, titoli, URL e asset scelti per ogni immagine.
- Campionare i frame del master finale in tutte e cinque le scene; verificare corrispondenza tra soggetto visibile e scena.
- Non contare una caption e la sua immagine come due overlay distinti.
- Se una scena non raggiunge dieci elementi pertinenti, registrare il conteggio e la causa senza riempire la scena con immagini irrilevanti.
- Chiudere solo dopo la verifica visiva del video pubblicato.


## Verifica R19

R19 è stato renderizzato e pubblicato. La revisione del contact sheet delle immagini contestuali mostra soggetti coerenti con le cinque scene: carriera calcistica e televisiva nelle scene 1 e 3, relazione/matrimonio nella scena 2, Totti e Blasi nei materiali della separazione in scena 4, apparizioni/documentario e carriera successiva in scena 5. Le 20 query esplicite per scena hanno eliminato il tipo di risultati fuori tema osservato su R18. Una foto della corsia separata `entity_image` confonde l'alias `Ilary` con Hillary Clinton: è registrata nel ticket 28 e non riapre il bug delle query contestuali.
