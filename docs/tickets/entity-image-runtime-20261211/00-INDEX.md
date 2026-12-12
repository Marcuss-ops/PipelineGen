# Entity-image runtime — 12 ticket (5 chiusi in codice + 7 nuovi dall'analisi del 2026-12-11)

> **Aggiornato 2026-12-12** — 06, 08 e 09 sono chiusi dai commit
> `207195c7a`, `e61ad3498` e `059cb69aa`; restano aperti 07, 10, 11, 12 e i
> residui di deploy di 01–03/05.

**Data:** 2026-12-11
**Origine:** verifica dei tre video Belén/Stefano (`4f137dfc`, `ec0b693e`,
`6b1bffdb`): 2 immagini in 36 minuti, entrambe manuali, zero immagini trovate
o riusate a runtime.
**Regola di chiusura:** un ticket `CHIUSO` deve avere un comando con output o
uno SHA; un ticket senza prova resta `APERTO`.

## Mappa

| # | Ticket | Priorità | Stato | Cosa sblocca |
|---|---|---|---|---|
| 01 | [detected_entity_count = 0](01-detected-entity-count-zero.md) | P0 | `CHIUSO-CODICE/TEST` (cache vuota) — resta il deploy | diagnosi completa: motore ok, cache vuota servita come hit |
| 02 | [Cascata provider PERSON](02-person-provider-cascade.md) | P0 | `CHIUSO-CODICE/TEST` | Commons + SearXNG quando il pool è thin |
| 03 | [Riuso catalogo `vlm disabled`](03-catalog-reuse-verdict.md) | P0 | `CHIUSO-CODICE/TEST/DATI` — resta il re-index ANN | le foto verificate tornano riusabili; 3 falsi positivi ritirati |
| 04 | [Catalogo PERSON-only e byte](04-catalog-scope-content-identity.md) | P1 | `DECISIONE REGISTRATA` — 312 non eseguita | in `stock_only` contano solo le entity images PERSON |
| 05 | [Payload Belén/Stefano](05-belen-stefano-payload.md) | P0 | `APPLICATO` — preflight bloccato dai PTS stock | payload corretto e validato; il blocco è il ticket postmortem 01 |
| 06 | [`explicit_only` spegne la lane + `images: disabled`](06-explicit-only-spegne-la-lane-e-contraddizione-images.md) | P0 | `CHIUSO` — `207195c7a` | riaccende i ritratti nei 5 payload del 2026-12-11 e rifiuta la contraddizione |
| 07 | [NER non è identità: linking prima del ritratto](07-ner-non-e-identita-linking-prima-del-ritratto.md) | P0 | `APERTO` — design pronto | impedisce `Domenica In portrait` senza blacklist |
| 08 | [Pool entity-image: riuso e scene 4–13](08-pool-entity-image-riuso-rotazione-e-scene-4-13.md) | P0 | `CHIUSO` — `e61ad3498` (ritratti per scena + `runSeed`) | copertura su tutte le 13 scene e zero re-download |
| 09 | [CAS immutabile: branch e path invertito](09-cas-immutabile-branch-e-path-invertito.md) | P0 | `CHIUSO` — `059cb69aa` (CAS immutabile e path sharded) | protegge gli oggetti CAS e chiude il mismatch byte |
| 10 | [Due finalità: ritratto e contestuale](10-due-finalita-ritratto-e-contestuale.md) | P1 | `APERTO` — design pronto | immagini di scena sopra lo stock senza contaminare i ritratti |
| 11 | [Gate: copertura primaria e contatori](11-gate-copertura-e-osservabilita.md) | P0/P1 | `APERTO` — policy pronta | un falso PERSON non uccide il video; trace per scena |
| 12 | [Canary Belén e criteri di chiusura](12-canary-belen-e-criteri-di-chiusura.md) | P0 | `APERTO` — runbook | job ID, metriche, SHA, Drive e revisione visiva |

## Ordine di esecuzione

### Wave 1 (01–05)

1. **01, 02, 03 sono nel working tree** con i test verdi. Costruire e
   distribuire il binario; senza deploy restano `CHIUSO-CODICE`.
