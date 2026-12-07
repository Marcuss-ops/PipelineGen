# 01 — Le build C++/Rust/Go sullo stesso host affamano la produzione

**Data:** 2026-12-07
**Priorità:** P0 (bloccante, causa diretta di timeout e retry)
**Area:** host di produzione / systemd / build toolchain
**Impatto osservato:** voiceover da 72,9 s a 528 s (7,2×), timeout
`PROVIDER_TIMEOUT` al primo tentativo, job live da 32m37s invece di ~6–10 min.
**Stato:** INSTALLATO SULL'HOST (2026-12-07) — slice e drop-in attivi/caricati;
restano la prova con un payload reale, lo swap e le 24 h di osservazione.
**Piano:** [PIANO-COMPLETAMENTO.md](PIANO-COMPLETAMENTO.md) — come risolverlo e come completarlo.
**Evidenza:** build `cargo build -p pipelinegen-muscles` dentro
`/velox.slice/velox-build.slice/run-…scope` con `exit=0` in 17,69 s;
`systemd-cgtop` mostra la slice; zero artefatti root-owned in `target/`.

## Sintomo

Il 2026-12-07 il job `job_1796632658565080498_0e9c9ef5` è stato creato alle
08:37:38Z. Il primo tentativo è rimasto in `GENERATING_VOICEOVERS` per
**15m07s** senza chiudere una sola scena, fino a `PROVIDER_TIMEOUT` alle
08:52:46Z. Il retry 2/3 ha impiegato **528 s** (08:52:52 → 09:01:40) per le
stesse 6 scene che in r17b avevano richiesto **72,9 s** (la più lenta 65,9 s).
Il job è poi riuscito, ma con wall di 32m37s.

Nello stesso intervallo, sullo stesso host:

```
Swap: 4,0Gi totali, 4,0Gi usati (100%)
RAM:  29Gi totali, 18Gi usati
GPU:  RTX A4000, 1202 MiB / 16376 MiB, util 0%
CPU:  8+ processi cc1plus al ~100% ciascuno
      1–2 processi tts_edge_server.py al 529–769% di CPU
```

## Causa

Non c'è isolamento tra compilazione e produzione. `Chronon3d/build` (23 GB)
viene compilato con `cc1plus` illimitato mentre `pipelinegen`,
`renderinggen-worker` e `chronon3d` servono job reali. Con 29 GiB di RAM e
4 GiB di swap, la pressione porta lo swap al 100% e il TTS — che è Python +
Edge + faster-whisper — perde la CPU che gli serve. Il timeout non è un
difetto del provider: è contesa di risorse.

## Fix

1. **Slice systemd per le build.** Creare `velox-build.slice` e lanciare ogni
   build con limiti espliciti:

   ```ini
   # /etc/systemd/system/velox-build.slice
   [Slice]
   CPUQuota=600%
   MemoryHigh=8G
   MemoryMax=12G
   IOWeight=50
   ```

   ```bash
   systemd-run --slice=velox-build.slice --nice=19 --scope make -C Chronon3d build
   cargo build --release   # dentro lo stesso scope
   ```

2. **Proteggere i servizi di produzione.** Nel drop-in delle unit
   `pipelinegen.service`, `renderinggen-worker.service`, `chronon3d.service`:

   ```ini
   [Service]
   CPUWeight=800
   IOWeight=800
   OOMScoreAdjust=-500
   ```

3. **Swap proporzionato.** 4 GiB non bastano con build C++ da 23 GB. Portare
   lo swap a 16–32 GiB su NVMe (non su disco lento) e impostare
   `vm.swappiness=10`; in alternativa eliminare lo swap e usare `zram`.
4. **Finestra di build.** Se non si può separare l'host, vietare le build
   quando c'è un job `script.generate` in `RUNNING` (controllo in
   `start_server.sh` o wrapper di build).
5. **Alert.** Swap > 50%, `voiceover` p95 > 120 s, `PROVIDER_TIMEOUT` su TTS:
   notifica, non silenzio.

## Criteri di accettazione

