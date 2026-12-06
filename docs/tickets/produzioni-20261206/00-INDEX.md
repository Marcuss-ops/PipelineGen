# Produzioni 2026-12-06 — ticket dei problemi incontrati

**Data:** 2026-12-06
**Run:** `ops/jobs/produzioni-20261206/` (payload v19 → v30, `r5` → `r17`)
**Consegna:** cinque video completati con 49/49 render, assemblaggio Master 51
e pubblicazione Drive; il primo video approvato è rimasto invariato.

Ogni problema distinto ha un ticket. I limiti editoriali richiesti sono stati
mantenuti: contesti 15–35 parole, epiloghi 620–675 parole, durata pianificata
38–47 minuti.

## Ticket

| # | Ticket | Priorità | Esito |
|---|---|---|---|
| 01 | [01-gemma-2b-contesto-massimo-35-parole.md](01-gemma-2b-contesto-massimo-35-parole.md) | **P1** | Gemma e4b/e2b produce 51–62 parole su un massimo di 35; tre tentativi identici, poi dead letter. **RESOLVED:** trim deterministico + provenienza per scena. |
| 02 | [02-verbatim-stock-scena-clip-only.md](02-verbatim-stock-scena-clip-only.md) | **P1** | I binding usano `index: 22–27` invece di 44–49 e `segment_id` viene ignorato. **RESOLVED:** resolver per identità, preflight 422, `STOCK_BINDING_LOST`. |
| 03 | [03-stock-pool-preflight-verde-master-fallisce.md](03-stock-pool-preflight-verde-master-fallisce.md) | **P1** | Preflight verde sulla cartella `1QoY…`, ma il Master estrae `stockpool:1MzozAnr…` e `master_asset_bridge` non lo risolve. **PARZIALE:** fail-closed + ricorsione lato Producer; filtro bridge lato Master aperto. |
| 04 | [04-preflight-only-non-esegue-preflight-api.md](04-preflight-only-non-esegue-preflight-api.md) | **P2** | `VELOX_PREFLIGHT_ONLY=1` esce prima di `POST /api/script/preflight`. **RESOLVED:** la modalità esegue il gate API ed esce col verdetto. |

## Sequenza dei fallimenti

| Quando (UTC) | Job | Fase | Causa | Ticket |
|---|---|---|---|---|
| 08:18–08:22 | `job_1796545130315600457_a8f623fb`, `job_1796545337446089416_176a6b25` | `GENERATING_SCENE_TEXT` | contesti 51–62 parole su massimo 35 | 01 |
| 09:10 circa | `job_1796546736192703681_16d41198`, `job_1796546675202160862_8160afc8` | `PUBLISHING_DOCUMENTS` | binding stock su indici 22–27: epilogo senza stock, trattato clip-only | 02 |
| 09:20 circa | `job_1796547742293643777_b258ca69` | `PUBLISHING_DOCUMENTS` | `stockpool:1MzozAnr… asset not found` | 03 |

Lo stesso errore del ticket 02 era già comparso il 2026-12-05
(`job_1796500851563928469_3ed55bef` e altri tre): non è una regressione di
questo run, è un contratto mai chiuso.

## Come si è arrivati alla consegna

1. I payload v20 (e4b) e v21 (e2b) sono morti sul word-budget (ticket 01).
2. Il passaggio a testi forniti dall'operatore in `source_text_verbatim` ha
   sbloccato il testo; gli epiloghi sono rimasti scoperti perché gli indici
   dei binding erano 22–27 invece di 44–49 (ticket 02).
3. Il pool stock per cartella è stato accettato dal preflight e respinto dal
   Master (ticket 03); il `v30` usa sei `asset_id` già indicizzati per ogni
   epilogo, presi dalla stessa cartella Drive e senza crearne di nuovi.
4. I cinque job del `v30` hanno completato 49/49 render, handoff e consegna.

## Note operative (senza ticket)

- **Destinazione Drive incoerente:** un payload aveva `item.id`/`correlation_id`
  a `r6` ma `output.render.drive_subfolder_name` ancora a `r5`; il job è stato
  annullato all'85% per non scrivere nella cartella sbagliata. È un errore dello
  script di generazione dei payload, non un difetto del pipeline; resta il fatto
  che il submit non verifica l'unicità della destinazione.
- **Disco al 98%:** 7,7 GB liberi contro i 7 GB richiesti da
  `VELOX_REQUIRED_STAGING_BYTES`, con il preflight che accetta. È un margine
  operativo, non un difetto emerso in questo run.
- **Provenienza del testo:** i payload consegnati dichiarano `gemma4:e2b`, ma i
  22 contesti sono testi curati dall'operatore passati in verbatim. La richiesta
  di rendere questa provenienza esplicita è nel ticket 01 (punto 3) e nel
  ticket 02 (punto 5).

## Limiti

- Tre ticket su quattro sono chiusi nel repository `refactored/`. Il ticket 03
  resta parziale: la selezione e la risoluzione `stockpool:` avvengono nel
  repository del Master, assente dal workspace. Il Producer ora rifiuta un pool
  che non riesce a verificare e valida anche le sottocartelle.
- La provenienza per scena distingue `generated` da `source_text_verbatim`; il
  trim di un testo generato resta auditabile dal contatore
  `segment_trimmed_to_max` e dal log, non da un terzo valore sulla scena.
- Verifica eseguita: `go build ./...`, test dei pacchetti `capabilities/scripts`
  (incluso `gencore`, `payloadcheck`, `finaljob`), `capabilities/script`,
  `app/wiring/scriptpreflight`, `platform/drive`, `kernel/script`,
  `app/modules/script` e `scripts/tests/submit-and-poll_test.sh`: tutti PASS.
