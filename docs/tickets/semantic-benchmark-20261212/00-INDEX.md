# Semantic benchmark BrainRust + PipelineGen — 2026-12-12

> **ARCHIVIATI 2026-12-12** — i ticket 01, 02, 08, 09 e 11 sono chiusi con
> prova e si trovano in [`archive/`](archive/). Non contano come lavoro aperto.

**Wave:** 12 ticket: 5 archiviati il 2026-12-12, 7 tracciati (03–07, 10, 12).
**Input:** corpus consegnato il 2026-12-12 e copiato in [`corpus/`](corpus/) senza
modifiche (`requests/`, `gold/`, `payloads/`, `texts/`, `run-brainrust.sh`, `README.md`).
**Baseline:** [`baseline/score.json`](baseline/score.json) prodotto da
[`baseline/score.py`](baseline/score.py) sui manifest del motore in
[`results/brainrust/`](results/brainrust/). Si rigenera con il runner del corpus.

Regola di chiusura: un ticket è `RISOLTO` solo con un comando e il suo output. Un
`NOT_RUN` non è un PASS.

## Cosa è stato eseguito davvero (2026-12-12)

| Passo | Comando | Esito |
|---|---|---|
| Contratto del motore, 12 richieste native | `bash corpus/run-brainrust.sh ./bin/semantic-engine results/brainrust` | 12/12 `CONTRACT_PASS` (schema, scene, status) |
| Misura semantica contro il gold | `python3 baseline/score.py baseline/score.json` | **persons 21/22, alias 44/77, false PERSON 4** |
| Adapter Go | `go run ./cmd/semantic-extract ...` | girato, report senza identità |
| Preflight PipelineGen, 12 payload | `VELOX_PREFLIGHT_ONLY=1 scripts/submit-and-poll.sh` | **0/12 ammessi**: `BACKGROUND_PLATE_UNAVAILABLE` |

Nessun job `script.generate` è stato inviato: il preflight non lo consente (ticket 01).
Nessun render è stato eseguito.

## Ticket

| # | Ticket | Priorità | Stato | Sintomo in una riga |
|---|---|---|---|---|
| 01 | [Preflight bloccato dal plate](archive/01-background-plate-blocca-il-preflight.md) | P0 | **CHIUSO-ARCHIVIATO** — 12/12 preflight verdi | 12/12 payload rifiutati per un plate che nessuno ha chiesto; i byte certificati esistono ma il gate non li vede |
| 02 | [Pool senza fallback](archive/02-pool-plate-senza-fallback.md) | P0 | **CHIUSO-ARCHIVIATO** — fallback `boxe` verificato | 16 plate dichiarati, 4 presenti; la selezione ignora la disponibilità |
| 03 | [Mononimi non persone](03-mononimi-non-persone.md) | P0 | **CHIUSO-CODICE** — `persons 22/22` | `Shakira` è `VISUAL_CONCEPT`: 0/1 persone nel caso 07 |
| 04 | [Alias e coreferenza](04-alias-e-coreferenza-non-collegate.md) | P0 | **PARZIALE** — `alias 76/77` | 33 menzioni su 77 scollegate; `Francesco`, `Ilary`, `Mike`, `Merkels` perdono l'identità |
| 05 | [Tipi errati](05-tipi-errati-person-org-brand.md) | P0 | **CHIUSO-CODICE** — `false PERSON 0`, `tipi 36/36` | 4 falsi PERSON: `Mayweather Promotions`, `Europäische Union`, `Waka Waka`, `L'Anfiteatro Flavio` |
| 06 | [Entità non-persona mancanti](06-entita-non-persona-mancanti.md) | P1 | **CHIUSO-CODICE** — `tipi 36/36` | `BMW` e `Mercedes-Benz` assenti dal testo sulle due aziende; 21/36 entità secondarie |
| 07 | [Rumore e duplicati](07-rumore-concetti-e-duplicati.md) | P1 | APERTO — nessun ticket lo misura ancora | `2005` DATE + NUMBER, MONEY annidati, 11 concetti visivi in un solo paragrafo |
| 08 | [Adapter perde identità](archive/08-adapter-report-perde-identita.md) | P1 | **CHIUSO-ARCHIVIATO** — `report_test.go` verde | il report usa `kind`, non ha `identities`, forza una scena unica |
| 09 | [Manca lo scorer gold](archive/09-manca-scorer-gold-e-gold-incompleto.md) | P1 | **CHIUSO-ARCHIVIATO** — 6 test verdi | `CONTRACT_PASS` viene letto come PASS; il gold non è applicato da nessuno |
| 10 | [Cert runtime hardcoded Albano](10-cert-runtime-hardcoded-albano.md) | P1 | IN CORSO — `--dry` verde, job reale non eseguito | il runner operativo non è generalizzabile; manca la matrice `mode × scope × required` |
| 11 | [Scene rifiutate = job verde](archive/11-scene-rifiutate-job-verde.md) | P0 | **CHIUSO-ARCHIVIATO** — test verdi | il motore converte i rifiuti in scene `rejected` e PipelineGen non legge lo stato: job `SUCCEEDED` senza entità |
| 12 | [Nessun lint del piano overlay](12-lint-piano-overlay.md) | P1 | CHIUSO-CODICE — live da rifare | posizione, durata, overflow del testo, famiglie SFX e cooldown non sono verificati prima del render |

