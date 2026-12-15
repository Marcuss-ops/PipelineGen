# Ticket 12 — Test concorrente flaky (`TestYouTubeClipDriveDelivery_UploadsVideoAndSidecar`) ed ergonomia di `make verify-main`

**Stato:** RISOLTO in locale: fix lookup per `DestinationFolderID` in `internal/app/modules/clips/youtube_drive_outbox_test.go`, `go test -race -count=20` sul test e `-race -count=10` su `clips/delivery/finaljob` verdi; `cmd/archcheck --fast` esegue il controllo `pkg_size` in ~4s all'inizio di `verify-architecture` (commit `f7747b8ce`). Resta da valutare la cache Go dedicata in produzione/CI.
**Priorità:** P2 (causa falsi rossi durante i gate di rilascio e allunga inutilmente i cicli di verifica)
**Area:** Test Suite / Concurrency / Build Cache (`internal/app/modules/clips`, `make/verify.mk`)

---

## 1. Sintomo osservato ed evidenze

Dalla sessione (`codex-session-01a2756f-930b-7c51-8eb8-f7ef31a0ef74.md`, righe 77832, 78019, 79029, 80390, 80394):
1. Durante `make verify-main`, la suite unit fallisce su un test completamente estraneo alle modifiche Garlasco:
   ```text
   TestYouTubeClipDriveDelivery_UploadsVideoAndSidecar: expected video folder, got subtitle folder
   ```
   Il test in `internal/app/modules/clips/youtube_drive_outbox_test.go:86-92` asseriva `reqs[0].DestinationFolderID == req.FolderID` e `reqs[1].DestinationFolderID == req.Subtitle.FolderID`, mentre il publisher carica video e sottotitolo **in goroutine concorrenti**, rendendo l'ordine di `reqs` non deterministico!
2. Durante la sessione, `make verify-main` è stato rilanciato 3–4 volte complete con `GOCACHE` fredda (spostata su `/dev/shm` dopo la pulizia disco), impiegando diversi minuti per ogni iterazione soprattutto per `cmd/archcheck` (~2 minuti) e la ricompilazione dell'intero repository, esasperando l'utente (*"non abbiamo tutto il giorno per fare i test"*).

---

## 2. Causa radice

1. **Asserzioni posizionali su output di fan-out concorrente:** test scritti con `reqs[0]` / `reqs[1]` su slice riempite da goroutine parallele producono flakiness randomica che rompe i gate pre-push nel momento peggiore.
2. **Mancanza di ordine "fail-fast" ottimale nel gate `verify-main`:** quando `cmd/archcheck` (che impiega ~1–2 minuti) è già rosso per `pkg_size`, eseguire prima tutta la suite unit a cache fredda brucia 5–10 minuti prima di scoprire che il gate architetturale era comunque bloccato.

---

## 3. Serve un cambiamento strutturale?

**PARZIALE (miglioramento strutturale della suite e del Makefile di verifica).**
Il fix del singolo test è locale e già scritto (`byFolder[published.DestinationFolderID]`, verificato 10/10), ma serve un breve audit anti-flakiness e un'ottimizzazione del percorso critico di `make verify-main`.

---

## 4. Risoluzione passo per passo (per filo e per segno)

### Fase A — Consolidare il fix e fare audit di altri test concorrenti posizionali
1. Portare su `main` la patch di `internal/app/modules/clips/youtube_drive_outbox_test.go` (lookup per `DestinationFolderID` invece di `reqs[0]`/`reqs[1]`).
2. Eseguire uno sweep mirato sui test con fan-out/upload/publish parallelo per individuare altri `reqs[0]`/`events[0]` non deterministici:
   ```bash
   go test -race -count=10 ./internal/app/modules/clips/... ./internal/capabilities/delivery/... ./internal/capabilities/scripts/finaljob/...
   ```
   Correggere qualunque asserzione posizionale su risultati concorrenti sostituendola con lookup per chiave (`AssetID`, `DestinationFolderID`, `SceneID`).

### Fase B — Ergonomia e velocità di `make verify-main` (senza togliere alcun controllo!)
1. **Eseguire i controlli rapidi e deterministici per primi (o in parallelo con short-circuit):**
   - `pkg_size` (conteggio LOC dei file di produzione) impiega **< 1 secondo**, mentre l'analisi AST completa di `cmd/archcheck` impiega ~1–2 minuti!
   - Aggiungere in `cmd/archcheck` un flag o una fase iniziale fail-fast che esegue i check economici (`pkg_size`, `max_lines_per_file_strict`, `check-tickets.sh`) nei primi secondi, stampando subito gli errori di budget prima di far attendere 10 minuti di test completi.
2. **Cache Go dedicata e persistente per `verify-main`:**
   - Non cancellare l'intera `GOCACHE` quando serve liberare spazio se non necessario (usare una quota massima es. `GOCACHE` su directory dedicata o pruning solo dei file più vecchi di 7 giorni), così i rerun dopo un piccolo fix completano in 20–40 secondi anziché 5+ minuti.

---

## 5. Criteri di accettazione e prove di chiusura

- [x] `go test -race -count=20 -run TestYouTubeClipDriveDelivery_UploadsVideoAndSidecar ./internal/app/modules/clips` passa 20/20.
- [x] Audit `-race -count=10` sui package concorrenti chiave (`clips`, `delivery`, `finaljob`) senza fallimenti intermittenti.
- [x] Violazioni `pkg_size` segnalate in pochi secondi all'avvio di `verify-architecture` (`archcheck --fast`), evitando di scoprire un blocco di budget solo alla fine di un giro completo.
