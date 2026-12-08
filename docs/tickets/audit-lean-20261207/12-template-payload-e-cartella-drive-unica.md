# 12 — Payload copiati a mano (v1…v31) e cartelle Drive non uniche

**Data:** 2026-12-07
**Priorità:** P2 (errore umano già avvenuto: r6 nella cartella di r5)
**Area:** `refactored/ops/jobs/`, preflight, consegna Drive
**Impatto:** 2.642 JSON / 1,4 GB in 143 directory; 31 versioni per 5 video;
un run ha scritto nella cartella di un altro all'85%.
**Stato:** PARZIALE (2026-12-07) — l'unicità della sottocartella Drive è al preflight: claim di un job **in corso** → 422, claim di un job **terminale** → warning che nomina il job (i 5/5 payload v30 reali passano, prima erano tutti rifiutati). **Template + generatore + nome per SHA-256 sono fatti** (`fda7134ac`: `ops/jobs/_templates/payload.template.json` + `velox payload render`, test verde); resta l'adozione dei 31 payload esistenti. Il gate è su `origin/main` (`622e0a873`), la regola e il fix del ledger in `d8bc9476f`/`5387378fd`.
**Piano:** [PIANO-COMPLETAMENTO.md](PIANO-COMPLETAMENTO.md) — come risolverlo e come completarlo.
**Evidenza:** `go test -count=1 ./internal/capabilities/script ./internal/platform/sqlite/jobs ./internal/app/wiring/scriptpreflight` verde; test `TestScriptPreflightRejectsAReusedDriveSubfolder`, `TestScriptPreflightRejectsDuplicateFoldersInsideOnePayload`, `TestClaimedDriveSubfolderFindsThePreviousJob`, `TestClaimedDriveSubfolderEscapesLikeMetacharacters`.

## Sintomo

`refactored/ops/jobs/produzioni-20261206/` contiene `v19` → `v31` per cinque
video, copie quasi identiche da 30–50 KB modificate a mano. La serie
Al Bano/Romina ha `r1` → `r17b`. Il caso r6 ha usato un
`drive_subfolder_name` già usato da r5 e ha iniziato a scrivere nella stessa
cartella, con r5 cancellato all'85%.

`delivery_visibility.go` espone `drive_subfolder_name` nella vista di coda,
ma **non esiste un controllo di unicità** prima della consegna.

## Causa

Non c'è un template parametrico: il payload è il documento di lavoro, quindi
ogni modifica è una copia. Non c'è un preflight che verifichi che la
sottocartella Drive sia nuova per quel job, né che non contenga già un MP4
finale di un altro job.

## Fix

1. **Template + parametri**: un `payload.template.json` con segnaposto
   (`video_id`, `title`, `texts[]`, `clips[]`, `voice`, `drive_folder`).
   Un generatore (script o comando `velox payload render`) produce il payload
   finale; niente più copie `vN`.
2. **Preflight cartella**:
   - rifiutare `drive_subfolder_name` duplicato sotto lo stesso parent;
   - rifiutare se la cartella contiene già un artefatto finale di un altro
     `job_id`;
   - includere il `job_id`/run nella cartella o nel nome file per
     costruzione.
3. **`payloadlint`**: regole per campi obbligatori, versione, coerenza
   durata/parole (già presente in parte), e divieto di `vN` manuale.
4. **Archivio**: i payload generati sono content-addressed (SHA nel nome),
   non versionati a mano; `ops/jobs` conserva solo il payload effettivamente
   inviato.

## Implementato il 2026-12-07: unicità della sottocartella al preflight

Il caso r6 nella cartella di r5 ora si ferma **prima** del submit. Il preflight
legge il ledger locale delle consegne (i `job_results.result_payload`, dove un
run registra la cartella in cui ha scritto) e rifiuta con 422:

