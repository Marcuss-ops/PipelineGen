# 32 — BrainRust: `HEAD` non compila da checkout pulito

**Data:** 2026-12-10
**Priorità:** P0 (rendiva non riproducibile ogni build di `pipelinegen-muscles`)
**Area:** `BrainRust/pipelinegen-muscles` (config, cut, encoder, gpu)
**Stato:** **CHIUSO e verificato** (`07caec1`): build e test da worktree
pulita, set completo installato (`semantic-engine`, `pipelinegen-muscles`,
manifest) e `make verify-rust-binary` verde.

## Sintomo

Un checkout pulito di `c1504f4` (**prima** del fix) non compila:

```text
error[E0425]: cannot find function `resolve_decode_accelerator` in module `crate::gpu`
  --> pipelinegen-muscles/src/cut.rs:70:21
error[E0425]: cannot find function `delivery_filter` in module `crate::config`
  --> pipelinegen-muscles/src/render_stock_canonical_executor.rs:246:24
error[E0425]: cannot find function `delivery_filter` in module `crate::config`
  --> pipelinegen-muscles/src/transform_operations.rs:142:32
error[E0425]: cannot find function `delivery_filter` in module `crate::config`
  --> pipelinegen-muscles/src/transform_operations.rs:206:32
error[E0599]: no method named `decode_policy` found for struct `MediaConfig`
  --> pipelinegen-muscles/src/gpu.rs:237:38
error: could not compile `pipelinegen-muscles` (lib) due to 5 previous errors
```

Comando che lo riproduce:

```bash
git -C BrainRust worktree add /tmp/brainrust-clean-c1504f4 c1504f4
cd /tmp/brainrust-clean-c1504f4
CARGO_NET_OFFLINE=true CARGO_TARGET_DIR=/tmp/brainrust-clean-target \
  cargo build --release -p pipelinegen-muscles --locked
```

## Causa

Il commit `6b0409e` («applicare la policy di decode a ogni capability video»)
ha cambiato `gpu.rs` (nuova `DecodePolicy`, `parse_decode_policy`,
`resolve_decode_for`) ma **non** ha committato i file complementari che i
chiamanti già usavano:

| File | Cosa mancava in `HEAD` |
|---|---|
| `pipelinegen-muscles/src/config.rs` | `MediaConfig::decode_policy`, `EncoderPolicy::threads`, `config::delivery_filter` |
| `pipelinegen-muscles/src/cut.rs` | chiamata a `decode_policy`/`resolve_decode_for`, filtro fps-first, pool continuo |
| `pipelinegen-muscles/src/encoder.rs` | `threads` nel costruttore di `EncoderPolicy` e `-threads` solo per encoder software |

`render_stock_canonical_executor.rs` e `transform_operations.rs` (già
committati) chiamavano `config::delivery_filter`, quindi **`HEAD` era già
rotto indipendentemente dal commit 6b0409e**. Il working tree locale
compilava solo perché conteneva le modifiche non committate: ogni build
«locale» produceva un binario non attribuibile (`worktree_dirty=true`), e un
deploy da checkout pulito falliva.

## Fix applicato

Commit **`07caec1`** in `BrainRust`:

```text
perf(muscles): completare policy di decode, filtro di delivery e pool di cut
```

Contiene esattamente i tre file `pipelinegen-muscles` (config, cut, encoder),
con:

- `delivery_filter(fps, width, height)` unico, ordine **fps → scale → pad →
  setsar=1**;
- `MediaConfig::decode_policy()` con token sconosciuti fail-closed;
- `EncoderPolicy::threads` opzionale, emesso solo per encoder software e mai
  per NVENC/QSV/VAAPI;
- pool di cut continuo con conservazione dell'ordine di richiesta.

I file `overlay-compiler/...` modificati nel working tree **non** sono stati
committati: appartengono a un'altra sessione e non servono a questo fix.

## Verifica eseguita

```bash
# worktree pulita sul commit del fix
git -C BrainRust worktree add /tmp/brainrust-clean-07caec1 07caec1
cd /tmp/brainrust-clean-07caec1
CARGO_NET_OFFLINE=true CARGO_TARGET_DIR=/tmp/brainrust-clean-target \
  cargo build --release -p pipelinegen-muscles --locked
# → Finished `release` profile

CARGO_NET_OFFLINE=true CARGO_TARGET_DIR=/tmp/brainrust-clean-target \
  cargo test --release -p pipelinegen-muscles --locked --lib
# → test result: ok. 171 passed; 0 failed
```

