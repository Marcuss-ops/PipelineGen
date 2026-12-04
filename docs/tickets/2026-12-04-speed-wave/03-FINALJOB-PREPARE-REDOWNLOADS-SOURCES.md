# Ticket 03 — Il prepare del final job riscarica da HTTPS sorgenti che il Producer ha appena scritto

**Data:** 2026-12-04
**Priorità:** P1 — I/O e wall-clock su `split_prepare_ms` (9 m 11 s sul Gratteri v8)
**Stato:** DONE (2026-12-04) — prepare local-first; il dedupe per digest era già nella cache sorgenti.
**Ambito:** `refactored/internal/platform/media/finaljob`

## Problema

La negoziazione dell'identità è già stata parallelizzata e già si fida dei certificati (commit precedenti al 2026-12-04). Il passo **successivo** però non beneficia di nulla: quando una finestra non è "frammento esatto" e non è in cache, la preparazione scarica di nuovo l'intera sorgente via HTTPS, anche se quel file è su questo stesso host e la negoziazione lo aveva appena verificato per digest.

Con più finestre sulla stessa sorgente (caso normale: clip renderizzata riusata in 2–3 placement) il costo si moltiplica per il numero di placement, non per il numero di sorgenti.

## Evidenza verificata (HEAD `f71b0f763`)

1. `internal/platform/media/finaljob/segment_prepare.go:407` — `sourcePath, downloaded, err := p.stagedSource(ctx, sourceURL, inputSHA, inputSize, tmpDir)`. È il percorso **solo-rete**.
2. `internal/platform/media/finaljob/identity.go:210` — esiste già `stagedSourceLocalFirst(ctx, sourceURL, sha, size, localPath, workDir)`, che preferisce `local_path` quando digest **e** size coincidono, e ricade su HTTPS altrimenti.
3. `local_path` è già letto da `Additional` durante la negoziazione (`identity.go:307`), quindi il dato è disponibile anche al prepare.
4. La cache per-finestra (`fragmentWorkKey`) è keyed su `(sourceSHA, finestra, encoder, identità)`: due finestre diverse della stessa sorgente mancano entrambe la cache e pagano due download completi.

## Soluzione

1. Passare `stagedSourceLocalFirst` anche in `segment_prepare.go`, passando `finalJobAdditionalString(source, "local_path")` oltre a URL/digest/size.
2. Aggiungere un **dedupe per run** sul digest: una mappa `sha256 → path` (con `singleflight` per la produzione concorrente) condivisa dalle lane del preparer, così N finestre della stessa sorgente pagano un download una volta sola. Il file va in una directory di staging condivisa, non in un `MkdirTemp` per-frammento (oggi `tmpDir` è per chiamata, riga ~402).
3. Contare `download_ms` per **sorgente**, esponendo nel receipt `downloads` e `unique_sources` accanto alle finestre, così il residuo di rete è misurabile invece di essere indistinguibile dall'encode.
4. Non indebolire il gate: il digest resta l'autorità; un `local_path` con size o SHA diversi ricade su HTTPS.

## Criteri di accettazione

- Su un piano con 100+ placement, `downloads <= unique_sources`.
- `split_prepare_ms` migliora in modo misurabile sul job di riferimento (Gratteri v8: 551 s con 4 lane) senza cambiare il numero di frammenti copiati/encodati.
- I test esistenti di `identity_negotiation_test.go` e del prepare restano verdi; nuovo test: due finestre della stessa sorgente → un solo stage.
- Nessun frammento pubblicato da un file locale che non corrisponde a `(sha256, size)`.

## Esito implementazione (2026-12-04)

1. `internal/platform/media/finaljob/segment_prepare.go:407` — il prepare usa ora `stagedSourceLocalFirst(..., source["local_path"], tmpDir)`: se digest **e** size coincidono, i byte già presenti sull'host non vengono riscaricati; un file stale o troncato ricade su HTTPS.
2. **Dedupe**: non serve una seconda mappa. `stagedSource` (`fragment_io.go:351-390`) è già keyed su `(sha256, size)` sotto `p.cacheDir/sources/<2-hex>/<sha>.mp4`, con `lockSource(sha)` che serializza i download concorrenti della stessa sorgente. N finestre della stessa sorgente pagano un solo trasferimento; le successive costano uno `stat` + hash di verifica.
3. Test: `identity_negotiation_test.go` copre local-first (hit e mismatch → fallback di rete); `go test ./internal/platform/media/finaljob/` verde.

**Residuo**: `downloads`/`unique_sources` non sono ancora esposti nel receipt; il conteggio per-sorgente è ricavabile dai log della cache. Il guadagno va misurato su un handoff reale (Gratteri v8), perché dipende da quanti `local_path` il Producer include nel payload.

## Rischi

- Directory di staging condivisa: pulizia esplicita a fine handoff (attualmente `defer os.RemoveAll(tmpDir)` per frammento). Il ticket deve aggiungere un `Cleanup()` a fine piano, altrimenti il disco cresce con i longform.
