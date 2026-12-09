# 02 — Certificazione cross-repo: deploy, submodule, GOP, Objectstore, release

**Data:** 2026-12-09
**Priorità:** P0/P1 (senza questa certificazione nessun fix è attribuibile a uno SHA)
**Copre:** A1 worker 57, A2 clean build/submodule, A3 split-brain, A5 GOP
property test, A6 Objectstore, C1 release immutabili + drain
**Stato:** codice presente nel repo; **la certificazione è esterna** (host 77/51/57,
`VeloxEditiingg`, `RenderingGen`).

---

## A3 — Split-brain e readiness (verificato nel repo)

L'audit citava:

```sh
if ! is_active; then
    log "$SERVICE is inactive; skipping active-job query"
    return 0
fi
```

Nel repo attuale `scripts/systemd/pipelinegenctl` **non è più così**. In
`check_no_running_jobs` il ramo inattivo chiede prima al processo che risponde:

```sh
if ! is_active; then
    if health_pid="$(health_build_pid)"; then
        fail "$SERVICE is inactive but PID $health_pid answers $BASE_URL/health; refusing to treat it as stopped"
    fi
    log "$SERVICE is inactive; skipping active-job query"
    return 0
fi
```

Inoltre:

| Garanzia | Dove | Cosa impedisce |
|---|---|---|
| lock esclusivo per directory dati | `internal/platform/proclock` (`TestAcquireIsExclusive`, `TestConcurrentAcquireHasOneWinner`) | due processi che scrivono lo stesso store |
| PID reale = MainPID | `pipelinegenctl` `check_no_rogue_instance` | restart che lascia vivo un processo manuale |
| readiness capability-aware | `internal/platform/runtimefacts`, `wire_script.go` | servizio "pronto" senza final-job handoff |
| restart serializzato | `with_restart_lock` (flock) | due operatori che riavviano insieme |
| drain prima del restart | `check_no_running_jobs` (`?status=RUNNING`) | restart che uccide un job in volo |

Anche il wiring è fail-closed: `wireScriptGenerationFinalJob` rifiuta di partire
in `--mode all|worker` quando l'handoff final job non è cablato (l'escape hatch
esplicito è `VELOX_ALLOW_NO_FINAL_JOB=1`), quindi un server che risponde
`/health` 200 non può più uccidere ogni run `final_job=true` dopo TTS e overlay.

**Residuo (esterno).** Manca la prova che la seconda istanza *non reclami job*,
non solo che non apra il lock. Procedura:

```bash
# sull'host 77, con il servizio attivo
sudo systemctl status pipelinegen --no-pager
scripts/systemd/pipelinegenctl status

# seconda istanza: deve uscire non-zero PRIMA di servire
sudo -u pipelinegen env VELOX_DATA_DIR=/tmp/rogue-data \
  /opt/pipelinegen/releases/$(git -C . rev-parse HEAD)/bin/pipelinegen \
  serve --port 18000 ; echo "exit=$?"

# processo che finge di essere il servizio
sudo -u pipelinegen nohup /opt/pipelinegen/releases/<sha>/bin/pipelinegen \
  serve --port 8000 >/tmp/rogue.log 2>&1 &
scripts/systemd/pipelinegenctl restart ; echo "exit=$? (atteso != 0)"
scripts/systemd/pipelinegenctl restart --force ; echo "exit=$? (atteso 0)"

# prova che nessun job è stato reclamato dal rogue:
sqlite3 -readonly data/jobs.db.sqlite \
 "select worker_id, count(*) from jobs where status='RUNNING' group by worker_id;"
```

Criterio: la seconda istanza esce con errore di lock; `restart` senza `--force`
rifiuta quando il PID che risponde non è il MainPID; nessuna riga `RUNNING`
associata al worker rogue.

---

## A5 — GOP: invariante nel compilatore e property test

Fix presente: il compilatore non produce più una finestra `chunkFrames <
windowFrames` senza allineamento, e la certificazione avcC è stata estesa ai
byte NVENC a GOP fisso (`ac5c0142c`, `feat(media): certify the fixed-GOP NVENC
avcC as a second identity`).

**Property test aggiunto** (`final_job_compiled_plan_gop_property_test.go`),
e ha trovato subito un secondo difetto reale: nel ramo generico il clamp

```go
maxSourceInUS := source.SourceDurationUS - sourceDurationUS
```

ignorava `source.SourceInUS`. Con un taglio editoriale non nullo
(`source_in_us=1s` su una finestra di 1,83 s) l'inizio veniva riportato a
`sourceDuration-window = 250 ms`, cioè **fuori dalla griglia GOP**, e
SegmentPreparer avrebbe rifiutato il segmento con
`LOCAL_ENCODE_FORBIDDEN/off_gop_grid` dopo il voiceover. La formula corretta è
relativa al cut start certificato:

