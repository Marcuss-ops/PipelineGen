# Job del 27 e 28 dicembre 2026

[Indice generale](../00-INDEX.md) · **Stato** APERTO · **Area** script.generate · **Priorità** P0

Intervallo UTC dal 27 alle 00:00 al 28 alle 09:42 escluso, per creazione. Su 68 invii il broker registra 30 fallimenti, 10 cancellazioni e 28 successi. Per 20 successi /full espone final_video_delivered=true. Gli altri otto sono prove overlay e ClipFX, senza conferma di consegna in quel campo. Il flag non verifica la disponibilità odierna del file. Le schede possono condividere una stessa esecuzione. I tre annullamenti in coda sono controlli di RJ-18.

## Sequenza di intervento

1. Conservare le cause con RJ-03, RJ-06 e RJ-18. Proteggere lo spazio e il risultato già calcolato con RJ-01 e RJ-05.
2. Verificare compatibilità e telemetria con RJ-02 e RJ-04. Applicare RJ-07 prima di RJ-08–10, poi riconciliare il lavoro remoto con RJ-11 e RJ-12.
3. Anticipare i controlli di RJ-13–17. Acquisire la baseline RJ-19 prima delle modifiche e ripetere il confronto alla fine.

| Ticket | Priorità | Problema | Casi citati |
|---|---|---|---:|
| [RJ-01](RJ-01.md) | P0 | Spazio L2 esaurito durante il fan-out | 4 |
| [RJ-02](RJ-02.md) | P0 | Incompatibilità del campo preset nel piano overlay | 1 |
| [RJ-03](RJ-03.md) | P0 | Errore IPC senza causa del processo Chronon | 1 |
| [RJ-04](RJ-04.md) | P1 | Sidecar Chronon mancante dopo render | 1 |
| [RJ-05](RJ-05.md) | P0 | Workspace di staging assente dopo 39 render | 1 |
| [RJ-06](RJ-06.md) | P1 | Errore terminale presente solo negli eventi | 1 |
| [RJ-07](RJ-07.md) | P0 | Effetti automatici oltre la timeline | 9 |
| [RJ-08](RJ-08.md) | P1 | Trim automatico più lungo della sorgente | 2 |
| [RJ-09](RJ-09.md) | P1 | Quattro tagli richiesti senza evento SFX | 1 |
| [RJ-10](RJ-10.md) | P1 | SFX non rilevabile nel master decodificato | 2 |
| [RJ-11](RJ-11.md) | P0 | Ricevuta PREPARE oltre dieci minuti | 5 |
| [RJ-12](RJ-12.md) | P0 | Scadenza sul Master prima di FINALIZE | 1 |
| [RJ-13](RJ-13.md) | P1 | Timeout durante l’attesa del link Drive delle immagini | 2 |
| [RJ-14](RJ-14.md) | P1 | Immagini obbligatorie con zero persone selezionabili | 3 |
| [RJ-15](RJ-15.md) | P1 | TTS italiano rifiutato per lingua inglese | 1 |
| [RJ-16](RJ-16.md) | P1 | Animazione geografica incompatibile con i pin | 1 |
| [RJ-17](RJ-17.md) | P1 | Sorgente priva di tipo al momento della risoluzione | 1 |
| [RJ-18](RJ-18.md) | P1 | Cancellazione durante il voiceover descritta come run fallito | 4 |
| [RJ-19](RJ-19.md) | P1 | Attesa in coda e durata del rendering localizzato | 6 |

## Come riprodurre le osservazioni

Le schede descrivono interventi proposti. Gli estratti provengono da PipelineGen 26c29c43c, RenderingGen a38d8ed, Chronon3d 7cc16cb424 e VeloxEditiingg fc4cda2f. Le revisioni in servizio durante i job non sono accertate. I percorsi esterni sono relativi ai rispettivi checkout. Le correzioni precedenti vanno confrontate con la build attiva prima di applicare nuove modifiche.

Dalla radice PipelineGen eseguire il comando passando l’ID completo della scheda al posto di JOB_ID. Consultare anche l’evento terminale quando error è vuoto. I tempi provengono da timing, n.d. indica campo assente. Una durata zero è riportata come registrata.

```bash
scripts/with-velox-auth bash -c '
  curl -fsS -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN"     "${VELOX_BASE_URL:-http://127.0.0.1:8000}/api/jobs/$1/full"
' _ JOB_ID | jq '{id,status,created_at,final_video_delivered,
  timing:(.timing|{queue_wait_ms,wall_ms,bottleneck_stage}),
  error:((.error // "")[:1100]),ultimo:(.events[-1]|{type,message})}'
```

Per chiudere una scheda conservare una fixture minima anonimizzata, mostrare l’esito sulla revisione affetta e su quella corretta, registrare versione del worker e prove negative. A parità di payload verificare effetti, lingue e destinazione richiesti. Per gli artefatti controllare ricevuta e disponibilità tramite HEAD. In caso di regressione fermare il rollout e ripristinare la coppia compatibile di produttore e consumatore, mantenendo checkpoint e chiavi di idempotenza.

## Lavori collegati

- [Staging, mux e gestione del lavoro remoto TR-01–06](../trilogie-20261227/00-INDEX.md)
- [Contratto degli effetti CF-01–07](../clip-fx-20261227/00-INDEX.md)
- [Classificazione e cancellazioni SG-02, SG-12 e SG-13](../scriptgenerate-problemi-20261227/00-INDEX.md)
- [Producer e RenderingGen](../producer77-20261227/00-INDEX.md)
