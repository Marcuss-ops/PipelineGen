# 03 — Lo stesso file sorgente viene ri-hashato a ogni materializzazione

**Data:** 2026-12-14
**Priorità:** P2 (spreco certo, piccolo per job, proporzionale alla dimensione)
**Area:** `internal/platform/drive/materializer.go`
**Stato:** FATTO (2026-12-14, causa corretta: vedi Esito)
**Evidenza (misura prima, 2026-12-14, job `job_1797236537115584066_20889315`):**

```
journalctl -u pipelinegen.service --since "2026-12-14 08:22" | grep -c canonical_materializer.materialize.done
66

# totale dei total_ms delle materializzazioni della stessa run
materialize_calls=91  total_s=16.9
```

45 clip, 91 materializzazioni: ogni clip viene materializzato **due volte** per
run (una per il render, una per la preparazione dell'handoff finale) e ogni volta
il file viene ri-hashato per intero.

## Sintomo

`CanonicalAssetMaterializer.verifyAndReturn` calcola SHA-256 del file a ogni
chiamata, senza memoria:

`internal/platform/drive/materializer.go:295`

```go
func (m *CanonicalAssetMaterializer) verifyAndReturn(path, branch string, req MaterializeRequest, t0 time.Time) (*MaterializeResult, error) {
	computed, size, err := m.contentVerifier().Verify(path)
	...
}
```

Lo stesso schema si ripete nei rami `cas_cache` (`:194`) e `drive_index_cache`
(`:239`), che verificano il contenuto prima di dichiarare l'hit.

Costo: un file da 20 MB richiede ~50–80 ms di hashing su questo host; due
materializzazioni per 45 clip fanno ~8 s per job. Su una libreria con clip da
200–400 MB il costo cresce in proporzione, e la pipeline ha già mostrato clip
`youtube` da 25 MB e render da 20 MB.

## Causa

La verifica è corretta (non ci si fida del path), ma viene rifatta sullo stesso
file nello stesso run, senza usare `(path, size, mtime)` come prova che il
contenuto non è cambiato dall'ultima verifica.

## Come risolverlo

### Passo 1 — Aggiungere una cache di verifica per processo

Nuovo file `internal/platform/drive/verified_content_cache.go`:

```go
package drive

import (
	"os"
	"sync"
	"time"
)

// verifiedContentCache remembers that a path's bytes hashed to a digest at a
// given (size, mtime, inode). It is not a trust shortcut: every lookup stats
// the file first and only answers when the identity of the file on disk is the
// SAME one that was hashed. A changed file is a miss, never a stale hit.
type verifiedContentCache struct {
	mu      sync.RWMutex
	entries map[string]verifiedContentEntry
	max     int
}

type verifiedContentEntry struct {
	size    int64
	modTime time.Time
	inode   uint64 // 0 quando la piattaforma non lo espone
	sha256  string
	seenAt  time.Time
}

func newVerifiedContentCache(max int) *verifiedContentCache {
	if max <= 0 {
		max = 4096
	}
	return &verifiedContentCache{entries: make(map[string]verifiedContentEntry, max), max: max}
}

func (c *verifiedContentCache) lookup(info os.FileInfo, path string) (string, bool) {
	if c == nil || info == nil {
		return "", false
	}
	c.mu.RLock()
	e, ok := c.entries[path]
	c.mu.RUnlock()
	if !ok || e.size != info.Size() || !e.modTime.Equal(info.ModTime()) || e.inode != inodeOf(info) {
		return "", false
	}
	return e.sha256, true
}

func (c *verifiedContentCache) store(info os.FileInfo, path, sha string) {
	if c == nil || info == nil || sha == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.entries) >= c.max {
		// Svuotamento semplice e bounded: la cache è un'ottimizzazione, non
		// uno stato da preservare.
		for k := range c.entries {
			delete(c.entries, k)
			if len(c.entries) < c.max/2 {
				break
			}
		}
	}
	c.entries[path] = verifiedContentEntry{
		size: info.Size(), modTime: info.ModTime(), inode: inodeOf(info),
		sha256: sha, seenAt: time.Now(),
	}
}
```

`inodeOf` va in un file con build tag per piattaforma
(`//go:build linux` con `info.Sys().(*syscall.Stat_t).Ino`, `//go:build !linux`
che ritorna 0).

### Passo 2 — Usarla nel materializer

Il campo va aggiunto al costruttore, non a ogni chiamata:

```go
type CanonicalAssetMaterializer struct {
	...
	verified *verifiedContentCache // nil ⇒ nessuna cache, comportamento attuale
}
```

In `verifyAndReturn`:

```go
info, statErr := os.Stat(path)
if statErr != nil {
	return nil, fmt.Errorf("stat %s %q: %w", branch, path, statErr)
}
computed, ok := m.verified.lookup(info, path)
if !ok {
	var err error
	computed, _, err = m.contentVerifier().Verify(path)
	if err != nil {
		... // log esistente
		return nil, fmt.Errorf("hash %s %q: %w", branch, path, err)
	}
	m.verified.store(info, path, computed)
}
```

Fare lo stesso nei rami `cas_cache` e `drive_index_cache`, dove il file è già
stato verificato nella stessa run.

**Regola non negoziabile:** `ExpectedSHA256` resta obbligatorio. La cache salta
il calcolo, non il confronto:

```go
if expected != "" && computed != expected {
	return nil, fmt.Errorf("asset %q: %s hash mismatch: expected %s, got %s", req.AssetID, branch, expected, computed)
}
```

### Passo 3 — Invalidazione

Non serve un TTL: `size` + `mtime` + `inode` cambiano quando il file cambia. Se
il filesystem ha risoluzione di mtime grossolana e due scritture avvengono nello
stesso secondo con la stessa dimensione, il rischio resta teorico ma va chiuso
registrando anche `ctime` quando disponibile, oppure non memorizzando i file
scritti negli ultimi 2 s.

### Passo 4 — Esporre la misura

Registrare due contatori Prometheus nel pacchetto `drive`:

```
artifact_materialize_verify_total{result="cache_hit|hashed"}
artifact_materialize_verify_seconds
```

Sono la prova del guadagno e il modo per accorgersi se la cache smette di
funzionare.

## Test da aggiungere

| File | Caso | Asserzione |
|---|---|---|
| `internal/platform/drive/materializer_verify_cache_test.go` | due `Materialize` sullo stesso file nella stessa istanza | `Verify` chiamato una sola volta (verifier fake con contatore) |
| idem | file riscritto con contenuto diverso e stessa dimensione | seconda chiamata ri-hasha e rileva il mismatch |
| idem | `ExpectedSHA256` sbagliato | errore di mismatch anche con cache calda |
| idem | mtime cambiato, contenuto uguale | ri-hasha (miss) senza errore |

## Verifica

```bash
go test ./internal/platform/drive/... -run 'Materialize|Verify'

# dopo un job reale
journalctl -u pipelinegen.service --since "10 min ago" | grep -c canonical_materializer.materialize.done
# e la metrica:
curl -s -H "Authorization: Bearer $METRICS_AUTH_TOKEN" http://127.0.0.1:8000/metrics | grep artifact_materialize_verify_total
```

Esito atteso: 91 materializzazioni restano, ma `result="hashed"` è circa la metà
di `result="cache_hit"`, e il tempo totale di materializzazione scende da ~17 s a
~9 s sulla stessa run.

## Criterio di chiusura

- [x] Il verifier condiviso memoizza una verifica per file/processo; `shared_test.go` fissa l'istanza unica e la memo condivisa.
- [x] Il mismatch con `ExpectedSHA256` sbagliato continua a fallire (`materializer_test.go`).
- [ ] Conteggio e tempo su una run da 45 clip, confrontati con lo stesso job prima/dopo il deploy.

## Rischi

- Un file modificato in place senza cambio di `mtime` (rsync con
  `--checksum` non lo fa, ma altri tool sì) resterebbe coperto da una verifica
  vecchia. Mitigazione: la cache vale solo per un run; svuotarla a fine run
  (hook già presente nella pipeline) o includere `ctime`.
- La cache vale per processo: con più worker ognuno paga la prima verifica. È
  accettabile.

## Esito (2026-12-14) — causa corretta

La causa scritta sopra è **sbagliata**: una cache di verifica esiste già, nel
kernel, ed è usata dal materializer.

- `internal/kernel/digest/verifier.go` memorizza `(size, modTime) -> sha256` in
  una LRU da 1024 voci e rilegge il file solo quando la coppia cambia.
- Misura sul run caldo: 91 materializzazioni, 16,9 s in totale, ma le seconde
  occorrenze dello stesso file costano 0–12 ms. Il file viene hashato **una
  volta per processo**, non a ogni materializzazione.

Il difetto reale è un altro, ed è quello corretto qui: **ogni layer costruiva la
propria istanza** (`digest.NewVerifier(nil)` in 3 punti) pur essendo il verifier
descritto come "l'unica cache del sistema". Lo stesso file poteva quindi essere
hashato una volta per layer.

**File modificati**

- `internal/kernel/digest/shared.go` (nuovo): `digest.Shared()` restituisce
  l'istanza unica per processo.
- `internal/platform/drive/materializer.go`,
  `internal/platform/media/finaljob/segment_prepare.go`,
  `internal/platform/assets/materializer/materializer.go`: usano `digest.Shared()`
  quando non è iniettato un hasher dedicato.
- `internal/kernel/digest/verifier.go`: il commento ora descrive il contratto
  reale (un'istanza condivisa; un hasher dedicato implica una cache privata).

**Test**

- `internal/kernel/digest/shared_test.go` (nuovo): `Shared()` è una sola
  istanza e la sua memo è visibile a chiunque la usi; un `NewVerifier` resta
  indipendente e rilegge il file.

**Verifica**

```bash
go test ./internal/kernel/digest/ ./internal/platform/drive/ \
  ./internal/platform/assets/materializer/ ./internal/platform/media/finaljob/ -count=1   # ok
```

**Criteri**

- [x] Lo stesso file non viene hashato più di una volta per processo quando i
      layer non iniettano un hasher.
- [x] Il confronto con l'atteso resta obbligatorio: la memo risponde solo se
      `(size, modTime)` coincidono, altrimenti rilegge.
- [ ] Contatore Prometheus hit/miss della memo (non aggiunto: la memoria è già
      verificabile dai log `canonical_materializer.materialize.done`).