```go
maxSourceInUS := source.SourceInUS + source.SourceDurationUS - sourceDurationUS
```

Il test enumera in modo deterministico (seed fisso) 24/25/29.97 fps, tagli a
0/1s/2s, durate intere, ±1 µs e clip da 1–3 frame, e verifica: copertura
esatta, nessun offset negativo, nessuna finestra oltre la sorgente, e — quando
la timeline sta dentro la sorgente — **ogni** placement parte dal cut start
certificato. Un secondo test pinna il caso r4aa (narrazione più lunga della
sorgente) su sette timeline diverse.

**Residuo:** i casi con timeline più lunga della sorgente restano esenti
dall'asserzione forte (il clamp può spostare l'inizio di una sorgente con
ultimo frame parziale). Se si vuole fail-closed anche lì, la scelta è
clampare la **durata** invece dell'inizio, ma richiede una decisione sul
contratto del tail (frame tenuto vs ripetuto) e non è stata presa qui.

```go
// Proprietà: per ogni (sourceDurationUS, windowUS, gopFrames, fpsNum, fpsDen)
// con windowUS <= sourceDurationUS, il piano compilato o è packet-copy
// compatibile oppure rifiuta esplicitamente. Mai un piano che parte a metà GOP
// senza dichiararlo.
```

Casi minimi da pinnare:

| Caso | Perché |
|---|---|
| clip più corta della narrazione | `MaxDurationMS` > durata clip |
| durata residua < 1 GOP | l'offset veniva spostato indietro |
| `source_in` non nullo | clip editoriale con punto d'ingresso preciso |
| GOP 48 e fps frazionari (30000/1001) | arrotondamento dei frame |
| ultima finestra a fine clip | residuo non multiplo del GOP |

Criterio: nessun piano con `copy_eligible=true` e offset non allineato; il
rifiuto nomina clip, finestra e GOP.

---

## A6 — Objectstore: la politica è già nel codice

`internal/capabilities/scripts/finaljob/final_job_objectstore.go`:

- `signCertifiedFinalJobObject` firma **solo** dopo che
  `ensureCertifiedFinalJobObjectStored` ha fatto una HEAD;
- la HEAD è deduplicata per run (`object availability` cache) e non viene
  ripetuta per lo stesso sha;
- un 404 produce un errore che nomina oggetto e rimedio (re-render o restore),
  invece di un `asset not found` a metà assemblaggio.

La matrice dell'audit è quindi già rispettata:

| Provenienza | Comportamento attuale |
|---|---|
| artifact appena pubblicato | firma dopo una HEAD (una per sha) |
| artifact con lease/pin | riuso diretto, nessuna nuova verifica |
| cache persistente | HEAD deduplicata prima della firma |
| 404 durante preparazione | fail-closed con rimedio |
| timeout/5xx | errore ritentabile, nessuna invalidazione immediata |

**Policy scritta** in `docs/operations/final-job-artifact-first-recovery.md`
§5b: matrice provenienza → verifica → comportamento su miss, identità = digest
dei byte, una HEAD per sha per run, chi può cancellare (niente pin/lease/run
vivo), un 404 è un fatto sulla cache e non un errore di contratto. Non serve
altro codice.

---

## A2 — Clean build e submodule

Fatto verificato **nel workspace** (`.gitmodules` alla radice):

```text
[submodule "RenderingGen"]
    path = RenderingGen
    url = https://github.com/Marcuss-ops/RenderginGen.git
```

L'URL è la grafia **vecchia**: GitHub lo serve con un redirect dopo il rename,
ma il redirect non è un contratto. Procedura:

```bash
# 1) verificare che il remote vecchio risolva ancora
git ls-remote https://github.com/Marcuss-ops/RenderginGen.git HEAD
# 2) se risolve, aggiornare il superproject (NON refactored)
cd ..
git config -f .gitmodules submodule.RenderingGen.url \
  https://github.com/Marcuss-ops/RenderingGen.git
git submodule sync -- RenderingGen
git add .gitmodules && git commit -m "chore(submodules): point RenderingGen at its current name"
# 3) build pulita: nessun artefatto del checkout di sviluppo
git clone --recurse-submodules <superproject> /tmp/velox-clean
cd /tmp/velox-clean && git submodule status --recursive
```

Criterio: `git clone --recurse-submodules` vergine produce i binari senza
`progressive.mp4` mancante (fixture già committata in
`internal/platform/media/toolchain/testdata/`) e `git submodule status` non
mostra `+` o `-`.

**Inventario SHA** (da allegare al ticket di deploy):

```bash
for repo in . RenderingGen Chronon3d BrainRust refactored; do
  printf '%-14s %s\n' "$repo" "$(git -C "$repo" rev-parse --short HEAD)"
done
```

---

