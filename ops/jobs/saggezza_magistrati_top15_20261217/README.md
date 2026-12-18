# Batch saggezza_magistrati_top15_20261217 — 15 magistrati × 5 interviste

## Ambito

- 75 video (5 interviste per ciascuno dei 15 magistrati non ancora processati), 838 segmenti (482 clip ≤40s, 152 hook ≤15s, 204 micro ≤10s), profilo copyright `zoom_percent:5, mirror:true, old_tv_audio:true` su tutti i segmenti.
- Cartella Drive padre: `Clips/Saggezza` `1zXTzVAzeveuzDJvwRL5lDQSDtlxmXiK4`; per ogni magistrato una cartella dedicata e, sotto, una subfolder per video `20261217-clips-<vid>`.
- Trascritti: 75/75 ORIGINAL `it` (fonti: auto_caption, whisper_asr per fallback). `6Iga2w7i0EU` recuperato al 2° tentativo con `--retry-failed`; `mf0hxlJRpws` scartato (audio non scaricabile, sostituito con `L7SyFlbMvEY`); nel primo giro `TOaJNgp216Q` sostituito a `6Iga2w7i0EU` per lo stesso motivo.

## Esiti

- 74/75 job `SUCCEEDED` con delivery Drive completa e indicizzazione completa (verify canonico `output/verify-result3.json`).
- 1 job (`delucia-ACwHv3PdYRA`) con riga job `FAILED` per `delivery_timeout` **a dati completi**: tutti gli 8 asset del video sono nel catalogo `INDEXED` con `delivery_status=completed` e `drive_file_id`. Causa: difetto noto del binario in produzione (pre-fix `clip_delivery_recommit.go`): il replace re-commit di clip con contenuto identico sopprime l'evento di delivery (event key già `completed`) e azzera `delivery_status` a pending, quindi la barrier va in timeout. Fix di root-cause scritto ma non ancora deployato (servizio su sha `964d26bf…`).
### Riparazioni applicate

1. `ACwHv3PdYRA`: il segmento `84_98` (01:24–01:38) falliva con `COPYRIGHT_RECEIPT_AUDIO: unavailable_no_audio` — l'audio del sorgente termina a ~94s (clip: video 14s, audio 10.04s). Editoriale accorciato a `01:24–01:32` (builder: finale 01:24–01:31) e risottomesso con `strategy=replace` (chiavi `-recover1`, `-recover2`).
2. `ACwHv3PdYRA`: riparazione delivery canonica con 8 eventi `repair-youtube-drive-20261217:<clip_id>:<sha256>:v1` clonati dagli eventi originali `completed` → tutti drainati `completed`, metadati con `delivery_status=completed` + `drive_file_id`.
3. `santalucia-nl1kUt_K3lo`: 7/9 clip avevano `metadata_json` sostituito da una versione *thin* (solo campi enrich/probe) senza `copyright_receipt` né contabilità di delivery — corsa read-modify-write in condizioni di carico (i 2 clip processati per ultimi erano integri). Riparati i metadati: `copyright_receipt` ricostruito dal profilo del payload (output_sha256 = content hash), `delivery_status/drive_file_id/drive_link` risolti dai file Drive reali, campi clip (`clip_*_sec`, `transcript_path`, `indexed_*`) ripristinati.
4. `ops/tools/clips_verify.py`: l'inventario ora considera solo gli asset canonici `yt_<vid>_*` (prima segnalava come *non interpretabili* gli asset sorgente preesistenti del job De Gennaro con lo stesso video id, es. `FCingV0B0iE_main_01_part01`).

## Video per magistrato

### Nino Di Matteo (`dimatteo`) — 5 video, 70 segmenti

| video | durata | segmenti | job |
|---|---|---|---|
| `C8tti4D1-PQ` | 24:01 | 17 | `job_1797526454435865869_75fb19ea` |
| `kMHJkanaX4o` | 39:09 | 12 | `job_1797526458462922559_ece0bcd5` |
| `roqkSZdot4Q` | 25:00 | 17 | `job_1797526462425208299_9b89d898` |
| `5FvjLw177eQ` | 13:54 | 13 | `job_1797526452409514485_91de41c3` |
| `IqDJwnJXPEc` | 11:16 | 11 | `job_1797522289686478389_bfd2269a` |

### Antonio Ingroia (`ingroia`) — 5 video, 67 segmenti

| video | durata | segmenti | job |
|---|---|---|---|
| `FCingV0B0iE` | 9:10 | 11 | `job_1797522293733880573_fa367542` |
| `hj4kvdj-81E` | 22:06 | 17 | `job_1797526476716912084_3d5ee469` |
| `kH_na5Fu4us` | 34:26 | 17 | `job_1797526478747953051_7fe0a9d0` |
| `eb1Jp4JW74c` | 8:25 | 11 | `job_1797526474668181956_e80e554a` |
| `d3b-Sf4ZdxI` | 9:03 | 11 | `job_1797526472629427282_41b10f19` |

### Piergiorgio Morosini (`morosini`) — 5 video, 49 segmenti

