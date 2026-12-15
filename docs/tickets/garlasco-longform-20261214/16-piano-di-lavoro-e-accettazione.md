# Piano di lavoro e criteri di accettazione — Garlasco longform

**Obiettivo:** individuare e correggere i difetti accertati nella serie Garlasco senza rigenerare alla cieca dieci video, quindi certificare un canarino audiovisivo prima di qualsiasi nuova serie.

## Checklist principale

- [x] **P0 — Baseline verificata.** Checkout attivo `89fc555ddcb05e3ba75ed04ef05702df536bcbc5`; servizio installato `c2a6551fe`, pulito e pronto. Il servizio segnala un job in esecuzione: non riavviare né distribuire mentre resta attivo.
- [x] **P0 — Difetti editoriali misurati.** I dieci payload hanno 23 scene con audio originale ciascuno; gli epiloghi vanno da 1.778 a 3.254 parole. Vedi ticket 03.
- [x] **P0 — Limite della prova vocale registrato.** Le richieste osservate riportano Giuseppe `-12Hz`, ma il controllo per richiesta non certifica l'artifact associato al piano consegnato. Il fan-out salta ogni `AudioReference` con ID, senza controllare il profilo. Vedi ticket 04 e 11.
- [x] **P0 — Guardia di resume TTS.** Propagati fingerprint canonico, run ID di sintesi e SHA-256 dell'artifact all'AudioReference/checkpoint. I checkpoint legacy, incompatibili, mancanti o modificati vengono eliminati e risintetizzati; `force_refresh` invalida i checkpoint di run precedenti senza duplicare il lavoro appena fatto nello stesso run. Test compatibile, mismatch profilo, hash alterato, legacy e force refresh passati.
- [ ] **P0 — Identità TTS fino al master/video.** Fingerprint e SHA sono ora inclusi negli eventi del piano e quindi nella chiave cache del master; per i final job la corrispondenza piano → riferimento → percorso risolto → byte viene validata prima del riuso/render. Resta da portare la prova nel manifest di consegna e verificare sui byte effettivi i quattro stadi (grezzo, post-processato, master, traccia muxata), quindi produrre/ascoltare il canarino. I vecchi dieci video non sono certificati da questa modifica.
- [ ] **P0 — Prova acustica riproducibile.** Salvare e confrontare hash e profilo dell'output TTS grezzo, post-processato, master e traccia estratta dal video; aggiungere fixture di confronto con stessa frase e profili diversi. Non dichiarare uniformità solo dai log o dalla stima F0 di frasi diverse.
- [x] **P0 — Mix senza doppia voce (guardie codice).** Aggiunte validazioni pre-render: `ValidateAudioLayerSeparation` e `ValidateFixedMediaAudioCoverage`; i test certificano clip protette, layer non autorizzati e scene fixed senza audio. Payload Ep.01 usa `voiceover_only`; resta la verifica d'ascolto sull'MP4.
- [x] **P0 — Budget editoriale (payload e piano misurato).** Preflight limita raccordi a 45 parole, clip a >=25 minuti dichiarati e outro a 1.500–2.300 parole stimate. Gate sul piano compilato richiede 35–50 minuti totali, 25–32 minuti clip originali udibili, almeno 25 placement e 10–15 minuti di epilogo TTS. La prova effettiva sarà il canarino Ep.01.
- [x] **P0 — Intro multi-clip a durate diverse.** Fix `finalJobFixedClipPlacement` presente nel checkout; test unitari esistenti coprono finestre diverse.
- [ ] **P0 — Certificare il binario per intro multi-clip.** Fixture/canarino con cinque clip di durata diversa; controllare ordine, somma durata e audio originale sul piano finale e sull'MP4.
- [ ] **P0 — Riutilizzo della stessa sorgente su più placement.** Verificare identità separata sorgente/placement/render artifact e test con una clip visuale ripetuta con finestre diverse.
- [ ] **P0 — Griglia finale audio/video.** Riprodurre il difetto di 2–3 frame con piano completo, FPS razionale e durata AAC riproducibile; correggere il calcolo alla radice senza allargare la tolleranza.
- [ ] **P1 — Artifact mancante sul bridge.** Tracciare receipt Producer, registry Master, object storage e worker; aggiungere fixture di errore e recupero sul medesimo artifact.
- [ ] **P1 — Retry dello stesso episodio.** Garantire che il retry tecnico mantenga testo e identità editoriale senza indebolire il controllo di duplicati fra episodi distinti.
- [x] **P0 — Test e gate di codice/documentazione.** Suite `go test ./internal/capabilities/scripts/... ./internal/capabilities/audio/... ./internal/capabilities/voiceover/service ./internal/app/modules/voiceover -count=1`, `make verify-static`, `scripts/ci/check-tickets.sh` e `git diff --check` verdi dopo gli ultimi cambi. Il test fixed-media multi-clip ora usa tre render certificati con indici e finestre espliciti, come il percorso runtime.
- [ ] **P0 — Gitleaks e gate completo.** `make verify-agent` si arresta nel sottogate gitleaks, che segnala contenuto sensibile nel file operativo non tracciato `ops/jobs/saggezza_carminati_stock_20261215/run_stock.sh`; file e contenuto sono stati lasciati intatti. Il gate completo resta da ripetere dopo la bonifica di quel file da parte del suo proprietario.
- [ ] **P0 — Canary editoriale.** Payload Ep.01 pronto, con 32 placement originali e 25:16 dichiarati, epilogo 1.810 parole (stima 12:02), raccordi 22–32 parole, mix `voiceover_only`, preflight API `ok:true`. Dopo il deploy inviare soltanto questo video, misurare i secondi reali di clip/TTS/outro e chiedere l'approvazione utente; gli altri nove restano fermi.
- [ ] **P0 — Distribuzione.** Solo a job attivi zero: costruire il nuovo binario da checkout pulito, installarlo, verificare SHA, `/health`, `/ready`, commit e assenza di modifiche locali. Poi eseguire il singolo episodio canary e verificare i byte audio effettivamente muxati.

