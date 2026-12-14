# Piano esecutivo: ridurre lavoro ripetuto e attese

**Baseline:** report operativo del 2026-12-14  
**Stato:** in esecuzione  
**Repository:** PipelineGen `refactored/` (repository attiva)

## Obiettivo

Ridurre lavoro eseguito e wall time senza cambiare durata richiesta, target
parole, risoluzione, qualità audio o correttezza di tagli e overlay. Ogni
risparmio richiede una misura prima/dopo confrontabile. Le fasi sovrapposte non
si sommano; un contatore assente non equivale a zero.

## Wave 0 — Baseline e protezione del workspace

- [x] Confermato che `refactored/` è il codice attivo e rilevato il worktree
      preesistente.
- [x] Preservate le modifiche locali già presenti; nessuno snapshot modificato.
- [x] Registrati i dati riferiti: script freddo 1250 s e caldo 366 s (non
      confronto controllato); staging YouTube 258 s medi, fanout 78 s medi;
      17 warning non provano 17 job né byte riscaricati.
- [ ] Per ogni nuova misura live salvare fixture, commit, stato cache, comando
      e output grezzo; ripetere tre run comparabili quando possibile.

## Wave 1 — Evitare render destinati a fallire

- [x] Preflight CAS: aprire ogni file locale con identità del servizio Producer
      e verificare la risoluzione del path prima del render. Procedura:
      [ticket 13](13-preflight-cas-permessi.md). Restano replay live e consumer
      remoto Worker 57, che richiede un controllo sul Worker stesso.
- [x] Preflight sottotitoli: il codice window-aware e i test sono già presenti
      ([ticket audit 01](../audit-2026-12-09-strutturale/01-finestra-cue-sottotitoli.md));
      resta replay live del payload reale.
- [x] Certificare finestra e durata da timebase/frame count: fix e test già
      presenti ([ticket audit 12](../audit-2026-12-09-strutturale/12-window-past-source-durata-non-frame-allineata.md));
      resta replay live della sorgente anomala.
- [ ] Testare che gli errori deterministici terminino prima di `generate`, con
      codice errore e asset/finestra diagnosticabili.

## Wave 2 — YouTube

- [x] Cache parziale: pianificare solo miss preservando gli indici; test
      package usecase passato. Dettagli: [ticket 09](09-youtube-cache-parziale.md).
- [ ] Misurare fixture live 10 hit + 2 miss: blocchi, byte, clip e wall time.
- [x] Sopprimere i download per-segmento dopo un fallimento dello staging
      condiviso; preservare la causa dei timeout tipizzati:
      [ticket 10](10-youtube-fallback-errori-e-budget.md). La classificazione
      strutturata di tutte le cause yt-dlp e il benchmark restano aperti.
- [ ] Riutilizzare staging valido e non riscaricare byte per un errore di probe.
- [x] Fare partire il taglio per blocco pronto preservando receipt e limiti;
      test controllato a due blocchi passato. Resta benchmark live. Dettagli:
      [ticket 11](11-youtube-fanout-incrementale.md).
- [ ] Verificare ForceKeyframes, SourceWindow, preroll e offset prima di
      cambiare codifica/taglio. Se i confini non sono certificati, mantenere il
      percorso corrente.
- [ ] Benchmark cold, warm, cache parziale e fallback con stessi input.

## Wave 3 — Render localizzati e final job

- [ ] Verificare che fingerprint render contenga solo sorgente, finestra,
      sottotitoli, effetti, profilo e revisione renderer che cambiano i byte.
- [ ] Separare render queue, GPU execution, download/encode, hit/miss e frame
      riusati; non interpretare somme di chiamate Gemma parallele come wall time.
- [ ] Misurare concorrenza 1–4 su fixture identica e isolata; scegliere per
      frame/s complessivi, non per numero di processi avviati.
- [ ] Certificare bitstream prima del packet copy e misurare segmenti copiati,
      encodati e fallback lane.
- [ ] Tenere `PlacementTag` fino al canary Master 51 / Worker 57: 10 placement,
      un artifact fisico, zero remux/upload duplicati, durata e frame corretti.
      **Bloccato da repository e ambiente esterni.**
- [ ] Prima di modificare il fallback dell'intero piano, provare la negoziazione
      anticipata della lane sulle stesse sorgenti.

## Wave 4 — Audio e letture ripetute

- [x] Nel worktree esiste già un fix per saltare il probe post-silence quando
      l'edit map certifica la durata; la modifica era preesistente e non è stata
      alterata in questa wave.
