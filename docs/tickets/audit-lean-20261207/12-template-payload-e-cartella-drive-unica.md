# 12 — Payload copiati a mano (v1…v31) e cartelle Drive non uniche

**Data:** 2026-12-07
**Priorità:** P2 (errore umano già avvenuto: r6 nella cartella di r5)
**Area:** `refactored/ops/jobs/`, preflight, consegna Drive
**Impatto:** 2.642 JSON / 1,4 GB in 143 directory; 31 versioni per 5 video;
un run ha scritto nella cartella di un altro all'85%.
**Stato:** PARZIALE (2026-12-07) — l'unicità della sottocartella Drive è al preflight (rifiuto 422 con il job precedente nominato). Restano template + generatore parametrico e payload content-addressed. Il codice è committato e pushato su `origin/main` (`622e0a873`, 2026-12-07).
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

## Cosa manca

Il **template + generatore** (fix 1, 3, 4). Non è un dettaglio tecnico ma una
scelta di flusso: oggi il payload è il documento di lavoro, e un generatore va
deciso con l'operatore (quali campi sono parametri, dove vivono i testi lunghi,
se il template è uno per video o uno per formato). Proposta minima, pronta da
implementare quando c'è la decisione: `ops/jobs/_template/payload.template.json`
con segnaposto tipizzati + `velox payload render --template … --params …` che
scrive `ops/jobs/<data>/<video>.<sha8>.generate.json` e rifiuta un `vN` scritto a
mano in `payloadlint`.

## Criteri di accettazione

- [ ] Un video = un payload generato da template, con SHA.
- [x] Tentativo di riusare una cartella Drive esistente → rifiuto al preflight
  con messaggio che nomina il job precedente.
- [ ] Crescita di `ops/jobs` limitata ai payload inviati.

## Verifica

- Generare due payload con lo stesso `drive_subfolder_name` e verificare il
  rifiuto.
- Confrontare il numero di file in `ops/jobs` prima/dopo una settimana di
  lavoro.
