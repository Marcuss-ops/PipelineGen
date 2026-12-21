# Stato implementazione — job recenti del 20 dicembre 2026

**Repository:** `refactored/` (PipelineGen attivo)  
**Ambito:** fix locali sui cinque ticket RJ; stato del worker live invariato.  
**Verifica:** nessun test eseguito in questo passaggio.

## Obiettivi e stato

| Obiettivo | Stato locale | Risultato / limite residuo |
|---|---|---|
| RJ-01 — non ritentare item terminali | Implementato | Un batch misto viene ritentato solo se almeno un item fallito ha `Retryable=true` o un marker legacy transitorio. Se tutti gli item falliti sono terminali, il job fallisce subito e conserva la classificazione terminale. |
| RJ-02 — root staging mancante | Parziale | `Prepare` ricrea e verifica la root, ripete una volta il probe spazio dopo una rimozione concorrente, e `Release` si serializza con `Prepare` dello stesso stage ID. Non è stata aggiunta una lease persistente contro cleanup esterno né cambiata la policy systemd/tmpfiles. |
| RJ-03 — finestre oltre EOF | Parziale | Il builder rifiuta finestra non valida, durata sorgente ignota/non finita e fine oltre EOF; rifiuta anche un end arrotondato oltre la durata. Il preflight HTTP Go non riceve ancora una misura attendibile della durata sorgente. |
| RJ-04 — receipt audio assente | Fail-closed già presente, retry corretto | La receipt richiede trattamento audio applicato quando `old_tv_audio=true`; l’assenza audio resta errore terminale. RJ-01 evita che il job misto ritenti gli item `retryable=false`. Non viene introdotto un esito “non applicabile”: la policy esistente rende il filtro obbligatorio. |
| RJ-05 — batch parziali | Parziale | `clips_wait.py` aggiunge una riga append-only in `attempts.jsonl` per ogni polling/ripresa, con job, errore, stato consegna/indice e hash del payload. `clips_verify.py --inventory-scope batch_subset` controlla gli asset attesi senza far fallire il batch per il solo materiale circostante. Manca ancora la mappa autorevole file Drive → singolo segmento/revisione e la classificazione automatica degli extra appartenenti a tentativi precedenti. |

## Modifiche effettuate

- `internal/capabilities/youtube/jobs/classify.go`: verdetto di retry per item anche nei risultati misti; non promuove più un errore terminale a retry solo perché altri segmenti sono riusciti.
- `internal/platform/acquisition/filesystem_stager_prepare.go`: ricreazione e verifica della root prima del fetch; retry del probe spazio dopo una possibile rimozione fra controlli.
- `internal/platform/acquisition/filesystem_stager_release.go`: lock per stage durante il rilascio, condiviso con il percorso `Prepare`.
- `ops/tools/clips_payload_builder.py`: controllo fisico della finestra prima della generazione; nessuna correzione silenziosa di finestre oltre EOF.
- `ops/tools/clips_wait.py`: append di `attempts.jsonl` con hash SHA-256 del payload e risultato job per ogni osservazione finale/ripresa.
- `ops/tools/clips_verify.py`: scope batch calcolato sugli asset attesi; conteggi di asset circostanti separati dalla completezza del batch.

## Criteri ancora aperti

1. RJ-02: identificare e correggere il cleanup esterno che può rimuovere la root mentre il worker è attivo; validare la lease tra riavvii e processi distinti.
2. RJ-03: fornire al preflight server una misura della durata sorgente e distinguere EOF, seek/keyframe e sorgente troncata nei dettagli item-level.
3. RJ-05: registrare identità e SHA dell’asset consegnato per ogni segmento, Drive file ID e relazione `supersedes`; fare riconciliazione read-only completa delle revisioni.
4. Eseguire le suite mirate e correggere eventuali regressioni prima di chiudere i ticket. In questo passaggio non è stata eseguita alcuna suite.
5. I 15 errori `script.generate` restano assegnati ai ticket SG-01/02/04/06/07/08/10/11/12 già presenti. SG-19..24 non sono in questo checkout e non sono stati ricreati qui.

## Confine operativo

Le modifiche sono locali al repository. Nessun job è stato inviato, ritentato, cancellato o modificato; nessun servizio è stato riavviato e nessun binario è stato compilato o distribuito. La revisione live/build del Producer 77 non è verificata.