- [ ] Tracciare gli usi MD5 legacy; eliminarlo solo se nessun consumer lo usa
      per cache, verifica o persistenza.
- [ ] Se MD5 e SHA-256 servono entrambi, calcolarli nello stesso stream e
      verificare i contratti dei consumer.
- [ ] Riusare edit map, fatti audio, loudness e decode; stream copy solo per
      audio canonico senza trasformazioni richieste.
- [ ] Fondere decode/encode solo dopo test di sample count, priming AAC,
      continuità, ducking, BGM/SFX e transizioni.
- [ ] Misurare processi, decode, encode, probe, hash e wall time prima/dopo.

## Wave 5 — Risorse, telemetria e certificazione

- [ ] Usare le resource class presenti per proteggere video attivo/audio,
      download necessari, YouTube, prewarm e manutenzione.
- [ ] Misurare thread/processi FFmpeg totali, non solo job concorrenti.
- [ ] Aggiungere metriche solo dove manca un equivalente; distinguere `0` da
      `non misurato`.
- [x] Test YouTube/acquisition/media, script e wiring; race su YouTube/acquisition/media,
      `git diff --check` e `TMPDIR=/var/tmp make verify-agent` passati il
      2026-12-14; output finale `agent development verification passed`.
- [ ] Eseguire benchmark cold/warm identico, resume ed errore deterministico;
      verificare frame, audio e sottotitoli finali.
- [ ] Aggiornare ticket con comando, commit, fixture, output grezzo e confronto;
      non segnare target prestazionali come raggiunti senza misurazione.

## Verifiche fuori dal repository

Verifica del binario BrainRust distribuito, benchmark GPU Chronon3d/RenderingGen,
telemetria remota e canary Master 51/Worker 57 dipendono da repository/servizi
non contenuti qui. Non rimuovere workaround di placement prima del canary.

## Stato corrente

- Ticket 01–08 risultano già marcati completati lato codice nei documenti
  presenti nel worktree; restano scrape e nuove misure live.
- Ticket 09 implementato e test package passato; resta la misura live.
- Ticket 11 implementato e test package passato; resta la misura live.
- Ticket 10 è parzialmente risolto: nessun fallback per-segmento moltiplicato
  dopo staging tentato; classificazione strutturata delle cause yt-dlp e misura
  tentativi/byte restano aperte.
- Ticket 13 ha il gate locale con `open`, diagnostica asset/SHA e test POSIX;
  il binario Producer live non è stato ricostruito o riavviato e il Worker
  remoto resta da verificare.
- Deploy PipelineGen completato e verificato sul commit
  `195d2387d11132953a75c9c5b9af9ccecbd3cb8e`: `/health` e `/ready` 200,
  `git_dirty=false`, PID 178679 e SHA live uguale al binario installato
  (`d8d8f6a1cb77d82491d3bdc04f77af56ec3f1078e190c8b72a2504b299661cca`).
  Il manifest BrainRust è fresco sul commit
  `3884343f8fdf506784536bdcc5230935f7cd75ee`; dettagli nel ticket 16.
- Il preflight-only del payload Garlasco post-deploy passa e non ha inviato job.
  Nessun benchmark pre/post è stato eseguito: non si dichiara alcun risparmio
  prestazionale live.
- BrainRust: le correzioni mirate a bitstream canonico, binding percentuali e
  binding UD russo/indonesiano passano i test interessati. La suite completa è
  bloccata dalla fixture di entità italiana preesistente (ticket 15), riprodotta
  sia in modalità fallback sia con GLiNER. Non segnare la suite completa come
  verde. Il build release BrainRust è completato e il manifest corrisponde al
  commit `3884343f8fdf506784536bdcc5230935f7cd75ee`; `make verify-rust-binary`
  passa.
- PipelineGen: il clean-tree gate ha rifiutato il build nel worktree operativo;
  il build finale è stato eseguito dal commit `195d2387d` in un checkout pulito.
  I primi restart sono stati rifiutati in sicurezza mentre c'era un job attivo;
  dopo drain completo deploy e identità live sono stati verificati. Dettagli
  nel [ticket 16](16-deploy-clean-build-e-drain.md).
- Nessun risparmio live è dichiarato. Dettagli nei
  [ticket 14](14-brainrust-test-regressions.md) e
  [ticket 15](15-brainrust-fixture-entity-italia.md).
