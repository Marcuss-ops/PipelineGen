# Andrea Ruscica e Maria Sole Barbieri — rapina in villa a Milano (14-17/12/2026) — 20261217

Batch per processare i nuovi video YouTube sulla rapina con sequestro subita
nella notte di lunedì 14 dicembre 2026 dall'imprenditore **Andrea Ruscica** e
dalla moglie, la fitness influencer **Maria Sole Barbieri**, nella loro villa
in zona San Siro a Milano.

Cartella Drive creata prima dei job:
`Clips/Saggezza/Andrea Ruscica e Maria Sole Barbieri`
(`1zZR5lQPuqZ7-GceZmA_j0n1e3PC1it21`), sotto `Clips/Saggezza`
(`1zXTzVAzeveuzDJvwRL5lDQSDtlxmXiK4`).
Sottocartelle `20261217-clips-<video_id>`.

Tutti i payload usano la policy copyright completa:
`copyright: {"zoom_percent": 5, "mirror": true, "old_tv_audio": true}`.
Clip corte: `max_clip: 14` in tutti gli editoriali (211/211 segmenti <= 14 s).

## Esito

- Fonti selezionate: 26 video YouTube (cronaca, interviste, reazioni, analisi).
- Video processati: 26. Segmenti unici caricati: 211 (120 clip + 36 hook + 55 micro).
- Job inviati: 26. Tutti `SUCCEEDED` nella verifica finale.
- Cartelle Drive: 26 (`20261217-clips-<video_id>`), sotto
  `Clips/Saggezza/Andrea Ruscica e Maria Sole Barbieri`
  (`1zZR5lQPuqZ7-GceZmA_j0n1e3PC1it21`).
- Trascrizioni: 26/26 in italiano originale (`audit_transcripts.py`: 0 tradotte,
  0 originali mancanti).
- Validazione payload: 0 violazioni; copertura editoriale OK su 25 video;
  `-ED-FCFYXpA` (42:48) ha override motivato in
  `output/ruscica--ED-FCFYXpA.coverage-override.json` (usata solo la finestra
  04:38–09:05 sulla rapina, il resto tratta altri temi).
- Verifica canonica (`verify-result.json`): `ok=true`, `jobs_total=26`,
  `jobs_ok=26`, `segments_total=211`, `issues=0`; 26 cartelle e 26 inventari
  corrispondono a catalogo e Drive (`search=unique=ready=expected=drive`).

### Nota operativa (recupero post-restart)

Durante il batch il servizio PipelineGen è stato riavviato alle 13:06 UTC.
Quattro job (`ruscica-GaUyLEBhufQ`, `ruscica-IDAAdbHJ_KI`,
`ruscica-KlpO-81xkYw`, `ruscica-LJetayjy8y4`) sono stati recuperati con una
nuova idempotency key (`recover_jobs.py`, `strategy=replace`) e un repair
canonico degli eventi di consegna Drive; i job originari sono in
`jobs-recovery.json`. La verifica finale è verde su tutti i 26 job.

### Correzione del difetto di fondo (17/12)

Causa: su un `strategy=replace` con gli stessi byte, il upsert del writer clip
sovrascriveva `drive_file_id`/`drive_link` con l'identità solo locale e
l'evento di delivery con la stessa `event_key` già `completed` veniva
soppresso dall'arbiter outbox, lasciando l'asset senza consegna Drive fino al
timeout della barrier.

Correzione nel repository (`refactored/internal/platform/postgres/media/`):
`clip_delivery_recommit.go` preserva la proiezione Drive già consegnata per gli
stessi byte e ri-chiave (`:redeliver:<uuid>`) un evento terminale quando
l'identità Drive è assente; `checkOutboxTerminalAfterCommitPG` e `CommitAndIndex`
trattano come fallimento solo `dead_letter`/`dead`, considerando `completed` e
`superseded` terminali di successo. Test unitari aggiunti in
`clip_delivery_recommit_test.go` (più test PG gated in
`clip_delivery_recommit_pg_test.go`).

Pulizia operativa: la vecchia riga dead-letter `181837`
(`yt_IDAAdbHJ_KI_33_42_v1`, payload pre-recupero) è stata marcata `superseded`;
per i 4 video del recupero restano `0` dead-letter.

## Video processati