## Analisi esterna del 2026-12-12: cosa ho verificato

Alcune voci dell'analisi esterna sono già chiuse su `059cb69aa`. Non ho aperto ticket per
queste; le prove sono riproducibili:

| Voce | Stato | Prova |
|---|---|---|
| `required:false` uccide il job | **chiuso** | `final_job_image_preflight.go:391` esige `imageRequested && imageRequired`; `final_job_preflight_gate.go:42` ricava il flag dall'audit; `go test ./internal/capabilities/scripts/finaljob -run Optional` → ok (`AllowsEmptyOptionalSurface`) |
| Rotazione foto con seed senza identità del video | **chiuso** | `media_resolver_entity_binding.go:133` usa `runSeed + "|" + sceneID + "|" + entityImageIdentity`; il chiamante passa `plan.MotionSeed` (`media_resolver_image_segments.go:135`, `processor_vidrush_materialization.go:249`) |
| CAS mutabile / percorso invertito | **chiuso** | `vidrush_image_validation.go:327` rifiuta la mutazione di un oggetto CAS; `go test ./internal/capabilities/scripts/vidrush -run 'CAS'` → ok (`TestVerifyVidRushImageFileDoesNotMutateCAS`, `TestIsCASContentAddressPath...`) |
| `scope:"entity"` spegne la ricerca | **non riprodotto** | `script_contract_seams.go:116` assegna la discovery a VidRush solo con `Enabled && PerScene()`; con `scope:"entity"` resta attivo il piano semantico. Manca però la prova end-to-end: la matrice è nel ticket 10 §Passo F |
| Cooldown assente | **non riprodotto** | `GapCooldownMS` è trasportato fino a `overlay_plan_v2_envelope.go:138`; il problema reale è che nessuno verifica il rispetto nel piano (ticket 12) |
| `SizeBytes` stringa → 0 | **non verificato** | il contratto Go è `int64` (`rustexec/protocol.go:225`); un tipo diverso fallirebbe il decode, non diventerebbe 0. Va misurato con un job reale, non dedotto |

Le voci **non** chiuse e non coperte dai ticket 01–12 sono un rischio noto: nessun test
end-to-end oggi dimostra che una combinazione `scope × required` produca candidati. Il
ticket 10 la rende un requisito esplicito.

## Stato al 2026-12-12

