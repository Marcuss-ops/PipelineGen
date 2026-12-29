# P0-06 — Il semantic plan riconosce le persone ma VidRush non le lega al catalogo

**Priorità:** P0 — il render finale fallisce il gate immagini.  
**Stato:** fix di binding e preservazione deployato; R75 deve dimostrare il piano completo.  
**Repo:** `refactored/`.

## Evidenza runtime

R73 (`job_1798574453851097855_e06f2dfc`, piano `run_01cc0d9d-12b7-5819-9915-a3777a4e5cd3`) è stato inviato con mappe disabilitate, `cache_only`, estrazione `entities + persons`, e senza pin immagine generici. Preflight valido; il job è arrivato alla compilazione del piano e si è fermato correttamente prima del render/pubblicazione:

```text
editorial quality gate failed
category_population: images
distinct_entity_image_digests: unique entity image SHA-256 digests=0
```

Nel report del piano:

- `plan.image_items=0`, `plan.entity_image_items=0`;
- le annotazioni di tutte e 10 le scene non contengono `PERSON` né `special_names`;
- il semantic plan globale contiene invece `person_01 = Maria De Filippi` e `person_20 = Maurizio Costanzo`, con unità `entity_search` / `entity_card` e riferimenti ai loro scene ID;
- `Fascino PGT` compare erroneamente come `person_66` in quel piano, benché la frase la definisca «la società legata ai programmi»;
- `finishSceneTextPhase` salta il semantic search batch perché `vidRushEntityImageOwnsDiscovery` è vero. Le unità di Maria e Costanzo restano quindi `pending`/`reuse` senza `ResolvedImage`;
- il catalogo locale contiene materiale già accettato per `person:maria-de-filippi` e `person:maurizio-costanzo`; dunque manca il raccordo identità → scena annotata → immagine durevole, non la disponibilità di immagini.

## Causa nel codice

1. `internal/capabilities/scripts/runner_phase_script.go`, `finishSceneTextPhase`: la regola di ownership evita correttamente una seconda ricerca, ma non prevede un passaggio di sola lettura sul catalogo dopo che il semantic plan è stato calcolato.
2. `internal/capabilities/scripts/runner_phase_script.go`, `applySceneEditorialEnrichment`: il piano semantico viene prodotto dopo la fase incrementale VidRush; le persone non rilevate dal NER non sono state presenti nel fan-out iniziale.
3. `internal/capabilities/scripts/vidrush/media_resolver_entity_binding.go`: `projectEntityImageBindingsForRun` lega immagini solo alle annotazioni entity già presenti. Non riceve le identità pianificate in `SemanticProductionPlan`.
4. `internal/capabilities/scripts/vidrush/entity_image_catalog.go`: il catalogo sa già caricare righe accettate, verificare lo stato di materializzazione e proiettarle in candidati content-addressed; quel percorso è però avviato solo per persone già annotate.
5. `internal/capabilities/scripts/overlayplan/semantic_plan_binding.go`: il fallback precedente richiedeva un `ResolvedImage` e uno span `SpecialNames`; R73 non soddisfa nessuno dei due prerequisiti. Perciò quel fix da solo non può riparare questo caso.

6. Dopo il primo fix, R74 ha dimostrato un secondo punto di perdita: il binder catalog-only è stato invocato e ha legato 3 immagini, ma `applyVidRushPrepareProjections` in `internal/capabilities/scripts/runner_overlay_prepare.go` sostituiva le annotazioni del risultato con quelle ricostruite dal ramo prepare. Le nuove annotazioni non contenevano Maria/Costanzo, quindi le tre immagini sparivano prima della compilazione: nel log di R74 i segmenti arrivano al planner con `ready=0` e il bundle sigillato ha `assets=0`.

## Correzione strutturale preparata

### `internal/capabilities/scripts/runner_phase_script.go`

Prima di compilare overlay, dopo la costruzione del semantic plan, invocare sul materializer un’interfaccia opzionale `BindSemanticPersonImages`. È una riconciliazione catalog-only: non lancia provider search e non chiama un VLM.

### `internal/capabilities/scripts/vidrush/processor_semantic_catalog_bindings.go`

Il nuovo binder:

1. accetta solo identità semantiche `PERSON` ammesse per media;
2. richiede una unità `entity_search`/`entity_card` con un solo ID persona;
3. richiede la superficie completa in una scena referenziata, con confini di parola e span calcolati sul testo originale;
4. carica esclusivamente candidati del catalogo che sono già materializzati, hanno SHA-256 e percorso locale o Drive;
5. aggiunge/aggiorna l’annotazione `PERSON` della scena con quell’asset content-addressed;
6. esclude un’identità quando il nome è un’apposizione societaria esplicita, come «Fascino PGT, la società…»;
7. ordina gli occurrence key per rendere stabile la scelta tra scene.

L’assenza di asset resta un esito vuoto: non crea un’immagine sintetica e non abbassa il gate.

### `internal/capabilities/scripts/vidrush/entity_image_catalog.go`

Prima di riusare qualsiasi riga di catalogo, escludere i domini stock commerciali con anteprime comunemente watermarkate. La protezione deve valere anche sul replay cache/catalog, non solo sul nuovo risultato provider.

### `internal/capabilities/scripts/vidrush/entity_image_filter.go`

Il controllo di dominio viene condiviso con il gate persona, insieme ai segnali watermark già presenti. R73 aveva lasciato eleggibile la riga Alamy `candidate_id=3511`, SHA `dc363da01011090a53ed80ab9e64b3f9d520a4d9ec4a9b76931221a93ca2f3ef`, perché il vecchio verdetto era «deterministic identity verification confirmed (vlm disabled)».

### `internal/capabilities/scripts/runner_overlay_prepare.go`

`applyVidRushPrepareProjections` ora chiama `preserveVerifiedEntityImageBindings` prima di sostituire le annotazioni. La fusione conserva un binding soltanto quando `status=bound`, SHA-256 valida e `asset_id` presenti; unisce prima per `canonical_entity_id`, poi per nome canonico o superficie normalizzata. Le annotazioni/persona bound non presenti nel risultato ricostruito vengono riaggiunte. Le entità senza asset verificato non vengono promosse.

### `internal/capabilities/scripts/runner_phrase_entity_toggle_test.go`

`TestApplyPrepareProjectionsPreservesVerifiedSemanticPersonBinding` riproduce la sostituzione osservata in R74 e richiede che Maria resti nel risultato insieme alle annotazioni GPE appena proiettate, con identico asset ID e SHA.

## Verifica

- Aggiunto test per Maria/Costanzo: identità esatta → binding da catalogo con SHA verificato.
- Aggiunto caso Fascino PGT in apposizione «la società»: non viene promosso a persona.
- Aggiunto test Alamy: il catalogo/provider candidate viene rifiutato.
- Verifica locale eseguita: test mirati VidRush passati; compilazione del package `scripts` passata senza eseguire test del package.
- Test mirato della preservazione passato; build, vet e gate pre-commit del package `scripts` passati. Commit `24cb3dd02` deployato come build runtime.
- R74 (`run_f6cd24aa-c3e2-5936-97fe-5d45ab5ac81d`): binder logga `bindings=3`, ma il sealed bundle ha `assets=0`; la causa è la sostituzione nel prepare projection descritta sopra.
- R75 usa una storia nuova di 8 scene, mappe disabilitate e replay cache/catalog senza provider image search. Il preflight aspetta il deploy del commit; il deploy è in drain perché il servizio ha trovato job clip RUNNING. Ticket aperto finché il piano sigillato mostra almeno due SHA persona distinti, zero Alamy e nessun binding per Fascino PGT.
