# [P1] Overlap e retry: distinguere revisione tecnica da duplicazione editoriale

**Stato:** APERTO — regressione/certificazione da verificare sul runtime.
**Issue:** [#130](https://github.com/Marcuss-ops/PipelineGen/issues/130)

## Evidenza
Preflight ha segnalato overlap di 39–50% su shingles di 8 parole contro limite 35%; override autorizzato in alcuni tentativi. Il codice `internal/capabilities/script/preflight_script_overlap.go` e i ticket 07/13/14 della raccolta garlasco-risoluzione-20261215 trattano già l'identità: verificare applicazione ai batch e record legacy.
## Soluzione
1. Stabilire episode_id immutabile, editorial_revision e attempt_id separati; propagate dalla request al ledger, idempotency, script run e delivery. Hash testo normalizzato e placement manifest. Migrare/reconcile legacy con report ambiguo anziché inferire da slug.
2. Retry tecnico stesso episodio/revisione non confrontato col proprio tentativo; confronto obbligatorio con altri episodi consegnati nello scope dichiarato. Mai disabilitare globalmente overlap.
3. Restituire match spans, percentuale, episodio di confronto, ragione e soglia; distinguere testo citato/fatti standard dalla policy di originalità solo se documentato. Override scoped, autorizzato, scadenza, actor e motivo auditabili.
4. Su errore offrire rewrite editoriale verificato, ma conservare script invariato per retry puramente tecnico. Non sovrascrivere consegna esistente senza policy esplicita.
## DoD
Retry invariato fallito/succeeded, nuovo episodio al 35% e 50%, stessa slug con identità diversa, legacy ambiguo, override mancante/scaduto, cancel/resume. Zero falso blocco sul retry tecnico; nuovo episodio sopra soglia respinto; audit e lineage consultabili.
