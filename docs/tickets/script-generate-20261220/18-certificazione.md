# SG-18 — Certificare la catena completa su Villa, Argint e Subway

**Stato:** APERTO

**Priorità:** P1

**Area:** Collaudo integrato

**Dipendenze per la chiusura:** [SG-04](04-preflight.md), [SG-07](07-asset-remoti.md), [SG-08](08-sottotitoli.md), [SG-09](09-profilo-editoriale.md), [SG-10](10-budget-durata.md), [SG-11](11-errori-terminali.md), [SG-12](12-ripresa.md), [SG-13](13-coda.md), [SG-14](14-consegna.md), [SG-15](15-release.md), [SG-16](16-testi.md), [SG-17](17-certificato-serie.md)

[Indice della serie](00-INDEX.md) · Collaudo di chiusura · nessun nuovo invio autorizzato da questo documento

## Problema e riproduzione

Il successo tecnico dei primi Boosie non garantiva fonti corrette o durata concordata. Villa ha superato più preflight prima degli annullamenti. Serve una prova ripetibile che copra sia i rifiuti prima del lavoro costoso sia la qualità e la consegna del video finito. Questo ticket riguarda il collaudo. Le singole correzioni rimangono nei ticket collegati.

## Dove intervenire

- [`submit-and-poll.sh`](../../../scripts/submit-and-poll.sh)
- [`submit-series-batch.sh`](../../../scripts/submit-series-batch.sh)
- [`script-generate-payload-schema.md`](../../../docs/operations/script-generate-payload-schema.md)
- [`final-job-artifact-first-recovery.md`](../../../docs/operations/final-job-artifact-first-recovery.md)

## Soluzione passo per passo

1. Creare fixture sintetiche con le caratteristiche critiche della sessione. Villa con cinque intro da 14 s e offset di 1 s, Argint con molte clip brevi raggruppate, Subway con tracce in lingue diverse. Aggiungere un caso Boosie con stock estraneo e uno Sauce Walka senza traduttore.

2. Eseguire il percorso HTTP con servizi finti e contatori di chiamata. Per ogni caso negativo verificare la prima fase di rifiuto, il codice, la posizione e l’assenza di lavoro successivo. Ripetere dopo una correzione minima e confrontare gli artefatti riutilizzati.

3. Prima del collaudo reale riconciliare i job già inviati. Verificare che progetto, revisione, profilo, fonti e output siano quelli approvati. Se manca materiale o la configurazione è diversa, bloccare il singolo episodio con il motivo. Non utilizzare automaticamente i JSON v15.

4. Per una sessione di produzione autorizzata eseguire prima il solo preflight del singolo episodio. Controllare gli avvisi e i controlli differiti. Inviare con submit-and-poll.sh, chiave stabile e manifesto dedicato solo dopo esito valido. Attendere la consegna e controllare il risultato prima di procedere da Villa ad Argint e infine a Subway.

5. Verificare sul file consegnato tracce, durate, scarto A/V, integrità e corrispondenza al manifesto. Confrontare l’intera lista di posizioni con le fonti autorizzate. Visionare tutte le intro, almeno un gruppo per fonte, le transizioni critiche e la chiusura. Ascoltare voce e audio originale. Controllare lingua, sottotitoli, stock e leggibilità.

6. Registrare per ciascun episodio job e revisione, release, hash del file, destinazione, originale in secondi, epilogo, durata totale e risultato editoriale. Usare le metriche persistite per conteggiare tentativi e lavoro riutilizzato. Se fallisce una prova riaprire il ticket competente e sospendere i successivi.

## Prove da aggiungere

- Fixture valide e invalide devono essere riproducibili in CI senza Drive, GPU o chiamate a provider reali.
- Simulare un riavvio fra sintesi e assemblaggio e un secondo fra upload e conferma. Deve esistere una sola consegna.
- Confrontare preflight e runtime sugli stessi input immutati. I soli esiti differibili devono dipendere da dati prodotti dopo la prima verifica.

Comandi di verifica dalla radice di PipelineGen dopo la modifica

```bash
make verify-pipeline-e2e
bash scripts/tests/submit-and-poll_test.sh
bash scripts/tests/submit-series-batch_test.sh
```

## Criteri di chiusura

- [ ] Suite ermetica verde con rifiuti e riavvii verificati.
- [ ] Per tutti e tre i casi sono disponibili prove tecniche ed editoriali della revisione corretta, oppure il ticket resta aperto con indicazione dei casi mancanti.
- [ ] Nessun video successivo parte mentre il precedente è bloccato, in attesa di consegna o ancora da verificare.
