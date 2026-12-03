# Contesa VRAM GPU (Ollama + Chronon3d), timeout Gemma 3m e violazione budget 400–700 parole/scena

**Data:** 2026-12-02
**Priorità:** P0 — causa timeout in generazione, crash Vulkan e violazione del requisito 400–700 parole su 5 lingue
**Stato:** PARZIALE — handoff Ollama deployato, budget 400–700 certificato su tutte e 10 le lingue e retirement Vulkan Chronon3d deployato; resta solo la certificazione VRAM live

## Evidenza

1. **Esaurimento/ritenzione VRAM su Chronon3d**: nel run `pt-BR` r2 (`job_1796158641122677728_f8bb43a4`, `2026-12-01T21:04:44Z`) il renderer GPU ha fallito su `item:048` (`static__ansa__organization__01`) e `item:054` (`image-fade-reveal__scene-04-image-6`):
   ```text
   [error] [executor] frame 1 failed: node 'CompositeNode' error [ExecutionFailure] failed to acquire composite destination framebuffer
   [warning] [vulkan] transient cleanup retained bindings=25 surfaces.physical_surfaces=357 unplanned=6 job_persistent=351
   ```
2. **Handoff Ollama e timeout**: i commit `fc3e50924`/`e76f0cc86` mantengono Gemma calda durante la generazione, fanno unload prima di `RENDERING_OVERLAYS` e tolgono le verifiche VLM opzionali dalla lane Gemma. Le ultime run certificate non hanno riportato `PROVIDER_TIMEOUT`.
3. **Budget aggiornato sulle run più recenti** (tutte le scene devono restare tra 400 e 700 parole):
   - `pt-BR R6`: `526/459/555/572/525` — conforme.
   - `PL R6`: `430/425/466/414/414` — conforme.
   - `RU R5`: `448/445/413/449/470` — conforme.
   - `TR R4`: `458/416/471/402/428` — conforme.
   - `ID R5`: `426/438/534/495/490` — conforme, ma job fallito al gate visuale (ticket 34).
   - `DE R3`: ancora 4/5 sotto soglia; payload `DE R4` preparato con target 700 e min/max 400–700.
4. **Leak Vulkan ancora aperto**: il diff locale `Chronon3d` aggiunge il retirement delle superfici `JobPersistent` non più referenziate. La prima build test completata aveva Vulkan disabilitato e quindi non includeva il test aggiunto; non viene conteggiata come verifica. La build `linux-video-test` con Vulkan ON ha poi rilevato che il materializer non è un membro di `Impl`; il codice è stato spostato nella `VulkanSurfaceAuthority`, che ne è proprietaria. La build/test mirata è ripartita; fix non ancora nel daemon live.

Evidenza storica dei timeout e dei run sotto-budget:
   - `pt-BR` r4 (`job_1796159794630550415_778d1c79`) ha impiegato **35m 17s**.
   - I job `job_1796159433297257188_23017d57` (`pt-BR` r3), `job_1796162985917067372_6d77d50e` (`pl` r2) e `job_1796167341472441018_58d685a7` (`de` r2) sono falliti in `GENERATING_SCENE_TEXT` con `PROVIDER_TIMEOUT` dopo `3m0s`.
5. **Violazione storica del requisito editoriale 400–700 parole/scena**: i primi retry avevano payload ridotti e master fuori specifica:
   - **PL r5** (`1a786249`): `291 / 287 / 336 / 284 / 410` (4/5 scene < 400)
   - **RU r2** (`11dfab7c`): `279 / 284 / 309 / 281 / 286` (5/5 scene < 400)
   - **TR r1** (`1ce85f2b`): `273 / 304 / 319 / 310 / 291` (5/5 scene < 400)
   - **ID r2** (`ebed47f0`): `334 / 340 / 327 / 456 / 391` (4/5 scene < 400)
   - **DE r3** (`e71005e7`): `319 / 316 / 292 / 386 / 404` (4/5 scene < 400; `DE r1` `9c9cb91f` era invece `543/594/487/536/519`).

## Correzione richiesta

- **Handoff VRAM esplicito**: invece di affidarsi solo al timer passivo `keep_alive=2m`, scaricare esplicitamente il modello Ollama (`keep_alive: 0`) al termine della fase `GENERATING_SCENE_TEXT` (o immediatamente prima di avviare il render GPU degli overlay) e mantenerlo caldo durante tutte e 5 le scene del job.
- **Analisi ritenzione superfici Vulkan in Chronon3d**: investigare perché `surfaces.physical_surfaces=357` (`job_persistent=351`) rimangono allocati tra job consecutivi sulla RTX A4000 e assicurare rilascio deterministico tra run.
- **Rispetto rigoroso del budget 400–700 parole**: ripristinare `segment_words: 600–670` (o correggere il floor silenzioso `target * 0.60` in `internal/capabilities/scripts/usecase/gencore/segment_validation_rules.go:105` quando `min_words` è esplicito) e tarare il timeout per segmento per lingue non-latine (`ru`, `tr`, `pl`) senza tagliare la lunghezza narrativa.

## Criteri di accettazione

- Zero errori `CompositeNode` framebuffer / VRAM durante 5+ run sequenziali consecutivi.
- Zero `PROVIDER_TIMEOUT` su `gemma4:e4b` con 5 scene × 400–700 parole.
- Tutte e 10 le lingue certificate hanno **ogni scena narrata compresa tra 400 e 700 parole**.

### Checkpoint live — 2026-12-02 11:17 UTC

