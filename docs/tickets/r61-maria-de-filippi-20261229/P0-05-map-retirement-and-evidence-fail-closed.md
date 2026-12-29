# P0-05 — Ritiro persistente delle mappe e grafica solo con prove sufficienti

**Stato:** APERTO  
**Priorità:** P0 — una mappa errata o ripescata dopo la rimozione è un errore editoriale visibile  
**Repository:** `refactored/`, `BrainRust/`, `ChrononPlugin/`, `Chronon3d/`

## Evidenza verificata

- R61 (`run_76b998ae-b865-52a8-972d-d62f7b6a65db`) ha sigillato quattro overlay `map`: `static__lombardia__map__01`, `static__pavia__map__01`, `static__roma__map__01` e `static__roma__map__02`. L'audit li conserva in `planned_overlays` con coordinate, pin e intervallo temporale.
- Dati puntuali da `/var/tmp/pipelinegen/pipelinegen-overlay-status/run_76b998ae-b865-52a8-972d-d62f7b6a65db.json`:

  | ID overlay sigillato | scena | intervallo | coordinate/pin del report |
  |---|---|---:|---|
  | `static__lombardia__map__01` | `scene-01-venezia-1989` | 88.244–96.245 s | Lombardia `45.5703694, 9.7732524`; Italia `42.6384261, 12.674297` |
  | `static__pavia__map__01` | `scene-02-collaborazione` | 189.564–197.565 s | Pavia `10.7748057, 122.5419293`; Iloilo `10.9522168, 122.5799456`; Filippine `12.7503486, 122.7312101` |
  | `static__roma__map__01` | `scene-04-le-nozze` | 300.580–308.581 s | Roma `41.8933203, 12.4829321` |
  | `static__roma__map__02` | `scene-06-una-cronologia` | 500.161–508.162 s | Roma `41.8933203, 12.4829321` |

  Le due istanze Roma sono le due mappe ripetute più plausibili rispetto alla segnalazione dell'utente. Il report però non contiene `asset_id`, `composition_id` né SHA-256 del render: non dimostra che siano proprio i due file rimossi dall'utente. Il ticket deve chiudere questa lacuna di provenienza aggiungendo l'identità immutabile della composizione e del render; non si deve inventare una corrispondenza fra nomi visuali e file rimossi.
- Il payload R61 dichiarava esplicitamente `overlay_categories.maps="enabled"` e `map_presentation.enabled=true`. La pipeline quindi ha ricevuto l'autorizzazione a rigenerare mappe; la rimozione di file o di elementi in una cartella locale non era un divieto persistente nel contratto del job.
- La prova di controllo è R67 (`run_c7318f08-488d-5661-9d25-e0aa476d7485`): il payload ha `overlay_categories.maps="disabled"`, `map_presentation.enabled=false` e il piano sigillato riporta `planned_by_kind.map=0`. Questo dimostra che l'opt-out esplicito funziona nel percorso nuovo; non dimostra il ritiro persistente dei render storici, perché l'audit non registra hash/composition identity e la prova non esercita una cache hit del vecchio render.
- Il contratto di `MapPresentationSpec` risolve una specifica presente con `enabled` omesso a `true` (`internal/kernel/script/detail/map_presentation.go`, `defaultMapPresentation` e `Normalize`). La stessa normalizzazione sceglie modalità `auto`, stile predefinito e animazione `random`.
- Il report R61 documenta mappe non accettabili: Pavia/Iloilo/Filippine e la vista nazionale dell'Italia applicata a Roma. L'audit, però, non espone un verdetto di ritiro editoriale legato all'ID/hash della composizione.

## Causa strutturale, file per file

1. **`internal/kernel/script/detail/map_presentation.go`** — `Enabled` omesso eredita `defaultMapPresentation().Enabled == true`. La distinzione tra «nessuna preferenza» e «l'utente vuole mappe» non è rappresentata: il planner può interpretare l'omissione come consenso.
2. **`internal/capabilities/scripts/overlayplan/overlay_plan_v2_map_items.go`** — `ApplyRequestedMapPresentation` applica composizione e stile a ogni item mappa già presente; il contratto `require` controlla capacità obbligatorie, ma non è un consenso esplicito a creare mappe. Va verificata anche la fase che materializza `MapCandidate` prima di questo passaggio.
3. **`internal/capabilities/overlays/map_presets.go` e `map_composition.go`** — sono la registry e il gate dei trattamenti cartografici. Una composizione che non è più approvata deve essere rifiutata qui, prima che il renderer riceva il piano; rimuoverne un file o un alias dalla cartella non ritira un ID dalla registry.
4. **`internal/capabilities/scripts/renderqueue/render_queue_map.go`, `render_queue_map_composition.go` e `render_queue_map_cache.go`** — questo confine materializza e riusa i render. Il cache dinamico verifica chiave, manifest, dimensione e SHA-256, ma la cache integrity non equivale a un'approvazione editoriale: serve validare lo stato di ritiro e l'epoch della policy prima di un hit.
5. **`ChrononPlugin/plugins/maps/src/editorial_map_pack_geo.cpp` e il registry di composizioni di Chronon** — qui si deve propagare il rifiuto senza sostituire una composizione ritirata con il primo trattamento compatibile. Se non rimane un trattamento approvato e fondato, il risultato corretto è nessuna mappa.
6. **`internal/capabilities/scripts/editorialgate/editorial_gate.go`** — l'attuale gate non certifica che una mappa sia esplicitamente autorizzata, non ritirata e sostenuta da coordinate/provenance coerenti. Deve consumare il verdict della policy e fallire o sopprimere l'overlay con una ragione stabile.

