# 01 — Due sessioni committano nello stesso checkout durante il lavoro

**Data:** 2026-12-11
**Priorità:** P0 di processo
**Area:** `refactored`, coordinamento agenti
**Stato:** `APERTO` (guardrail di scrittura, non solo di deploy)

## 1. Sintomo

Mentre questa sessione leggeva lo stato:

```text
08:04  HEAD = c9a57c133
08:05  HEAD = d1c402d90   (due commit comparsi da soli)
```

I commit erano:

- `75c272d4a fix(admin): scrivere il report di reconcile-drive-identities in modo atomico`
- `d1c402d90 test(script): fornire i segmenti al fixture ORCH-07`

Nello stesso momento erano attivi:

```text
PID 12344  codex --no-daemon
PID 5685/7196/9050/69644/134552  freebuff
PID 2329   bin/pipelinegen --mode all  (25 min di uptime)
```

Non è un bug di codice: è la stessa classe della "guerra tra agenti" del
ticket 09, ma sul **working tree**, non sul deploy.

**Seconda prova, 2026-12-11:** durante la verifica finale del merge Velox,
`preparation_gate.go` e `jobs_repository_transitions.go` sono ricomparsi
modificati dopo il commit `0f9c77c9`, senza intervento di questa sessione. Il
build e i test dei due package sono verdi, ma il WIP non è stato committato:
prima del push va attribuito e revisionato.

## 2. Perché è pericoloso

- Un agente che esegue `git add -A && git commit` può includere le modifiche
  non committate di un altro;
- un `git checkout -- .` o un rebase può cancellare lavoro non committato;
- due build sullo stesso albero producono un binario che non corrisponde a
  nessun commit;
- le prove cambiano sotto i piedi (HEAD diverso tra il momento della misura e
  quello della scrittura del ticket).

## 3. Cosa non fare

- Non usare `git reset --hard`, `git clean -fd`, `git checkout -- .` per
  "ripulire".
- Non assumere che HEAD sia stabile durante una sessione.
- Non committare con `git add -A` senza aver elencato i file.

## 4. Procedura completa

### Passo 1 — Lock di scrittura del checkout

Estendere `scripts/lib/production-lock.sh` con una modalità `--shared` per le
letture e una esclusiva per le scritture:

```bash
source scripts/lib/production-lock.sh
velox_production_lock_acquire "git write ${PROJECT}" --wait 300 || exit 75
```

Regole:

- ogni comando che scrive (`git commit`, `git rebase`, `git checkout`,
  `go build` con output in `bin/`) acquisisce il lock;
- le letture (`git status`, `git log`, test) non lo acquisiscono;
- il lock è per checkout, non per host: usare
  `VELOX_PRODUCTION_LOCK=/var/lock/velox-<project>.lock`.

### Passo 2 — Preflight di sessione

Prima del primo commit, ogni agente registra:

```bash
git rev-parse --short HEAD
git status --porcelain=v1 | sha256sum
ps -eo pid,etime,cmd | grep -E 'codex|freebuff' | grep -v grep
```

e li annota nel ticket/README della wave. Se HEAD o lo status cambiano senza
che l'agente abbia agito, la sessione si ferma e chiede all'operatore quale
agente è l'owner.

### Passo 3 — Commit per pathspec

Mai `git add -A`. Sempre:

```bash
git add -- cmd internal scripts docs/tickets/<wave>
git diff --cached --name-only   # review umana
git commit -m "..."
```

### Passo 4 — Rilevamento automatico

Aggiungere a `scripts/tests/` un controllo che fallisce se, tra l'inizio e la
fine di un comando di build/test, HEAD è cambiato:

```bash
before="$(git rev-parse HEAD)"
go test ./internal/... 
after="$(git rev-parse HEAD)"
[ "$before" = "$after" ] || { echo "HEAD moved during the run"; exit 1; }
```

## 5. Verifica

Simulare due sessioni:

1. la sessione A acquisisce il lock di scrittura e dorme 5 s;
2. la sessione B tenta un commit: deve uscire 75;
3. A rilascia; B committa e il commit contiene solo i suoi path.

Output atteso: `exit 75` per B al primo tentativo, `exit 0` dopo il rilascio.

## 6. Criteri di accettazione

- [ ] Esiste un lock di scrittura per checkout, usato da tutti gli agenti.
- [ ] Nessun comando del piano usa `git add -A`.
- [ ] Il preflight di sessione è registrato nel README della wave.
- [ ] Il test a due sessioni passa.
- [ ] La prova è incollata qui.

## 7. Rollback

Il lock è advisory e rilasciato dal kernel alla morte del processo. In
emergenza l'operatore può rimuoverlo, ma deve annotare chi lo ha fatto e
perché.