- ID R6 (`job_1796209997092807501_f1b69534`) è fallito in `GENERATING_SCENE_TEXT` con `PROVIDER_TIMEOUT` a 3 minuti; nessuna scena né overlay è stata prodotta.
- Root cause ambientale osservata: `chronon3d_cli` inattivo tratteneva 10.607 MiB sulla RTX A4000 da 16.376 MiB; `ollama ps` era vuoto e Gemma 7.5B non entrava in GPU. Riavviando `chronon3d.service` a job terminato, la memoria è scesa a 145 MiB. Il daemon è ripartito col binario precedente; il nuovo lifecycle finalizer resta da compilare e testare.
- `ollama run gemma4:e4b` ha risposto `OK`; retry ID R6 `job_1796210282121182876_503ee55c` è poi riuscito: 5 scene `408/407/575/533/497` parole, tutte nel budget. Restart temporaneo ha mitigato il consumo VRAM, ma non sostituisce il fix lifecycle Chronon3d.
- Build del test Vulkan ripresa sul preset con Vulkan ON; raggiunte 150/401 unità compilate. La build non è ancora completata; test e deploy del nuovo daemon sono ancora pending.
- Per non contendere CPU alla certificazione DE R4 (`job_1796211038012588171_95f7ff76`), la build è stata sospesa a 150/401 unità. Test mirato e deploy restano aperti.
- DE R4 ha prodotto TTS `501/530/395/438/491` parole; una scena resta sotto il minimo 400 e il gate del job è ancora pending. Se il gate la respinge, il retry dovrà dare un margine sopra il minimo (non puntare a 400 esatte).
- Payload DE R5 di retry preparato (non inviato): mantiene strict e il vincolo tecnico 400–700, ma chiede esplicitamente 520–680 parole con target 600 per lasciare margine al conteggio finale.
- DE R4 è terminato `SUCCEEDED`, ma non certificabile: TTS `501/530/395/438/491`, una scena sotto 400. Drive video ancora in pending. Il retry R5 verrà inviato dopo il deploy del disambiguamento Roma→Rom.
- Il fix `Roma`→`Rom` è live nel build `f14e26475`; test package mirato e pre-commit build/vet passano. DE R5 (`job_1796211751127335930_c84fbb0b`) è partito, prompt 520–680 parole per aumentare il margine; esito ancora pending.
- TTS DE R5: `529/473/680/496/581`; tutte le scene entro 400–700. Render mappe/overlay e gate finale ancora pending.
- DE R5 (`job_1796211751127335930_c84fbb0b`) è fallito in `COMPILING_AUDIO`: `max_gap=28.157s` supera 25s con cap 4 frasi/scena. DE R6 (`job_1796212045820788517_12625b0e`) è stato inviato con `max_phrases_per_scene=10`, `max_phrase_overlays=50`, short=6, long=4; risultato pending.
- DE R6 (`job_1796212045820788517_12625b0e`) ha prodotto TTS `513/443/584/484/562`, tutte entro il budget; ha completato render e gate (`SUCCEEDED`) e il video è stato pubblicato su Drive. Il problema `max_gap` è chiuso con cap 10 frasi/scena; restano soltanto i falsi pin DE `Dauer` e PL `Derby` per la certificazione mappe.

### Chiusura budget — 2026-12-02 11:59 UTC

- **PL R7** (`job_1796213118825707318_4c99b86c`): scene `429/427/412/436/420`, mappe `Rzymem`/`Curva Sud`/`Rzymie`, pubblicata su Drive `13x4ESpQd0hGxhzB4UJBx29_Y0MFwrNJJ`.
- **DE R8** (`job_1796214734393528033_5dd1ef99`): scene `523/489/489/524/509`, mappe Roma/Curva Sud conformi, pubblicata su Drive `102b0J_uITEIjj4V2UfCHjAiF5XpYr4As`.
- Con PL e DE conformi, **tutte e 10 le lingue** dispongono di una run `SUCCEEDED` con intro localizzata e ogni scena narrata in 400–700 parole. Il criterio editoriale del ticket è quindi soddisfatto.
- **Residuo aperto:** il retirement deterministico delle superfici `JobPersistent` è nel commit `Chronon3d` `ed8ccdb7b`, pulito e allineato a `origin/main`. Il deploy sul **Producer 77** è stato eseguito il 2026-12-03 (vedi sotto); resta la certification VRAM (5+ run sequenziali senza `CompositeNode`/framebuffer errors), che richiede run live e non è verificabile offline.

### Deploy del retirement Vulkan sul Producer 77 — 2026-12-03

- `chronon3d_cli` ricostruito da `ed8ccdb7b` con `JOBS=6 ./build-fast.sh video-dev` (590/590 step, exit 0), `strip --strip-debug`: **231.531.552 byte**, stessa forma del binario precedente (231.531.280, `not stripped`, senza `debug_info`).
- Backup del precedente in `/usr/local/bin/chronon3d_cli.pre-20261201-1741`; installato il nuovo in `/usr/local/bin/chronon3d_cli`, sha256 `639d746468dd0b82…` identico al file costruito.
- `systemctl restart chronon3d` alle 09:33Z: unit `active`, probe GPU `NVIDIA RTX A4000` (interop, NVDEC, NVENC, NV12/H.264/HEVC/AV1), 52 composizioni registrate, socket `/run/chronon3d/chronon.sock` in ascolto; nessun render in corso al momento del restart (log del daemon fermo alle righe di avvio).
- **Ancora da fare:** la certificazione VRAM vera e propria (5 run sequenziali senza `CompositeNode`/framebuffer errors). Il deploy rende la prova eseguibile, non la sostituisce.
