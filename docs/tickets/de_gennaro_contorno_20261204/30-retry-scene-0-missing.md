# Compilation carte v2d: retry senza la scena 0 dopo il timeout TTS

**Status:** FIXED IN CODE — replay dello snapshot pre-TTS nel coordinator; rerun live pendente
**Priority:** P1
**Area:** Script generation / durable run retry / scene coordinator
**Observed:** 2026-12-04T14:42–14:43Z
**Job:** `job_1796394344080124190_f18524f0`
**Run:** `run_8d6161f2-6768-4348-9ce8-290e5390dbd2`

## Errore

Dopo il timeout TTS della scena `epilogo-finale-06` (ticket 29), il job è stato
rimandato con `PROVIDER_TIMEOUT`. I tentativi successivi dello stesso durable
run sono falliti immediatamente con:

```text
scene ready downstream failed:
stage GENERATING_SCENE_TEXT blocked in operation "scene_ready_wait" for 0s:
scene ready coordinator missing scene 0
```

Il run è arrivato a `run attempt 4/3` e il job è finito in dead letter con
`retry_count: 0`. L’errore finale non contiene più il timeout TTS originale:
il retry ha mascherato la causa root e non ha potuto ritentare la sintesi.

## Causa

Il retry riparte da `scene_ready_wait` senza ricostruire lo stato del
coordinator delle scene; la scena 0 non è presente e il controllo fallisce
subito. Il job consuma i retry senza eseguire una nuova generazione.

## Azione nel job v2e

Il payload v2e avvia un nuovo run mantenendo clip e struttura, così il
checkpoint difettoso del v2d non viene riutilizzato. Questa è una mitigazione
operativa, non la correzione del retry.

## Prossimi passi

- Ricostruire/resetare lo stato del coordinator prima di rientrare in
  `scene_ready_wait` su un retry.
- Conservare l’errore root (`PROVIDER_TIMEOUT`/TTS) nell’errore finale.
- Aggiungere un test di retry dopo un timeout provider che verifichi la
  presenza della scena 0 e il nuovo tentativo TTS.