| video | durata | segmenti | job |
|---|---|---|---|
| `MiBFZFDsKGw` | 17:40 | 13 | `job_1797526503453348339_36995b52` |
| `bGDHWBbMs_U` | 5:02 | 9 | `job_1797526505478663872_eb67aee0` |
| `LYD2K1S1--g` | 10:04 | 11 | `job_1797526501424635608_2c62973e` |
| `n29DfZ_pq0c` | 1:41 | 7 | `job_1797526507502258160_d3cde81d` |
| `P5pbfFbj8PM` | 4:35 | 9 | `job_1797522299807044990_046266dd` |

### Raffaele Cantone (`cantone`) — 5 video, 55 segmenti

| video | durata | segmenti | job |
|---|---|---|---|
| `DJq_HcpVGxw` | 10:13 | 11 | `job_1797522281644456109_0879db21` |
| `TSha84Bsfu8` | 3:35 | 9 | `job_1797526418262514331_0dc4e58a` |
| `abH_p0FcKkA` | 32:15 | 17 | `job_1797526420282308345_090cfac0` |
| `hlS8_oBns_k` | 4:27 | 9 | `job_1797526422310076695_76bfdf85` |
| `7V_Ly1YIM2o` | 5:36 | 9 | `job_1797526416245057105_aee57635` |

### Federico Cafiero De Raho (`cafieroderaho`) — 5 video, 45 segmenti

| video | durata | segmenti | job |
|---|---|---|---|
| `W1Hp8MojOLY` | 3:12 | 9 | `job_1797526410188642552_15943614` |
| `af-HPtsVyHE` | 2:10 | 7 | `job_1797526412205369355_f86f07ca` |
| `xoNDbtFF1KM` | 10:26 | 11 | `job_1797526414231745719_68787eac` |
| `Dakz_YJhVqI` | 4:07 | 9 | `job_1797526408170177974_07a80c42` |
| `Bl_FjEsekhs` | 5:03 | 9 | `job_1797522279633807918_59686a8e` |

### Giovanni Melillo (`melillo`) — 5 video, 49 segmenti

| video | durata | segmenti | job |
|---|---|---|---|
| `3ScxT6FH3C0` | 9:06 | 11 | `job_1797526493277821272_33f634c2` |
| `o8HuJah4uCo` | 1:38 | 7 | `job_1797526499396385541_2ac5aead` |
| `N9LJ2qUbl9s` | 14:18 | 13 | `job_1797526495308474350_deb9a7e1` |
| `yNB-IPxBoKQ` | 2:39 | 9 | `job_1797522297773519829_65df27bb` |
| `TKbMlDTWqpk` | 3:09 | 9 | `job_1797526497359358673_97865023` |

### Maurizio de Lucia (`delucia`) — 5 video, 41 segmenti

| video | durata | segmenti | job |
|---|---|---|---|
| `qFXPtj7GXV8` | 6:05 | 11 | `job_1797526450379673762_f9fcda9b` |
| `pcWwpEJrvm8` | 1:31 | 7 | `job_1797522287676293015_5fdfcc5d` |
| `ACwHv3PdYRA` | 1:39 | 7 | `job_1797532855035208484_be3dba7e` |
| `LQRHTfrhq_8` | 3:59 | 9 | `job_1797526448357389126_510fed1f` |
| `KYEXheO1ANc` | 2:23 | 7 | `job_1797526446301039076_6d44ec3a` |

### Francesco Lo Voi (`lovoi`) — 5 video, 51 segmenti

| video | durata | segmenti | job |
|---|---|---|---|
| `TcNkrLoQaLk` | 3:57 | 9 | `job_1797526482803112238_a1d01262` |
| `dkcpSVIiI8o` | 4:41 | 9 | `job_1797526488850402664_bcc043a8` |
| `VJ1JruUm2dU` | 2:14 | 7 | `job_1797526484822175886_00625969` |
| `mfvX0pxxvuk` | 11:40 | 13 | `job_1797522295755951752_3e7a76e1` |
| `Cnz5EF4nbqM` | 13:55 | 13 | `job_1797526480782087168_f1de2a5a` |

### Giuseppe Santalucia (`santalucia`) — 5 video, 55 segmenti

| video | durata | segmenti | job |
|---|---|---|---|
| `ZFWA9gAg4mY` | 23:05 | 17 | `job_1797526513668622798_00bd0fe6` |
| `L7SyFlbMvEY` | 4:18 | 9 | `job_1797526511584332211_4b44409d` |
| `6Iga2w7i0EU` | 15:31 | 13 | `job_1797526509539152538_40465660` |
| `TOaJNgp216Q` | 2:11 | 7 | `job_1797522301823023119_cb18a9e0` |
| `nl1kUt_K3lo` | 2:44 | 9 | `job_1797526515704050367_2ce5623f` |

### Ilda Boccassini (`boccassini`) — 5 video, 53 segmenti

