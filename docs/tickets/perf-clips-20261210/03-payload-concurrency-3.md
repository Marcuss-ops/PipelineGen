# 03 — Payload clip a `concurrency: 3` mentre il servizio ne consente 6

**Stato:** RISOLTO nei generatori operativi.

## Sintomo

In `systemd`, `pipelinegen.service` ha:

```
VELOX_CONCURRENT_VIDEO_EXTRACTS=6
```

ma i payload dei job Sauce Walka e OTF Jam dichiaravano `"concurrency": 3`.
`fanOutConcurrency` usa `min(limite_servizio, richiesta)`, quindi ogni job
girava a 3 lane e lasciava 3 slot inutilizzati.

## Causa

Il valore è stato copiato tra i `build_payload.py` dei job storici. Non esiste
un default applicativo diverso: con `concurrency` omesso il servizio userebbe 6.

## Soluzione applicata

Tutti i generatori in `ops/jobs/**/build_payload.py` sono passati da 3 a 5:

```bash
grep -rl '"concurrency": 3' ops/jobs --include='build_payload.py' \
  | xargs sed -i 's/"concurrency": 3/"concurrency": 5/'
```

File aggiornati:

- `sauce_walka_federal_case_20261210`
- `lil_durk_otf_jam_20261210`
- `sauca_walka_obsession_20261209`
- `coronasland_20261210`
- `sauce_walka_rappers_react_20261210`
- `fedez_chiara_ferragni_20261208`
- `garlasco_20261204`

## Perché 5 e non 6

L'encode canonico libx264 veryfast su un clip 1080p usa ~5 core (misurato:
18,5–22 s per 60 s, CPU 490–570%). Con 24 core:

- 3 lane ≈ 15 core → margine sprecato;
- 4 lane ≈ 20 core → sicuro;
- 5 lane ≈ 25 core → saturazione piena, un filo di oversubscription;
- 6 lane ≈ 30 core → contesa, utile solo se parte del tempo è rete/Whisper.

Con il daemon Whisper ora caldo, la lane passa più tempo a encodare e meno ad
aspettare: 5 è il compromesso. Se il job è quasi tutto rete (sorgenti corte),
6 può essere leggermente meglio; se compaiono timeout o latenza nel delivery,
scendere a 4.

## Verifica

```bash
grep -rn '"concurrency":' ops/jobs --include='build_payload.py'
```

Tutti i generatori devono mostrare 5. I payload già inviati restano com'erano:
il cambio vale per i job futuri generati da questi script.

## Rollback

Riportare il valore a 3 nei generatori. Non serve toccare il servizio.

## Nota

Questo knob non riguarda lo stock: lo stock ha
`max_concurrent_stock_downloads: 6` e `max_concurrent_stock_cuts: 3`, che sono
altri budget (rete vs CPU/FFmpeg) e non vanno confusi con la fan-out YouTube.
