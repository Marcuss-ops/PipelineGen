# 12 — Stock pool sostituito da 2 clip e testo troppo vicino al v6: due regressioni di contenuto non intercettate

**Data:** 2026-12-09
**Priorità:** P1 (il video "sembra" consegnato ma tradisce la richiesta)
**Area:** `refactored/internal/capabilities/scripts/payloadcheck/payloadcheck.go`,
`internal/capabilities/script/handler_preflight.go`,
`internal/platform/sqlite/scripts/`
**Stato:** RISOLTO NEL WORKING TREE — `STOCK_DIVERSITY_TOO_LOW`, overlap tra episodi, stock summary e template canonico; residuo: deploy.

> **Esito 2026-12-09.** Implementati: `STOCK_DIVERSITY_TOO_LOW`
> (`payloadcheck/final_job_stock_diversity.go`, wired in `SubmissionErrors`);
> `SCRIPT_DUPLICATE_OVERLAP` con lettore `ports.RecentNarrativeReader` →
> `sqlite/scripts.RecentNarratives`, shingle da 8 parole, soglia
> `VELOX_SCRIPT_OVERLAP_MAX` (default 0.35), override esplicito
> `allow_script_overlap` che declassa a warning nominato; `stock_summary` nel
> preflight e riga `stock:` in `submit-and-poll.sh`; template canonico
> `ops/jobs/canonical/longform-30m-drive-stock-v3.json`.
> Prove: `go test ./internal/capabilities/scripts/payloadcheck -run StockDiversity`,
> `go test ./internal/capabilities/script -run 'Overlap|StockSummary'`,
> `go test ./cmd/velox -run CanonicalLongform` (tutti verdi).
> Resta fuori dal repository: il dry-run live del template con il folder pool
> reale (richiede catalogo/Drive).
**Evidenza:** per aggirare i problemi di `stock_bindings` l'agente ha
alternato **2 sole clip** ClipRender come sfondo di tutte le 6 scene invece del
pool Drive; nel rifacimento da 30 min ha riutilizzato troppo da vicino il testo
del v6.

---

## 1. Causa

1. **Nessun controllo di diversità.** `stock_bindings` con lo stesso asset
   ripetuto è sintatticamente valido. Il pool Drive (`folder_id`) è opzionale
   e nessuna regola impone che, su un video lungo, gli sfondi siano vari.
2. **Nessun controllo di duplicazione.** Il repository `scripts` conserva
   `NarrativeText`, `Topic`, `Language`, `CreatedAt`, ma nessun gate confronta
   il nuovo testo con gli episodi già consegnati dello stesso progetto.
3. **Nessun template canonico.** Ogni payload long-form viene ricostruito a
   mano; l'agente ha "aggiustato" i parametri invece di partire da una forma
   verificata.

---

## 2. Soluzione completa, passo per passo

### Passo 1 — `STOCK_DIVERSITY_TOO_LOW`

In `payloadcheck.itemErrors` (o in un file dedicato
`payloadcheck_stock_diversity.go`):

```go
// Per final_job=true e durata stimata > 10 minuti:
// - conta gli asset stock distinti referenziati dalle scene;
// - se una scena usa folder_id (pool), la diversità è garantita dal Master;
// - se non c'è pool e gli asset distinti sono <= 2, rifiuta.
```

Regole esatte:

- `final_job != true` → nessun controllo (i payload brevi possono usare una
  clip).
- `estimated duration <= 10 min` → nessun controllo.
- almeno una scena con `folder_id` → verde (il pool è la diversità).
- `distinct assets <= 2` e nessun pool → **errore**:

```text
STOCK_DIVERSITY_TOO_LOW: 14 minuti di video con 2 soli asset stock
(asset-a, asset-b) ripetuti su 6 scene. Usa un folder_id del pool Drive
oppure almeno 4 asset distinti.
```

- Contare anche le clip intro/coda: sono parte della diversità percepita.
- Il conteggio è sugli asset **concreti**, non sui riferimenti: due binding
  allo stesso `asset_id` contano una volta.

### Passo 2 — `SCRIPT_DUPLICATE_OVERLAP`

Serve un lettore degli script recenti. Il repository esiste già
(`internal/platform/sqlite/scripts`), con `NarrativeText`, `Topic`,
`Language`, `CreatedAt`.

