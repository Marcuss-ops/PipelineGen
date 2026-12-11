# 08 — VeloxEditiingg: 19 conflitti, 6 commit locali e 52 upstream

**Data:** 2026-12-11
**Priorità:** P0 cross-repo
**Area:** `VeloxEditiingg` (Master 51 / Worker 57)
**Stato:** `CHIUSO-CODICE` su `integration/20261211` (`0f9c77c9`); deploy `APERTO`

## 1. Situazione iniziale

```text
main (locale):            64e75661c7
origin/main:              +52 commit (remediation Master/Worker)
worktree:                 12 file sporchi, 3 commit locali non pubblicati
```

I sei commit locali contenevano:

1. cancel tipizzato con `CancelCommand`;
2. stream relay con sessione per valore;
3. GET pubblico Drive senza OAuth;
4. cooldown dopo TaskResult;
5. contratto di preparazione;
6. riconciliazione tardiva.

Il main upstream conteneva già la stessa semantica con SHA diversi.

## 2. Cosa è stato fatto

1. Backup dei file sporchi:

```bash
git diff > /var/tmp/velox-wip-20261211.patch   # 621 righe
git stash   # non usato: il patch è la fonte
```

2. Branch di integrazione:

```bash
git checkout -b integration/20261211 848632fd
```

3. Merge:

```bash
git merge origin/main     # 14 file, 19 conflitti
```

4. Risoluzione:

- per i file Master/Worker: `--theirs`, perché contengono i fix verificati;
- per `CancelWithReason`: adapter in
  `DataServer/internal/store/jobs_repository_transitions.go` che valida
  `cmd.Reason`, default a `jobs.CancelSourceOwner`, delega a
  `CancelWithSource`;
- per `worker_capacity.go`: ripristinata la classificazione corretta
  (`strings.HasPrefix("asset_prefetch@")`, `"artifact_publish@"`) persa nel
  merge. Il bug originale usava `len > 14` con slice `[:14]`, quindi il
  prefisso non combaciava mai.

5. Verifiche:

```bash
go build ./DataServer/... ./RemoteCodex/native/worker-agent-go/...
go test ./DataServer/internal/store/ \
        ./DataServer/internal/handlers/server/pipeline/ \
        ./DataServer/internal/grpcserver/ \
        ./RemoteCodex/native/worker-agent-go/internal/publisher/ \
        ./RemoteCodex/native/worker-agent-go/internal/taskrunner/executors/ \
        ./RemoteCodex/native/worker-agent-go/internal/worker/ \
        ./RemoteCodex/native/worker-agent-go/pkg/config/ -count=1
bash scripts/ci/ratchet-sql.sh
```

Esito: build 0, test ok (worker 25.9 s), ratchet OK dopo baseline (ticket 06).

Al momento della chiusura il branch è **0 behind / 9 ahead**. Un'altra sessione
sta però modificando due file in parallelo (`preparation_gate.go` fail-fast e
`jobs_repository_transitions.go` `cancelled_at`): build e test store/grpc sono
verdi anche con quel WIP, ma **non è stato committato da questa sessione**.
Prima del push va deciso se includerlo (ticket 01).

6. Pubblicazione:

```bash
git push -u origin integration/20261211
```

**Non eseguito:** richiede autorizzazione al push.

## 3. Perché un branch e non `main`

`main` ha i 6 commit originali; il branch ha upstream + adapter + merge. Tenere
entrambi permette di confrontare il comportamento senza riscrivere la storia.
Quando il branch è verde in canary, `main` può essere fast-forwardato o il
branch diventa la release.

## 4. Procedura di chiusura

1. Push del branch.
2. Deploy Master 51 dal branch:

```bash
ssh master51 'cd /opt/velox && git fetch && git checkout integration/20261211 && make build && systemctl restart velox-master'
```

3. Canary: 1 job `enforce`, poi gli altri 2.
4. Solo dopo: merge del branch in `main` e tag.

## 5. Criteri di accettazione

- [x] Build e test dei package toccati verdi.
- [x] `origin/main` è antenato del branch (0 behind).
- [x] I fix locali non sono andati persi (adapter + pool).
- [ ] Branch pushato.
- [ ] Master 51 e Worker 57 girano il branch.
- [ ] Canary 3/3 (ticket 07).

## 6. Rollback

Il branch è isolato. In caso di regressione, il Master torna a
`64e75661c7` con `git checkout main` e restart; nessun dato è riscritto dal
merge.