## Regole di chiusura

Un ticket è chiuso solo quando il criterio è riproducibile nel codice o supportato da una verifica live registrata. I log di input non dimostrano la proprietà dei byte finali. Le verifiche d'ascolto devono nominare file, intervalli e hash; i controlli automatici devono confrontare gli artifact effettivamente collegati al piano.

## Registro esecuzione

| Data UTC | Azione | Esito |
| --- | --- | --- |
| 2026-12-15 | Baseline checkout/runtime e dieci payload verificati | Completata; al controllo iniziale runtime `c2a6551fe`, checkout `f3245859f`; i valori precedenti sono storici, non lo stato deploy finale |
| 2026-12-15 | Provenienza TTS dei dieci output verificata | In corso; i log registrano solo il profilo richiesto, non attestano gli artifact legati al piano finale |
| 2026-12-15 | Propagazione del fingerprint canonico e guardia checkpoint | Implementata; `go test ./internal/capabilities/scripts ./internal/capabilities/voiceover/service ./internal/app/modules/voiceover -count=1` PASS; `git diff --check` PASS |
| 2026-12-15 | Binding TTS nel piano e cache del master | Implementato; eventi del piano includono fingerprint+SHA e il final job valida byte e asset table prima di riuso/render; test/gate finali in corso |
| 2026-12-15 | Criterio finale canary/editoriale aggiornato su richiesta utente | Un solo episodio completo dopo il deploy; ~25–30 min clip originali udibili + ~10–15 min epilogo; attesa della revisione prima degli altri nove |
| 2026-12-15 | Guardie audio/editoriali prima del render | Implementate e testate in pacchetti dedicati; clip originali misurate come placement/eventi, epilogo misurato in microsecondi nel piano |
| 2026-12-15 | Regressione render fixed-media multi-clip | Test fixture allineata ai metadati placement/window prodotti da `runner_fixed_render.go`; test e suite scripts/audio/voiceover PASS |
| 2026-12-15 | Gate statici e ticket | `make verify-static`, `scripts/ci/check-tickets.sh` (19 file), `git diff --check` PASS |
| 2026-12-15 | Payload canary Ep.01 | Preflight API `ok:true`; 51 ingressi, 32 clip originali per 25:16, outro 1.810 parole; nessun job ancora inviato |
| 2026-12-15 | Gate repository, drain runtime | `make verify-agent` resta bloccato dal finding gitleaks nel file operativo non tracciato `ops/jobs/saggezza_carminati_stock_20261215/run_stock.sh`, lasciato intatto. Ultima verifica live: `/ready` 200 ma due job non-Garlasco attivi (`youtube_clip.extract`, `asset.text.materialize`); deploy/restart rinviati finché terminano |
