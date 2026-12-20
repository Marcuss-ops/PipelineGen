# SG-10 — Misurare separatamente clip, voce, epilogo e video finito

**Stato:** APERTO

**Priorità:** P1

**Area:** Durate e TTS

**Dipendenze per la chiusura:** [SG-02](02-finestre-audio-video.md), [SG-03](03-gruppi-clip.md), [SG-09](09-profilo-editoriale.md)

[Indice della serie](00-INDEX.md) · Sessione, righe 24941, 28458, 43801, 45833 e 46605

## Problema e riproduzione

Boosie ha prodotto 1.232,1 s di audio contro un minimo di 1.500 s. Altri tentativi sono stati respinti con 24,9 minuti di clip o con un epilogo mostrato come 10,0 minuti, apparentemente entro il limite. Il messaggio arrotonda a un decimale. Il valore preciso va recuperato dal piano.

La validazione iniziale conta le clip dichiarate nei segmenti. Nei tre v15 i segmenti sono tutti narrati e gli estratti sono in media_plan. Il controllo finale si attiva invece quando la timeline raggiunge 35 minuti. Oggi il profilo globale verifica 35–50 minuti totali, 25–32 di originali, almeno 25 posizioni e 10–15 di epilogo.

## Dove intervenire

- [`editorial_budget.go`](../../../internal/capabilities/scripts/payloadcheck/editorial_budget.go)
- [`editorial_budget.go`](../../../internal/capabilities/scripts/audio/editorial_budget.go)
- [`runner_phase_audio.go`](../../../internal/capabilities/scripts/runner_phase_audio.go)
- [`handler_preflight.go`](../../../internal/capabilities/script/handler_preflight.go)
- [`final_job_source.go`](../../../internal/capabilities/scripts/finaljob/final_job_source.go)

Collegato al [budget editoriale e mix](../postmortem-sessione-20261215/09-mix-audio-alternanza-e-budget-editoriale-reale.md).

## Soluzione passo per passo

1. Usare il profilo risolto in SG-09 per decidere quale contratto verificare. Applicarlo anche quando un video lungo richiesto risulta troppo corto. Eliminare la dipendenza dalla durata osservata per attivare la verifica del minimo.

2. Prima del TTS calcolare gli originali sulle posizioni effettive, incluse intro e post_segments con audio, dopo trim e allineamento. Evitare doppi conteggi fra sorgenti e posizioni. Distinguere il contributo audio dalla sola presenza visiva di una clip.

3. Verificare prima la fattibilità aritmetica. Con 25 minuti originali e 10 di epilogo restano al massimo 5 minuti per intro non già contata, raccordi e altri tempi entro un tetto di 40. Se gli intervalli non si intersecano, riportare il deficit senza cambiare il contratto.

4. Stimare la sintesi con voce, lingua e velocità richieste. Misurare i byte TTS prodotti e riconoscere l’epilogo tramite il ruolo della scena, evitando di aggregare ogni voce successiva all’ultima clip. Ricalcolare la durata sulla timeline con sovrapposizioni e silenzi reali.

5. Prima dell’assemblaggio finale confrontare valori interi in microsecondi, esponendo misura, minimo, massimo e scarto in millisecondi. Se manca testo, correggere la sola scena interessata e invalidare le dipendenze temporali. Vietare rallentamenti o riempitivi automatici non previsti dal profilo.

## Prove da aggiungere

- Epilogo di 599.999, 600.000, 900.000 e 900.001 ms. Solo i due valori centrali rispettano il profilo 10–15.
- Originali a 1.499.999 e 1.500.000 ms distribuiti tra intro e post_segments. Provare anche 24 e 25 posizionamenti.
- Verificare un piano corto erroneamente classificabile come breve, uno con sovrapposizioni e uno con epilogo seguito da un elemento muto.

Comandi di verifica dalla radice di PipelineGen dopo la modifica

```bash
go test ./internal/capabilities/scripts/{audio,payloadcheck,finaljob} -count=1
go test ./internal/capabilities/scripts -run 'Audio|Editorial|Duration' -count=1
```

## Criteri di chiusura

- [ ] Per ogni fallimento si leggono componente, valore esatto e scarto.
- [ ] Le posizioni di media_plan partecipano alle due verifiche senza duplicazioni.
- [ ] Il video finito rispetta i limiti concordati senza abbassare la durata minima.
