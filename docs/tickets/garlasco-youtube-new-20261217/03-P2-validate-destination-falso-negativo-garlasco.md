# 03 — [P2] `validate-clips-destination.sh` dà falso negativo sulle cartelle `Clips/Saggezza/Garlasco`

**Data:** 2026-12-17
**Stato:** RISOLTO (2026-12-17)
**Area:** `scripts/validate-clips-destination.sh`, `docs/operations/media-clip-discovery-and-review.md` §0

## Evidenza misurata

Prima del submit del batch `garlasco_youtube_new_20261217`, con destinazione
`1N-Y9TuhrMZ8Iyzq1zD0wACLbudpglGOp` (`Clips/Saggezza/Garlasco`, la stessa usata
da tutti i batch Garlasco del 15–16/12):

```text
$ cd refactored
$ ./scripts/with-velox-auth ./scripts/validate-clips-destination.sh 1N-Y9TuhrMZ8Iyzq1zD0wACLbudpglGOp
DESTINATION_OUTSIDE_CANONICAL_ROOT destination=1N-Y9TuhrMZ8Iyzq1zD0wACLbudpglGOp
canonical_root=1CsceU2THbcXuZ0w4wz7pveHtBPbT7Gyx
chain=1N-Y9TuhrMZ8Iyzq1zD0wACLbudpglGOp<1zXTzVAzeveuzDJvwRL5lDQSDtlxmXiK4<
      1t_Szw00QTlWc3Oa69hUQ65VXf_a7qxcD<1MB9pTRjvHUdMXUtGOMBcvgRc-MZG2rA4<0AF40V6ijC_t4Uk9PVA
```

Il root canonico hardcoded nello script è quello dell'albero `Rap`
(`1CsceU2THbcXuZ0w4wz7pveHtBPbT7Gyx`), mentre la destinazione `Clips/Saggezza/...`
è sotto un altro albero del Drive (root `0AF40V6ijC_t4Uk9PVA` → … →
`1N-Y9…`). Lo script serve a impedire upload nel vecchio albero `Rap`
duplicato (`1X0xT…`), non a validare l'intero Drive: applicato a Garlasco dà
sempre exit non-zero.

## Impatto

- Il passo di pre-submit documentato nel runbook (§0) fallisce per tutti i
  batch `Clips/...` e `Rap/...` fuori dal sottoalbero `1Csce…`; chi lo esegue
  alla lettera si blocca o impara a ignorarlo (riduzione di valore del gate).
- Rischio opposto: la validazione vera dell'albero `Rap` legacy non viene
  applicata se si disattiva lo script.

## Soluzione passo-passo

1. In [`validate-clips-destination.sh`](../../../scripts/validate-clips-destination.sh)
   aggiungere `--root <folder_id>` per la root attesa di quel batch. Definire
   la precedenza `--root`, `VELOX_CLIPS_ROOT_ID`, Rap A. Conservare il flag
   posizionale per la destinazione. Nel runbook, associare ogni flusso alla
   root autorizzata per ID. Per questo batch usare l'ID già configurato in
   `sources.json` per la root Garlasco, con gli eventuali figli come
   destinazioni. L'ID del Drive condiviso ha un perimetro molto più ampio.
2. Risolvere sempre la destinazione tramite
   [`POST /api/drive/resolve-by-id`](../../../internal/capabilities/system/handler_drive.go),
   anche se coincide con la root. Richiedere l'unico record con ID esatto,
   MIME di cartella e `trashed=false`. Usare JSON generato da `jq` e
   controllare status HTTP, struttura della risposta e record mancanti. Un
   errore di risoluzione deve avere un messaggio distinto dal caso fuori
   root, con exit non-zero in entrambi.
3. Risalire la catena di ID tenendo traccia dei nodi visitati e
   dell'eventuale corrispondenza con la root attesa. Continuare oltre la
   corrispondenza per verificare che la chain non attraversi Rap B
   (`1X0xT_jAeo6O6x_2rsWFDW0PIMU__r0KY`), inclusa una root configurata
   dentro il ramo escluso. Rifiutare chain cicliche, genitore ambiguo,
   risposta parziale e superamento del limite di profondità. Considerare
   terminale una root Drive risolta senza genitori. Usare exit 0 solo per
   cartelle risolte, autorizzate e fuori dal ramo escluso.
4. Aggiornare il runbook §0 con il comando Rap A predefinito e l'esempio
   Garlasco con `--root`. Eseguire il gate per l'ID realmente passato a
   `destination.folder_id`, prima di avviare un nuovo job.

## Verifica che chiude il ticket

- Con uno stub di `resolve-by-id` coprire root, discendente, ramo omonimo
  esterno, Rap B come root, figlio di Rap B impostato come propria root,
  file, cestino, 403/404 e risposta incompleta. Verificare anche la
  precedenza tra flag e variabile d'ambiente.
- Dopo il deploy, da `refactored/`, usare il gate in lettura. Garlasco e Rap
  A devono uscire con 0. Rap B deve uscire con codice diverso da 0 anche
  se il chiamante lo passa come root esplicita.

```bash
garlasco=1N-Y9TuhrMZ8Iyzq1zD0wACLbudpglGOp
rap_a=1CsceU2THbcXuZ0w4wz7pveHtBPbT7Gyx
rap_b=1X0xT_jAeo6O6x_2rsWFDW0PIMU__r0KY
./scripts/with-velox-auth ./scripts/validate-clips-destination.sh --root "$garlasco" "$garlasco"
./scripts/with-velox-auth ./scripts/validate-clips-destination.sh --root "$rap_a" "$rap_a"
./scripts/with-velox-auth ./scripts/validate-clips-destination.sh --root "$rap_b" "$rap_b"
```

## Chiusura (2026-12-17) — RISOLTO

Commit: `90890c8cf`. Runbook aggiornato: `docs/operations/media-clip-discovery-and-review.md` §0.

- `scripts/validate-clips-destination.sh` cammina la catena parent via
  `/api/drive/resolve-by-id`, accetta `--root <id>` / `VELOX_CLIPS_ROOT_ID`
  (default Rap A), esclude il ramo Rap B e usa exit code espliciti
  (0/2/3/4). Non dipende più dal naming dei path.
- Test: `ops/tools/tests/test_validate_clips_destination.py` (7 test, includono
  albero A, ramo escluso, root mancante, risposta malformata).

Verifica live:

```text
$ ./scripts/with-velox-auth ./scripts/validate-clips-destination.sh \
    --root 1N-Y9TuhrMZ8Iyzq1zD0wACLbudpglGOp 1N-Y9TuhrMZ8Iyzq1zD0wACLbudpglGOp
OK destination=1N-Y9TuhrMZ8Iyzq1zD0wACLbudpglGOp ... rc=0
$ ... --root 1CsceU2THbcXuZ0w4wz7pveHtBPbT7Gyx 1CsceU2THbcXuZ0w4wz7pveHtBPbT7Gyx
OK ... rc=0
$ ... --root 1X0xT_jAeo6O6x_2rsWFDW0PIMU__r0KY 1X0xT_jAeo6O6x_2rsWFDW0PIMU__r0KY
DESTINATION_IN_EXCLUDED_BRANCH ... rc=3
$ python3 -m pytest ops/tools/tests/test_validate_clips_destination.py -q
7 passed
```