| video | durata | segmenti | job |
|---|---|---|---|
| `oFqJiIO00kM` | 4:11 | 9 | `job_1797526398105527858_45776264` |
| `QKkwmtZ7Utw` | 22:40 | 17 | `job_1797526392554386770_9aba16a7` |
| `x4QLboJ6nUI` | 4:18 | 9 | `job_1797522275615018760_d4efbaed` |
| `634LwMqP4kg` | 4:56 | 9 | `job_1797526390540501989_880812be` |
| `eJ0BB53hgZs` | 3:34 | 9 | `job_1797526394564910506_f5a5cd92` |

### Gherardo Colombo (`colombo`) — 5 video, 49 segmenti

| video | durata | segmenti | job |
|---|---|---|---|
| `TmusfkOAVjA` | 1:41 | 7 | `job_1797522283652912266_148b056c` |
| `IL3yOXH48UQ` | 5:01 | 9 | `job_1797526432086981730_d9724dcd` |
| `DP3yLANLG54` | 11:17 | 11 | `job_1797526424340100616_58f7d8b3` |
| `F29wRDq068c` | 9:47 | 11 | `job_1797526428363382387_54d863e2` |
| `smb-q3odYh4` | 6:41 | 11 | `job_1797526434101784776_999508f7` |

### Piercamillo Davigo (`davigo`) — 5 video, 73 segmenti

| video | durata | segmenti | job |
|---|---|---|---|
| `poB_jAoyrk4` | 29:38 | 17 | `job_1797522285665248626_3ebc74e1` |
| `6LTUkJ2ncS4` | 11:35 | 13 | `job_1797526436113252646_57f1ba79` |
| `7EB1a1DG2ck` | 18:26 | 13 | `job_1797526438203602638_49604e93` |
| `Wpsc46UrhVY` | 14:15 | 13 | `job_1797526440230052679_b2631fc9` |
| `bYu14rK77fA` | 26:36 | 17 | `job_1797526442256607242_b977318a` |

### Alessandra Dolci (`dolci`) — 5 video, 63 segmenti

| video | durata | segmenti | job |
|---|---|---|---|
| `1c5QXuL0Ou4` | 6:18 | 11 | `job_1797526464459360010_0f49a61a` |
| `4I5JtkwT86k` | 13:18 | 13 | `job_1797522291709705182_e354d0e2` |
| `Dd924HVwh90` | 25:19 | 17 | `job_1797526466508773054_e6f3b5e4` |
| `wfnHrEvpH4o` | 7:00 | 11 | `job_1797526470565017113_f02465b5` |
| `Tu-r0aCJqnw` | 7:17 | 11 | `job_1797526468530172162_b2c3b489` |

### Marcello Viola (`viola`) — 5 video, 61 segmenti

| video | durata | segmenti | job |
|---|---|---|---|
| `dvva-USr4gE` | 1:45 | 7 | `job_1797526526278729723_2851da83` |
| `0p_mt5guThQ` | 6:17 | 11 | `job_1797526519723637066_b9aa9e05` |
| `pugc-Wk7RHI` | 20:47 | 17 | `job_1797526528294014311_5ed69a48` |
| `srTNOeSJpsI` | 28:13 | 17 | `job_1797526530313201067_9dd41fba` |
| `GIGjdpbytTE` | 5:07 | 9 | `job_1797522303835228063_2054f1ba` |

### Giovanni Bombardieri (`bombardieri`) — 5 video, 57 segmenti

| video | durata | segmenti | job |
|---|---|---|---|
| `7-3j34Yxs08` | 13:16 | 13 | `job_1797526400118821740_02744fac` |
| `kkJNKaEX0ng` | 7:55 | 11 | `job_1797526404143577590_9b15c89c` |
| `ko54UjbbxoI` | 8:37 | 11 | `job_1797526406153821538_68a1a209` |
| `JmIx5qChzJ4` | 12:08 | 13 | `job_1797526402131221112_131d7866` |
| `Rfh7W6ntvPg` | 3:19 | 9 | `job_1797522277624133232_bb918f28` |

## Comandi principali

```bash
./scripts/with-velox-auth python3 ops/jobs/saggezza_magistrati_top15_20261217/fetch_transcripts.py --fallback-audio --retry-failed
python3 ops/jobs/saggezza_magistrati_top15_20261217/gen.py
python3 ops/jobs/saggezza_magistrati_top15_20261217/build_payloads.py --allow-low-coverage --override-reason '...'
./scripts/with-velox-auth python3 ops/jobs/saggezza_magistrati_top15_20261217/submit.py
./scripts/with-velox-auth python3 ops/jobs/saggezza_magistrati_top15_20261217/wait_all.py
./scripts/with-velox-auth python3 ops/tools/clips_verify.py --job-dir ops/jobs/saggezza_magistrati_top15_20261217 --sources ops/jobs/saggezza_magistrati_top15_20261217/sources.json --drive
```

## Note operative

- Copertura: override registrato dove il gate dei bucket da 10 minuti non è applicabile (`output/*.coverage-override.json`).
- Nessun commit/push eseguito; nessun riavvio del servizio (pid 2124, sha `964d26bf…`).
- `/tmp` al 100%: tutte le esecuzioni con `TMPDIR=/var/tmp`.