# Build isolation (ticket 01)

The host runs production services (`pipelinegen`, `renderinggen-queue`,
`renderinggen-worker`, `chronon3d`) and compiles Chronon3d C++ on the same
24-vCPU / 29 GiB machine. Without a bound, eight `cc1plus` processes plus the
TTS worker saturate the host, fill the 4 GiB swap file and turn a 73 s
voiceover into a 528 s retry.

## Install the slice

```bash
sudo install -m 0644 ops/systemd/velox-build.slice /etc/systemd/system/velox-build.slice
sudo systemctl daemon-reload
```

This is inert until a build uses it.

## Run a build

```bash
scripts/build-isolated.sh make -C Chronon3d build
scripts/build-isolated.sh cargo build --release
```

The script enters `velox-build.slice` (6 cores, 8 GiB soft / 12 GiB hard,
`nice 19`). If the slice is missing or the caller cannot enter it, it falls
back to `nice -n 19` and says so; it never skips the build silently.

## Protect the production units (maintenance window)

Install the drop-in into each unit that must win against a build:

```bash
for unit in pipelinegen renderinggen-queue renderinggen-worker chronon3d; do
    sudo install -d "/etc/systemd/system/${unit}.service.d"
    sudo install -m 0644 ops/systemd/10-protect-production.conf \
        "/etc/systemd/system/${unit}.service.d/10-protect-production.conf"
done
sudo systemctl daemon-reload
```

Restarting the units is a separate, explicit step; it interrupts running jobs.

## Verify

```bash
systemctl cat velox-build.slice
systemd-run --quiet --scope --slice=velox-build.slice -- true && echo slice-ok
systemd-cgtop --order=cpu
```

Acceptance: with a build running, a six-scene voiceover stays ≤ 90 s and swap
stays below 1 GiB.
