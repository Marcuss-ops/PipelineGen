# SG-06 — Vincolare lo stock alla sottocartella corretta e al worker

**Stato:** PARZIALE · la regola del pool unico ora viene applicata anche in preflight; commit e deploy da completare

**Priorità:** P0

**Area:** Stock e Drive

**Dipendenze per la chiusura:** [SG-05](05-fonti-episodio.md)

[Indice della serie](00-INDEX.md) · Sessione, righe 18456, 18829, 22902 e 46211 · confronto dei 22 JSON

## Problema e riproduzione

I 19 payload originali del batch e i 3 Boosie hanno lo stesso output.stock_bindings dell’epilogo Garlasco. Entrambi i generatori partono da un JSON Garlasco. Il controllo sul nome della cartella può produrre un avviso. Il costruttore finale rifiuta più cartelle distinte usate come pool. Questi due vincoli sono indipendenti.

## Dove intervenire

- [`build_all_remaining.py`](../../../ops/jobs/batch_20261219/build_all_remaining.py)
- [`handler_preflight_stock.go`](../../../internal/capabilities/script/handler_preflight_stock.go)
- [`final_job_payload.go`](../../../internal/capabilities/scripts/finaljob/final_job_payload.go)
- [`remote_final_job_stock_snapshot.go`](../../../internal/app/modules/script/remote_final_job_stock_snapshot.go)
- [`remote_final_job_prewarm.go`](../../../internal/app/modules/script/remote_final_job_prewarm.go)

Approfondimento sul [pool misto e l’indicizzazione](../postmortem-sessione-20261215/05-onboarding-stock-committer-e-pool-misti.md).

## Soluzione passo per passo

1. Rimuovere dal modello riutilizzabile cartelle, asset, progetto, output, titolo e identificativi dell’episodio precedente. Creare il binding solo dopo avere risolto le fonti dell’episodio corrente.

2. Per lo stock richiesto usare direttamente l’ID della sottocartella Clips già processata. Risolvere link e ID con la stessa funzione del backend. Verificare appartenenza tramite relazioni del catalogo e elenco ammesso, evitando decisioni basate esclusivamente sul nome.

3. Distinguere cartella pool, asset diretto e clip originale. Chiamare FinalJobStockPoolFolder anche in preflight sulla richiesta normalizzata. Accettare riferimenti ripetuti alla stessa cartella e respingere due pool distinti con gli ID dei segmenti coinvolti.

4. Confrontare i candidati realmente selezionabili dal worker con quelli autorizzati. Se la cartella è mista, usare un filtro per ID solo quando il worker lo supporta e lo applica. In caso contrario bloccare la selezione indicando gli intrusi. Evitare copie e nuove sottocartelle automatiche.

5. Usare la stessa selezione per riscaldamento, preparazione e render. Se cambiano elenco o versione, rifare la verifica. Impedire il passaggio automatico da stock richiesto a clip_only o testo animato.

## Prove da aggiungere

- Confrontare in sola lettura il binding dell’epilogo dei 22 originali con quello Garlasco. Usare poi fixture sintetiche prive di ID Drive reali in CI.
- Provare due alias della stessa cartella, due cartelle diverse, cartella estranea dal nome simile, elenco vuoto, cartella mista e asset diretto non ammesso.
- Un cambio di contenuto tra preflight e selezione finale deve invalidare il verdetto precedente.

Comandi di verifica dalla radice di PipelineGen dopo la modifica

```bash
go test ./internal/capabilities/script ./internal/capabilities/scripts/finaljob ./internal/app/modules/script -count=1
```

## Stato dell’implementazione

La preflight costruisce la richiesta normalizzata e applica `FinalJobStockPoolFolder`, la stessa decisione usata dal prewarm e dal costruttore finale. Due pool distinti ora producono un errore nominando entrambi gli ID prima del TTS; più posizioni nella stessa cartella restano valide. Il fix e i test sono inclusi in `271026340`, distribuito con esito `MATCH`; `go test ./internal/capabilities/script -count=1` passa. Restano la verifica di contenuto del pool e il collaudo del worker.

## Criteri di chiusura

- [ ] Nessun progetto eredita stock da un altro.
- [ ] Ogni elemento selezionabile ha provenienza verificabile e il worker riceve al massimo un pool distinto.
- [ ] L’operazione non crea né sposta file Drive e non cambia il formato richiesto.