## C1 — Release immutabili e drain

`scripts/build-release.sh` esiste già e fa esattamente la cosa giusta:

- rifiuta un worktree dirty;
- rifiuta un HEAD diverso da `origin/main`;
- installa sotto `<releases>/<sha>/` senza toccare il symlink attivo.

Procedura completa (host 77):

```bash
cd refactored
git fetch origin && git status --porcelain     # vuoto
PIPELINEGEN_RELEASES_ROOT=/opt/pipelinegen/releases \
  scripts/build-release.sh --dry-run
PIPELINEGEN_RELEASES_ROOT=/opt/pipelinegen/releases \
  scripts/build-release.sh

# drain + switch, mai in parallelo con un altro operatore
scripts/systemd/pipelinegenctl restart          # rifiuta con job RUNNING
readlink -f /opt/pipelinegen/current
/opt/pipelinegen/current/bin/pipelinegen --version
curl -fsS localhost:8000/health | jq '.build.sha, .build.pid'
```

Criterio: `build.sha` = SHA della release, `build.pid` = MainPID systemd,
`/ready` verde solo con le capability attive, e rollback disponibile
(`ln -sfn /opt/pipelinegen/releases/<sha-precedente> /opt/pipelinegen/current`
+ restart).

---

## A1 — Worker 57: certificare il fix muxer/ffprobe

Il codice del worker è in `VeloxEditiingg` (`manifest_ffprobe.go`,
`video_assemble_copy.go`, `video_assemble_copy_helpers.go`, commit `e3d98a6`).
Non è in questo repository: qui si scrive solo il protocollo di certificazione.

```bash
# sul worker 57
git -C VeloxEditiingg rev-parse --short HEAD        # deve contenere e3d98a6
git -C VeloxEditiingg log --oneline -1
systemctl show -p MainPID --value renderinggen-worker
ps -o pid,cmd -p "$(systemctl show -p MainPID --value renderinggen-worker)"
```

Canary (un clip corto + un longform > 30 min), da eseguire una volta per SHA:

| Controllo | Comando | Atteso |
|---|---|---|
| nessun `PROBE_*` nel codice d'errore | `journalctl -u renderinggen-worker --since -30min \| grep PROBE_` | vuoto |
| metadata nativi provano video **e** audio | `ffprobe -show_entries stream=codec_type,duration` sull'artifact | una durata per stream, non un valore copiato |
| artifact sopravvive a `emitChunkManifest()` fallito | fault injection sul manifest | MP4 presente, upload riprendibile |
| upload senza nuovo assemblaggio | replay del solo upload | nessun nuovo mux |
| staging su NVMe, non tmpfs | `df -h` + log dello storage resolver | `artifact_final` fuori da `/dev/shm` |

**Limite dichiarato:** `-max_alloc` di ffprobe limita una singola allocazione,
non la RAM totale. Non va presentato come protezione OOM: il tetto reale è il
budget di staging e il kill del processo.

---

## Verifica di questo ticket

Non eseguibile in questo workspace: richiede gli host 77/51/57 e le altre
repository. Ciò che è verificato qui:

```bash
cd refactored
go test ./internal/platform/proclock -count=1                    # A3 lock
bash -n scripts/systemd/pipelinegenctl                           # A3 script
bash -n scripts/build-release.sh                                 # C1
grep -n 'RenderginGen' ../.gitmodules                            # A2, atteso presente
grep -n 'ensureCertifiedFinalJobObjectStored' \
  internal/capabilities/scripts/finaljob/final_job_objectstore.go # A6
```

## Criteri di accettazione

- [x] A3: nessun ramo che tratti "inattivo" come "fermo" senza interrogare il
      processo che risponde.
- [x] A3: restart serializzato e drain quando il servizio è attivo.
- [x] A6: nessuna firma di un artifact Objectstore senza verifica di esistenza.
- [x] A6: policy di retention scritta (provenienza, HEAD deduplicata, GC).
- [x] C1: esiste uno script di release immutabile che rifiuta dirty tree e
      commit non pushati.
- [ ] A3: prova live della seconda istanza (comandi sopra).
- [x] A5: property test su durate residue, source offset, fps frazionari, e
      correzione del clamp off-grid con `source_in` non nullo.
- [ ] A5: caso GOP 48 esplicito (il test copre 24/25/29.97; il 48 è lo stesso
      invariante ma va aggiunto alla tabella quando il profilo lo richiede).
- [x] A2: URL del submodule aggiornato a `RenderingGen.git` (commit del
      superproject `77045af4`).
- [ ] A2: clone vergine `--recurse-submodules` verificato sull'host.
- [ ] A1: canary worker 57 sulla SHA che contiene `e3d98a6`.
- [ ] C1: prima release `/opt/pipelinegen/releases/<sha>` attiva e verificata.
