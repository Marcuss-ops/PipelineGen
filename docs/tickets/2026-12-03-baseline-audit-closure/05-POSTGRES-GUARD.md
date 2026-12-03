# La guardia N+1 non è imposta in CI senza `TEST_POSTGRES_DSN`

**Data:** 2026-12-03 (aggiornata 2026-12-03, wave di chiusura)
**Priorità:** P2
**Stato:** **CHIUSO**
**Area:** `internal/platform/postgres/media`, `.github/workflows/ci.yml`

## 1. Problema

Il fix N+1 è coperto da test e benchmark che richiedono un PostgreSQL con
pgvector (`TEST_POSTGRES_DSN`). Senza la variabile:

- i test del searcher fanno `t.Skip` e non validano la query;
- `BenchmarkMediaSearcherSearch` fa `b.Skip`.

Quindi una regressione che reintroducesse una query per hit non verrebbe
intercettata dalla CI attuale: la correttezza era provata solo su una macchina
con il container di test attivo.

Inoltre — punto decisivo emerso in questa wave — **nessun test contava le
statement**: `TestCutover_*` e `TestHNSW_*` asseriscono il *risultato*, e una
regressione a `fetchAsset` per hit restituirebbe la stessa pagina corretta.
Aggiungere solo il job CI non avrebbe quindi chiuso l'acceptance #1: sarebbe
stato un job verde su una proprietà non misurata.

## 2. Intervento (due parti, entrambe necessarie)

### 2.1 Guardia di regressione senza database di produzione

Nuovo file **test-only** `internal/platform/postgres/media/media_searcher_statement_count_test.go`
(nessuna modifica al codice di produzione):

- `statementCounter` implementa `pgx.QueryTracer`: `TraceQueryStart` scatta una
  volta per `Query`, `QueryRow`, `Exec` e per l'esecuzione di una prepared
  statement in cache, quindi il conteggio è il numero reale di round trip e non
  un'inferenza dal testo SQL.
- `openCountingDB` apre il DSN di test con `pgx.ParseConfig` + `stdlib.OpenDB`
  e il tracer agganciato: la seam è **solo nel test**, `NewMediaSearcher`
  continua a ricevere un `*sql.DB`.
- `TestMediaSearcherStatementsDoNotScaleWithPageSize` semina 100 asset con
  embedding, cerca la stessa fixture con `Limit=2` e con `Limit=100`, e richiede
  che il numero di statement sia **identico** (`largePage != smallPage` ⇒ fail)
  più un tetto di sanità (`mediaStatementsPerPageMax = 6`).

L'asserzione è "il conteggio non cresce con la pagina", non "è esattamente N":
una futura riorganizzazione legittima del percorso non fa fallire il gate,
mentre `1 + N` sì.

### 2.2 Job CI con lo stesso pin pgvector

`.github/workflows/ci.yml`, nuovo job `postgres-media` (nessun
`continue-on-error`, nessun `|| true`):

- service container `pgvector/pgvector:pg18` — **lo stesso pin** di
  `docker-compose.test-postgres.yml` — con healthcheck `pg_isready` e
  `POSTGRES_DB: pipelinegen_media_test` (il nome che `pgtest.RequireDestructive`
  richiede per i fixture distruttivi);
- step `psql "$TEST_POSTGRES_DSN" -c 'CREATE EXTENSION IF NOT EXISTS vector'`
  così un'immagine sbagliata fallisce in un punto chiaro invece che dentro la
  suite;
- `go test ./internal/platform/postgres/media -run 'TestCutover|TestHNSW|TestMediaSearcherStatementsDoNotScaleWithPageSize' -count=1 -v`,
  con `set -euo pipefail` + `tee`, e un controllo esplicito che la guardia non
  compaia come `--- SKIP` (`::error::... exit 1`): **uno skip non è un pass**;
- smoke del benchmark: `-run '^$' -bench BenchmarkMediaSearcherSearch -benchtime=1x -benchmem`.

## 3. Prove eseguite

Il container di test è già attivo (`docker compose -f docker-compose.test-postgres.yml up -d --wait`
→ `pipelinegen-postgres-test Up 3 hours (healthy)`).

Guardia verde sull'implementazione a una statement:

