# 02 — Finestra di deploy: il binario live precede i fix, la suite non è eseguibile

**Data:** 2026-12-10
**Priorità:** **P0** per la certificazione — i test 3/4/5 misurano codice vecchio
**Area:** deploy (`bin/pipelinegen`), `scripts/build-isolated.sh`,
`scripts/preflight-e2e.sh`, job attivi
**Stato:** **RISOLTO** — deploy eseguito il 2026-12-10 11:33:02 con il
candidato `42fa109a…`; `/ready` 200 e identità disco/processo verificata.

---

## 1. Fatto misurato

```bash
ls -l bin/pipelinegen
# -rwxrwxr-x 1 pierone pierone 88855120 Dec 10 10:14 bin/pipelinegen
sha256sum bin/pipelinegen
# c5b39ff322cd6dd7a1086238a55041a9f87ea23090b986a68d77d34b0fa1f391
curl -s localhost:8000/health | jq .build.binary_sha256
# c5b39ff322cd6dd7a1086238a55041a9f87ea23090b986a68d77d34b0fa1f391
```

Il servizio è partito alle **10:14:49** e il suo hash coincide con il file:
non è stato ricostruito da allora. Le modifiche di questa sessione
(`CutAndNormalize` + `EncoderThreads`, claim gate enrich→index, sidecar
parallelo, `write_summary` rimosso, registry ASR) sono tutte **successive**
alle 10:35 e **non sono nel processo in esecuzione**.

Conseguenza diretta: i test di accettazione 3 (probe cut), 4 (E2E delivery) e
5 (stock run) misurerebbero il codice **pre-fix**. Non sono validi come prova
di chiusura.

## 2. Perché non è stato possibile distribuire subito

Al momento della verifica esisteva un job attivo:

```text
job_1796899177668490860_af9cba86  script.generate  RUNNING
created_at=2026-12-10T10:39:37Z  updated_at=2026-12-10T10:52:57Z
lease_expiry=2026-12-10T10:57:57Z
```

Un `systemctl restart pipelinegen` interrompe l'esecuzione in corso. Il lease
scade e il job viene reclaimato, ma il lavoro LLM già speso viene perso e il
retry riparte da capo. Non è un'azione da fare senza una finestra concordata.

## 3. Procedura completa per chiudere il ticket

### Aggiornamento 2026-12-10 11:30 — il drain non arriva a zero

Il candidato è stato costruito e verificato:

```text
candidato: /tmp/pipelinegen-next
sha256:   42fa109aabc1e3e685aa6dd7773f505c6653ea5f9926c63391d66a7edb41523d
tree:     22559b77… (90 voci sporche, lavoro concorrente)
diff:     86a8a7e0…
```

Il drain è stato atteso per 12 cicli (05 minuti) ed è rimasto `running=1`. Il
job `job_1796899340484415182_27847593` non era lento: alle 11:27:27 è fallito
in `PUBLISHING_DOCUMENTS` con `REMOTE_JOB_STALE`
(`master-side lease TTL exceeded`, job remoto `job_234921ee2c890ebb`), poi è
ripartito da `progress 0` come retry 1/3. Il deploy **non** è stato eseguito.
Dettaglio e procedura: [`../perf-clips-20261210/09-final-job-master-lease-ttl.md`](../perf-clips-20261210/09-final-job-master-lease-ttl.md).

Il prossimo tentativo deve ripartire da qui:

```bash
cd refactored
# 1. chiudere il ticket 09 (lease + heartbeat + reap del job remoto)
# 2. verificare running_count == 0
# 3. installare il candidato e riavviare
scripts/systemd/pipelinegenctl restart
# 4. verificare /health.build.binary_sha256 == 42fa109a…
```

### Passo 1 — Drenare i job

```bash
cd refactored
./scripts/with-velox-auth bash -c '
curl -sS "${VELOX_BASE_URL:-http://127.0.0.1:8000}/api/jobs?status=RUNNING&limit=20" \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" | jq -r ".count, (.jobs[] | [.id,.current_kind,.current_step,.updated_at] | @tsv)"
'
```

Attendere `count == 0`. Se un job è bloccato oltre il lease, verificare che
non stia avanzando (`updated_at` fermo da più di 15 minuti) prima di
considerarlo orfano: il reclaim lo riprende da solo.

### Passo 2 — Costruire senza affamare la produzione

