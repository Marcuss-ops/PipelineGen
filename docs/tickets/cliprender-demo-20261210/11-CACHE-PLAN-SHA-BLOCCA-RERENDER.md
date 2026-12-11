# 11 — La cache per `plan_sha256` impedisce di ri-renderizzare dopo un fix del renderer

**Data:** 2026-12-10
**Priorità:** P1 (operativo: dopo un upgrade del renderer lo stesso payload
continua a servire l'artefatto vecchio, quindi il fix non è verificabile né
consegnabile senza alterare il payload)
**Area:** `clip.render` (PipelineGen) → deduplica per piano sigillato
**Stato:** RISOLTO (2026-12-10; committato in `f92d4ac3a` il 2026-12-11) — epoch del renderer nella chiave + `execution.force`
**Scoperto durante:** verifica del fix del ticket 07

---

## 0. Risoluzione (2026-12-10)

### 0.1 L'identità del renderer entra nella fingerprint

La fingerprint non è più solo `RendererLoweringVersion`: è `RendererEpoch()`,
calcolata in `internal/kernel/renderinfo`.

- **Nessun digest configurato** → l'epoch è esattamente la lowering version
  storica: nessuna invalidazione gratuita, le cache esistenti restano
  indirizzabili.
- **`CHRONON3D_BUILD_SHA256` configurato** (deploy del binario) → l'epoch è
  `lowering + "+abi:" + backend_abi + "+sha256:" + build_sha256`. Installare un
  renderer nuovo cambia la fingerprint, quindi il payload identico produce un
  child e un artefatto nuovi invece dell'hit sul vecchio.
- Il digest è validato (64 hex): un valore malformato **fallisce la
  composizione** (`cliprender.Build`) invece di degradare in silenzio a
  "nessun epoch", che avrebbe riaperto il ticket esattamente dopo un upgrade.
- L'epoch è pubblicato su `/api/health` come `renderer_epoch`
  (`kernel/renderinfo` + `transport.HealthHandler.SetRendererEpoch`).

Committato in `f92d4ac3a` (2026-12-11); lo stesso commit porta i contatori
nativi della maschera arrotondata nel sidecar e nei metadati del job.

### 0.2 `execution.force`

Nuovo campo sul payload: `{"execution":{"force":true}}`.

- salta **entrambi** i percorsi di riuso (cache handler, cache worker e
  `tryRenderReuse` destination-independent);
- la correlazione del job diventa `cliprender:<fp>:force:<nonce>`, con il nonce
  preso da `X-Request-ID` / `Idempotency-Key` quando presenti (un retry forzato
  converge sullo stesso child) e casuale altrimenti;
- il risultato del job dichiara `force_render: true` e `render_reused: false`;
- `force` **non** entra nella fingerprint: due richieste degli stessi pixel
  restano un'unica identità di render, il bypass è per-sottomissione.

### 0.3 File toccati

| Area | File |
|---|---|
| Identità | `internal/kernel/renderinfo/renderinfo.go`, `internal/capabilities/cliprender/renderer_identity.go`, `fingerprint.go` |
| Force | `request_specs.go`, `handler.go`, `worker.go`, `worker_result.go`, `module.go`, `internal/app/wiring/registry_internal_modules_render.go` |
| Health | `transport/health.go`, `routes_health.go` |
| Test | `renderer_identity_test.go`, `force_render_test.go`, `health_renderer_epoch_test.go` |

### 0.4 Criteri di accettazione

| # | Criterio | Stato |
|---|---|---|
| 1 | Cambio di `chronon_build_sha256` ⇒ child/artefatto nuovi | **Soddisfatto** (epoch nella fingerprint; verificato end-to-end) |
| 2 | `render.force: true` forza il render e il job lo dichiara | **Soddisfatto** (`force_render` nel result; test handler + result) |
| 3 | Payload identico + stesso renderer ⇒ riuso del child | **Soddisfatto** (default epoch = lowering version; test) |
| 4 | Epoch visibile in `/api/health` | **Soddisfatto** (`renderer_epoch`) |

> Resta vero il workaround storico (perturbare un float che quantizza allo
> stesso byte) ma non è più necessario: `force` è il contratto esplicito, e
> l'epoch rende l'upgrade automaticamente invalidante quando il deploy esporta
> il digest del binario.

---

## 1. Sintomo

1. Si installa il binario Chronon corretto e si riavviano i daemon.
2. Si rilancia **lo stesso** payload demo su `/api/clips/render`.
3. La risposta è immediata e il child è **quello di prima**:

```
parent: job_1796920649728101531_3cd1583e
child:  job_1796920650705774688_161b25ed
plan_sha256: 4e4ef666b6c62e748113c0eb80dcf46c2b121c561a992977520d37eb9fb3ee2c
asset: cliprender_52769cdda131fe0bef8d5328   # il render quadrato pre-fix
```

Nessun render nuovo parte: `phase` del child resta `rendered` con il vecchio
timestamp. Il fix è installato ma non viene mai eseguito.

## 2. Causa

`clip.render` deduplica i render sul piano sigillato: a parità di
`plan_sha256` riusa il child già completato. Il piano è una funzione pura del
payload (sorgente + stile + output + audio), quindi **non contiene nessuna
identità del renderer**: versione di Chronon, ABI degli shader, versione del
compilatore di piano, né il binario in uso.

