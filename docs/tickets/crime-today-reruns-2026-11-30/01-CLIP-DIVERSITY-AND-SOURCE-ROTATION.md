# Ticket 01 — Diversità delle clip e rotazione dei sorgenti

**Stato:** mitigato nei payload r6; controllo sistemico aperto  
**Priorità:** alta — qualità editoriale

## Problema

Nei payload r4, segmenti consecutivi riutilizzavano estratti dello stesso video originale. Per esempio, `agenda-rossa-carte-rerun-r4` concatenava vari segmenti da `3By8Vxp5VXM` (Addaura, rientro di Contorno, Agenda Rossa, Corvo) prima di passare ad altri sorgenti. La stessa concentrazione compariva negli altri due episodi e alcune clip ricorrevano fra i video.

Il catalogo live del 30 novembre contiene 141 clip dedicate a De Gennaro da 14 sorgenti, più una clip correlata: il montaggio deve sfruttare quella varietà e non far percepire più ritagli dello stesso video come segmenti consecutivi.

## Mitigazione applicata

I payload r6 aggiungono dieci clip per episodio, selezionate da sorgenti alternate. Tutti e tre i payload passano il controllo: nessuna coppia consecutiva di segmenti clip ha lo stesso prefisso di sorgente. Le clip aggiunte hanno ID distinti dai segmenti già presenti nello stesso payload.

## Criteri di accettazione

- L’assemblaggio segnala o riordina automaticamente segmenti adiacenti dallo stesso video sorgente.
- Il piano usa sorgenti differenti lungo l’episodio quando il catalogo offre alternative tematicamente adatte.
- Le stesse clip non vengono collocate nella stessa sequenza/posizione in tutti gli episodi se esistono alternative.
- Il report di preflight mostra conteggio di clip e conteggio di sorgenti originali distinti.

## Evidenza

Payload aggiornati: `ops/jobs/crime_today_20261130/*-rerun-r6.generate.json`. Job master r6 elencati in `00-INDEX.md`.
