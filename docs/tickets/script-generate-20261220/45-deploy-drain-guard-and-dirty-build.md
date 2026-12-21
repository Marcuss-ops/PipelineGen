# SG-45 · Deploy bloccato da drain guard (`youtube_clip.extract`), `dirty_build` su `/ready` e file untracked ignorati

**Stato:** Aperto  
**Priorità:** P0  
**Area:** `scripts/systemd/pipelinegenctl`, `internal/platform/httpserver/transport/health.go`, procedura di release  
**Correlati:** SG-15 (release isolata), SG-43 (permessi lock), SG-31 (figli di v21 non cancellati)

## Problema ed evidenza verificata

Durante i tentativi di deploy dei fix del 20 dicembre (righe 45259–45386, 55943, 69449–70342 di `codex-session-01a29378-35e1-7f11-9e14-56f18d9c063b.md`), la messa in produzione di fix urgenti ha subito quattro blocchi distinti:

1. **Gate `clean-tree` bloccato da directory untracked ignorata (`king_azoulay_piertv_20261220/`)**:
   - Lo stash normale (`git stash push`) ignorava quella directory locale, facendo fallire ripetutamente il build di deploy e costringendo a uno stash con file ignorati (operazione lenta e rischiosa sui file di lavoro).
2. **Gate locale di `push` che rifiuta branch diversi da `main`**:
   - Isolare il commit `fe8e78138` su un branch dedicato è stato rifiutato; è stato necessario preparare un clone/checkout pulito di `main`, applicarvi il solo commit ed eseguire `make verify-main` manualmente perché il clone pulito non ereditava l'hook locale.
3. **`dirty_build` su `/ready` che ha fatto fallire `restart-verify` e il canary Drive**:
   - In `internal/platform/httpserver/transport/health.go` (righe 376–381), se `identity.GitDirty == true`, `/ready` risponde `503` con `"ready_blocked_by": "dirty_build"`.
   - Durante il deploy del fix Go di timeout (`321d43280`), la prima build è stata marcata `dirty`, il servizio si è riavviato caricandola, `/ready` l'ha correttamente bloccata e `restart-verify` ha restituito `FAIL` sul canary Drive. È servito un secondo ciclo completo (commit isolato → rebuild pulita → nuovo wait del drain → secondo restart).
4. **Drain guard bloccato indefinitamente dalla coda `youtube_clip.extract`**:
   - Anche con `script.generate` fermo, i 4 slot di `youtube_clip.extract` continuavano a riprendere nuovi job dalla coda (`6` in coda, alcuni in retry), impedendo al contatore `RUNNING` di scendere a `0`.
   - Il binario nuovo è rimasto su disco in attesa per lunghi intervalli mentre i vecchi job clip di v21 continuavano a girare (e persino a caricare MP4 intermedi su Drive, vedi SG-31).

## Causa radice

1. Il flusso di release confonde due concetti diversi: **worktree di sviluppo/payload operativi** e **worktree di build di produzione**.
2. La compilazione avviene sul repo principale (`refactored/`) senza impedire a monte l'installazione di un binario `git_dirty=true` *prima* del restart (viene scoperto solo *dopo* il restart tramite `/ready`!).
3. Il drain guard controlla solo «ci sono job `RUNNING`?», ma non offre una modalità **pause-intake / drain reale** che impedisca ai worker di reclamare nuovi job dalla coda mentre stanno finendo quelli già in corso (altrimenti con una coda >0 `RUNNING` non torna mai a 0!).

## Soluzione passo per passo

1. **Mai compilare release dal worktree sporco principale**:
   - Usare sempre un `git worktree` temporaneo pulito basato sul commit target (`git worktree add --detach /var/tmp/pg-build-<sha> <sha>`), compilare lì e verificare che il binario riporti `git_dirty=false` e il SHA esatto **prima** di copiarlo in `refactored/bin/pipelinegen`.
   - Aggiornare lo script di release (`release-build` / `deploy-release`) per **rifiutare** qualsiasi binario che riporti `git_dirty=true` prima di toccare il binario installato o riavviare systemd.
2. **Separare i file operativi (`ops/jobs/**`, payload, report) dal codice sorgente per il gate `clean-tree`**:
   - Verificare in `.gitignore` e nello script di release se i payload di lavoro non versionati devono stare fuori dal checkout di build (o in una directory esterna configurata via env, es. `VELOX_JOBS_WORK_DIR`), così nessun file locale può mai bloccare uno stash o un deploy.
3. **Introdurre una vera modalità di `drain` (stop claiming) nel worker**:
   - Aggiungere un flag/endpoint admin `POST /api/admin/drain` (o `SIGUSR1` / file sentinella) che:
     1. smetta immediatamente di fare *claim* di nuovi job dalla coda (`youtube_clip.extract`, `script.generate`, ecc.);
     2. lasci terminare solo i job già `RUNNING` fino a `0`;
     3. esponga `draining=true`, `running_jobs` e `queued_jobs` su `/ready` o `/api/admin/status`.
   - Integrare `pipelinegenctl restart` con il drain reale: `enable drain -> wait running==0 (bounded timeout) -> atomic binary swap -> restart -> verify /ready (git_sha == target, git_dirty == false)`.
4. **Rendere esplicito il messaggio di `restart-verify` quando `/ready` fallisce per `dirty_build`**:
   - In `restart-verify`, controllare prima `/ready` e stampare `ready_blocked_by` (`dirty_build`, `final_job_handoff_wired=false`, ecc.) **prima** di lanciare il canary Drive, così non si diagnostica falsamente il canale Drive quando il vero problema è la build identity!
5. **Garantire coerenza dell'hook di verifica nei worktree**:
   - Eseguire il gate CI/verify tramite target `Makefile` canonico (o `core.hooksPath` versionato nel repository) invece di hook locali solo nel clone principale.

## Test da aggiungere

1. Test su script di deploy:
   - Passare un binario finto con `git_dirty=true` e asserire che `deploy-release` esca con errore **senza** sostituire il binario attivo né riavviare systemd.
2. Test Go su `drain` del dispatcher/queue:
   - Con 1 job `RUNNING` e 5 `QUEUED`, attivare `drain`: verificare che il job `RUNNING` termini normalmente e nessuno dei 5 `QUEUED` venga reclamato prima del restart.
3. Test su `restart-verify`:
   - Con `/ready` che risponde `503` + `ready_blocked_by=dirty_build`, verificare che `restart-verify` riporti chiaramente `dirty_build` e non esegua il canary Drive.

## Criteri di chiusura

- [ ] Impossibile installare o riavviare con un binario `git_dirty=true` (controllo pre-swap, non solo post-restart).
- [ ] Drain reale (`stop claiming`) implementato: una coda `youtube_clip.extract` non impedisce più al contatore `RUNNING` di arrivare a 0.
- [ ] Build di release eseguita sempre da worktree pulito staccato dal checkout dei payload di lavoro.
- [ ] `restart-verify` riporta `ready_blocked_by` prima del canary Drive.
