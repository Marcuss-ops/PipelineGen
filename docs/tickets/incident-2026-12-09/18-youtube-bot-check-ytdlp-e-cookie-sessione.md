# 18 — YouTube: bot-check, n challenge e cookie jar senza sessione bloccano ogni download

**Data:** 2026-12-09
**Priorità:** **P0** (nessun video YouTube nuovo può essere scaricato o processato)
**Area:** `scripts/yt-dlp-pipeline`, binario yt-dlp dell'utente di servizio,
`/etc/pipelinegen/secrets/youtube.cookies.txt`,
`internal/capabilities/youtube` (acquisizione), job `clips.process`
**Stato:** **CHIUSO LATO CODICE E LIVE** — yt-dlp nightly
`2026.12.08.232658` installato in modo permanente (checksum verificato),
wrapper con guardia versione, `scripts/refresh-youtube-cookies.sh` con
validazione `SID`/`LOGIN_INFO`, transcript live 200 e codice job
`youtube_auth_required`. Residuo: nessuno sul Producer; altri host devono
installare la stessa nightly.

---

## 1. Sintomo

Il video `RbqkMSu2Si4` (*Sauce Walka’s Obsession With Pimping Might Cost Him
Everything*, Trap Lore Clips, 1880 s) non era acquisibile:

- `GET /api/clips/transcript?url=…` → **404** con
  `{"ok":false,"error":"no transcript available for this video (no captions on the configured languages)"}`;
- `yt-dlp` 2026.10.21 → `ERROR: [youtube] RbqkMSu2Si4: Sign in to confirm you’re not a bot`;
- job `clips.process` (`local_only`, segmento 0–5 s) →
  `FAILED … video_processing_failed: failed to download youtube clip … exit status 1`
  con lo stesso bot-check (`job_1796843957166481129_e9166f09`);
- `--extractor-args "youtube:player_client=android_creator"` →
  `WARNING: Skipping unsupported client "android_creator"`.

Dopo il fix (nightly + cookie di una sessione loggata) lo stesso job di prova
è passato (`job_1796845216378352301_51897fce`, 5 s, `processed`), e il job
reale ha processato **40/40** segmenti.

---

## 2. Evidenza raccolta

### 2.1 Il cookie jar non conteneva una sessione

Il file `/etc/pipelinegen/secrets/youtube.cookies.txt` (mtime 2026-12-09
19:17) conteneva solo cookie anonimi/visitatore:

```text
DEVICE_INFO GPS PREF __Secure-ROLLOUT_TOKEN __Secure-YNID __Secure-YT_DERP
__Secure-YT_TVFAS SOCS VISITOR_INFO1_LIVE VISITOR_PRIVACY_METADATA YSC
YT_DEVICE_MEASUREMENT_ID
```

Nessun `SID`, `__Secure-1PSID`, `SAPISID` o `LOGIN_INFO`: YouTube trattava
il client come non autenticato e attivava il bot-check.

### 2.2 Il binario stabile non risolve la challenge JS

