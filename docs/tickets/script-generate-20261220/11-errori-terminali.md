# SG-11 — Fermare i job con errori deterministici e mostrare la causa

**Stato:** RISOLTO · `WORD_BUDGET_FAILED` deterministico in `927380f47`, fail-fast tipizzato e propagazione al padre verificati il 22/12

**Priorità:** P0

**Area:** Runner e osservabilità

**Evidenza:** `TestSceneReadyStopsDispatchOnFirstEnqueueFailure`, `TestVoiceoverPhaseFailsParentOnRenderEnqueueError`, `TestSceneReadyWaitReportsDistinctBarriers`; `LOCALIZED_RENDER_ENQUEUE_FAILED` classificato deterministico e senza retry.

**Dipendenze per la chiusura:** nessuna

[Indice della serie](00-INDEX.md) · Sessione, righe 22545–22555, 43801, 45833 e 48177–49035

## Problema e riproduzione

Il job Villa risultava ancora in lavorazione al 70% quando i log riportavano cinque errori di accodamento dell’intro. La sessione è arrivata all’annullamento manuale. In altri casi un errore di budget è stato classificato come VOICEOVER_FAILED/provider. I riepiloghi con attempt 50/3 o 91/3 richiedono di distinguere tentativi, riprese e attese. Non dimostrano da soli altrettanti rendering completi.

Il canarino Villa v18 ha riprodotto un altro caso: `AUDIO_COMPILE` è fallito con `duplicate scene id "finaljob-post-segment-clip-description-001"`, ma il job padre è rimasto `RUNNING` al 70% fino alla cancellazione via API. La proiezione doppia è corretta nel working tree e ha test di regressione; la propagazione terminale ai render già avviati resta aperta in questo ticket.

**Aggiornamento 22/12 — sweep dei job del 21–22/12:** 7 job `script.generate` sono passati a `CANCELLED` mentre il run interno risultava ancora `RUNNING`, con `stage=UNKNOWN_STAGE`, `code=NO_ERROR_CODE` e progresso 70–85%: `job_1797872555141317801_5d36970a`, `job_1797873406963853342_bad9c206`, `job_1797879669561824063_ba0f4d69`, `job_1797882439018818885_f8dabaaa`, `job_1797888130916298472_a7190304`, `job_1797890551411222961_73bba39b`, `job_1797926967692216037_02c70028`. L'ultimo è stato annullato alle 08:55Z del 22/12 dopo aver emesso `render 169/5` (vedi SG-41). Il quadro conferma che la propagazione terminale descritta sopra non è ancora risolta. Le cause deterministiche osservate nello stesso sweep sono state separate nella [wave job-failures 22/12](../job-failures-20261222/00-INDEX.md).

## Dove intervenire

- [`runner_fixed_render.go`](../../../internal/capabilities/scripts/runner_fixed_render.go)
- [`scene_ready_coordinator.go`](../../../internal/capabilities/scripts/scene_ready_coordinator.go)
- [`runner_retry.go`](../../../internal/capabilities/scripts/runner_retry.go)
- [`failure_class.go`](../../../internal/capabilities/scripts/jobs/failure_class.go)
- [`generation_handler.go`](../../../internal/capabilities/scripts/jobs/generation_handler.go)

## Soluzione passo per passo

1. Riprodurre un errore di accodamento immediato con cinque intro, callback concorrenti e una voce ancora attiva. Tracciare il primo errore dal sink OnFailed alle barriere del coordinatore e al record durevole. Misurare quando il padre conosce l’esito.

2. Trasportare la causa tipizzata e il contesto della posizione attraverso gli involucri di errore. Aggiornare deriveErrorCode e classifyRunFailure per distinguere finestra impossibile, budget violato, dipendenza assente, errore remoto transitorio e annullamento.

3. Al primo errore definitivo impedire nuovi invii del tentativo, annullare il lavoro dipendente tramite il contesto e raccogliere le goroutine già partite. Assicurare un solo esito per posizione. Conservare il primo errore utile anche se giungono cancellazioni successive.

4. Persistire esito, fase, codice e messaggio prima di notificare il padre. Mostrare nel polling quante unità sono riuscite, fallite e ancora attive. Rendere distinguibile l’attesa legittima di un figlio da una fase ferma.

5. Contare separatamente esecuzioni effettive, riprese del runner e attese. Applicare il limite di retry ai soli errori recuperabili. Per esiti remoti incerti riconciliare prima il job già inviato.

## Prove da aggiungere

- Simulare cinque errori simultanei, fallimento del primo invio, callback tardiva e annullamento utente. Verificare assenza di attese residue e doppie transizioni terminali.
- Provare 50 attese senza lavoro effettivo e un errore di budget. Nessuno deve apparire come un guasto intermittente del provider.
- Simulare un timeout recuperabile seguito da successo, misurando i tentativi con un orologio finto.

Comandi di verifica dalla radice di PipelineGen dopo la modifica

```bash
go test ./internal/capabilities/scripts/jobs -count=1
go test -race ./internal/capabilities/scripts -run 'SceneReady|FixedMedia|Retry|Failure' -count=1
```

## Aggiornamento 22/12 — chiusura

- L'invio di un'unità localized render è ora un punto di verità unico: gli
  errori dell'adattatore e del coalescer sono avvolti in
  `ErrSceneReadyRenderEnqueueFailed` con codice stabile
  `LOCALIZED_RENDER_ENQUEUE_FAILED`; i guasti di trasporto tipizzati
  `retry.TransientInfrastructureError` mantengono il codice storico
  `LOCALIZED_RENDER_FAILED` e restano retryable.
- `scene_ready_coordinator.go` usa un contesto figlio cancellabile: al primo
  errore definitivo `recordFatal()` ferma `dispatchPendingRenders()`, chiude
  i figli in volo e restituisce la **prima** causa, non un nudo
  `context.Canceled`. Il test concorrente con cinque invii e callback tardive
  verifica che le unità successive non vengano dispatchate.
- `TestVoiceoverPhaseFailsParentOnRenderEnqueueError` completa la catena
  fino al ledger: il run passa a `FAILED` con codice e messaggio della
  prima causa e `NextRetryAt == nil`, senza annullamento manuale.
- Le barriere `scene_ready_wait_tts`, `scene_ready_wait_nlp` e
  `scene_ready_wait_localized_renders` restano distinte e non entrano nel
  contatore errori (`TestSceneReadyWaitReportsDistinctBarriers`).

## Criteri di chiusura

- [x] Un rifiuto deterministico arriva al padre senza intervento manuale né un nuovo tentativo uguale.
- [x] Le attese non consumano il contatore degli errori e il riepilogo è interpretabile.
- [x] Il test concorrente termina entro la scadenza della fixture e passa con il rilevatore di race.