| Video ID | Upload | Canale | Titolo | Durata | Segmenti | Job | Stato | Cartella Drive |
|---|---:|---|---|---:|---:|---|---|---|
| `NvN20PiwvMo` | 2026-12-17 | Notizie Pop | Maria Sole Barbieri, il VIDEO SHOCK della rapina diventa virale: scoppia la polemica | 154s | 9 | `job_1797512181173266575_26f39b9b` | SUCCEEDED | `1u0_vZD5ioDooXclJUiRVuXGWI0VE5hXZ` |
| `6qUJlO4XGhk` | 2026-12-17 | Rai | Rapina in villa a Milano, le nuove immagini dell'assalto - 1mattina News 17/12/2026 | 76s | 7 | `job_1797512161416309983_86a3da84` | SUCCEEDED | `1uOP-dvHbe6QsTDdNcl53uUlrPrSrRBAT` |
| `teE0CHVbf18` | 2026-12-17 | DIEGO DOLCIAMI | Rapina in villa a Milano: «succede solo a chi ostenta». Perché sbagliano tutti | 113s | 7 | `job_1797512199379359926_cd6ab938` | SUCCEEDED | `1oUnNeU1KT3I0vbh1RKFSwRpVoPqUpo4R` |
| `RnpLCSxz77U` | 2026-12-17 | TRS TiVù | Rapina nella villa di Milano, spunta un nuovo video #milano #rapina | 93s | 7 | `job_1797512187243350692_e4fd3490` | SUCCEEDED | `114kVjWC9ntUonGbyS5tB7fN0_dtpRh6w` |
| `-ED-FCFYXpA` | 2026-12-16 | GoodMorning Milano | Ep. 368, 16 dicembre. Rapina in casa, Don Chisciotte senza Mancia, Cosa fare ad est di Milano | 2568s | 7 | `job_1797512153359987964_c860083c` | SUCCEEDED | `1_lNRhS5qaaPKZ_3ssCSFU3EQNsMxFDsc` |
| `LJetayjy8y4` | 2026-12-16 | Rai | La rapina di Milano, Maria Sole Barbieri: tutto il racconto in diretta - Vita in diretta 16/12/2026 | 827s | 12 | `job_1797514014506867598_840a821a` | SUCCEEDED | `1poLl2IlZlSFNII98O8rmzA2S0RTK4L_l` |
| `B1j6h4yxVLk` | 2026-12-16 | Lorenzo Ruzza | MARIA SOLE BARBIERI ED ANDREA RUSCICA SONO STATI SEQUESTRATI E RAPINATA NELLA LORO ABITAZIONE. | 102s | 7 | `job_1797512165443687099_20444bc1` | SUCCEEDED | `1w_Io-fOYH3vFYKI3w5oprPkPysFP5Mgo` |
| `q53RJPPOOgQ` | 2026-12-16 | Radar Politico | MARIA SOLE BARBIERI rapinata in VILLA a Milano: «È il FAR WEST». Ma per il web «se l'è cercata» | 237s | 9 | `job_1797512197366291441_0464838b` | SUCCEEDED | `1h1QZvRfcndOV1X8ATXWy6te0N0fijC8_` |
| `P_bc9GVgSfc` | 2026-12-16 | TRS TiVù | Maria Sole Barbieri: "Ho una costola rotta e ho temuto di morire, ma non voglio… #barbieri #sole | 100s | 7 | `job_1797512185231432511_dc04eb55` | SUCCEEDED | `1v6j4llbFnREEbCd_8M_Ev33gDJQaHxMc` |
| `_aN97Nukq_c` | 2026-12-16 | Rai | Milano, il video della rapina: il ladro che carica la pistola - Vita in diretta 16/12/2026 | 120s | 7 | `job_1797512191298093870_72e1a19e` | SUCCEEDED | `1wvm3kr-BcmneeEfLS3lkJNwGCiHEo8PG` |
| `GaUyLEBhufQ` | 2026-12-16 | Rai | Milano, rapina milionaria ai danni dell'influencer Maria Sole Barbieri - Ore 14 16/12/2026 | 480s | 11 | `job_1797514008443976983_f6346dfb` | SUCCEEDED | `1dp8gimOJUL4aziCLdIvanxQfgETaRSwD` |
| `IDAAdbHJ_KI` | 2026-12-16 | Loris Poletti Content Creator | RAPINA, VIDEO VIRALE E POLEMICHE! 📱 #MariaSole #Social #Instagram | 47s | 7 | `job_1797514010466230318_68d09898` | SUCCEEDED | `1aUDshxIvyKqmO5efCfiBOi6yDxqGLDcl` |
| `XGASmoe1Wa8` | 2026-12-16 | Rai | Rapina da film in villa a Milano: famiglia sotto choc - 1mattina News 16/12/2026 | 69s | 7 | `job_1797512189281142760_d903e125` | SUCCEEDED | `1L-Qokry3LA8hWXOhAP279cKw3QayFHzR` |
| `OoXHf2zxRQw` | 2026-12-16 | Modo News | Rapina in villa a Milano: bloccata con fascette durante l'allenamento | 52s | 7 | `job_1797512183213990697_96b9c876` | SUCCEEDED | `13GIiX75TQvJ3QeRHGnDF_nMQFlkMdVmE` |
| `wvZDvSjDNrg` | 2026-12-16 | Il Commissario Spina | Rapina in villa a Milano: cosa non torna nel racconto di Maria Sole Barbieri | 612s | 11 | `job_1797512203429069709_4e40a380` | SUCCEEDED | `1hhIFKMp6SvJEGMrxN0UIAhwd-laGnzkT` |
| `fjJgPzjnJ8g` | 2026-12-16 | Milano Pavia NEWS, l'informazione di MilanoPaviaTV | Rapina nella villa dell'influencer, Maria Sole Barbieri: “Ci seguivano da mesi” | 160s | 9 | `job_1797512193328638151_b18c0c5d` | SUCCEEDED | `16TQBQXKjBcoTNgI9JdpwUp_u9JhSxw1k` |
| `BjJs37O1SQQ` | 2026-12-16 | Otilia Lorena | Sequestrai e rapinati in casa, erano in cinque e armati #rapina | 99s | 7 | `job_1797512167459921797_83b000eb` | SUCCEEDED | `1Lvf6XXW9_06vLfIO4AkamNWIX53kaIoC` |
| `pOA3O3BYrWs` | 2026-12-16 | Stefano Corradino | Sequestrati e rapinati influencer e imprenditore. Un bottino da quasi un milione di euro. | 77s | 7 | `job_1797512195351159738_389c2831` | SUCCEEDED | `12RlytAdYlYM-d2zNKLj1ZUVfGxFnSV2c` |
| `KlpO-81xkYw` | 2026-12-16 | Fuori Norma · Roberto Conti | Sequestrati in villa a Milano: la baby sitter, nascosta, chiama il 112 #shorts | 88s | 7 | `job_1797514012482791269_6b77ce0c` | SUCCEEDED | `1vucjCPVgROOcpuf28u2tHkM9WYtWpMHb` |
| `4hjZ74dmdk8` | 2026-12-15 | SQUAD SMPD | #Imprenditore e #influencer #MariaSoleBarbieri sequestrati e #bottino da un #milione #Milano | 143s | 7 | `job_1797512159407688536_8ef21beb` | SUCCEEDED | `17o80mdg_oGhnxE91QVTzMoWsUfhvJ6jo` |
| `1080hku50Dw` | 2026-12-15 | Rai | Imprenditori sequestrati e rapinati in casa a Milano, bottino da 1 milione - Vita in diretta | 315s | 9 | `job_1797512155376659941_d9e1a736` | SUCCEEDED | `18JxLwAjHTsoz12Gyn3nC9nd1cVVCL7BG` |
| `wMhoLeVfico` | 2026-12-15 | TRS TiVù | Irruzione armata nella villa a Milano: terrore in casa e fuga in tangenziale #milano #irruzione | 43s | 7 | `job_1797512201391457747_3abb9b49` | SUCCEEDED | `1_w1TboNh0IZUPhxJwzauy3sUIN4Ejs5R` |
| `M3cQvht-12M` | 2026-12-15 | Tag24 | Maria Sole Barbieri e il marito sequestrati e rapinati in casa: dibattito con Fabio Dragoni | 480s | 11 | `job_1797512177529728696_0d697a30` | SUCCEEDED | `1oRi7b7OcPOjblOS_kwvYo3IJAyGMgDhh` |
| `wyo4kFnfJVM` | 2026-12-15 | ne parliamo dopo | Maria Sole Barbieri sequestrata in villa a Milano: bottino da un milione | 40s | 7 | `job_1797512205448055559_55cb3cc4` | SUCCEEDED | `1UniOWzh06c5JssMBMCqKjntLNwn_BJYa` |
| `3Zr1ZhA3vug` | 2026-12-15 | TG La7 | Milano, imprenditore e influencer sequestrati nella loro villa: il bottino da un milione | 268s | 9 | `job_1797512157396321161_d85e1701` | SUCCEEDED | `1Q9DjO4HIsbIChKF1QvZ-gbOCkZ3wqAmn` |
| `7BBzTm56uRo` | 2026-12-15 | FlashTV® | RAPINA CHOC A MILANO: I DUE NOTI IMPRENDITORI PICCHIATI IN CASA DAVANTI AI FIGLI. FURTO DA 1 MILIONE | 178s | 9 | `job_1797512163431369982_eb1ff9e1` | SUCCEEDED | `1spqXI91W-aIRjddl9D_eeMkCYtenI2W1` |