```text
$ TEST_POSTGRES_DSN=postgres://pipelinegen:pipelinegen@localhost:16432/pipelinegen_media_test?sslmode=disable \
  go test ./internal/platform/postgres/media -run TestMediaSearcherStatementsDoNotScaleWithPageSize -count=1 -v
=== RUN   TestMediaSearcherStatementsDoNotScaleWithPageSize
--- PASS: TestMediaSearcherStatementsDoNotScaleWithPageSize (0.43s)
ok  …/internal/platform/postgres/media  0.513s
```

**La guardia morde davvero** (prova negativa, sonda temporanea su
`media_searcher.go` poi rimossa e riverificata: `grep -c "TEMPORARY regression probe"`
→ `0`):

```text
--- FAIL: TestMediaSearcherStatementsDoNotScaleWithPageSize (0.53s)
    media_searcher_statement_count_test.go:155: a search page costs 8 statements at limit=2
    but 106 at limit=100: hydration is fanning out per hit (1 + N) instead of
    travelling in the ranking statement
FAIL
```

Ripristinata la produzione, l'intera suite DSN-gated resta verde:

```text
$ TEST_POSTGRES_DSN=… go test ./internal/platform/postgres/media \
    -run 'TestCutover|TestHNSW|TestMediaSearcherStatementsDoNotScaleWithPageSize' -count=1
ok  …/internal/platform/postgres/media  14.340s
```

La forma esatta degli step del job, eseguita in locale:

```text
$ TEST_POSTGRES_DSN=… go test ./internal/platform/postgres/media \
    -run 'TestCutover|TestHNSW|TestMediaSearcherStatementsDoNotScaleWithPageSize' -count=1 -v \
    | tee /tmp/media-postgres.log
…
PASS
ok  …/internal/platform/postgres/media  10.400s
$ grep -qE -- '^--- SKIP: TestMediaSearcherStatementsDoNotScaleWithPageSize' …  → non trovato
SKIP-CHECK OK: guard ran
```

Benchmark (smoke come in CI):

```text
$ TEST_POSTGRES_DSN=… go test ./internal/platform/postgres/media -run '^$' \
    -bench BenchmarkMediaSearcherSearch -benchtime=1x -benchmem
BenchmarkMediaSearcherSearch-24  1  20171613 ns/op  195488 B/op  2818 allocs/op
PASS
```

Wiring del workflow validato (YAML parsato, job e pin verificati):

```text
$ python3 -c "import yaml; …"
job keys: ['env', 'name', 'runs-on', 'services', 'steps']
image: pgvector/pgvector:pg18
dsn env: postgres://pipelinegen:pipelinegen@localhost:16432/pipelinegen_media_test?sslmode=disable
steps: ['Check out code', 'Set up Go', 'Verify Go toolchain contract',
        'Require the pgvector extension in the test database',
        'Run the media parity suite and the N+1 statement-count guard',
        'Smoke the hydrated search benchmark']
all jobs: ['verify-main', 'build', 'lint', 'vuln', 'secrets', 'postgres-media',
           'rust-contract', 'lexicon-parity']
```

Comportamento senza variabile (hermetico, come deve restare):

```text
$ unset TEST_POSTGRES_DSN && go test … -run TestMediaSearcherStatementsDoNotScaleWithPageSize -v
--- SKIP: TestMediaSearcherStatementsDoNotScaleWithPageSize (0.00s)
PASS
```

Nota: il job non è stato eseguito su un runner GitHub (serve una push
autorizzata, vedi [03](03-CI-PUSH-PROOF.md)); la forma degli step, il pin
dell'immagine, il fail-closed sullo skip e la negazione della guardia sono
provati in locale con gli stessi comandi.

## 4. Acceptance

1. [x] Un job CI fallisce se la ricerca torna a fare 1 + N statement — la
       guardia conta le statement reali e fallisce sulla forma 1+N (prova
       negativa qui sopra), e il job fallisce anche se la guardia *skippa*.
2. [x] Il job usa lo stesso pin pgvector del compose di test:
       `pgvector/pgvector:pg18`, database `pipelinegen_media_test`.
3. [x] Il benchmark resta eseguibile in locale con il comando documentato in
       [06](06-MEDIA-SEARCH-NPLUS1.md) §4 (verificato sopra).
