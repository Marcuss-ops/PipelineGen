# 15 — Drift Git dei submodule: codice live non committato

**Data:** 2026-12-10
**Priorità:** **P1** — igiene del repository e riproducibilità dei binari
**Area:** `BrainRust`, `RenderingGen`, `VeloxEditiingg`, superproject
`VeloxEditing`
**Stato:** **APERTO**

---

## 1. Evidenza

Il project root è un superproject con submodule inizializzati. Al 2026-12-10:

```text
 91da1ca2 BrainRust        (v0.3.8-98-g91da1ca)   8 file modificati
 2c6e6177 RenderingGen    (queue/v0.1.0-37)     21 file modificati/untracked
 cf565186 VeloxEditiingg                         2 file modificati, 2 commit non pushati
 52320b2a refactored      (worker-calendar-v1.1.0-833)  appena committato
```

Dettaglio:

- **BrainRust**: modifiche in `overlay-compiler` (planner/tests) e
  `pipelinegen-muscles` (`config.rs`, `cut.rs`, `encoder.rs`, `gpu.rs`,
  `render_stock_canonical_executor.rs`, `transform_operations.rs`). I filtri
  fps-first sono già nel binario live `pipelinegen-muscles`, quindi il codice
  che gira non è quello committato.
- **RenderingGen**: 21 file tra `overlay`, `processor`, `media`, `go.mod` e
  `go.sum`. Include modifiche a subtitle burn, text plate, canonical encode e
  finalization.
- **VeloxEditiingg**: `manifest_ffprobe.go` e `probe_error_test.go` modificati;
  i commit `cf565186` e `d24448bd` non sono su `origin/main`.
- **refactored**: gli artefatti `ops/assets-store/` e quattro JSON di
  `ops/jobs/entity_images_20261210/` sono untracked (non parte dei fix 11/12).

## 2. Perché è un problema

1. Un rebuild di `pipelinegen-muscles` dal commit pulito non riproduce il
   binario live.
2. Un checkout fresco di RenderingGen perde le modifiche che hanno prodotto i
   risultati dei test di oggi.
3. Il superproject punta a SHA di submodule che non contengono le modifiche
   locali: un `git submodule update` le cancella.
4. I due commit Master non pushati possono divergere da ciò che è deployato.

## 3. Procedura

### Passo 1 — Fotografare ogni working tree

```bash
for repo in BrainRust RenderingGen VeloxEditiingg refactored; do
  echo "=== $repo ==="
  git -C "$repo" status --short
  git -C "$repo" diff --stat
  git -C "$repo" log --oneline -3
done
```

Salvare l'output in `ops/jobs/git-drift-20261210/` (non nel ticket) per poter
confrontare dopo il commit.

### Passo 2 — Separare le modifiche per scopo

Per ogni repo, dividere i file in:

- fix già validati e presenti nel binario live (es. fps-first in BrainRust);
- lavoro in corso non validato (non committare alla cieca);
- artefatti generati (ignorare o aggiungere a `.gitignore`).

Non usare `git add -A` su BrainRust/RenderingGen: i 21 file RenderingGen
potrebbero contenere più cambi indipendenti.

### Passo 3 — Test e commit per repo

```bash
# BrainRust
cd BrainRust
cargo test -p pipelinegen-muscles
cargo test -p overlay-compiler
cd ..

# RenderingGen
cd RenderingGen/renderinggen
go test ./internal/overlay/... ./internal/processor/...
cd ../..

# VeloxEditiingg
cd VeloxEditiingg
go test ./DataServer/internal/... ./RemoteCodex/native/worker-agent-go/internal/publisher/...
cd ..
```

Committare con messaggi che spiegano il perché (non solo il file), poi pushare
ogni repo sul proprio remote. Per VeloxEditiingg i due commit esistenti vanno
pushiati solo dopo aver verificato che il Master deployato corrisponda.

### Passo 4 — Allineare il superproject

Dopo i commit dei submodule:

```bash
git add BrainRust RenderingGen VeloxEditiingg refactored
git commit -m "chore: allineare i submodule ai fix del 2026-12-10"
```

Il superproject deve puntare agli SHA pushati, non a commit locali.

### Passo 5 — Artefatti di `refactored`

Decidere per `ops/assets-store/` e i JSON di
`ops/jobs/entity_images_20261210/`:

- se sono input/output operativi necessari alla riproduzione, committarli in
  una cartella `ops/jobs/...` con un README che dice come sono stati prodotti;
- se sono cache, aggiungerli a `.gitignore` e rimuoverli dall'index.

Non lasciarli untracked: il prossimo `git status` li confonderebbe con il
lavoro del ticket.

## 4. Criteri di accettazione

- [ ] `git -C BrainRust status --short` è vuoto e `HEAD` è su `origin/main`.
- [ ] `git -C RenderingGen status --short` è vuoto e `HEAD` è su un commit
  pushato.
- [ ] `git -C VeloxEditiingg status --short` è vuoto e i 2 commit sono su
  `origin/main`.
- [ ] Il superproject punta ai nuovi SHA e `git submodule status` non mostra
  `+`.
- [ ] Un rebuild di `pipelinegen-muscles` dal commit pulito produce lo stesso
  comportamento del binario live (filtri fps-first inclusi).
- [ ] Nessun artefatto operativo resta untracked senza una decisione esplicita.

## 5. Rollback

I commit sono separati per repo: un revert per repo riporta il codice allo
stato precedente senza toccare gli altri. Non fare `git submodule update
--force` prima di aver salvato le modifiche locali.
