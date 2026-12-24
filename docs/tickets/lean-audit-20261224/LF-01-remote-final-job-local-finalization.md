# LF-01 · `remote_final_job` domina il wall: finalizzazione locale ufficiale per i piani clip-only

**Stato:** CHIUSO (test + evidenza live 2026-12-24)
**Priorità:** P0
**Area:** final job, assemblaggio finale, configurazione
**Impatto stimato:** -88/-94% del wall sui piani clip-only (canary: 149 s → ~20 s)

## Evidenza misurata

- 7 job del 24/12 (log `scriptgeneration: critical path`):
  - `remote_final_job` **88,0% medio** del wall (max 97,3%)
  - `localized_render` 8,3%
  - `voiceover` 3,4%
- Canary v1.4.101 `job_1798101438619252300_0456e596` (video 71,656 s): wall 149,1 s,
  `remote_final_job` = 140,1 s = **94%**.
- Controprova locale già esistente (ST-02): `job_1798052783051134933_6d5b72ca`
  (stesso tipo di piano clip-only) ha chiuso in **27,2 s** con log
  `finalization.mode=auto: clip-only plan assembled locally` e `final_video` su Drive
  (`1UrQ9N2iBa_pVym3OzXvX7NC5K6bbYbSe`).
- Config in produzione: `config.yaml` → `finalization.mode: remote` (l'assemblatore locale è
  cablato ma non selezionato).

## Causa radice

1. `config.yaml` (righe 372-373) forza `finalization.mode: remote`, therefore ogni job
   clip-only viene spedito al Master anche quando non c'è nulla che il Master debba fare
   (nessun overlay, render già certificati, audio finale già certificato).
2. `internal/app/wiring/wire_script.go` (righe 646-666) installa
   `FinalizationModeSubmitter` solo se `mode != "remote"`, quindi il percorso locale
   esiste ma è di fatto dormiente.
3. Il flusso remoto somma coda Master + preparazione + prefetch + download artefatto:
   il rendimento di valore reale (render + audio) è ~10% del wall.

## Soluzione file-per-file

### 1. `config.yaml`
```yaml
# prima
finalization:
  mode: remote

# dopo (default di prodotto per i piani clip-only; overlay e piani non assemblables
# ricadono automaticamente sul Master grazie al fallback fail-closed di "auto")
finalization:
  mode: auto
```
Nota: `auto` sceglie locale **solo** quando `LocalClipSubmitter.CanAssemble(result)` è vero
(nessun overlay, timeline canonica presente, audio finale con path, render certificati);
in tutti gli altri casi usa il Master.

### 2. `internal/platform/config/types.go`
`FinalizationConfig.Normalize()` già accetta `remote|local|auto`. Aggiungere la
documentazione del comportamento di default e un test di regressione:
```go
// internal/platform/config/types_test.go
func TestFinalizationAutoIsAcceptedAndDefaultsRemote(t *testing.T) {
    if got, err := (FinalizationConfig{}).Normalize(); err != nil || got != "remote" { t.Fatalf(...) }
    if got, err := (FinalizationConfig{Mode: "auto"}).Normalize(); err != nil || got != "auto" { t.Fatalf(...) }
}
```

### 3. `internal/app/modules/script/finalization_mode_submitter.go`
Aggiungere l'osservabilità della scelta (oggi c'è solo un log parziale):
```go
func (s *FinalizationModeSubmitter) SubmitFinalJob(ctx context.Context, result *contract.GenerateResult) (scriptgen.RemoteFinalJobResult, error) {
    if s.mode == "auto" && s.local.CanAssemble(result) {
        observability.FinalJobOwnerDecisionsTotal.WithLabelValues("local", "clip_only").Inc()
        s.log.Info("finalization.mode=auto: clip-only plan assembled locally")
        return s.local.SubmitFinalJob(ctx, result)
    }
    if s.mode == "auto" {
        observability.FinalJobOwnerDecisionsTotal.WithLabelValues("remote", "not_assemblable").Inc()
    }
    return s.remote.SubmitFinalJob(ctx, result)
}
```
Nuovo file `internal/platform/observability/metrics_finalization.go`:
```go
var FinalJobOwnerDecisionsTotal = promauto.NewCounterVec(prometheus.CounterOpts{
    Name: "final_job_owner_decisions_total",
    Help: "Final job owner decisions by owner (local|remote) and reason",
}, []string{"owner", "reason"})
```

