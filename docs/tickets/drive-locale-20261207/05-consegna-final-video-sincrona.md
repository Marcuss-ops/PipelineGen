# 05 — Il `final_video` blocca il job su Drive anche quando non serve

**Data:** 2026-12-07
**Priorità:** P2 (18–38 s sul wall percepito; richiede una decisione di
prodotto, non solo un flag)
**Area:** delivery `final_video`, `DELIVERING`, outbox Drive
**Impatto:** r17b e `012a213c`: ~18 s; video grandi fino a ~38 s. Il job
resta `DELIVERING` finché Drive non conferma.
**Stato:** APERTO — decisione di prodotto, nessuna modifica di codice in questa wave

## Sintomo

Il job `script.generate` non passa a `SUCCEEDED` finché l'MP4 finale non è
su Google Drive. Per una run di test o per un video che viene pubblicato
direttamente su YouTube/InstaEdit, quella copia non ha un lettore: il file
esiste già sul Master 51 e può essere scaricato con
`GET /api/v1/jobs/{id}/artifact` quando serve davvero.

A questo si somma il doppio hop del ticket
[08 dell'audit Lean](../audit-lean-20261207/08-prepare-pre-audio-e-upload-diretto.md):
Worker 57 → Master 51 (~10–20 s) e poi Master 51 → Drive (~18–38 s).

## Causa

La consegna Drive è nel path sincrono del job: `DELIVERING` attende
l'esito dell'upload prima di marcare il terminale. Non esiste una modalità
«consegna su richiesta» distinta dalla modalità «consegna obbligatoria», e
il contratto del Master non espone al Producer un artifact URL già pronto
per il download diretto.

## Fix

Decisione da prendere prima di scrivere codice:

1. **Consegna asincrona (preferita):** il job diventa `SUCCEEDED` quando
   l'artefatto è disponibile sul Master; la pubblicazione Drive passa a un
   outbox con stato osservabile (`delivery_status: pending/succeeded/failed`)
   e retry. Il chiamante che richiede Drive esplicitamente aspetta l'esito
   (comportamento attuale), gli altri no.
2. **Consegna su richiesta:** un campo payload
   (`delivery.drive: required|optional|none`) che il Producer onora; con
   `optional/none` il terminale non dipende da Drive e l'artefatto resta
   scaricabile dal Master.

In entrambe va mantenuta la provenienza: l'URL Drive, quando esiste, deve
comparire nel result con lo stato reale, non come se fosse già consegnato.

## Criteri di accettazione

1. Una run di test con `delivery.drive: none` raggiunge `SUCCEEDED` senza
   passare dall'attesa Drive, e l'MP4 è scaricabile dal Master.
2. Una run con consegna richiesta mantiene il comportamento attuale e il
   `delivery_status` terminale.
3. Il result distingue `delivered`, `pending` e `failed` senza ambiguità.
4. Nessun file temporaneo di staging resta su disco dopo l'esito.

## Perché non è stato implementato con gli altri

A differenza dei ticket 01–04, qui non esiste una scelta tecnica "giusta" da
ricavare dal codice: entrambe le opzioni del fix cambiano il contratto di
consegna del job (`SUCCEEDED` che non significa più "MP4 su Drive"). Sceglierla
senza il committente significa decidere al posto suo dove vive il deliverable.

Quando la decisione c'è, il campo payload proposto è
`delivery.drive: required|optional|none` (default `required` = comportamento
attuale), onorato dal Producer con la stessa autorità della policy di
`finalization.ArtifactDrivePolicy`. I ticket 01–04 non dipendono da questa
scelta e sono già implementati.

## Note

Questo ticket non copre il doppio hop in sé (ticket 08) né lo spostamento
dello stock condiviso su S3 (GH #37): sono interventi complementari.