2. **03 dati**: i 3 falsi positivi Belén sono già `retired` sul DB media
   locale, con backup. Resta il re-index ANN delle foto importate.
3. **05**: payload applicato e validato. Il preflight si ferma sui 21 errori
   PTS/assembly-ready dei clip stock (ticket postmortem 01): normalizzare e
   re-indicizzare quei clip è il passo che sblocca il canary.
4. **04**: decisione registrata — la lane di scena non è disponibile in
   `stock_only`; si parte con le entity images PERSON e si valuta la 312 solo
   se il canary resta sotto 10 immagini bindate.

### Wave 2 (06–12, analisi del report 2026-12-11)

1. **06** (P0, una funzione): `entityImageSurfaceEnabled` deve tenere accesa
   la lane identità in `explicit_only`. Senza questo, i cinque payload
   `belen_stefano_20261211` non bindano ritratti (il binder esce con
   `entityImagePolicy.Enabled=false`). Nello stesso ticket il payloadcheck
   rifiuta `images=disabled` + `entity_images.enabled`.
2. **07** (P0): il linking decide il tipo prima della query. `Domenica In`
   non produce un ritratto; Belén/Stefano sì; nessuna blacklist.
3. **09** (P0): portare `codex/belen-cas-reverify` su main e correggere
   `isCASContentAddressPath` (layout `<root>/<2>/<2>/<sha>`).
4. **11 minimo** (P0): `Selected=0` con `required=true` fallisce; i contatori
   per scena sono presenti. La copertura primary/secondary completa è P1.
5. **08** (P0 per la copertura): pool run-scoped, target catalogo allineato a
   `max_per_entity`, deduplica che non svuota le scene 4–13.
6. **12** (P0): un solo canary, senza stock concorrenti, con preflight PTS
   verde. Se il preflight è ancora rosso, fermarsi al ticket postmortem 01.
7. **10** (P1): dopo il canary, due finalità tipizzate (ritratto e
   contestuale) e overlay sopra lo stock.

## Verdetti sul report del 2026-12-11

Il report incollato dall'utente contiene 14 punti. Questa è la verifica sul
codice a `63eff86500`, non sul racconto:

| # | Affermazione | Verdetto | Ticket |
|---|---|---|---|
| 1 | `overlay_categories.images=disabled` fa scartare i ritratti | **Parziale**: il codice Go separa le lane, ma `explicit_only` spegne la lane in 13 punti; la categoria disarma l'audit. | 06 |
| 2 | Programmi TV classificati PERSON | **Confermato** in `sceneScopedImageQueriesForTypes`; nessun controllo di linking per i nomi multi-parola. | 07 |
| 3 | Gate troppo rigido/permissivo | **Confermato**: fallisce su ogni missing, passa con `Selected=0`. | 11 |
| 4 | Ritratti non riusati nelle scene successive | **Parziale**: `projectEntityImageBindings` riusa già; manca il pool run-scoped e la discovery può svuotarsi. | 08 |
| 5 | `isCASContentAddressPath` invertito | **Confermato, ma su branch**: `bb7bd4e49` non è su main; il check è invertito rispetto a `cas/store.go:244`. | 09 |
| 6 | Query contestuali sovrascritte | **Confermato**: `base = identity` in `planInternetImageDiscovery`. | 10 |
| 7 | Contesa con job stock | **Da misurare**: nessuna prova nel codice; il canary gira senza stock. | 12 |
| 8 | Normalizzazione immagini ridondante | **Confermato** su main: `VerifyVidRushImageFile` ricodifica in-place. Il branch lo corregge. | 09 |
| 9 | Verifica immagini troppo tardi (70%) | **Confermato**: il gate finale è al freeze; il pre-TTS copre solo `required`. | 11 |
| 10 | 146 candidati non sono 146 immagini | **Confermato**: sono risultati provider; il catalogo è catalog-first ma il target è 4. | 08 |
| 11 | `stock_only` limita la lane contestuale | **Confermato**: `clearStockBoundSceneImages` svuota `SecondaryImages`, ma `SceneImageCandidates` legge anche `Candidates` e può promuovere un ritratto. | 10 |
| 12 | Modifiche solo Producer | **Confermato** per questo incidente; BrainRust serve per il tipo/linking. | 07 |
| 13 | Checklist 24 punti | **Mappata** su 06–12; i punti non verificabili restano `DA MISURARE`. | 06–12 |
| 14 | Definizione di risolto | **Confermato**: serve copertura per scena e revisione visiva, non solo `SUCCEEDED`. | 11, 12 |

