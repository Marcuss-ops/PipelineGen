# SG-07 — Verificare gli asset ammessi dal servizio remoto

**Stato:** APERTO

**Priorità:** P1

**Area:** Consegna al Master

**Dipendenze per la chiusura:** [SG-06](06-stock.md)

[Indice della serie](00-INDEX.md) · Sessione, righe 19127 e 20252

## Problema e riproduzione

Due tentativi Gee Money con configurazioni stock diverse falliscono su asset_not_registered per lo stesso identificativo abbreviato 81b074b3604f. L’errore riguarda l’ammissione dell’asset finale. Per sapere se il file è audio, stock o un altro derivato serve la corrispondenza con il manifesto della richiesta. Cambiare cartella alla cieca può ripetere esattamente il guasto.

## Dove intervenire

- [`remote_final_job_objectstore.go`](../../../internal/app/modules/script/remote_final_job_objectstore.go)
- [`remote_final_job_split.go`](../../../internal/app/modules/script/remote_final_job_split.go)
- [`remote_final_job_resolve.go`](../../../internal/app/modules/script/remote_final_job_resolve.go)
- [`final_job_split_handoff.go`](../../../internal/capabilities/scripts/finaljob/final_job_split_handoff.go)
- [`final_job_plan_prepare.go`](../../../internal/capabilities/scripts/finaljob/final_job_plan_prepare.go)
- [`final-job-artifact-first-recovery.md`](../../../docs/operations/final-job-artifact-first-recovery.md)

## Soluzione passo per passo

1. Ricostruire dai due tentativi l’elenco degli asset inviati, inclusi quelli aggiunti tra PREPARE e FINALIZE. Collegare identificativo remoto, ruolo, scena, asset sorgente, hash, dimensione e fase. Registrare quale riferimento manca e dove è stato introdotto. Non registrare URL firmati o credenziali.

2. Per le sorgenti già note verificare risoluzione, accessibilità e ammissione al ruolo richiesto prima della sintesi. Usare le capacità dichiarate dal servizio. Se manca un controllo remoto preventivo, documentare ed estendere il contratto con il Master, lasciando l’esito non verificato fino alla conferma reale.

3. Per i derivati attendere la produzione dei byte. Verificare esistenza e dimensione sull’object store, identità rispetto al manifesto e conferma della registrazione remota. Una risposta positiva sulla presenza dei byte non dimostra l’ammissione al job.

4. Prima di FINALIZE calcolare la differenza fra riferimenti richiesti e insieme ammesso per quel job. Correggere la fase che omette il file. Se il protocollo rende immutabile PREPARE, ricostruire solo la preparazione interessata riutilizzando gli artefatti validi.

5. Distinguere registrazione assente, byte eliminati, hash errato e timeout. Consentire riattese limitate solo quando esiste una registrazione in corso verificabile. Collegare l’errore al relativo job remoto.

## Prove da aggiungere

- Simulare tramite un Master finto una sorgente registrata, un mix audio aggiunto tardi e un file fisicamente presente ma non ammesso.
- Rimuovere i byte dopo la certificazione. La consegna deve indicare l’asset perso senza inviare un manifesto incompleto.
- Ripetere PREPARE dopo un timeout a risposta persa e verificare che non si creino due consegne.

Comandi di verifica dalla radice di PipelineGen dopo la modifica

```bash
go test ./internal/app/modules/script ./internal/capabilities/scripts/finaljob -count=1
```

## Criteri di chiusura

- [ ] Il rapporto identifica il ruolo del file rifiutato oppure segnala chiaramente il dato storico non recuperabile.
- [ ] I percorsi di invio disponibili condividono la verifica delle ammissioni.
- [ ] Un asset mancante viene identificato prima della finalizzazione e il recupero riusa i byte validi.
