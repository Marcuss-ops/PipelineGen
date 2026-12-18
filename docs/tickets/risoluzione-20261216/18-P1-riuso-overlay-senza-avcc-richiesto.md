# 18 — [P1] Il riuso dei render localizzati non verifica l'avcC richiesto

**Data:** 2026-12-17  
**Stato:** IMPLEMENTATO E TESTATO in repository il 17/12; resta la verifica su canarino misto live.

## Evidenza

[`RenderReuseKey`](../../../internal/capabilities/localization/renderer.go)
usa il fingerprint del piano e il digest ASS. Il fingerprint contiene
profilo di output e versione renderer. Prima di riusare il file,
[`reusedArtifact`](../../../internal/capabilities/localization/render_reuse.go)
verifica integrità e disponibilità dei byte, poi restituisce
`ProfileID`, `CopyEligible` e `ExtradataSHA256` già memorizzati.
Il lookup attuale non riceve l'avcC richiesto dall'episodio e la chiave
non include l'identità decoder effettiva. Se il renderer può emettere due
avcC per lo stesso profilo nominale, byte validi per una produzione
possono quindi essere incompatibili con la successiva.

La cache della coda overlay ha già un modello utile:
[`overlay_render_cache.go`](../../../internal/capabilities/scripts/renderqueue/overlay_render_cache.go)
include la lane nella chiave e controlla l'avcC su lettura e scrittura.
La lane è oggi risolta globalmente. L'epoch può contenere il digest
della policy del worker se fornito all'avvio. Il riuso localizzato e
la ripresa da checkpoint sono altri punti in cui far valere lo stesso
contratto esplicito.

## Soluzione passo per passo

1. Distinguere identità della scena e variante dei byte. Conservare il
   fingerprint esistente (sorgente, intervallo, stile, effetti e ASS)
   e associare la variante a profilo, `extradata_sha256` atteso,
   revisione del contratto e revisione del renderer o digest della policy
   effettiva. Calcolare l'identità sul piano risolto e conservarla nel
   checkpoint. Applicarla alle richieste assembly-ready per cui il
   planner ha scelto una lane. Mantenere il contratto dei pass intermedi
   con alpha, che usano un profilo diverso.
2. Propagare la stessa variante nella richiesta renderer e nella
   cache localizzata. Allineare il selettore della cache overlay, usando
   la lane richiesta dal piano quando nota. Il default globale resta
   utilizzabile per flussi legacy che dichiarano quel default. Una
   configurazione che accetta più hash non identifica da sola la
   variante effettivamente prodotta.
3. Sul lookup verificare prima certificato, digest e dimensione,
   profilo, avcC, GOP chiuso, frame count e compatibilità con il range
   richiesto. Per un file remoto materializzato mantenere l'attuale
   verifica dei byte scaricati. Un risultato valido con avcC differente
   va contato come miss per questa variante. Può rimanere disponibile
   per un altro episodio che richiede esattamente quel profilo.
4. Applicare il controllo anche alle riprese che conservano
   `LocalizedRenderResult`, prima di riassociare il derivato al job.
   Se la versione precedente ha solo un ID e manca la ricevuta, usare
   l'asset effettivo e la certificazione esistente per validarlo al
   primo riuso. Se la prova non si può ottenere, rigenerare quella
   sola variante.
5. In scrittura, accettare esclusivamente risultati che corrispondono
   alla variante richiesta. Durante l'introduzione delle nuove chiavi
   leggere una riga legacy solo se certificabile per l'identità attesa
   e promuoverla senza modificare il file. L'atomicità e la
   coalescenza della chiave impediscono che due worker pubblichino
   varianti diverse sotto lo stesso indirizzo. Conservare le righe
   legacy fino alla normale retention.

## Verifica e chiusura

- Fixture con identico source/range/ASS e due file certificati con
  `7201ce80…` e `fee62853…`. Entrambe le varianti devono essere
  riusabili con richiesta corrispondente, anche incrociando l'ordine
  di scrittura. Per x264 con solo cache NVENC ci si aspetta un miss
  mirato. Coprire cache fredda, remota, legacy e resume da checkpoint.
- Eseguire
  `go test ./internal/capabilities/localization ./internal/capabilities/scripts/renderqueue ./internal/app/wiring/localizedrender -count=1`.
- Sullo stesso canarino misto, comparare la prima e la seconda esecuzione.
  I hit devono puntare alla variante compatibile, con stesso digest
  ove il visuale è invariato, senza nuove ricodifiche o
  `source_decoder_configuration`. Registrare miss di policy,
  render effettivi e hit validati.
- Per rollback ripristinare la policy precedente per i nuovi job.
  Usare le sue chiavi e continuare a verificare il relativo avcC
  quando si recupera un risultato.

## Aggiornamento 2026-12-17 — contratto di variante implementato

- `RenderReuseKey` estende fingerprint + ASS con `:avcc:<required>` quando il
  piano richiede un'identità; il fingerprint include
  `required-extradata:<hash>` (omesso se vuoto, quindi piani storici invariati).
- `cachedVariantMissReason` verifica certificato, profilo V3, avcC richiesto,
  GOP chiuso, primo frame keyframe, frame count minimo per la finestra; un
  risultato incompatibile è un MISS mirato (`variant_mismatch`,
  `missing_certificate`, `variant_profile_mismatch`, `variant_short_window`).
- La scrittura in cache avviene solo dopo la verifica della variante; un
  risultato fresco incompatibile fallisce e non viene memorizzato.
- Il fingerprint del checkpoint include `required_extradata_sha256`; una ripresa
  da envelope o checkpoint senza certificato o con avcC diverso viene scartata
  e rigenerata per quella sola variante.
- Test aggiunti: `internal/capabilities/localization/render_variant_test.go`,
  `internal/capabilities/scripts/localized_render_variant_test.go` (cache calda,
  doppia variante in entrambi gli ordini, miss mirato, legacy senza ricevuta,
  resume da checkpoint).

Verifica: `go test ./internal/capabilities/localization
./internal/capabilities/scripts/renderqueue ./internal/app/wiring/localizedrender
./internal/capabilities/scripts -count=1` PASS (TMPDIR=/var/tmp).

## Cosa resta da fare (canarino live, 17/12)

1. **Prima esecuzione del canarino misto** (lo stesso del ticket 16): verificare
   che i render nuovi producano la variante richiesta e che nessun risultato
   incompatibile entri nella timeline.
2. **Seconda esecuzione a cache calda.** Confrontare prima/seconda esecuzione:
   gli hit devono puntare alla variante compatibile, con lo stesso digest dove
   il visuale è invariato, senza nuove ricodifiche né
   `source_decoder_configuration`. Registrare i motivi di miss
   (`no_entry`, `variant_mismatch`, `missing_certificate`, …), i render
   effettivi e gli hit validati.
3. **Ripresa legacy/remota.** Se esiste un checkpoint legacy senza ricevuta,
   confermare in staging che venga rigenerata solo quella variante e che la riga
   venga riscritta con il certificato corretto. Con workspace locale ripulito,
   verificare che l'idratazione da locator durevole rivalidi la stessa identità
   prima di servire l'hit.
4. **Chiusura.** Allegare esiti, digest e log delle due esecuzioni; rollback:
   ripristinare la policy precedente per i nuovi job e continuare a verificare
   l'avcC quando si recupera un risultato.
