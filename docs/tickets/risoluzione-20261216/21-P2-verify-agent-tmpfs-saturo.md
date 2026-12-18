# 21 — [P2] La cache di RenderingGen satura /tmp e blocca verify-agent

**Data:** 2026-12-17  
**Stato:** PREFLIGHT SPAZIO NEL RUNNER IMPLEMENTATO E TESTATO il 17/12; migrazione cache del worker live resta operativa.

## Evidenza

La prima esecuzione di `make verify-agent` ha completato
`verify-foundation`, `gitleaks` e `go vet ./...`. In
`go build ./...` il linker ha restituito `mapping output file failed:
no space left on device` per più binari, inclusi server, worker e velox.
Dopo il fallimento `df -hP` ha misurato `/tmp` a 94% (507 MiB
disponibili su tmpfs da 8 GiB), mentre `/var/tmp` aveva 41 GiB liberi.
Gli inode erano disponibili. `GOTMPDIR` risultava vuoto.
Il worker RenderingGen usa percorsi sotto `/tmp/renderinggen/jobs`
mentre il build Go usa temporanei sotto `/tmp`.

Una misurazione successiva ha mostrato `/tmp` al 100%, con 28 MiB liberi
e due render in corso. `du` attribuisce circa 7,5 GiB a
`/tmp/renderinggen/cache` e 39 MiB al workspace dei job. Il live punta
`artifact_store.local_cache_dir` al tmpfs e non dichiara `l2_max_bytes`.
Il [default del worker](../../../../RenderingGen/renderinggen/internal/config/config_defaults.go)
per `L2MaxBytes` è 40 GiB, superiore alla capacità dell'intero volume qui
montato. I due processi di render erano ancora attivi alla verifica.

## Soluzione passo per passo

1. Prima del gate, controllare byte e inode sui filesystem effettivi
   di `TMPDIR`, `GOTMPDIR`, worktree e cache compilatore. Verificare
   la presenza di job live. Lasciare intatti spool, log e artefatti
   dei processi in corso.
2. Per rilanciare il gate, creare una directory temporanea privata
   su un filesystem con spazio sufficiente. Impostare entrambe le
   variabili per quella invocazione soltanto. `GOTMPDIR` indirizza il
   work dir Go e `TMPDIR` copre linker e subprocess. Il percorso
   breve riduce anche rischi nei test con socket Unix.

   ```bash
   verify_tmp=$(mktemp -d /var/tmp/velox-verify.XXXXXX)
   TMPDIR="$verify_tmp" GOTMPDIR="$verify_tmp" make verify-agent
   verify_status=$?
   rmdir "$verify_tmp"
   test "$verify_status" -eq 0
   ```

   Se `rmdir` segnala contenuti residui, ispezionare la sola directory di
   quel run. Preservare i log e gli artefatti necessari al debug.
3. Per chiudere il problema in modo durevole, configurare temporanei
   del runner di verifica su un volume esplicito con controllo
   preventivo di spazio. Dimensionare la soglia da un build completo
   misurato, includendo il picco del linker con la concorrenza
   configurata. La diagnostica deve indicare filesystem, spazio
   richiesto e disponibile prima di iniziare il gate. Tenere la
   nuova configurazione nel runner o nel runbook di verifica.
4. Risolvere la causa lato worker con un deploy drenato. Verificare
   il budget effettivo di cache e il volume destinazione. Configurare
   `artifact_store.local_cache_dir` su un disco con spazio utile misurato
   (il default è `/var/lib/renderinggen/cache`) e un `l2_max_bytes`
   che lasci margine a workspace, build e altri servizi co-residenti.
   Impostare il temporaneo del worker su un filesystem capiente per il
   [fallback degli oggetti L3 più grandi](../../../../RenderingGen/renderinggen/internal/storage/storage.go)
   e dimensionare `workspace.root` sui picchi di tre corsie. Il volume
   di root aveva 41 GiB liberi durante la verifica, quindi un budget L2
   di 40 GiB lì lascerebbe margine insufficiente.
5. A coda drenata creare le directory per l'utente del servizio e
   verificare che il backend L3 possa servire un oggetto noto. Partire
   su una cache nuova, oppure migrare gli oggetti verificati seguendo
   il percorso di gestione del worker. Dopo il riavvio controllare
   readiness, parità corsie, cache hit/miss, evizioni, tempi di fetch e
   spazio libero su entrambi i volumi. Provare un render a cache fredda
   e uno a cache calda. Recuperare lo spazio della vecchia directory con
   retention approvata solo dopo aver escluso riferimenti attivi. Per
   rollback conservare il worker e la configurazione precedenti, con
   un budget compatibile con la capacità del volume effettivo.