## Evidenza condivisa

- I tre payload finali hanno `provider_policy.internet_images="disabled"`,
  `entity_images.scope` assente e `max_per_entity: 1`
  (`ops/jobs/belen_stefano_20261210/*.retry26.generate.json`, verificato con
  `jq` l'11/12).
- `stockBoundEntityImageSearchEnabled` richiede `internet_images` abilitato,
  `entity_images.enabled` e `PerScene()`
  (`internal/capabilities/scripts/vidrush/pipeline.go:208-224`).
- Il runtime VLM-off scrive
  `deterministic identity verification confirmed (vlm disabled)`
  (`vidrush/entity_image_resolver.go:441-450`); il gate kernel accetta la
  frase, il catalogo richiedeva il suffisso `(trusted source)`.
- Le 6 voci manuali di `overlay_images` riusano 2 SHA: il planner le deduplica
  a 2 immagini.
- Misura riportata l'11/12: 382 foto web `vlm disabled`, 121 candidati bloccati
  su byte cambiati, 0 match ANN in Postgres per le foto importate.

## Verifica dei fix già applicati

```bash
cd refactored
go test ./internal/app/modules/script/ -count=1
go test ./internal/capabilities/images/entitycatalog/ -count=1
go test ./internal/capabilities/scripts/vidrush/ -run 'Catalog|EntityImage' -count=1
bash scripts/ci/check-tickets.sh docs/tickets/entity-image-runtime-20261211
```

**Nota (2026-12-11):** il working tree condiviso aveva
`internal/capabilities/cliprender` in rifacimento da un'altra sessione
(`clip_styles/*.json` assente, `strictObjectKeys` fuori scope). Se il primo
comando fallisce con `no matching files found` o `undefined:
strictObjectKeys`, non è un errore di questa wave. La prova dei 7 test PERSON è
stata eseguita su un worktree pulito a HEAD con i soli due file del fix (vedi
[02](02-person-provider-cascade.md), §5.0).

## Cosa è stato eseguito l'11/12 (wave 1)

- Fix cache vuota (01), cascata provider (02), filtro catalogo (03), con test.
- Pulizia DB: 3 falsi positivi Belén `retired`, backup 521 MB,
  `integrity_check` ok.
- Payload 05 applicato ai tre `retry26`, validato con `jq`, preflight eseguito:
  0 warning cartella, 21 errori PTS esterni.

## Cosa è stato verificato l'11/12 (wave 2, solo lettura)

- I cinque payload `belen_stefano_20261211` hanno `images: disabled`,
  `entity_images.enabled: true`, `scope: per_scene`, `max_per_entity: 5`,
  `upload_to_drive: false`, `image_search_mode: explicit_only`.
- `explicit_only` rende `entityImageSurfaceEnabled` falso; la lane identità
  è spenta in 13 call site, incluso il binder.
- `bb7bd4e49` è il tip del branch `codex/belen-cas-reverify`, non un antenato
  di main; il suo `isCASContentAddressPath` è invertito rispetto al layout
  CAS reale.
- `durableEntityImagePoolForSegment` e il riuso nel binder esistono; il
  target del catalogo è 4, sotto `max_per_entity=5`.

## Cosa non è stato fatto (e perché)

- Nessun deploy e nessun restart: serve un owner e una finestra a `/ready`
  0 job; i fix restano `CHIUSO-CODICE`.
- Nessuna migrazione 312: in `stock_only` la lane di scena non è disponibile,
  ma il canary PERSON-only può bastare; la 312 è il piano B.
- Nessun submit/canary: il preflight è bocciato dai clip stock non
  assembly-ready (ticket postmortem 01).
- Nessun re-index ANN delle foto importate: richiede il servizio embedding e
  una finestra operativa.