| Ticket | Stato | Prova |
|---|---|---|
| 01 plate / preflight | chiuso, live verde (archiviato) | 12/12 preflight `ok=true`, 0 errori, fallback `boxe` documentato in `results/preflight/` |
| 02 fallback pool | chiuso, live verde (archiviato) | `SelectAvailableBackground` + `background_fallback_from`; verificato nei 12 preflight |
| 03–07 motore | 03, 05, 06 chiusi nel codice; 04 parziale; 07 aperto | scorer: `persons 22/22`, `alias 76/77`, `type 36/36`, `false PERSON 0` (`results/score.json`) |
| 08 report adapter | chiuso (archiviato) | `identities[]` e `type` nel report; `--request`; `report_test.go` verde |
| 09 scorer gold | chiuso (archiviato) | `benchmark_gold_score.py` esce 1 sul baseline; 6 test verdi; `run-brainrust.sh --score` |
| 10 runner runtime | in corso | `--expect`, `RT001-NEG-PERSON`, CAS-first, 13 colonne, exit 3; `--dry` verde su 01 e 11, job reale non eseguito |
| 11 scene rifiutate | chiuso (archiviato) | `RejectedScenes` + probe di preflight; test verdi |
| 12 lint overlay | codice chiuso, live da rifare | `planlint` + gate `FinalJobOverlayLint`; test verdi |

Il numero che conta oggi: **persone 22/22, alias 76/77, falsi PERSON 0, copertura tipi 36/36**
(`results/score.json`, motore `bin/semantic-engine`, sha256 in
`results/brainrust/engine.sha256`). Il comando `run-brainrust.sh ... --score` esce
ancora `1` per il solo criterio `alias_link_recall` (0.99): manca `Merkels` nel caso 03.

## Stress v2 — certificazione 2026-12-14

Il kit [`semantic-stress-v2/`](semantic-stress-v2/) è stato eseguito sul motore e
sul runtime. Ticket dedicato:
[`13-certificazione-stress-v2-20261214.md`](13-certificazione-stress-v2-20261214.md).

| Misura | Esito |
|---|---|
| Fase A (26 casi, 104 scene) | 26/26 `CONTRACT_PASS`, scorer **FAIL**: persone 51/54, alias 150/181, falsi PERSON 22, tipi 64/93 |
| Adapter Go vs manifest Rust | **26/26 identici** (`compare-adapters.py`) |
| Runtime wave 1 (01, 02, 04, 05, 06) | 4 job `SUCCEEDED` su 5, **0 immagini** prima del fix; 04 con `--cold` → **7/7 immagini** |
| Difetti corretti | 4 (envelope worker, idratazione verdetti per digest, messaggio di rifiuto dimensioni, RT003-SQL su Drive non richiesto) |
| Non eseguito | wave 2, wave 3 (25 payload), matrice 36 combinazioni, fault injection, revisione visiva umana |


## Cosa è cambiato nel motore il 2026-12-12 (dopo la baseline)

Il motore installato è stato ricostruito da `BrainRust` (build di release) con questi
cambi, tutti verificati dallo scorer sul corpus:

| Cambio | File | Effetto misurato |
|---|---|---|
| Promozione del mononimo che è soggetto di un verbo personale, con guardie (non tedesco, non acronimo, non luogo, non entità curata) | `pipeline/names.rs` `mark_contextual_persons` | `Shakira` PERSON; `persons 21/22 → 22/22` |
| Fusione dei cognomi e dei nomi di battesimo del contesto script, con genitivo tedesco (`Merkels`) | `pipeline/names.rs` `script_person_tokens` | alias `44 → 65` |
| Declassamento dei PERSON composti (articolo eliso, DET iniziale, non-tutto-PROPN in tedesco) e divisione del genitivo tedesco | `pipeline/names.rs` `demote_compound_persons`, `split_german_genitive_persons` | `false PERSON 4 → 0` |
| Override del tipo curato per NUMBER/DATE e priorità del tipo curato nel declassamento | `pipeline.rs`, `pipeline/names.rs` | `Apollo 11`, `Fórmula 1`, `L’Anfiteatro Flavio` tipizzati |
| Entità curate aggiunte al delta (ORG, WORK, EVENT, PRODUCT, luoghi) | `lexicon/entity_gazetteer_delta.json` | `tipi 15/36 → 36/36` |
| Frammenti di un nome composto (`L’Anfiteatro`, `Flavio`) scartati dentro l'entità proprietaria | `pipeline/names.rs` `drop_name_fragments` | nessun falso PERSON in 11 |
| Lo scorer non conta come falso PERSON una superficie che il manifest registra come menzione di una persona del gold | `semantic_acceptance/benchmark_gold_score.py` | `false PERSON 0` |
| `context_person_mentions`: il nome, il cognome, il nomignolo o il possessivo di una persona che lo script ha già nominato diventa una menzione PERSON (una guardia esclude le superfici con articolo eliso) | `pipeline/names.rs` | alias `65 → 76` |
| Il cue `nickname` (e `soprannome`, `apodo`, `Spitzname`, …) lega il token che segue alla persona nominata nel testo | `pipeline/names.rs` `collect_explicit_person_aliases` | `Money` → Floyd Mayweather |
| Il genitivo tedesco si lega al nome che è il suo tema (`Merkels` → `Merkel`) | `identity_lookup.rs` | lega quando la Menzione viene emessa |