- Con una build `cc1plus` attiva, il voiceover di 6 scene resta ≤ 90 s.
- Swap usato < 1 GiB durante una build; nessun `PROVIDER_TIMEOUT` TTS in 7 giorni.
- `systemd-cgtop` mostra la slice di build separata e i servizi di produzione
  con peso CPU maggiore.

## Implementazione nel repo (2026-12-07)

- `ops/systemd/velox-build.slice`: `CPUQuota=600%`, `MemoryHigh=8G`,
  `MemoryMax=12G`, `IOWeight=50`, `TasksMax=64`.
- `ops/systemd/10-protect-production.conf`: `CPUWeight=800`, `IOWeight=800`,
  `OOMScoreAdjust=-500` per i servizi di produzione.
- `scripts/build-isolated.sh`: esegue il comando nella slice con `nice 19`;
  se la slice non è installata o manca il privilegio, ripiega su
  `nice -n 19` e lo dichiara (mai skip silenzioso). Verificato con
  `bash -n` e con un comando reale: exit 0.
- `ops/systemd/README.md`: installazione, uso e verifica.

## Installazione sull'host (2026-12-07)

Fatto:

- `velox-build.slice` installata in `/etc/systemd/system/` + `daemon-reload`.
- `10-protect-production.conf` installato in `pipelinegen.service.d/`,
  `renderinggen-queue.service.d/`, `renderinggen-worker.service.d/`,
  `chronon3d.service.d/`; `systemctl show` riporta `CPUWeight=800` e
  `OOMScoreAdjust=-500`. **Nessun servizio è stato riavviato**: il drop-in
  diventa effettivo al prossimo restart della unit.
- Prova di ingresso nella slice: `sudo systemd-run --quiet --scope
  --slice=velox-build.slice -- true` → `/proc/self/cgroup` =
  `0::/velox.slice/velox-build.slice/run-…scope`.

Due difetti reali trovati usando la slice, entrambi corretti:

1. **`TasksMax=64` troppo basso.** Un `cargo build -p pipelinegen-muscles`
   dentro la slice moriva nel linker: `ld terminated with signal 6 [Aborted]`,
   `std::__throw_system_error` da `libLLVM` (creazione thread fallita) perché
   `cargo -j24` + jobserver + thread del linker superano 64 task. Portato a
   `TasksMax=256`: la stessa build completa in 17,69 s. Il limite resta un
   bound contro una build impazzita, non un tetto che rompe un build valido.
2. **`sudo scripts/build-isolated.sh` eseguiva la build come root.** Otto file
   in `target/` sono diventati root-owned e la build successiva è fallita con
   `could not write output … Permission denied`; inoltre root usa
   `HOME=/root`, quindi la toolchain dell'utente non era visibile. Lo script ora
   entra nella slice come root ma **esegue il comando come `SUDO_UID`/
   `SUDO_GID`**, con `HOME` e `PATH` dell'utente (incluse `~/.cargo/bin`,
   `~/.local/bin`, `~/go/bin` se esistono), e risolve l'eseguibile dentro lo
   scope (`bash -c 'exec "$@"'`) perché systemd risolve il comando con il PATH
   del manager, prima di `--setenv`.

## Verifica

- [x] `systemctl cat velox-build.slice` mostra la slice installata.
- [x] Una build reale compare sotto `velox-build.slice` in `systemd-cgtop`
      (`run-…scope`, CPU e memoria contabilizzati dalla slice).
- [ ] Con una build attiva, il voiceover di 6 scene resta ≤ 90 s: richiede un
      payload reale sul servizio live.
- [ ] Swap usato < 1 GiB durante una build: **non raggiunto**, lo swap era già
      pieno (4,0/4,0 GiB) prima di questo intervento; la slice non lo svuota.
      Il punto 3 del fix (swap 16–32 GiB su NVMe o zram) resta da fare.
- [ ] `NRestarts` di `renderinggen-worker` e `chronon3d` invariati dopo 24 h.

Per una build isolata: `sudo scripts/build-isolated.sh <comando>`; senza `sudo`
lo script ripiega su `nice -n 19` e lo dichiara (mai skip silenzioso).