## Esito della verifica del 17/12

Rilancio con `TMPDIR` e `GOTMPDIR` dedicati su `/var/tmp`.
`verify-foundation`, `verify-static`, componenti impattati e parità
lessicale completati, exit 0. La configurazione e la capacità della
cache del worker restano il lavoro operativo da chiudere.

## Prova di chiusura

- `make verify-agent` completa con exit 0 mentre il worker ha job
  attivi, con directory temporanea su un volume capiente.
- La verifica successiva parte dalla configurazione ordinaria
  del runner, usa il volume previsto e completa con exit 0.
  Una fixture con spazio insufficiente fallisce prima della
  compilazione e identifica il filesystem saturo.
- Sotto carico a tre corsie la cache rispetta il budget, lo spool
  ha margine al picco e i primi due render dopo il cambio completano
  senza errori di capacità o perdita di artifact.

## Aggiornamento 2026-12-17 — preflight spazio nel runner

- Nuovo wrapper `scripts/ci/verify-with-tmp.sh`: controlla byte e inode del
  filesystem di `VELOX_VERIFY_TMP_ROOT` (default `/var/tmp`) prima di compilare,
  fallisce con diagnostica filesystem/mount/available/required se insufficiente,
  crea una directory privata, esporta `TMPDIR` e `GOTMPDIR`, esegue il comando e
  ripulisce in caso di successo.
- `make verify-agent` ora esegue i prerequisiti dentro il wrapper; soglie
  regolabili con `VELOX_VERIFY_MIN_FREE_BYTES` (default 4 GiB) e
  `VELOX_VERIFY_MIN_FREE_INODES`.
- Self-test `scripts/ci/test-verify-with-tmp.sh` e target
  `make verify-agent-tmp-selftest`: copre successo e fixture di spazio
  insufficiente che fallisce prima di eseguire il comando nominando il
  filesystem.
- `config.yaml` del repository punta già `local_cache_dir` a
  `/var/lib/renderinggen/cache` con `l2_max_bytes` 40 GiB; sul worker live la
  configurazione va ancora migrata fuori da `/tmp` a coda drenata (passo
  operativo, processi attivi non toccati).

Verifica: `bash scripts/ci/test-verify-with-tmp.sh` PASS.

## Cosa resta da fare (operativo worker live, 17/12)

Il preflight del runner è fatto e testato. Resta la migrazione del worker, da
eseguire **senza toccare i due render ancora attivi**:

1. **Attendere/drenare.** Verificare che i job RenderingGen attivi siano
   terminati prima di cambiare configurazione o riavviare il worker. Non
   cancellare spool, log o cache con riferimenti attivi.
2. **Misurare il volume destinazione.** Controllare spazio reale e picco atteso
   di tre corsie; il root aveva circa 39 GiB liberi, quindi `l2_max_bytes=40
   GiB` non lascia margine. Scegliere un budget compatibile (per esempio
   lasciando spazio a workspace, build e servizi co-residenti) e configurare in
   `/etc/renderinggen/renderinggen.yaml`:
   - `artifact_store.local_cache_dir` su un disco capiente (default
     `/var/lib/renderinggen/cache`, non `/tmp`);
   - `l2_max_bytes` coerente con la capacità misurata;
   - temporaneo del worker e `workspace.root` su filesystem adeguato ai picchi
     di tre corsie.
3. **Preparare directory e servizio.** Creare le directory per l'utente del
   servizio, verificare che il backend L3 serva un oggetto noto, partire da
   cache nuova oppure migrare gli oggetti verificati seguendo il percorso di
   gestione del worker.
4. **Riavvio e verifica.** Dopo il riavvio controllare `/ready`, parità corsie
   (3/3), hit/miss, evizioni, tempi di fetch e spazio libero su entrambi i
   volumi; eseguire un render a cache fredda e uno a cache calda.
5. **Recupero spazio e chiusura.** Solo dopo aver escluso riferimenti attivi e
   con retention approvata recuperare lo spazio della vecchia directory
   `/tmp/renderinggen/cache`. Verificare infine `make verify-agent` con worker
   attivo e configurazione ordinaria del runner. Rollback: conservare worker e
   configurazione precedenti con un budget compatibile con il volume effettivo.