Conseguenza: un upgrade del renderer non invalida nulla. La cache è corretta
per "stesso input → stesso output", ma l'assunzione "stesso piano ⇒ stessi
pixel" è falsa nel momento in cui cambia il codice che esegue il piano.

## 3. Impatto

- Un fix del renderer non è verificabile end-to-end con il payload reale: per
  vedere i pixel nuovi bisogna **cambiare il payload**, cioè produrre un
  artefatto che non corrisponde più al documento consegnato.
- In produzione, un cliente che ri-lancia lo stesso job dopo un fix continua a
  ricevere l'artefatto difettoso, senza alcun segnale.
- Il workaround usato in questa sessione (perturbare un float invisibile,
  `subtitles.style.background.opacity: 0.72 → 0.7200001`) funziona solo perché
  il valore quantizza allo stesso byte ASS: è una coincidenza sfruttata, non un
  contratto.

## 4. Fix, passo per passo

### Passo 1 — Mettere l'identità del renderer nella chiave di riuso

Aggiungere al piano (o al calcolo della chiave di deduplica) un blocco
`renderer`:

```json
"renderer": {
  "chronon_version": "0.1.0",
  "chronon_build_sha256": "4bf0c4620782c9d6eaee996217dee63f18ff5ea0de637076a77e1639ef4b1199",
  "backend_abi": "vulkan-surface-api/3",
  "plan_compiler": "clip-render-plan.v1+2026-12-10"
}
```

Regole:

- `chronon_build_sha256` è lo SHA-256 del binario `chronon3d_cli` installato
  (o del pacchetto), letto dal daemon all'avvio e riportato in ogni risposta;
- `backend_abi` è una costante di codice, incrementata quando cambia il
  contratto degli op di surface (come `mask_rounded_rect_surface` introdotto
  dal ticket 07);
- il blocco entra nel calcolo di `plan_sha256` **solo** per la chiave di
  deduplica, non nel piano sigillato che descrive i pixel: due piani con lo
  stesso contenuto visivo ma renderer diversi devono produrre due artefatti
  distinti e due record distinti.

### Passo 2 — Esporre un override esplicito

Sulla richiesta `clip.render`:

```json
"render": { "force": true }
```

Semantica: salta la deduplica per piano, crea un child nuovo, mantiene
l'idempotenza dell'upload Drive (che è già per `asset_id + filename`, vedi
`drive_outbox.go`). Va rifiutato con 400 se `force` è presente e il payload non
è valido, e deve essere tracciato nel job (`render_reused: false`,
`force_render: true`) per l'audit.

### Passo 3 — Invalidazione automatica all'upgrade

Al riavvio, se `chronon_build_sha256` è cambiato rispetto all'ultimo valore
registrato:

- scrivere una riga di audit (`renderer_epoch_changed from=… to=…`);
- non cancellare nulla: la deduplica semplicemente non trova più match, quindi
  il prossimo submit ri-renderizza;
- esporre l'epoch corrente in `/api/health` e nel pannello operativo.

### Passo 4 — Documentare il workaround finché il fix non c'è

Nel README della demo e in `docs/operations/`:

> Dopo un upgrade del renderer, per forzare un nuovo render con lo stesso
> payload si può perturbare un valore che quantizza allo stesso byte
> (es. `subtitles.style.background.opacity` a 7 decimali). Verificare sempre
> che l'artefatto del sottotitolo abbia lo stesso SHA-256 del payload
> originale: se cambia, il payload è cambiato davvero.

La prova usata in questa sessione:

```
payload 0.72        -> subtitles.ass sha256 f2fe7695c493e596211a0853aa3c5431b185febcab8fe4017442e3a38b9d2c77
payload 0.7200001   -> subtitles.ass sha256 f2fe7695c493e596211a0853aa3c5431b185febcab8fe4017442e3a38b9d2c77
alpha ASS: 0.72 -> 71 (0x47), 0.7200001 -> 71 (0x47)
```

## 5. Criteri di accettazione

1. Dopo un cambio di `chronon_build_sha256`, lo stesso payload produce un
   child nuovo e un artefatto nuovo.
2. `render.force: true` forza il render e il job lo dichiara.
3. Un payload identico con lo stesso renderer continua a riusare il child
   (nessuna regressione sulla deduplica).
4. L'epoch del renderer è visibile in `/api/health`.

## 6. Riferimenti

- Payload demo:
  `refactored/ops/jobs/albano-romina-demo-20261210/albano-romina-sub-bg-grid-demo.json`
- Child riusato: `job_1796920650705774688_161b25ed`
  (`plan_sha256 4e4ef666…`, asset `cliprender_52769cdda131fe0bef8d5328`)
- Child nuovo dopo la perturbazione: `job_1796929870000075473_6944f1ec`
  (`plan_sha256 b2b9671b…`, asset `cliprender_aa61cefe1482fb56df6bfe8e`)
- Binario installato: SHA-256
  `4bf0c4620782c9d6eaee996217dee63f18ff5ea0de637076a77e1639ef4b1199`
  (backup del precedente: `/usr/local/bin/chronon3d_cli.prev-20261210`)