Artefatto pulito già messo da parte:

```text
/tmp/brainrust-deploy-clean/pipelinegen-muscles
sha256 fa1ac34d71662cc80039ffd3f731efc1000a2cf5ce7a957a19ba768023713de0
```

## Deploy eseguito il 2026-12-10 alle 19:38 UTC

Con `running_jobs=0` e nessun processo `pipelinegen-muscles` vivo:

```text
installato: bin/pipelinegen-muscles      0057e6a9f72ebac1f34e2486f9b78023b186b6479e37564bb974cc21a0dcfa54
            bin/semantic-engine             d19c0b2373ca257e1548aa10e6ab2dced340ee2bacc73521c9d443ad5f585df6
            bin/BRAINRUST_RELEASE.json      git_sha=07caec1, worktree_dirty=false
backup:     bin/pipelinegen-muscles.bak-20261210-fa1ac34d e
            bin/semantic-engine.bak-20261210-pre-full
```

Il set è stato costruito da `/tmp/brainrust-clean-c1504f4` (checkout pulito di
`07caec1`) con `build-semantic-engine.sh`; il primo passaggio muscles-only
(`fa1ac34d…`) è stato sostituito dal set coerente `0057e6a9…`/`d19c0b23…`.
Il Producer è stato riavviato dopo l'installazione e `make verify-rust-binary`
riporta `fresh: BrainRust 07caec1` con entrambi gli SHA.

## Deploy (solo a job fermi)

Il binario è usato dai processi `pipelinegen-muscles` **generati dal
Producer**; non c'è un demone da riavviare. Sostituirlo mentre un processo è
vivo mescola versioni solo per i nuovi job, quindi:

```bash
# 1. nessun job attivo
curl -sS http://127.0.0.1:8000/ready | jq '.checks.jobs.running_jobs'   # 0
pgrep -af 'pipelinegen-muscles' | grep -v grep                          # vuoto

# 2. backup del binario live (sha 5b2db4bd…)
ROOT=/home/pierone/src/go-master/projects/Pyt/VeloxEditing/refactored
cp -p "$ROOT/bin/pipelinegen-muscles" \
      "$ROOT/bin/pipelinegen-muscles.bak-20261210-5b2db4bd"

# 3. build del set completo dal checkout pulito (muscles + semantic-engine +
#    manifest, così il freshness gate resta verde)
cd "$ROOT"
BRAINRUST_DIR=/tmp/brainrust-clean-07caec1 \
RUST_BIN_DIR=/tmp/brainrust-deploy-clean \
  bash scripts/ci/build-semantic-engine.sh

# 4. install atomico
install -m 0755 /tmp/brainrust-deploy-clean/pipelinegen-muscles \
  "$ROOT/bin/pipelinegen-muscles.new"
mv -f "$ROOT/bin/pipelinegen-muscles.new" "$ROOT/bin/pipelinegen-muscles"
install -m 0644 /tmp/brainrust-deploy-clean/BRAINRUST_RELEASE.json \
  "$ROOT/bin/BRAINRUST_RELEASE.json"

# 5. verifica
sha256sum "$ROOT/bin/pipelinegen-muscles"   # fa1ac34d…
make -C "$ROOT" verify-rust-binary
```

**Rollback:** rimettere `pipelinegen-muscles.bak-20261210-5b2db4bd` e il
vecchio `BRAINRUST_RELEASE.json` (release v0.3.8), poi verificare che il
Producer riparta con i job normali.

## Criterio di chiusura

- [x] Un checkout pulito di `HEAD` compila.
- [x] I test unitari di `pipelinegen-muscles` passano (171).
- [x] Esiste un binario attribuibile al commit, con SHA registrato.
- [ ] Il binario è installato e `verify-rust-binary` è verde.
- [ ] Un job con `normalize`/`cut`/`proxy` mostra `-threads` solo su encoder
  software e nessuna regressione di durata/SHA.

## Riferimenti

- Fix: `BrainRust` `07caec1` (parent `c1504f4`).
- Policy decode: `BrainRust/pipelinegen-muscles/src/gpu.rs`.
- Filtro delivery: `BrainRust/pipelinegen-muscles/src/config.rs`.
- Build/stamp: `refactored/scripts/ci/build-semantic-engine.sh`.
