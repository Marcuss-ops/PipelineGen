# SG-04 — Condividere i controlli tra preflight, invio e rendering

**Stato:** PARZIALE · i due difetti di render dei post-segmenti sono corretti in `271026340`; la proiezione audio idempotente è verificata localmente, parità complessiva preflight/submit ancora aperta

**Priorità:** P0

**Area:** API e compilazione

**Dipendenze per la chiusura:** [SG-01](01-durata-sorgente.md), [SG-02](02-finestre-audio-video.md), [SG-03](03-gruppi-clip.md), [SG-06](06-stock.md), [SG-08](08-sottotitoli.md)

[Indice della serie](00-INDEX.md) · Sessione, righe 41266–41290, 45611–45655 e 46211

## Problema e riproduzione

Argint e Subway hanno superato il preflight e fallito subito all’invio per finestre di apertura differenti. Villa ha superato il controllo con più cartelle stock e si è fermato alla pubblicazione. collectFinalJobPlanDryRun dichiara esplicitamente la verifica del piano finale come deferred. Il riepilogo dello script oggi omette questo dettaglio.

## Dove intervenire

- [`handler_preflight.go`](../../../internal/capabilities/script/handler_preflight.go)
- [`handler_preflight_editorial.go`](../../../internal/capabilities/script/handler_preflight_editorial.go)
- [`builder.go`](../../../internal/capabilities/scripts/builder.go)
- [`final_job_preflight_gate.go`](../../../internal/capabilities/scripts/finaljob/final_job_preflight_gate.go)
- [`final_job_payload.go`](../../../internal/capabilities/scripts/finaljob/final_job_payload.go)
- [`submit-and-poll.sh`](../../../scripts/submit-and-poll.sh)

## Soluzione passo per passo

1. Creare test di parità che passino lo stesso JSON al preflight e al costruttore della richiesta. Registrare differenze di codice e percorso del campo. Iniziare da due intro con durata uguale e offset diversi, due pool e un gruppo con audio troppo corto.

2. Estrarre dal builder la parte deterministica di normalizzazione e validazione. Usarla su una copia dell’input in preflight e sul percorso reale di submit. Evitare chiamate a TTS, creazione di cartelle, selezione casuale o scritture durante la simulazione.

3. Invocare la stessa promozione delle intro, il controllo dei gruppi, la risoluzione della cartella unica e i controlli per posizione. Deduplicare i messaggi per codice, elemento e posizione. Esporre tutte le violazioni indipendenti insieme.

4. Separare nel report gli ingressi verificati, gli errori bloccanti e le prove che richiedono byte ancora da produrre. Un dato obbligatorio mancante oggi deve impedire l’invio. Rendere visibili nello script le verifiche rinviate e il loro motivo.

5. Dopo la sintesi utilizzare il piano effettivo e il controllo finale esistente. Invalidare i risultati preliminari se cambiano asset, profilo, capacità del worker o payload. Conservare i controlli finali su byte, overlay e durata.

6. Aggiungere il controllo di parità alla suite HTTP e aggiornare schema operativo e test dello script. Anche l’invio diretto all’API deve rifiutare gli stessi errori.

## Prove da aggiungere

- I tre casi iniziali falliscono prima di creare un job. I contatori finti di generazione, sintesi e invio remoto restano a zero.
- Un input valido con TTS ancora da produrre riporta esplicitamente la verifica differita. Un asset modificato dopo il primo controllo viene respinto al successivo.
- Eseguire due preflight identici e confrontare esito e ordine degli errori, escludendo i tempi di esecuzione.

Comandi di verifica dalla radice di PipelineGen dopo la modifica

```bash
go test ./internal/capabilities/script ./internal/capabilities/scripts ./internal/capabilities/scripts/finaljob -count=1
bash scripts/tests/submit-and-poll_test.sh
```

## Criteri di chiusura

- [ ] Tutti i casi deterministici della serie hanno esito coerente tra preflight e invio.
- [ ] Il riepilogo mostra ciò che resta da misurare dopo il TTS.
- [ ] La simulazione non lascia job, file Drive o prenotazioni di output.