Totale: **211 segmenti**.

## Video scartati (nessuna traccia vocale / solo musica)

6 video trovati e scartati perché Whisper ASR non rileva parlato (trascrizione vuota):

| Video ID | Canale | Titolo | Durata | Motivo |
|---|---|---|---:|---|
| `kn4jqdvytX8` | Corriere della Sera | Il video della rapina in casa degli imprenditori milanesi: la donna bloccata e immobilizzata | 56s | nessuna traccia vocale / solo musica (Whisper ASR vuoto) |
| `FZUWWnck88g` | Leggo | Coppia sequestrata e rapinata a Milano, il video del colpo milionario pubblicato sui social | 58s | nessuna traccia vocale / solo musica (Whisper ASR vuoto) |
| `J_1mfFhe5SM` | InterNapoli | Maria Sole Barbieri con marito e figli rapinati e sequestrati in casa, bottino milionario | 53s | nessuna traccia vocale / solo musica (Whisper ASR vuoto) |
| `QY1Pg0as6aU` | Il Mattino | Maria Sole Barbieri, il video choc della rapina pubblicato sui social | 58s | nessuna traccia vocale / solo musica (Whisper ASR vuoto) |
| `JrzGnB8N1ss` | Il Messaggero | Maria Sole Barbieri, il video choc della rapina pubblicato sui social: «Entra nel mio film» | 58s | nessuna traccia vocale / solo musica (Whisper ASR vuoto) |
| `q48EVe0Q-FE` | Reggio SERA | Rapina in villa a Milano, rubati 100mila euro e gioielli: il video dell’irruzione | 52s | nessuna traccia vocale / solo musica (Whisper ASR vuoto) |