```
items[0]: drive_subfolder_name "de-gennaro-r5" è già stato usato dal job job_r5
(SUCCEEDED, 2026-12-04T10:00:00Z); il renderer riusa la cartella esistente,
quindi questo run scriverebbe sopra una consegna precedente — scegli un nome
nuovo (o includi l'id del job nel nome)
```

Tre verdicti, tutti distinti:

| Caso | Verdetto |
|---|---|
| nome già usato da un altro job | **errore** (422): la collisione è provata |
| stesso nome su due item dello stesso payload | **errore** (422): scriverebbero nella stessa cartella |
| ledger non collegato, o lettura fallita | **warning**: l'unicità non è dimostrata, mai dichiarata passata |

Dettagli che contano:

- nessuna lettura di Drive: il ledger è locale, quindi il preflight resta una
  query sola e non dipende dalla rete del Master;
- la finestra del ledger è quella della retention `job_results` (ticket 10): una
  cartella rivendicata più vecchia della finestra non è visibile, e questo è
  scritto nel codice perchè nessuno lo legga come garanzia totale;
- `_` e `%` nel nome sono escapati nella `LIKE`, altrimenti
  `de-gennaro-r6_copy` rivendicherebbe `de-gennaro-r6Xcopy`;
- la voce "unicità della sottocartella Drive: ticket 12" è stata rimossa dai
  controlli `deferred` di `final_job`, perché ora è un controllo reale.

File: porta e collector in `internal/capabilities/script/handler_preflight.go`,
lettore in `internal/platform/sqlite/jobs/drive_subfolder_claim.go`, adattatore
in `internal/app/wiring/scriptpreflight/drive_folder_gate.go`, wiring in
`internal/app/wiring/wire_script.go`.

## Verifica reale del gate (2026-12-07): 5/5 v30 rifiutati

Verificato **sul Producer live** (`POST /api/script/preflight`, build
`7bcf421c7`, `git_dirty=false`, avviato 11:31:20Z) e, in modo ripetibile, con il
ledger vero in sola lettura (`handler_preflight_real_ledger_test.go`).
I cinque payload `contorno-inchiesta-2026`, `gratteri-saviano-potere`,
`gratteri-saviano-racconto-mafie`, `riina-jr-antimafia-potere`,
`riina-jr-memoria-familiare` (`.v30-remy-it-20261206`) rispondono tutti
**HTTP 422** con `ok:false` e un solo errore, sempre quello della cartella.

**Esito: 5/5 rifiutati.** Ogni nome di cartella è già attribuito a un job
**SUCCEEDED** dello stesso progetto, dalla stessa giornata:

| Payload | Cartella dichiarata | Job precedente | Stato |
|---|---|---|---|
| contorno-inchiesta-2026 | `…-20261206-remy-it-r17` | `job_1796551367689501171_b283b420` | SUCCEEDED 10:02:47Z |
| gratteri-saviano-potere | `…-20261206-remy-it-r17` | `job_1796551421974188033_bd22ecc9` | SUCCEEDED 10:03:41Z |
| gratteri-saviano-racconto-mafie | `…-20261206-remy-it-r17` | `job_1796551421982097826_6cd56637` | SUCCEEDED 10:03:41Z |
| riina-jr-antimafia-potere | `…-20261206-remy-it-r17` | `job_1796548182925858369_4dd6afa5` | SUCCEEDED 09:09:42Z |
| riina-jr-memoria-familiare | `…-20261206-remy-it-r17` | `job_1796551421966115826_012a213c` | SUCCEEDED 10:03:41Z |

Controprova live: lo stesso payload v30 con un nome libero
(`…-replay-20261207`) risponde **HTTP 200, `ok:true`, zero errori**. Il gate
quindi funziona come scritto e il resto del preflight è pulito; il problema era
la regola, non l'implementazione.