## Modifica richiesta

### 1. Rendere l'intento esplicito e monotono

Nel contratto V3 distinguere `unspecified`, `enabled` e `disabled`. Per nuovi job `unspecified` deve significare **disabled**. `overlay_categories.maps=disabled` deve prevalere su qualsiasi richiesta generata a valle; `map_presentation.enabled=true` senza categoria maps abilitata deve essere un errore di contratto, non un permesso implicito. Un vecchio payload che omette entrambi i campi non deve riattivare mappe.

### 2. Persistire il ritiro degli asset e delle composizioni

Aggiungere una registry/tombstone canonica per i trattamenti ritirati, con `canonical_id`, `content_sha256` quando applicabile, motivazione, data, ticket e stato. Estrarre dai manifest/cache e dal render revisionato i due ID delle mappe legacy che l'utente ha rimosso e registrarli esattamente. R61 fornisce gli ID delle istanze; `static__roma__map__01/02` sono le due mappe duplicate candidate, ma mancano l'ID della composizione e i digest del render. Prima di dichiarare che corrispondono ai file rimossi, il sistema deve esportare il manifest di provenienza o riprodurre la relazione con evidenza. Non usare nomi visuali o solo path come identità. Il resolver deve escludere tombstone prima della selezione; il planner non deve rimpiazzarli silenziosamente con un alias o una copia cache.

- Per immagini/basemap statiche: il resolver assets deve consultare lo stato canonico `retired/blocked`, compreso il digest.
- Per composizioni native: la registry Go e quella Chronon devono condividere la stessa allowlist/versione; una composizione ritirata non può essere selezionata da `random`, `auto`, fallback o alias legacy.
- Incrementare l'epoch del dynamic-map cache e invalidare i manifest derivati dalla policy precedente. Non cancellare cache solo per path: verificare chiave, digest e policy identity.

### 3. Introdurre un unico verdetto di evidenza cartografica

Prima della materializzazione richiedere, per ogni pin, label normalizzata, coordinate finite, scope amministrativo, country code, provenienza e confidenza minima configurata. Se un pin manca, ha omonimia non risolta o contraddice paese/regione della scena, emettere `MAP_EVIDENCE_INSUFFICIENT` con pin e causa. Non scegliere un'altra mappa per riempire il buco; sopprimere soltanto quell'overlay e lasciare la scena senza cartografia. La policy deve distinguere pin città, regione e paese, e impedire che un pin urbano autorizzi una mappa nazionale (collegamento a P0-02).

### 4. Conservare l'esito nell'audit

Per ogni candidato cartografico scrivere `requested`, `evidence_verdict`, `composition_id`, `asset_id`, `content_sha256`, `policy_version`, `cache_hit`, `suppression_reason` e la scena. Il gate deve verificare l'assenza degli ID tombstoned nel piano sigillato e nei segmenti renderizzati.

## Test fail-before / pass-after richiesti

1. `internal/kernel/script/detail/map_presentation_test.go`: specifica con `enabled` omesso non abilita mappe; `enabled:true` le abilita solo con categoria maps esplicitamente enabled; il vecchio comportamento deve fallire prima della modifica.
2. `internal/capabilities/scripts/overlayplan/overlay_plan_v2_map_items_test.go`: categoria maps disabled sopprime map items prodotti da semantic plan, gap repair o fallback; nessun item `map` sopravvive al seal.
3. `internal/capabilities/overlays/map_presets_test.go` / `map_composition_test.go`: ID legacy tombstoned rifiutato in modalità manual, auto e random; non viene sostituito con un preset simile.
4. `internal/capabilities/scripts/renderqueue/render_queue_map_cache_test.go`: cache valida per SHA ma creata con policy epoch precedente è miss; una tombstone rende non servibile il render cache.
5. `internal/capabilities/scripts/editorialgate/editorial_gate_test.go`: piano con mappa tombstoned o senza evidence verdict fallisce con `retired_map_asset` / `map_evidence_missing`; piano senza mappe è valido quando il contratto dice disabled.
6. Test di integrazione PipelineGen→Chronon: dati insufficienti producono zero mappe e un report `MAP_EVIDENCE_INSUFFICIENT`, senza fallback nazionale o recupero dal catalogo legacy.

## Criteri di chiusura

- Il ticket registra gli ID e SHA-256 delle due mappe legacy rimosse dall'utente e la relativa tombstone persistente.
- Il canary R67 con mappe disabilitate ha `planned_by_kind.map=0`; dopo l'implementazione della tombstone, una prova aggiuntiva deve dimostrare zero mappe nei render e zero cache hit per gli ID ritirati.
- Con coordinate ambigue non compare una mappa e il report registra la ragione; una mappa approvata viene usata solo quando l'utente l'ha richiesta esplicitamente e l'evidenza è completa.
- `SUCCEEDED` non è possibile se il piano contiene un ID ritirato, una mappa non autorizzata o una sostituzione automatica non dichiarata.