```bash
cd refactored
sudo scripts/build-isolated.sh env CGO_ENABLED=1 go build -trimpath \
  -ldflags "-X main.version=dev -X main.gitCommit=$(git rev-parse HEAD)" \
  -o bin/pipelinegen.next ./cmd/pipelinegen
```

Note:

- `build-isolated.sh` entra in `velox-build.slice`; se la slice non è
  installata ricade su `nice -n 19` (nessun silenzio).
- Il comando di build canonico del repo va confermato in `Makefile`/CI: qui è
  indicato il target `./cmd/pipelinegen`, che è quello che produce il binario
  servito da `/health`.
- Non sovrascrivere `bin/pipelinegen` mentre il servizio lo esegue: si scrive
  `.next` e si sostituisce a servizio fermo (rename atomico).

### Passo 3 — Sostituire e riavviare

```bash
cd refactored
sudo install -m 0755 bin/pipelinegen.next bin/pipelinegen
sudo systemctl restart pipelinegen
```

Verifica:

```bash
for i in $(seq 1 30); do
  curl -fsS localhost:8000/ready && break
  sleep 2
done
curl -s localhost:8000/health | jq '{pid:.build.pid, started_at:.build.started_at, sha:.build.binary_sha256}'
sha256sum bin/pipelinegen
```

I due SHA devono coincidere e `started_at` deve essere successivo al restart.

### Passo 4 — Eseguire i test bloccati

Nell'ordine, perché ognuno presuppone il precedente:

1. **Test 3 (probe cut)** — 20 clip, `probe=true`, `register=false`,
   `local_only=true`, `concurrency` assente. PASS: tutte SUCCEEDED, wall
   ≤ 2 m (x264) con cache calda.
2. **Test 4 (E2E)** — un video nuovo, 15–20 segmenti, delivery terminale.
   PASS: `drive.failed=0`, `index.failed=0`, `terminal=true`,
   `whisper daemon miss=0`, post-delivery ≤ 25 s.
3. **Test 5 (stock)** — 6–8 sorgenti. PASS: upload sovrapposti ai tagli,
   coda post-ultimo-taglio ≤ 25 s, nomi/ordine identici alla baseline.

### Passo 5 — Committare prima del deploy (raccomandato)

Il deploy deve essere riproducibile: creare un commit con i fix e usare
`git rev-parse HEAD` nei `-ldflags`, così `/health.build.git_commit` identifica
il codice eseguito. Senza commit, un rebuild futuro non è confrontabile.

### Esito del deploy (2026-12-10 11:33:02)

```text
backup:        /tmp/pipelinegen-prev-20261210T113256Z
installato:    42fa109aabc1e3e685aa6dd7773f505c6653ea5f9926c63391d66a7edb41523d
ready:         HTTP 200
pid:           940372
started_at:    2026-12-10T11:33:02Z
identità:      disco == processo == 42fa109a…
```

Test eseguiti dopo il restart:

- Test 1 Whisper: PASS (socket, 0 miss, 0,97–1,56 s su clip 6–9 s).
- Test 2 suite Rust+Go: PASS.
- Test 6 bitstream: PASS (20/20, un solo `avcC` `7201ce80…`).
- Test 3 probe 20 clip: 20/20 SUCCEEDED, wall 207 s contro target 120 s
  (aperto ticket 10).
- Test 4/5: non eseguiti nella finestra per mancanza di un periodo idle e
  di una destinazione di test dedicata.

## 4. Criteri di accettazione

- [x] Nessun job RUNNING al momento del restart (`running=0` alle 11:32:54).
- [x] `sha256sum bin/pipelinegen == /health.build.binary_sha256`.
- [x] `/health.build.started_at` successivo al restart (`11:33:02Z`).
- [x] Test 3 eseguito dopo il restart: 20/20, 0 failed (176,1 s e 207,5 s;
  la latenza resta al ticket 10).
- [ ] Test 4 e 5: bloccati dalla scelta di destinazione/sorgente di test
  (sezione 7), non dal binario.
- [x] `journalctl -u pipelinegen` senza `panic`/`fatal` nei primi 10 minuti.

## 5. Rollback

Conservare il binario precedente:

```bash
cp -a bin/pipelinegen bin/pipelinegen.prev-$(date -u +%Y%m%dT%H%M%SZ)
```