`yt-dlp 2026.10.21` (installazione pip dell'utente) con cookie browser:

```text
WARNING: [youtube] [jsc] Error solving n challenge request using "node" provider:
Error running node process (returncode: 1): <anonymous_script>:4350
TypeError: a.addOnDisposeCallback is not a function
WARNING: [youtube] RbqkMSu2Si4: n challenge solving failed: Some formats may be missing.
WARNING: [youtube] RbqkMSu2Si4: Some web_embedded client https formats have been skipped
as they are missing a URL. YouTube may have enabled the SABR-only streaming experiment…
WARNING: Only images are available for download.
ERROR: [youtube] RbqkMSu2Si4: Requested format is not available.
```

Il plugin PO Token era presente ma disallineato:

```text
PO Token Providers: bgutil:http-2.0.2 (external), bgutil:script-node-2.0.2 (external, unavailable)
plugin: 2.0.2, HTTP server: 1.3.1
```

### 2.3 Cosa ha funzionato

Con **yt-dlp nightly 2026.12.08.232658** (`yt-dlp_linux` dalla release
`yt-dlp-nightly-builds`) e i cookie di Chrome `Profile 2`:

```text
1880|Sauce Walka’s Obsession With Pimping Might Cost Him Everything|Trap Lore Clips
```

e i sottotitoli automatici `en` / `en-orig` sono stati scaricati
(345.508 byte ciascuno, 2.053 cue, durata 00:31:21).

Il profilo Chrome `Profile 2` conteneva 126 cookie, inclusi
`SID`, `__Secure-1PSID`, `SAPISID`, `LOGIN_INFO`. Il profilo `Default`
aveva solo una parte dei cookie di login e continuava a ricevere il
bot-check.

### 2.4 Il runtime JS deve essere esplicito

Senza `--js-runtimes node`, yt-dlp abilita solo `deno` (non installato) e
fallisce la n challenge anche con cookie validi. La combinazione minima è:

```bash
yt-dlp --cookies <jar> --js-runtimes node <url>
```

---

## 3. Causa

1. **Cookie jar scaduto/anonimo.** Il file usato dal servizio non conteneva
   una sessione Google/YouTube loggata; il bot-check è la risposta attesa.
2. **Binario yt-dlp troppo vecchio per il player corrente.** La release
   stabile 2026.10.21 non risolve la n challenge del player `98ec7f09`
   (`addOnDisposeCallback` non è una funzione nel contesto EJS). Il nightly
   2026.12.08 la risolve.
3. **Runtime JS non dichiarato.** `--js-runtimes node` non è un default; il
   wrapper `scripts/yt-dlp-pipeline` aggiunge `node` al `PATH` ma non passa
   l'argomento a yt-dlp.
4. **Nessun preflight di acquisizione.** Il job scopre il problema dopo
   aver accodato l'intera estrazione, con un errore terminale non ritentabile
   (`retryable:false`) che non distingue bot-check, cookie scaduti e video
   senza format.

---

## 4. Soluzione completa, passo per passo

### Passo 0 — Backup e rollback

Prima di toccare il binario o il segreto:

```bash
cp -p /home/pierone/.local/bin/yt-dlp \
      /home/pierone/.local/bin/yt-dlp.bak-$(date +%Y%m%d)
cp -p /etc/pipelinegen/secrets/youtube.cookies.txt \
      /etc/pipelinegen/secrets/youtube.cookies.txt.bak-$(date +%Y%m%d)
```

Rollback:

```bash
cp -p /home/pierone/.local/bin/yt-dlp.bak-YYYYMMDD /home/pierone/.local/bin/yt-dlp
cp -p /etc/pipelinegen/secrets/youtube.cookies.txt.bak-YYYYMMDD \
      /etc/pipelinegen/secrets/youtube.cookies.txt
chmod 600 /etc/pipelinegen/secrets/youtube.cookies.txt
```

### Passo 1 — Portare yt-dlp a una versione che risolve la challenge

Preferire una **release pinnata** (non `latest` mobile) e verificarne lo SHA:

```bash
cd /tmp
curl -fL -o yt-dlp_linux \
  https://github.com/yt-dlp/yt-dlp-nightly-builds/releases/download/2026.12.08.232658/yt-dlp_linux
chmod +x yt-dlp_linux
./yt-dlp_linux --version   # 2026.12.08.232658
```

Installazione nel path canonico usato dal wrapper
(`$HOME/.local/bin/yt-dlp`, con `HOME=/home/pierone`):

```bash
install -m 0755 /tmp/yt-dlp_linux /home/pierone/.local/bin/yt-dlp
```

In alternativa, se si vuole restare su pip, serve Python ≥ 3.11 (il master
yt-dlp rifiuta 3.10) e un wheel pinnato; su questa macchina l'unico Python
di sistema è 3.10, quindi il binario PyInstaller è la via più semplice.

**Nota:** `scripts/yt-dlp-pipeline` rifiuta il fallback silenzioso a un
binario diverso da `$HOME/.local/bin/yt-dlp`. Non aggirare il guard: o si
aggiorna quel path, o si imposta esplicitamente `YTDLP_REAL_BIN`.

### Passo 2 — Passare `--js-runtimes node` a ogni invocazione

Il wrapper aggiunge `$HOME/.nvm/versions/node/v22.22.2/bin` al `PATH`, ma
yt-dlp non lo usa come runtime JS senza il flag. Aggiungere la configurazione
utente letta da yt-dlp:

```bash
mkdir -p /home/pierone/.config/yt-dlp
cat > /home/pierone/.config/yt-dlp/config <<'EOF'
--js-runtimes node
--no-playlist
EOF
```

Verifica:

```bash
HOME=/home/pierone /home/pierone/.local/bin/yt-dlp \
  --cookies /etc/pipelinegen/secrets/youtube.cookies.txt \
  --skip-download --print '%(duration)s|%(title)s' \
  'https://www.youtube.com/watch?v=RbqkMSu2Si4'
# atteso: 1880|Sauce Walka’s Obsession With Pimping Might Cost Him Everything
```

Se si preferisce non usare un config globale, passare il flag dal chiamante
(`ProcessYouTubeSegmentUseCase` / downloader) e aggiungerlo ai test del
comando costruito.

### Passo 3 — Esportare cookie da una sessione loggata

Usare un profilo Chrome realmente loggato a YouTube. Verificare **senza
stampare i valori** che il jar contenga i cookie di sessione:

```bash
HOME=/home/pierone yt-dlp \
  --cookies-from-browser "chrome:/home/pierone/.config/google-chrome/Profile 2" \
  --cookies /tmp/youtube.cookies.new.txt \
  --skip-download --print '%(title)s' \
  'https://www.youtube.com/watch?v=RbqkMSu2Si4'

awk -F'\t' '!/^#/ && NF>6 {print $6}' /tmp/youtube.cookies.new.txt \
  | grep -E '^(SID|__Secure-1PSID|SAPISID|LOGIN_INFO)$'
# atteso: almeno SID, __Secure-1PSID, SAPISID, LOGIN_INFO
```

Installazione atomica e permessi:

```bash
install -m 0600 /tmp/youtube.cookies.new.txt \
  /etc/pipelinegen/secrets/youtube.cookies.txt
```

Non committare mai il jar, non stamparlo nei log, non copiarlo nel workspace
del job. Il file è già fuori dal repository.

### Passo 4 — Allineare o disabilitare il PO Token provider

Il warning di versione (`plugin 2.0.2` vs `HTTP server 1.3.1`) non è la causa
del bot-check, ma va chiuso per non avere failure intermittenti:

- aggiornare il server `bgutil` alla stessa release del plugin, **oppure**
- disabilitare il provider HTTP se non serve e usare solo il client
  `tv`/`android_vr` che non richiede PO token;
- per `web_creator` serve un **GVS PO token** esplicito:
  `--extractor-args "youtube:po_token=web_creator.gvs+<token>"`.

Non impostare `formats=missing_pot` in produzione: restituisce formati che
poi falliscono con HTTP 403.

### Passo 5 — Preflight prima di accodare un job

Aggiungere al preflight di `clips.process` (o a un comando operatore) una
prova a basso costo:

```bash
yt-dlp --simulate --skip-download --print '%(id)s|%(duration)s' <url>
```

Se il comando fallisce con `Sign in to confirm` o `Requested format is not
available`, il job deve fermarsi con un errore **ritentabile** e un codice
dedicato (`YOUTUBE_AUTH_REQUIRED` / `YOUTUBE_NO_FORMATS`), non con
`terminal failure`.

### Passo 6 — Rendere il fix permanente

1. Pinnare la versione yt-dlp nel deploy (checksum + data) e aggiungere un
   controllo di versione minima nel preflight.
2. Documentare in `docs/operations/` la procedura di refresh cookie e la
   scadenza attesa; un cron/servizio deve avvisare quando il jar perde
   `SID`/`LOGIN_INFO`.
3. Aggiungere un alert sui log del worker per
   `Sign in to confirm you’re not a bot` e `n challenge solving failed`.
4. Test di regressione: un job `local_only` su un video noto con un segmento
   di 5 s deve passare in CI live (o in un canary giornaliero).

---

## 5. Test eseguiti il 2026-12-09

```bash
# 1. Il jar contiene una sessione
awk -F'\t' '!/^#/ && NF>6 {print $6}' /tmp/fresh-youtube.cookies.txt \
  | grep -E '^(SID|__Secure-1PSID|SAPISID|LOGIN_INFO)$'

# 2. Metadati e format disponibili
HOME=/home/pierone /home/pierone/.local/bin/yt-dlp \
  --cookies /etc/pipelinegen/secrets/youtube.cookies.txt \
  --js-runtimes node --skip-download \
  --print '%(duration)s|%(title)s' \
  'https://www.youtube.com/watch?v=RbqkMSu2Si4'
# 1880|Sauce Walka’s Obsession With Pimping Might Cost Him Everything

# 3. Sottotitoli automatici
HOME=/home/pierone /home/pierone/.local/bin/yt-dlp \
  --cookies /etc/pipelinegen/secrets/youtube.cookies.txt \
  --js-runtimes node --skip-download --write-auto-subs \
  --sub-langs 'en.*,en' --sub-format vtt -o 'vtt/%(id)s.%(ext)s' \
  'https://www.youtube.com/watch?v=RbqkMSu2Si4'
# 2 file .vtt da 345.508 byte, 2.053 cue

# 4. Job di prova (prima FAILED, dopo SUCCEEDED)
curl -sS -X POST "$VELOX_BASE_URL/api/clips/process" \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" \
  -H "Idempotency-Key: $IDEMPOTENCY_KEY" \
  -H 'Content-Type: application/json' \
  -d '{"url":"https://www.youtube.com/watch?v=RbqkMSu2Si4","strategy":"verify","local_only":true,"keep_audio":true,"segments":[{"start":"00:00:00","end":"00:00:05","name":"probe","category":"probe"}]}'
# job_1796845216378352301_51897fce → SUCCEEDED, 1/1 processed
```

---

## 6. Criteri di accettazione

- [ ] Il binario canonico risolve la n challenge su `RbqkMSu2Si4` e su almeno
      un secondo video con player diverso.
- [ ] Il jar del servizio contiene `SID`/`__Secure-1PSID`/`LOGIN_INFO` e
      scade con un alert almeno 7 giorni prima.
- [ ] `clips.process` su un segmento di 5 s non restituisce mai
      `Sign in to confirm` in un test live.
- [ ] Un errore di autenticazione è classificato come **ritentabile** e
      nominato, non come `terminal failure`.
- [ ] La procedura di refresh cookie è documentata e testata da un altro
      operatore.

---

## 7. Note e limiti

- Il cookie export da Chrome richiede accesso al profilo dell'utente; non
  automatizzarlo senza consenso esplicito.
- Il nightly è un canale mobile: pinnare una data e conservare il checksum;
  non usare `latest` in produzione.
- Il fix locale del 2026-12-09 è stato **temporaneo e ripristinato** dopo il
  job (backup `.bak-20261209`). Questo ticket descrive come renderlo
  permanente.
