# r15 long EN: dynamic map render supera il timeout di cinque minuti

**Stato:** OPEN
**Priorità:** P0
**Rilevato:** 2026-11-30, certificazione long EN in policy `strict`

## Evidenza

- Job PipelineGen: `job_1796030082575769727_e67daa1f` (`r15-long-en`).
- Run: `run_1796030082800775334_66c16d390416`.
- Esito: `FAILED`, stage `COMPILING_AUDIO`, codice `PROVIDER_TIMEOUT`.
- Item: `static__new-york__map__01`.
- Renderer: `maps_dynamic_map_render`, processo `553933`, 1920×1080.
- Il renderer ha inviato heartbeat fino a `elapsed=5m0s`; PipelineGen ha terminato il processo al timeout. Nessun gate editoriale finale e nessuna pubblicazione Drive.

Messaggio terminale:

```text
dynamic map renderer timed out after 5m0s (pid=553933): context deadline exceeded
```

## Risultato richiesto

- Riprodurre e misurare il render dell'item `static__new-york__map__01` con il payload r15.
- Ridurre il lavoro per frame o la complessità della mappa, oppure correggere il limite se il tempo osservato è compatibile con il contratto.
- Tenere un timeout esplicito e bounded; non lasciare il processo senza heartbeat o senza un limite operativo.
- Ottenere un render mappa riuscito e completare long EN con gate strict 7/7 e Drive `published`.

## Impatto

La certificazione r15 non raggiunge il gate editoriale, il controllo live Indiana/Nevada o Drive. Il rollout delle varianti resta fermo finché un retry long EN non supera questo blocco.

## Avanzamento fix — 2026-11-30

- `draw_area_glow` ora rasterizza e sfoca l'alone su un buffer ridotto adattivo;
  il sigma del kernel resta bounded mentre cerchio interno e label restano HD.
- Aggiunto un test di render 1920×1080 con radius 1920 px e limite di 2 s.
- Build `maps_dynamic_map_render` e `maps_map_plate_render_test` riuscita;
  `map_plate_render_test` passa, incluso il caso HD.
- Ticket ancora aperto fino al deploy pulito del renderer e al render long EN
  riuscito con gate strict e Drive `published`.
- Installazione live completata il 2026-11-30: `/usr/local/bin/maps_dynamic_map_render`, SHA-256 `34dcac7601220cfeb667dd69e1246c6c9c7a1a30b950aa493a8f275333220882`.