Altri video trovati nelle ricerche YouTube sono stati esclusi perché in lingua
straniera (inglese, tedesco, arabo), duplicati/repackaging social senza contenuto
informativo o fuori tema; le ricerche grezze sono in `search-*.json`.

## File del batch

- `sources.json`, `skipped-sources.json`, `search-*.json` — discovery YouTube
- `transcripts/ruscica/<vid>.json`, `transcripts-index.json`
- `editorial/ruscica-<vid>.json`, `gen.py`, `gen.log`
- `payloads/ruscica-<vid>.json`, `output/ruscica-<vid>.json`, `build_payloads.py`
- `jobs.json`, `jobs-recovery.json`, `submit.py`, `submit.log`, `ack-<vid>.json`
- `wait.log`, `wait-result.json`, `wait-recover.log`, `wait-result-recover.json`
- `verify.log`, `verify-result.json`
- `recover_jobs.py` — recupero dei 4 job post-restart
- `build_payloads.py`, `fetch_transcripts.py`, `wait_all.py` (wrapper canonici)

## Comandi di verifica eseguiti

```bash
cd refactored
python3 ops/jobs/saggezza_ruscica_barbieri_20261217/build_payloads.py --validate-job
python3 ops/tools/audit_transcripts.py --job-dir ops/jobs/saggezza_ruscica_barbieri_20261217
./scripts/with-velox-auth python3 ops/tools/clips_verify.py \
  --job-dir ops/jobs/saggezza_ruscica_barbieri_20261217 \
  --sources ops/jobs/saggezza_ruscica_barbieri_20261217/sources.json \
  --drive --output-json ops/jobs/saggezza_ruscica_barbieri_20261217/verify-result.json
```

Risultato: validazione `0 violazioni`; audit trascrizioni `26/26 originali`;
verifica `TOTAL jobs 26/26 segments=211 issues=0`.

Nessun commit/push eseguito.
