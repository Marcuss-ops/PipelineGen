# SG-15 — Isolare le release dai file di lavorazione

**Stato:** APERTO

**Priorità:** P2

**Area:** Build e deploy

**Dipendenze per la chiusura:** nessuna

[Indice della serie](00-INDEX.md) · Sessione, righe 33029–33666 e 45214–45611

## Problema e riproduzione

Due aggiornamenti sono stati ostacolati dalla presenza di bozze, file di stato e modifiche locali. La sessione ha spostato temporaneamente il lavoro con stash. Il percorso di release immutabile esiste già. build-release.sh richiede comunque una directory pulita con HEAD uguale a origin/main. Lanciare lo stesso script dalla directory dei payload riproduce il blocco.

## Dove intervenire

- [`build-release.sh`](../../../scripts/build-release.sh)
- [`deploy-release.sh`](../../../scripts/deploy/deploy-release.sh)
- [`pipelinegen_deploy.sh`](../../../scripts/deploy/pipelinegen_deploy.sh)
- [`submit-and-poll.sh`](../../../scripts/submit-and-poll.sh)
- [`deploy_selftest.sh`](../../../scripts/deploy/deploy_selftest.sh)

Vedere il [precedente su release e directory di lavoro](../postmortem-sessione-20261215/11-frammentazione-worktree-release-disco-e-gitleaks.md).

## Soluzione passo per passo

1. Separare i file operativi mutabili dal sorgente utilizzato per la build. Mantenere gli input versionati intenzionalmente sotto controllo di versione, salvare manifesti e stato di esecuzione in un percorso operativo configurato con permessi adeguati. Migrare per copia verificata, senza cancellare i file di lavoro.

2. Usare un checkout di rilascio isolato sul commit pubblicato di main. Verificare che il commit contenga la correzione richiesta e che i moduli e gli strumenti necessari siano disponibili. Non creare branch di sviluppo o usare stash sul checkout dell’operatore.

3. Eseguire la simulazione della build nel checkout isolato. Costruire server e admin dalla stessa revisione con build-release.sh, verificare VERSION e identità incorporata. Eseguire la simulazione del deploy con lo SHA completo e il percorso del database operativo reale.

4. Verificare che il servizio utilizzi la release selezionata e che la directory dati sia indipendente. Effettuare il cambio solo nella finestra di rilascio, con blocco di produzione, arresto delle nuove acquisizioni e drenaggio verificato. Preservare il rilascio precedente per il ripristino.

5. Controllare dopo il cambio health, ready, SHA atteso e disponibilità dell’handoff. In caso di errore verificare il ripristino della release precedente. Nel submit usare il vincolo sul commit della correzione richiesto dalla procedura, evitando di ignorare differenze di codice senza verifica.

## Prove da aggiungere

- Simulare un checkout operativo sporco e una build isolata. Controllare che lo stato Git e il contenuto delle bozze iniziali restino invariati.
- Rifiutare SHA assente da origin/main, binario incoerente, database illeggibile e cambio con job attivi senza drenaggio.
- Estendere le prove con servizi finti al percorso release, includendo errore di readiness e verifica del rollback. La selftest esistente copre il deploy precedente.

Comandi di verifica dalla radice di PipelineGen dopo la modifica

```bash
bash -n scripts/build-release.sh
bash -n scripts/deploy/deploy-release.sh
bash scripts/deploy/deploy_selftest.sh
```

## Criteri di chiusura

- [ ] Nessuna build richiede stash, pulizia o commit dei file di altri lavori.
- [ ] Il commit in esecuzione è verificabile e contiene il fix richiesto.
- [ ] Il fallimento della nuova release lascia disponibile la precedente e preserva lo stato dei job.
