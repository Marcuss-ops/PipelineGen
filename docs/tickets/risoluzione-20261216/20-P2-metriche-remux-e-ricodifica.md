# 20 — [P2] Le metriche della canonicalizzazione confondono remux e ricodifica

**Data:** 2026-12-17  
**Stato:** IMPLEMENTATO E TESTATO il 17/12 (metriche tipizzate per esito).

## Evidenza

In
[`canonicalizeOutputMP4`](../../../../RenderingGen/renderinggen/internal/processor/canonical_encode.go)
il risultato booleano è `true` sia dopo un remux riuscito sia dopo
`encodeCanonicalOutput`. In
[`canonical_overlay.go`](../../../../RenderingGen/renderinggen/internal/processor/canonical_overlay.go)
lo stesso valore incrementa `encodedCount`. Il log dice
`canonical output emitted` e misura il wall complessivo; la metrica
`CanonicalizeOverlayMS` include il lavoro complessivo del passaggio.

Il 17/12 il p50 del wall riportato è stato 317 ms su 84 messaggi prima
delle 09:09:40 UTC e 2.377,5 ms su 86 messaggi dopo il riavvio delle
10:48:31 UTC, fino al campione delle 11:06 circa. I campioni appartengono
a workload e configurazioni diversi. Questi dati misurano un costo di fase,
senza identificare quanti output sono stati copiati o ricodificati.
Serve una misura distinta per chiudere il
[ticket 17](17-P1-renderinggen-doppia-codifica-overlay.md).

## Soluzione passo per passo

1. Sostituire il booleano interno con un esito tipizzato:
   `passthrough_receipt`, `passthrough_probe`, `remux_copy`,
   `encode_x264` oppure errore. Tenere separato l'esito finale
   dall'eventuale tentativo di remux seguito da fallback. Determinare
   l'esito nel punto in cui si verifica o si produce il file finale.
2. In `canonical_overlay.go` aggregare contatori e wall per esito
   mantenendo il wall complessivo per compatibilità. Riferire
   anche gli output senza modifica, altrimenti il denominatore di
   un A/B seleziona solo gli artifact che hanno richiesto lavoro.
   Nei metric label usare la categoria dell'esito o del fallback.
   Mettere job ID, digest, profilo e tipo di variante solo in
   log/receipt per evitare cardinalità elevata.
3. Nel report job accoppiare avcC di origine e finale e digest file
   con gli esiti della preparazione final job già registrati
   (`reuse`, `cache`, `copy`, `derived`, rifiuto).
   Distinguere wall del gruppo, durata della singola operazione e
   somma delle durate parallele. Conservare la versione del renderer
   e la revisione della policy. Evitare di attribuire i tempi storici
   agli asset serviti da cache in un run successivo.
4. Aggiungere un test table-driven che forza i quattro esiti più
   failure. In particolare, con remux di un NVENC certificato,
   `remux_copy=1` e `encode_x264=0`. Con remux fallito e x264
   riuscito, contare un `encode_x264` e una causa di fallback.
   Conservare le semantiche dei consumer che leggono il wall totale.

## Verifica e chiusura

- Da RenderingGen eseguire
  `go test ./internal/processor -run 'TestCanonicalize|TestCanonicalPostPass|TestNeedsCanonical' -count=1`.
  Verificare i contatori anche con più artifact eseguiti in parallelo.
- Eseguire lo stesso piano di staging con ricetta canonica corrente,
  un caso di remux supportato e un risultato già certificato.
  Per ciascuno la somma degli esiti riusciti deve coincidere con gli
  artifact riusciti e l'esito pubblicato deve corrispondere alla
  ricevuta e al file. Conservare p50/p95 e contatori, separando run
  a cache fredda e calda.
- Una modifica della telemetria può essere ripristinata senza
  cambiare la ricetta del renderer o l'identità degli artefatti.

## Aggiornamento 2026-12-17 — metriche tipizzate implementate

- `canonicalizeOutputMP4Result` restituisce un esito tipizzato
  (`passthrough_receipt`, `passthrough_probe`, `remux_copy`, `encode_x264`) più
  la causa di fallback (`remux_declined` quando il remux viene tentato e poi
  scartato prima dell'encode x264).
- `canonicalizeOutputPathsWithRequirement` conta ogni artifact esaminato
  (inclusi i passthrough) con contatori e wall per esito:
  `canonicalize_passthrough_receipt/probe_count/_ms`,
  `canonicalize_remux_copy_count/_ms`, `canonicalize_encode_x264_count/_ms`,
  `canonicalize_failure_count`, `canonicalize_fallback_remux_declined_count`.
  Il wall totale storico `canonicalize_overlay_us/ms` resta invariato quando
  c'è lavoro.
- Test table-driven aggiunto in
  `RenderingGen/renderinggen/internal/processor/canonical_outcome_test.go`
  (quattro esiti + failure + fallback + contatori su batch misto).

Verifica: `go test ./internal/processor -run 'TestCanonical|TestEveryEmittedMetricIsDeclared' -count=1`
PASS.

## Cosa resta da fare (conferma live, 17/12)

Il codice è chiuso; resta la verifica di esercizio sui job reali:

1. Eseguire lo stesso piano di staging con ricetta canonica corrente, un caso
   di remux supportato e un risultato già certificato.
2. Per ciascun caso verificare che la somma degli esiti riusciti coincida con
   gli artifact riusciti, che i contatori `canonicalize_passthrough_receipt_count`,
   `canonicalize_passthrough_probe_count`, `canonicalize_remux_copy_count`,
   `canonicalize_encode_x264_count` corrispondano a ricevute e file, e che
   `canonicalize_overlay_ms` resti il wall totale per compatibilità.
3. Conservare p50/p95 e contatori separando run a cache fredda e calda. Una
   modifica della telemetria può essere ripristinata senza cambiare la ricetta
   del renderer né l'identità degli artefatti.
