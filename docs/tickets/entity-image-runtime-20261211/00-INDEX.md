# Entity-image runtime — 5 ticket aperti l'11/12/2026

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

## Ordine di esecuzione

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

## Cosa è stato eseguito l'11/12

- Fix cache vuota (01), cascata provider (02), filtro catalogo (03), con test.
- Pulizia DB: 3 falsi positivi Belén `retired`, backup 521 MB,
  `integrity_check` ok.
- Payload 05 applicato ai tre `retry26`, validato con `jq`, preflight eseguito:
  0 warning cartella, 21 errori PTS esterni.

## Cosa non è stato fatto (e perché)

- Nessun deploy e nessun restart: serve un owner e una finestra a `/ready`
  0 job; i fix restano `CHIUSO-CODICE`.
- Nessuna migrazione 312: in `stock_only` la lane di scena non è disponibile,
  ma il canary PERSON-only può bastare; la 312 è il piano B.
- Nessun submit/canary: il preflight è bocciato dai clip stock non
  assembly-ready (ticket postmortem 01).
- Nessun re-index ANN delle foto importate: richiede il servizio embedding e
  una finestra operativa.
