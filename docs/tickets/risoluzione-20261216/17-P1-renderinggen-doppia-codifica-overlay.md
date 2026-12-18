# 17 — [P1] Gli overlay canonici possono pagare NVENC e una ricodifica x264

**Data:** 2026-12-17  
**Stato:** GATE E TEST REPOSITORY COMPLETATI il 17/12; A/B live su Chronon resta da eseguire (switch disattivato).

## Evidenza

Nel worker live `pipeline.native_avcc_sha256: []`. In
[`canonical_profile.go`](../../../../RenderingGen/renderinggen/internal/processor/canonical_profile.go)
l'uso automatico di `canonical_x264` a sessione singola è disattivato.
Il codice documenta un A/B precedente di **39,86 s** per la sessione
x264 diretta contro **5,81 s** per NVENC seguito dal post-pass, sullo
stesso piano sintetico da 49 frame. È una misura storica, precedente
alla build Release attuale.

[`canonicalizeOutputMP4`](../../../../RenderingGen/renderinggen/internal/processor/canonical_encode.go)
sa già accettare un output canonico con ricevuta, tentare il remux di una
configurazione ammessa o eseguire il post-pass x264. Il remux cambia il
contenitore e il timebase e lascia intatti i pacchetti, incluso l'avcC.
Il confronto osservato di 317 ms e 2.377,5 ms mediani nei due campioni di
journal misura il costo della fase canonica con due configurazioni e
workload diversi. Il [ticket 20](20-P2-metriche-remux-e-ricodifica.md)
serve a misurare il numero di ricodifiche effettive.

## Soluzione passo per passo

1. Partire dalla via certificata per gli episodi misti. Completarne un
   canarino con il [ticket 16](16-P0-final-job-avcc-incompatibile-dopo-render.md)
   e fissare la baseline sullo stesso piano, sullo stesso hardware e con
   la stessa versione di Chronon. Annotare revisioni di Chronon e
   RenderingGen, driver, profilo atteso, concorrenza e stato cache.
2. Preparare un A/B con `canonical_x264` esplicito nel
   `output_spec.encoder_profile` di un piano V3 video-only
   1920×1080 a 24/1, usando il percorso di staging previsto da Chronon.
   Tenere il controllo normale `NVENC + post-pass x264`.
   Confrontare durata completa, tempo GPU, tempo encode, code, CPU e
   picco memoria. Usare clip brevi, lunghe e con effetti, a una e a tre
   corsie. Verificare l'output per frame, sincronismo A/V, profilo,
   extradata canonica `7201ce80…`, GOP chiuso e timebase 1/90000.
3. Se la sessione diretta rallenta ancora, profilare trasferimento
   GPU→CPU, conversione pixel, attese della coda encoder e thread
   libx264. Correggere solo il costo misurato nel percorso Chronon
   interessato, con coda limitata e backpressure. Un'alternativa da
   misurare è alimentare x264 dai frame compositati prima che esista un
   MP4 NVENC intermedio. Entrambi i percorsi devono consegnare la
   stessa classe di bitstream certificato.
4. Verificare che la ricevuta della sessione diretta descriva i byte
   finali, con digest file e `codec_config_sha256` coerenti. Riutilizzare
   `receiptCertifiesCanonicalIdentity` per saltare il post-pass. Una
   ricevuta assente o incoerente usa il gate corrente. Versionare e
   selezionare la ricetta su richiesta, con rollout disattivabile,
   mantenendo la copertura esistente V1 e V3.
5. Per piani omogenei NVENC valutare l'altra via nel
   [ticket 19](19-P2-stock-varianti-nvenc-negoziazione.md).
   Un'allowlist globale misura quali avcC il worker riconosce. La
   compatibilità va scelta per episodio con tutti i segmenti presenti.

## Verifica, criteri e rollback

- Dal repository RenderingGen, eseguire
  `go test ./internal/processor -run 'TestCanonical|TestReceiptCertifiesCanonical' -count=1`
  e i test dell'encoder in Chronon. Aggiungere il controllo di integrazione
  che una sessione x264 valida abbia **un encode** e nessun encode nel
  post-pass, e che l'output venga copiato dal final job.
- Abilitare la sessione diretta solo dopo un confronto A/B con miglioramento
  di wall-time end-to-end, parità di output e throughput stabile a tre
  corsie. Salvare p50/p95, contatori e receipt. In caso di pareggio o
  regressione, conservare il percorso certificato corrente e allegare il
  profilo della risorsa che limita il guadagno.
- Per rollback ripristinare la ricetta di rendering precedente per i nuovi
  job. Conservare le varianti già certificate in cache con la loro identità.

## Aggiornamento 2026-12-17 — gate repository pronto, A/B live da eseguire

- Aggiunto `TestDirectCanonicalX264SessionPaysNoPostPass`
  (`RenderingGen/renderinggen/internal/processor/canonical_single_session_test.go`):
  una sessione diretta che emette l'avcC canonico con ricevuta valida viene
  accettata con esito `passthrough_receipt` e zero invocazioni ffmpeg nel
  post-pass (wrapper con marker).
- `canonicalizeOutputMP4Result` separa ormai gli esiti (ticket 20), quindi l'A/B
  può misurare encode diretto e post-pass senza ambiguità.
- `canonicalSingleSessionEnabled` resta `false`: l'A/B su host reale con
  Chronon e tre corsie richiesto dal ticket non è eseguibile da questo
  repository; la misurazione live e l'eventuale attivazione restano il passo
  successivo.

## Cosa resta da fare (A/B live, 17/12)

1. **Baseline dopo il canarino misto.** Completare prima il canarino del
   ticket 16 e fissare la baseline sullo stesso piano, hardware, versione
   Chronon, driver, profilo atteso, concorrenza e stato cache.
2. **Preparare l'A/B.** Piano V3 video-only 1920×1080 a 24/1 con
   `output_spec.encoder_profile=canonical_x264` esplicito nel percorso di
   staging Chronon, contro il controllo `NVENC + post-pass x264`. Usare clip
   brevi, lunghe e con effetti, a 1 e a 3 corsie.
3. **Misurare e verificare.** Per ogni caso salvare p50/p95 di wall completo,
   tempo GPU, tempo encode, CPU, picco memoria, contatori per esito
   (`canonicalize_*_count/_ms`) e ricevute. Verificare output per frame,
   sincronismo A/V, profilo, avcC `7201ce80…`, GOP chiuso e timebase 1/90000.
   Controllare che la sessione diretta abbia **un solo encode** e nessun encode
   nel post-pass e che il final job copi l'output.
4. **Decisione.** Attivare `canonicalSingleSessionEnabled` (o ricetta per
   richiesta con rollout disattivabile) solo se il wall end-to-end migliora a
   parità di output e con throughput stabile a 3 corsie; altrimenti conservare
   il percorso attuale e allegare il profilo della risorsa limitante. Rollback:
   ripristinare la ricetta precedente per i nuovi job, conservando le varianti
   già certificate in cache.