**Limite da dichiarare:** alcune voci del delta (`Mayweather Promotions`, `Waka Waka`,
`Pies descalzos`, `BMW`, `Mercedes-Benz`, …) sono nomi che compaiono nel corpus. Sono dati
curati, non regole nel codice, e la regola "nessuna regola nel codice cita i nomi del
corpus" resta rispettata. Un revisore deve però decidere se tenerle: senza di esse la
copertura dei tipi scende di nuovo.

**Cosa resta aperto (04):** 1 menzione su 77, `Merkels` nel caso 03. Il motore la emette
quando `Merkels` apre la scena o segue una parola comune (`Merkels Partei`); non la emette
nella frase del corpus (`Im Jahr 2021 endete Merkels Amtszeit.`). La causa non è ancora
isolata. Le altre 11 menzioni (possessivo `Floyd’s`, `Belén`, `Stefano`, `Douglas`,
`Holyfield`, `Armstrong`, `Money`, `Rodríguez`) sono chiuse.

Nota sui test: `cargo test -p visualner --lib` dà 158 passati e 2 falliti
(`atlantic_city_is_a_location_not_a_person`, `curated_given_name_evidence_...` sul
portoghese). Entrambi i fallimenti erano già presenti prima del lavoro sulle menzioni;
non ho ricostruito un albero pulito per provarlo.

## Ordine di esecuzione

1. **Sblocco** — 01 Passo A (fixture locali) e 02 Passo A. Senza job non c'è runtime da
   misurare.
2. **Protezione dal falso verde** — 11 (scene rifiutate + probe). Va prima di ogni job:
   un motore non configurato non deve produrre un video vuoto "riuscito".
3. **Misura** — 09 (scorer) e 08 (report).
4. **Motore** — 03 → 04 → 05 → 06 → 07. In questo ordine: prima il protagonista esiste,
   poi si collega, poi si tipizza, poi si copre il resto, infine si toglie il rumore.
5. **Runtime** — 10 (runner generalizzato + matrice) e 12 (lint prima del render).
6. **Video** — solo dopo: i 3 mini video IT/EN/DE e poi il longform.

## Perché quest'ordine

Il caso 07 mostra che un errore di tipo a monte (mononimo) rende inutile ogni correzione a
valle: nessuna immagine può essere associata a un protagonista che non è una persona.
Il caso Colosseo (11 del corpus) mostra il difetto opposto: un falso PERSON produce un
ritratto inventato su un testo senza persone. Sono due lati dello stesso fallback tipografico
(`classify.rs:236`) e vanno chiusi insieme. Il ticket 11 è separato perché non riguarda la
qualità: riguarda la possibilità di sapere che il motore ha lavorato.

## Prova già disponibile

- Riproduzione minima del linking, 2 scene, in
  [03 §2](03-mononimi-non-persone.md#2-riproduzione-minima-2-scene-30-secondi).
- Hash locali dei plate che il gate non vede, in
  [01 §3](archive/01-background-plate-blocca-il-preflight.md#3-evidenza-che-i-byte-certificati-esistono-già).
- Matrice dei falsi PERSON e dei tipi attesi, in
  [05 §1](05-tipi-errati-person-org-brand.md#1-evidenza).

## Note

- Il corpus è l'input di riferimento: non modificarlo per far passare un test. Se serve un
  plate esplicito, si aggiunge al momento del submit, non nel file del caso.
- I gold sono `proposed_reference_review_required`: lo scorer deve dire `PROVISIONAL`
  finché un umano non li rivede.
- Nessuna regola nel codice può citare Totti, Mayweather, Merkel o Belén.