### 4. `internal/capabilities/scripts/finaljob/local_clip_submitter.go`
Verificare che il percorso locale venga eseguito **prima** di qualunque chiamata PREPARE:
- `CanAssemble` già rifiuta overlay e render mancanti;
- aggiungere in `SubmitFinalJob` un controllo sul file finale (esiste, size > 0) e calcolo
  SHA-256 già presente, con errore stabile `LOCAL_FINAL_ARTIFACT_INVALID` se manca.
- aggiungere test `TestLocalFinalizerRefusesMissingRenderPath` (se non già presente).

### 5. `internal/app/wiring/wire_script.go`
Nessuna modifica funzionale: il wiring attuale è già corretto per `auto`. Aggiungere solo
log all'avvio anche per `remote` (oggi logga solo se `!= remote`) e il valore effettivo:
```go
log.Info("final job owner configured", zap.String("finalization_mode", finalizationMode))
```

## Test da aggiungere

1. `internal/platform/config/types_test.go`: Normalize auto/local/remote/unknown.
2. `internal/app/modules/script/finalization_mode_submitter_test.go` (già esistente):
   casi `auto` clip-only → local, `auto` con overlay → remote, `local` non assemblable → errore.
3. Test di integrazione canary: submit clip-only → nel log `job_inspect`/journal compare
   `finalization.mode=auto: clip-only plan assembled locally` e **nessuna** chiamata a
   `/api/v1/jobs/pre|finalize` verso il Master.

## Verifica live e criteri di chiusura

```bash
# su config.yaml modificato, restart servizio, submit canary clip-only
VELOX_SKIP_LOCAL_PREFLIGHT=1 VELOX_ALLOW_PROJECT_RERUN=1 \
  scripts/submit-and-poll.sh ops/jobs/longform_batch_20261223/payloads/whack100_canary_st05_remote.generate.json \
  whack100_goodbye_forever_timeline_20261222 lf01-local-canary-20261224 300
```
Criteri:
- [ ] `remote_final_job` risulta < 5% del wall nel canary (target < 10 s su 149 s).
- [ ] `final_video` pubblicato su Drive localmente (file_id nei log).
- [ ] `final_job_owner_decisions_total{owner="local",reason="clip_only"}` incrementato.
- [ ] Nessuna regressione su un job con overlay: rimane sul Master.

**Rollback:** riportare `finalization.mode: remote` in `config.yaml` e restart (nessuna
migrazione dati).

## Implementazione

Implementazione 2026-12-24: `config.yaml` portato a `finalization.mode: auto`; aggiunta metrica `final_job_owner_decisions_total` (`internal/platform/observability/metrics_finalization.go`) e incrementi in `FinalizationModeSubmitter`; test `TestFinalization*` verdi. Manca evidenza live post-deploy.

## Evidenza live (2026-12-24, deploy 4a8555f99)

- Job `job_1798102611562933506_efcec988` SUCCEEDED, wall **10,16 s** (baseline 149 s), `remote_final_job` **0,236 s = 2,3%** del wall.
- Log: `finalization.mode=auto: clip-only plan assembled locally` (08:57:01Z), `artifact published to Drive` file `1cbwVbfHYM-RGSihZUgB7roLN3PS5zW0O` (6.262.733 byte).
- `/health` serve `git_commit=4a8555f99`; criteri live di LF-01 soddisfatti.
