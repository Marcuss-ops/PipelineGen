# 04 — La guardia di versione `yt-dlp` blocca gli operatori e non protegge il servizio

**Data:** 2026-12-10
**Priorità:** P2 (la CLI operativa non può scaricare; il servizio gira su una
versione che la guardia stessa dichiara non supportata)
**Area:** `scripts/yt-dlp-pipeline`, `config.yaml` (`youtube.ytdlp_path`),
ticket [incident-2026-12-09/18](../incident-2026-12-09/18-youtube-bot-check-ytdlp-e-cookie-sessione.md)

**Stato:** FIXED (2026-12-10, vedi §6)

---

## 1. Cosa è successo

`scripts/yt-dlp-pipeline` impone `MIN_YTDLP_VERSION=2026.12.08`
(`scripts/yt-dlp-pipeline:64-76`) e rifiuta ogni invocazione reale con exit 78:

```text
$ scripts/yt-dlp-pipeline --no-warnings --skip-download --print '%(title)s' https://www.youtube.com/watch?v=IJo4-GdYRt0
yt-dlp-pipeline: yt-dlp 2026.10.21 is older than required 2026.12.08 (nightly EJS fix);
upgrade or set PIPELINEGEN_ALLOW_OLD_YTDLP=1
```

Ma:

1. La nightly richiesta **non è installata**: `/home/pierone/.local/bin/yt-dlp`
   è `2026.10.21`. Il ticket 18 la dava installata in modo permanente
   (`2026.12.08.232658`), quindi è stata sostituita o persa.
2. La nightly **non è ottenibile da PyPI**: `pip install --user --upgrade
   'yt-dlp>=2026.12.08'` risponde `No matching distribution found`; l'ultima
   versione pubblicata è `2026.10.21`.
3. Il servizio **non passa dalla wrapper**: `config.yaml:82` ha
   `ytdlp_path: "yt-dlp"`, che risolve il binario dal `PATH` invece di
   `scripts/yt-dlp-pipeline`. I download del servizio girano quindi su
   `2026.10.21` senza che la guardia li veda.

## 2. Causa

La guardia vive in un wrapper che il servizio non usa, e la versione che impone
non è distribuita sul canale che il wrapper stesso interroga (`pip --user`).

## 3. Impatto

- L'operatore non può usare la CLI documentata per diagnosticare un download
  senza conoscere la variabile di override.
- La protezione dichiarata (ticket 18) non copre la produzione: se YouTube
  rompesse di nuovo l'EJS, il servizio fallirebbe come prima.
- Due percorsi (CLI e servizio) con versioni e comportamenti diversi.

## 4. Criterio di accettazione

1. Una sola authority per il binario `yt-dlp`: o il servizio punta alla wrapper,
   o la guardia vive nel codice Go che lancia il processo.
2. La versione minima richiesta è installabile con un comando riproducibile
   (release GitHub pinnata + checksum, come già documentato nel ticket 18), e
   l'installazione è verificata all'avvio.
3. `scripts/yt-dlp-pipeline --version` e un download reale funzionano senza
   override su un host appena preparato.

## 5. Evidenza

- `~/.local/bin/yt-dlp --version` → `2026.10.21`; wrapper → exit 78.
- `pip install --user --upgrade 'yt-dlp>=2026.12.08'` → nessuna distribuzione.
- `config.yaml:82` → `ytdlp_path: "yt-dlp"`.
- `ps` durante il run: `/home/pierone/.local/bin/yt-dlp` invocato direttamente,
  senza wrapper.

---

## 6. Chiusura (2026-12-10)

**Stato: FIXED (una authority + versione installabile + verifica).**

- `config.yaml` usa `scripts/yt-dlp-pipeline` come `ytdlp_path`: il servizio
  non può più risolvere un `yt-dlp` dal PATH scavalcando la guardia.
- La nightly pinnata `2026.12.08.232658` è installata e verificata con
  checksum SHA2-256 (`yt-dlp.tar.gz`, release GitHub). Poiché richiede Python
  >= 3.11 e l'host ha 3.10, vive in un venv 3.11 dedicato
  (`~/.local/share/yt-dlp-nightly/venv`) insieme a
  `bgutil-ytdlp-pot-provider` 2.0.2; `~/.local/bin/yt-dlp` è lo shim che il
  wrapper risolve. Il PO Token provider è di nuovo rilevato
  (`bgutil:http-2.0.2`), quindi non si perde la protezione del ticket 18.
- `scripts/preflight-e2e.sh` valida il binario CONFIGURATO
  (`YTDLP_PATH`) contro `PIPELINEGEN_YTDLP_MIN_VERSION` (default
  `2026.12.08`), non il `yt-dlp` nudo del PATH.
- Prova live: `scripts/yt-dlp-pipeline --version` → `2026.12.08.232658`;
  download reale di una sezione da 4 s → `RC=0`; probe metadata senza override.