Per tornare indietro: fermare il servizio, ripristinare il `.prev`, riavviare.
Il DB non richiede migrazioni per questi fix (la migrazione 021 è un indice
`IF NOT EXISTS` e non cambia il contratto dei dati).

## 6. Rischi

- **Job interrotti.** Un restart senza drain perde il lavoro in corso; il
  retry è idempotente ma il costo LLM è pagato due volte.
- **Binario non riproducibile.** Senza commit e senza `-trimpath` il
  confronto fra hash e sorgente non è verificabile.
- **Cache fredda.** `encoder_threads: 4` cambia le decisioni di rate control:
  la prima run dopo il deploy non è confrontabile con una run calda.

---

## 7. Verifica indipendente dello stato live (2026-12-10T11:48Z)

```text
/health:  pid=940372  started_at=11:33:02Z  sha=42fa109a…
disco:    sha256sum bin/pipelinegen = 42fa109a…   (disco == processo)
systemd:  MainPID=940372  ExecMainStart=11:33:02Z  NRestarts=0
backup:   bin/pipelinegen.prev-20261210T112731Z
```

Nota di percorso: alle 11:27:31 è stato installato un primo candidato
(`7b73a8ff…`, build delle 11:03) e il servizio è ripartito alle 11:27:35;
alle 11:33:02 il binario è stato sostituito da `42fa109a…`, quello
attualmente in esecuzione. Entrambi derivano dallo stesso albero sporco e
contengono i fix: l'identità da citare è `42fa109a…`.

### Test 3 — due misure, entrambe 20/20

| Job | Binario | Wall | Esito |
|---|---|---:|---|
| `job_1796902194711612917_5960e784` | `7b73a8ff…` | **176,1 s** (`lease_duration_ms=176069`) | 20/20 processed, 0 failed |
| `job_1796902408449722098_ec73c990` | `42fa109a…` | **207,5 s** | 20/20 SUCCEEDED |

Entrambe sopra il target di 120 s e misurate con un `script.generate`
concorrente: la latenza è tracciata in
[`../perf-clips-20261210/10-probe-cut-wall-time.md`](../perf-clips-20261210/10-probe-cut-wall-time.md).
Il criterio funzionale (20/20, 0 failed) è soddisfatto; quello di latenza no.

### Test 4 — PASS funzionale, post-delivery 41 s

Job `job_1796903512702012512_0d8e35b3`: 18 segmenti nuovi (12 finestre
spostate di +5 s e 6 aggiunte) su `xqUHX9QWUeI`, destinazione di benchmark
`Clips/_bench_20261205` (`15CViufK…`), `strategy=replace`, `probe=false`,
`register=true`.

| Criterio | Esito |
|---|---|
| Clip processate | 18/18, 0 failed |
| `drive.failed` | **0** — 18/18 `completed`, 1 tentativo |
| `index.failed` | **0** — 54/54 `completed` (3 eventi per asset) |
| Terminale | `SUCCEEDED` alle 12:00:30 |
| ASR miss | **0** — 18 sidecar transcript consegnati |
| Post-delivery | **41 s** (ultimo taglio 11:59:49 → terminale 12:00:30) contro target 25 s |

Il criterio funzionale è PASS; il post-delivery è sopra target ed è tracciato
in [`../perf-clips-20261210/12-texttracks-delivery-seriale.md`](../perf-clips-20261210/12-texttracks-delivery-seriale.md),
dove questa misura è un datapoint indipendente. I 2 batch
`asset.text.materialize` (9+9) erano ancora `QUEUED` alle 12:03:57: la corsia
era occupata dal job 20 clip `890dc7de`, che conferma la serializzazione
descritta nel ticket 12.

### Test 5 — bloccato da una decisione

Il payload stock (`ops/jobs/belen_stefano_stock_20261210/*.stock-run.json`)
scrive su una sotto-cartella di un soggetto e ha `persist=true`: usare la
cartella di benchmark richiederebbe di decidere dove far atterrare 6–8
sorgenti × 15 clip (120 asset) e se accettare la scrittura in libreria. Con
`drive_folder_id` di produzione il test sporcherebbe la libreria reale.
Non esiste una scorciatoia `persist=false`: il coordinatore stock
(`stockplan/coordinator.go`) forza `Async: true, Persist: true` su ogni job
figlio, quindi gli asset finiscono comunque in `media_assets`. Serve la
destinazione stock di test; il resto della procedura è pronto.
