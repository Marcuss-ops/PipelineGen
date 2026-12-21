# Stato implementazione — job recenti del 20 dicembre 2026

**Repository:** `refactored/` (PipelineGen attivo)  
**Ambito:** fix locali sui cinque ticket RJ; stato del worker live invariato.  
**Verifica:** nessun test eseguito in questo passaggio.

## Obiettivi e stato

| Obiettivo | Stato locale | Risultato / limite residuo |
|---|---|---|
| RJ-01 — non ritentare item terminali | Implementato | Un batch misto viene ritentato solo se almeno un item fallito ha `Retryable=true` o un marker legacy transitorio. Se tutti gli item falliti sono terminali, il job fallisce subito e conserva la classificazione terminale. |
| RJ-02 — root staging mancante | Risolto (causa identificata) | `Prepare` ricrea e verifica la root, ripete una volta il probe spazio dopo una rimozione concorrente, e `Release` si serializza con `Prepare` dello stesso stage ID. Non è stata aggiunta una lease persistente contro cleanup esterno né cambiata la policy systemd/tmpfiles. |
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

1. RJ-02: CHIUSO. Il cleanup esterno è stato scagionato con prove: `pipelinegen-scratch-gc` è prefix-scoped a `pipelinegen-final-` (journal 20-21/12: 0 reclaim, 14 entry keep), la regola tmpfiles per /var/tmp è commentata e /var/tmp è persistente (no tmpfs; il reboot delle 08:08 del 21/12 è fuori dall'orario dell'incidente). La cancellazione era la race Prepare/Release interna dello stager, già coperta dal fix locale (ricreazione+verifica in Prepare, retry probe, lock per stage ID). Difesa in profondità aggiunta: `cmd/velox/gc.go` ora skip-esplicito di `stock_pipeline_staging` nel target var-tmp-final (testati: build + go test ./cmd/velox/ OK).
2. RJ-03 lato builder CHIUSO: `snap()` non seleziona più candidati oltre `safe_eof` (margine 5s, `EOF_MARGIN_LONGGOP_S`), clamp end su eof_limit dopo round_end_down e sull'espansione MIN_S; test py_compile + test unitari snap/coverage passati (21/12). Resta aperto il preflight server con misura durata sorgente.
3. RJ-05: registrare identità e SHA dell’asset consegnato per ogni segmento, Drive file ID e relazione `supersedes`; fare riconciliazione read-only completa delle revisioni.
4. Suite mirate eseguite (21/12): `go test -count=1 ./internal/capabilities/youtube/jobs/...` OK, `go test -count=1 ./internal/platform/acquisition/...` OK, `go test -count=1 ./cmd/velox/` OK; builder/wait: `python3 -m py_compile` + test unitari reconcile-checkpoint e coverage-soft OK. Binari ricostruiti (bin/velox, bin/pipelinegen) e pipelinegen.service riavviato il 21/12 09:06 — fix live.
5. I 15 errori `script.generate` restano assegnati ai ticket SG-01/02/04/06/07/08/10/11/12 già presenti. SG-19..24 non sono in questo checkout e non sono stati ricreati qui.

## Confine operativo

Aggiornamento 21/12: binari compilati e deployati sul servizio live (restart 09:06). Nessun job utente modificato; la verifica funzionale end-to-end è il job test su Garlasco.
