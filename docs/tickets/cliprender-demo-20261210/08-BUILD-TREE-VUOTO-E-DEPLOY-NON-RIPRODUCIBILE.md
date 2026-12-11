# 08 — Il tree di build di Chronon era vuoto: nessun rebuild incrementale possibile

**Data:** 2026-12-10
**Priorità:** P1 (blocca qualunque fix del renderer: senza build non si corregge
niente)
**Area:** Chronon — toolchain (`build-fast.sh`, `vcpkg_bootstrap`), deployment
systemd, configurazione RenderingGen
**Stato:** mitigato in questa sessione (rebuild completo eseguito); la causa
strutturale è ancora aperta.

---

## 1. Sintomo

Per correggere la maschera arrotondata (ticket 07) serve ricompilare Chronon.
Il primo comando di build trova:

```
Chronon3d/.tmp/chronon-builds/            # non esiste
Chronon3d/build/chronon/linux-video-fast-dev/   # esiste ma è VUOTA
Chronon3d/build/chronon/linux-turbo/CMakeFiles  # solo residui
Chronon3d/vcpkg_bootstrap/installed/vcpkg       # solo il tool, nessun pacchetto
```

`/etc/renderinggen/renderinggen.yaml` però dichiara:

```yaml
chronon:
  home: /home/pierone/.../Chronon3d/build/chronon/linux-video-fast-dev
```

cioè la directory di build **canonica di produzione** è vuota. Il binario in
esecuzione (`/usr/local/bin/chronon3d_cli`, 127.595.392 byte, 2026-12-07 11:51)
non ha più il suo tree: non è ricostruibile in modo incrementale e non è
verificabile che corrisponda al sorgente `HEAD`.

Conseguenza operativa: `./build-fast.sh turbo` non parte a compilare, avvia
prima il bootstrap completo di vcpkg (28 pacchetti, ffmpeg/icu/vulkan inclusi)
perché `installed/` non contiene le dipendenze. Misurato in questa sessione:
**~35 minuti** prima della prima riga di C++ compilato.

## 2. Impatto

- Ogni fix al renderer costa un bootstrap completo invece di un `ninja` mirato.
- Non esiste prova che il binario in produzione sia stato costruito dal
  sorgente attuale: il fix può essere "fatto" ma non "deployed" in modo
  verificabile.
- Il fallimento è silenzioso: `build/chronon/linux-*` esiste, quindi un
  controllo di esistenza della directory passa.

## 3. Causa

Il tree di build e `vcpkg_bootstrap/installed` sono stati rimossi (pulizia
manuale o job di CI locale) senza toccare:

1. i daemon systemd, che continuano a eseguire il binario installato in
   `/usr/local/bin`;
2. la configurazione RenderingGen, che punta ancora alla directory vuota.

Il repository non ha un comando unico "ricostruisci e reinstalla in modo
verificabile", quindi la ricostruzione è rimasta una procedura orale.

## 4. Fix completo, passo per passo

### Passo 1 — Rendere il tree di build parte del contratto di deploy

Aggiungere in `Chronon3d/scripts/` uno script `deploy-daemon.sh` che:

1. verifica l'esistenza di `build/chronon/linux-video-fast-dev/CMakeCache.txt`;
   se manca, esegue `./build-fast.sh video-dev` (non `turbo`: il daemon usa
   Vulkan + CUDA interop + FFmpeg native) e si ferma con un messaggio chiaro se
   il bootstrap vcpkg deve girare;
2. esegue il build incrementale del target `chronon3d_cli`;
3. **installa** il binario con `install -m 0755` in `/usr/local/bin`;
4. verifica l'hash del binario installato contro quello appena costruito
   (`sha256sum` dei due file) e fallisce se differiscono;
5. riavvia `chronon3d.service` e `chronon3d-b.service`, attende il socket
   (`/run/chronon3d/chronon.sock`, `/run/chronon3d-b/chronon.sock`) e fa un
   health check (`chronon3d_cli doctor`);
6. stampa `git rev-parse HEAD` e la data di build, così il deployment è
   tracciabile.

### Passo 2 — Esporre la versione dal binario

Aggiungere `chronon3d_cli --version` con commit SHA e data di build
(`-DCHRONON_BUILD_COMMIT=$(git rev-parse HEAD)` in CMake). Oggi non esiste un
modo per sapere quale sorgente sta girando: il primo passo della diagnosi del
ticket 07 è stato proprio verificare che il binario fosse "abbastanza recente",
e non era verificabile.

### Passo 3 — Non puntare a una directory vuota

In `renderinggen.yaml`, `chronon.home` deve essere validato all'avvio del
worker: se la directory non contiene un `CMakeCache.txt` o è vuota, il worker
deve loggare un `WARN` esplicito (non fallire: il path serve solo agli script
di build, non al runtime). Meglio ancora: spostare il valore in una variabile
d'ambiente `CHRONON_BUILD_HOME` con default documentato, così il path non è
duplicato in due posti.

### Passo 4 — Conservare il bootstrap vcpkg

`vcpkg_bootstrap/installed` e `vcpkg_bootstrap/packages` non devono essere
cancellati dalle pulizie: aggiungerli a una allowlist (o spostare il bootstrap
in una cache condivisa `~/.cache/chronon/vcpkg`). Oggi una pulizia di
`Chronon3d/` costa 35 minuti di rete + compilazione.

### Passo 5 — Documentare i tempi

Nel README di Chronon: bootstrap completo ~35 min (misurato), build
incrementale del solo `chronon3d_cli` ~2-4 min con `ccache` caldo. Chiunque
pianifichi un fix deve sapere quale dei due costi sta pagando.

## 5. Comandi usati in questa sessione

```bash
cd Chronon3d
./build-fast.sh turbo > /tmp/chronon-build.log 2>&1 &   # bootstrap vcpkg
tail -f /tmp/chronon-build.log
```

Output del bootstrap: `Installing 4/28 fmt`, … , `27` pacchetti con
`Elapsed time`, ultimo `icu` (il più lento).

## 6. Criteri di accettazione

1. `scripts/deploy-daemon.sh` esiste, è idempotente e verifica l'hash del
   binario installato.
2. `chronon3d_cli --version` stampa commit e data di build.
3. `vcpkg_bootstrap/installed` sopravvive alle pulizie ordinarie.
4. Il README di Chronon dichiara i tempi di bootstrap e di build incrementale.
5. Dopo il deploy, `systemctl status chronon3d chronon3d-b` è `active` e
   `chronon3d_cli doctor` passa.

## 7. Riferimenti

- `Chronon3d/build-fast.sh` (`turbo`, `video-dev`, `cli`)
- `Chronon3d/CMakePresets.json`
- `/etc/renderinggen/renderinggen.yaml` → `chronon.home`, `chronon.binary`
- `Chronon3d/scripts/systemd/` (unità dei due daemon)
