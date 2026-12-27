# SG · Problemi script.generate

27 dicembre 2026 · 15 ticket chiusi · Audit di [script-generate-problemi-20261227](../../../../ops/reports/script-generate-problems-20261227.md)

## Ordine di intervento

1. **SG-01, SG-02, SG-03**: prima il submit atomico, la mappatura errori e l'unico gate condiviso. Sono i rischi di correttezza e le cause di change amplification.
2. **SG-04, SG-05, SG-06, SG-07, SG-08**: latenza e costo del preflight. Eliminano N+1, serializzazione e ricalcoli.
3. **SG-09, SG-10, SG-11, SG-12**: struttura del handler, doppia decodifica, ordine dei guard e cancellazione client.
4. **SG-13, SG-14**: retry unico e pulizia dei file grandi.

## Registro

| Ticket | Priorità | Intervento |
|---|---|---|
| [SG-01](SG-01-submit-atomico.md) | P1 | Rendere atomico run + job + outbox |
| [SG-02](SG-02-error-code.md) | P1 | Mappare ogni gate al proprio codice errore |
| [SG-03](SG-03-gate-unico.md) | P1 | Unico SubmissionGate tra preflight e generate |
| [SG-04](SG-04-n-plus-one.md) | P1 | Eliminare N+1 su asset e sottotitoli |
| [SG-05](SG-05-preflight-parallelo.md) | P1 | Parallelizzare i collector di preflight |
| [SG-06](SG-06-semantic-cache.md) | P2 | Cache del probe semantico |
| [SG-07](SG-07-lingue-probe.md) | P2 | Probe semantico per tutte le lingue |
| [SG-08](SG-08-duplicate-scan.md) | P2 | Unica query per duplicate/payload attivo |
| [SG-09](SG-09-handler-split.md) | P2 | Separare HandlerGenerate in servizi |
| [SG-10](SG-10-double-decode.md) | P2 | Decodifica JSON in un solo passaggio |
| [SG-11](SG-11-guard-order.md) | P2 | Guard infrastrutturali prima dei gate costosi |
| [SG-12](SG-12-cancelled-timeout.md) | P3 | Distinguere cancel client e timeout enqueue |
| [SG-13](SG-13-retry-unico.md) | P3 | Unificare la decisione di retry run/job |
| [SG-14](SG-14-file-grandi.md) | P3 | Spezzare preflight.go e handler_preflight_stock.go |
| [SG-15](SG-15-codici-audit.md) | P3 | Consolidare codici e costanti dei gate |

## Legami

- Prestazioni e stalli: [script-latenza-20261226](../script-latenza-20261226/00-INDEX.md)
- Audit e metriche: [script-generate-audit-20261227](../../../../ops/reports/script-generate-audit-20261227.md)