1. Definire il port nel layer script:

```go
type RecentScriptReader interface {
    RecentNarratives(ctx context.Context, project string, language string, limit int) ([]RecentNarrative, error)
}

type RecentNarrative struct {
    ScriptID int64
    Topic    string
    Text     string
    CreatedAt time.Time
}
```

2. Implementazione SQLite: query su `scripts` filtrata per lingua/topic,
   ordinata per `created_at DESC`, `limit=10`, esclusa `is_deleted`.
3. Shingle da 8 parole, case-fold, punteggiatura rimossa:

```go
func shingleContainment(candidate, previous string, n int) float64 {
    // |shingles(candidate) ∩ shingles(previous)| / |shingles(candidate)|
}
```

4. In preflight (non in `payloadcheck`, che è puro):

```text
SCRIPT_DUPLICATE_OVERLAP: il testo condivide il 41% degli shingle da 8
parole con l'episodio <script_id> ("<topic>", <data>). Riscrivi i passaggi
condivisi o cambia angolo narrativo; il limite è 35%.
```

5. Soglia `VELOX_SCRIPT_OVERLAP_MAX` (default `0.35`), configurabile.
6. Il confronto è per **progetto** e lingua; un remake volontario deve poter
   usare `--allow-overlap` esplicito, loggato.
7. Se il progetto non è noto o non ci sono script precedenti, il gate è
   `unverified` (non verde silenzioso): il report lo dichiara.

### Passo 3 — Template canonico long-form

Creare `ops/jobs/canonical/longform-30m-drive-stock-v3.json` con:

- `min_duration_ms` / `max_duration_ms` (es. 27–33 min);
- `script_params.auto_beats=true`;
- `folder_id` del pool Drive per ogni scena narrata;
- intro multi-clip (3 clip) e coda;
- `subtitles` coerenti con `stock_only` (nessun burn su stock);
- `final_job=true`.

Il template deve passare il preflight **senza override**. Aggiungerlo a un
test che lo sottopone a `payloadcheck` e al dry-run.

### Passo 4 — Rendere visibile la scelta dello stock

Nel report di preflight, per ogni scena:

```json
"stock": {
  "source": "pool|bindings",
  "distinct_assets": 2,
  "pool_folder_id": "",
  "intro_clips": 1
}
```

e nel riepilogo di `submit-and-poll.sh` una riga:

```text
stock: pool=no distinct=2 intro=1 (soglia: 4 / pool)
```

L'agente che sta per degradare il payload lo vede prima del submit.

### Passo 5 — Test

```bash
cd refactored
go test ./internal/capabilities/scripts/payloadcheck -run 'StockDiversity' -count=1
go test ./internal/capabilities/script -run 'Preflight.*Overlap' -count=1
go test ./internal/platform/sqlite/scripts -count=1
go test ./cmd/payloadlint -count=1
```

Casi:

- 6 scene, 2 asset, 14 min, nessun pool → errore;
- 6 scene, 2 asset, 8 min → verde (sotto soglia);
- 6 scene, 2 asset, 14 min, una scena con `folder_id` → verde;
- testo identico al precedente → overlap ~100% → errore;
- testo nuovo sullo stesso topic → overlap < 35% → verde;
- template canonico → preflight verde senza override.

---

## 3. Criteri di accettazione

- [ ] Un long-form con ≤2 asset e senza pool non può essere sottomesso.
- [ ] Un testo con >35% di shingle condivisi con un episodio recente viene
      rifiutato, con lo script di riferimento nominato.
- [ ] Il preflight mostra fonte stock, asset distinti e intro.
- [ ] Il template canonico esiste e passa senza override.
- [ ] Gli override (`--allow-overlap`, deroga diversità) sono espliciti e
      registrati.

## 4. Rischi

- **Rischio:** il gate di overlap blocca sequel legittimi. **Mitigazione:**
  soglia 35%, confronto per progetto/lingua, override esplicito.
- **Rischio:** la diversità non garantisce qualità (4 clip sbagliate restano
  sbagliate). **Mitigazione:** il gate semantico di #10 resta il controllo di
  tema; questo ticket impedisce solo la ripetizione meccanica.