**Dopo la regola (2026-12-07):** gli stessi cinque payload passano — nessun
errore sulla cartella — e ognuno riporta un **warning** che nomina il job
precedente (`… è già stato usato dal job job_… (SUCCEEDED, …); questo run
sovrascriverà una consegna già chiusa`). Verificato con
`TestPreflightRealV30PayloadsPassTheDeliveryFolderGate` sui payload e sul ledger
veri; il caso "cartella libera" resta silenzioso
(`TestPreflightRealFreeFolderPassesQuietly`).

Stesso esito sui payload Al Bano/Romina: il file r12 (cartella
`albano-romina-20261206`) risponde 422 nominando `job_1796584946542547978_b89578bf`
(il run r17b andato a buon fine).

**Perché è un falso positivo.** Il nome contiene la versione del run (`r17`), non
un contatore unico, quindi ogni iterazione successiva di un progetto già
consegnato viene bloccata per sempre dalla prima che è andata a buon fine. La
lesione che questo gate deve evitare è la **sovrascrittura concorrente** (r6 che
scriveva nella cartella di r5 mentre r5 era all'85%): quella si riconosce dal
job *non terminale*, non dal fatto che il nome esista. Con la regola attuale
l'operatore deve rinominare la cartella a ogni nuovo tentativo.

**Regola applicata il 2026-12-07** (decisione di prodotto, non tecnica):
claim con job non terminale (`SCHEDULED`, `QUEUED`, `LEASED`, `RUNNING`,
`WAITING_CHILDREN`, `FINALIZING`, `RETRY_WAIT`, `INDEX_PENDING`, o stato
sconosciuto) → **errore 422** (collisione in corso); claim con job terminale
(`SUCCEEDED`, `PARTIALLY_SUCCEEDED`, `FAILED`, `CANCELLED`) → **warning** che
nomina il job e lascia passare, perché sovrascrivere una consegna già chiusa è
una scelta dell'operatore. Lo stato sconosciuto resta fail-closed: il gate non
può dimostrare che l'altro scrittore ha finito.

I test che pinnano la decisione sono
`TestScriptPreflightRejectsAnInFlightDriveSubfolderClaim`,
`TestScriptPreflightWarnsOnATerminalDriveSubfolderClaim`,
`TestScriptPreflightTreatsAnUnknownClaimStatusAsInFlight` e, sul ledger vero,
`TestPreflightRealV30PayloadsPassTheDeliveryFolderGate` (5/5 con warning, nessun
errore di cartella) più `TestPreflightRealFreeFolderPassesQuietly`.

**Il pezzo che mancava: il ledger non vedeva il job in corso.**
`ClaimedDriveSubfolder` leggeva solo `job_results`, che esiste a render finito.
Il caso r5/r6 — r6 che scrive nella cartella di r5 mentre r5 è all'85% — è
esattamente un job **senza** riga in `job_results`: con la query originale il
ramo "non terminale" non si sarebbe mai attivato e la regola sarebbe stata
decorativa. Il payload è invece scritto in `job_payloads` **al submit**, quindi
lo store cerca prima lì (job non terminale) e solo dopo ricade su `job_results`,
che resta l'unica fonte per un job terminale il cui payload la retention ha già
potato. Le due liste di stato sono legate: lo store usa il **complemento dei
quattro stati terminali**, esattamente come il predicato del preflight. Test:
`TestClaimedDriveSubfolderSeesTheRunningJob`,
`TestClaimedDriveSubfolderPrefersTheRunningJob`,
`TestClaimedDriveSubfolderFallsBackToTheDeliveredResult`.

**Nota secondaria, corretta il 2026-12-07.** `Preflight()` rispondeva 200 quando
il report aveva `errors[]` **e** `unverified=true` (reader non cablati): un
client che guardava lo status vedeva verde. Ora un errore hard è **422** a
prescindere da `unverified`, che continua a spiegare i controlli mancanti. Allineati
i tre test che codificavano il vecchio contratto (`TestScriptPreflightUnwiredCatalogIsNotGreen`,
`TestScriptPreflightStockWithoutRegistryIsUnverified`,
`TestScriptPreflightReportsNamedTargetsAsUnverifiedWithoutACatalog`).

**Seconda nota, replay.** Il payload del run r17b salvato in `job_payloads` non
si può ri-preflightare: risponde **HTTP 400** `items[0].output.audio: is
V2-only: use the item-level "audio" block`. È un limite di replay dei payload
storici, indipendente dal gate, e va tenuto presente per qualsiasi verifica
futura fatta ricaricando un payload dal ledger invece che dal file in
`ops/jobs/`.

## Cosa manca

**Il template e il generatore esistono** (`fda7134ac`):
`ops/jobs/_templates/payload.template.json` (segnaposto `text/template`, valori JSON
con `{{json .x}}`) e `velox payload render --template … --overrides …`, che rende
il payload, lo valida con lo **stesso** decoder stretto e lo stesso gate
semantico di `POST /api/script/generate`, e nomina il file con il prefisso
SHA-256 invece di un `vN` scritto a mano (`cmd/velox/payload_render.go`, test in
`cmd/velox/payload_render_test.go`, verde).

Resta **l'adozione**: i 31 payload fatti a mano in `ops/jobs/` vanno rigenerati
dal template (uno per volta, confrontando il diff), e `payloadlint` deve
rifiutare un `vN` manuale. Finché le due strade convivono, la copia a mano resta
possibile — che è la causa del r6/r5.

**Adozione osservata il 2026-12-08:** `ops/jobs/generated/` contiene 48 payload
con il prefisso SHA-256 nel nome (la forma del generatore), quindi le run nuove
passano già dal template; i 112 file con `vN` restano record storici.

**Perché l'adozione non è chiusa in questo giro:** i 31 payload sono record
storici di run già eseguite e in parte riusati come replay (r12–r16).
Rigenerarli dal template cambierebbe i byte della prova, non il comporta-
mento del gate: il criterio che conta (nessun `vN` nuovo scritto a mano) si
chiude con il rifiuto di `payloadlint`, che è una modifica al linter e va
decisa insieme all'adozione, non prima.

## Criteri di accettazione

- [ ] Un video = un payload generato da template, con SHA.
- [x] Tentativo di riusare una cartella Drive esistente → rifiuto al preflight
  con messaggio che nomina il job precedente (verificato su 5/5 payload v30
  reali; vedi «Verifica reale del gate» e il falso positivo che ne deriva).
- [x] Decidere la regola claim-in-corso (errore) vs claim-terminale (warning).
  **Decisa il 2026-12-07:** claim di un job **non terminale** → 422 (il run r6
  che scriveva nella cartella di r5 è esattamente questo caso); claim di un job
  nei quattro stati terminali → warning che nomina il job precedente, perché
  una cartella già consegnata non impedisce un nuovo video ma va dichiarata.
  Lo store legge prima `job_payloads` (claim al submit) e ricade su
  `job_results` per i job terminali, cioè il complemento esatto dei quattro
  stati terminali usato dal predicato del preflight
  (`internal/platform/sqlite/jobs/drive_subfolder_claim.go`,
  `internal/app/wiring/scriptpreflight/drive_folder_gate.go`). Test:
  `TestClaimedDriveSubfolderSeesTheRunningJob`,
  `TestClaimedDriveSubfolderPrefersTheRunningJob`,
  `TestClaimedDriveSubfolderFallsBackToTheDeliveredResult`,
  `TestPreflightRealV30PayloadsPassTheDeliveryFolderGate` (5/5 v30 con
  warning, nessun falso rosso). Commit `622e0a873` (gate) e `d8bc9476f`/
  `5387378fd` (ledger).
- [ ] Crescita di `ops/jobs` limitata ai payload inviati.

## Verifica

- Generare due payload con lo stesso `drive_subfolder_name` e verificare il
  rifiuto.
- Confrontare il numero di file in `ops/jobs` prima/dopo una settimana di
  lavoro.
