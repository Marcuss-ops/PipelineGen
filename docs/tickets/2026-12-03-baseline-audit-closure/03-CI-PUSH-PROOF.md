# La CI GitHub resta da provare: manca la push

**Data:** 2026-12-03 (riesaminata 2026-12-03)
**Priorità:** P0 (unico criterio dell'audit non raggiungibile in locale)
**Stato:** **BLOCCATO SOLO SULLA PUSH** — tutti i gate locali sono verdi
(2026-12-03 sera: `make verify-main` exit 0); manca la push autorizzata e la
run CI.
**Area:** `.github/workflows/`, `.github/actions/`

## 1. Cosa è provato in locale

Gate eseguiti in questa wave, con l'output:

```text
$ go build ./...                       → exit 0
$ go vet <package toccati>             → exit 0
$ gofmt -l internal cmd pkg            → nessun output
$ go run ./cmd/cyclo-budget -check     → ✅ passed: 30 functions above 40, 30 baseline entries
$ python3 scripts/regen_hotspots.py --check → OK: hotspots fresh
$ TEST_POSTGRES_DSN=… go test ./internal/platform/postgres/media \
    -run 'TestCutover|TestHNSW|TestMediaSearcherStatementsDoNotScaleWithPageSize' -count=1
ok  …/internal/platform/postgres/media  14.340s
$ # job `postgres-media`: gli stessi step, con tee + controllo SKIP
GUARD RAN · nessuno SKIP
$ TEST_POSTGRES_DSN=… go test ./internal/platform/postgres/media -run '^$' \
    -bench BenchmarkMediaSearcherSearch -benchtime=1x -benchmem
BenchmarkMediaSearcherSearch-24  1  20171613 ns/op  195488 B/op  2818 allocs/op
```

## 2. Cosa manca, e perché non è deducibile

Nessun commit della wave è stato pushato: la CI GitHub non ha mai eseguito
questo albero. Il criterio "CI verde" non è deducibile dai gate locali:

- la CI esegue anche job che dipendono da rete e runner (checkout BrainRust al
  pin di release, `queue-module-check`, cache Go);
- `make verify-main` era rosso per tre cause esterne documentate in
  [04](04-EXTERNAL-WIP-GATE.md) §3; sono state chiuse il 2026-12-03 e il gate
  ora termina con **exit 0**, `verify-architecture` inclusa.

Il codice locale è quindi pronto per la push, ma la prova CI resta
irriproducibile finché la push non viene autorizzata.

## 3. Procedura di chiusura (invariata)

1. Ottenere autorizzazione esplicita alla push (questa sessione non pusha da
   sola).
2. Prima: chiudere il WIP esterno di [04](04-EXTERNAL-WIP-GATE.md) §4 e
   riportare `make verify-main` verde in locale (l'hook dell'albero lo esegue
   comunque prima della push).
3. Committare la wave e pushare su `main` con l'hook `verify-main` attivo.
4. Registrare qui l'URL del run e l'esito di ogni job.
5. Se un job fallisce, aprire una scheda figlia con il log e la causa; non
   aggirare l'hook.

## 4. Acceptance

1. [ ] Push eseguita con l'hook abilitato.
2. [ ] Tutti i job del workflow verdi sul commit pushato.
3. [ ] URL del run registrato in questa scheda.
