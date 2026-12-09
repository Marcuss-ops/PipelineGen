# 02 — Doppia codifica: NVENC rende, x264 ricodifica tutto per l'avcC canonico

**Data:** 2026-12-09
**Priorità:** P0 — un pass CPU da 15,7 s per clip, per ogni clip del run
**Area:** `RenderingGen/renderinggen/internal/processor/canonical_encode.go`,
`canonical_overlay.go`, `renderinggen/config.yaml` (`pipeline.native_avcc_sha256`),
`refactored/internal/kernel/media/assembly_contract.go`
(`CanonicalVideoExtradataSHA256`)
**Spreco:** Sovra-elaborazione
**Stato:** PARZIALE — probe e hash NVENC misurati e stabili; allowlist non attivata (ricertificazione bloccante, vedi Esito)

## Sintomo

Ogni clip viene renderizzata una volta su GPU (NVENC) e **subito dopo
ricodificata interamente in CPU** con libx264:

```text
job_state=rendered elapsed_ms=48627.0 frames=1104 ... encoder=nvenc
canonical output emitted: 1/1 artifact(s) canonicalized to the canonical avcC
  (profile VELOX_OVERLAY_VIDEO_ONLY_V3, wall=15667ms)
```

`15,7 s` di x264 per una clip da 46 s, moltiplicati per le unità del run (65
secondo il payload: 30 ponte + 35 cutaway) ≈ **15–20 minuti di CPU** per video,
da misurare perché il run ha riportato 35/35 (ticket 03). La GPU è già libera quando questo passaggio gira (il
canonical pass è nel post pool), quindi non allunga la lane: allunga il
finalize e ruba CPU a probe, hash, upload e a `embedding_server` (ticket 06).

## Evidenza verificata nel repository

| Fatto | Dove | Valore |
|---|---|---|
| Il pass canonico è obbligatorio per V3/V1 | `canonical_profile.go:14-18` | `isCanonicalizedOutputProfile` |
| Senza allowlist si va **direttamente** all'encode x264, senza probe | `canonical_encode.go:66-93`, `canonical_receipt.go:73-93` | `needsCanonicalEncodeFromRenderReceipt` |
| La ricetta x264 è completa e non riducibile a un remux | `canonical_encode.go:34-78` | `-refs 1 -bf 0 -g 48 -sc_threshold 0 ...` |
| Il fast-path esiste già: packet-copy + timescale | `canonical_encode.go:142-192` | `remuxCanonicalV3` (`-c copy`, `-video_track_timescale 90000`) |
| Il fast-path è raggiungibile solo con un avcC in allowlist | `canonical_encode.go:125-138` | `profile.AcceptsCodecConfig(existing.CodecConfigSHA256)` |
| L'allowlist è vuota nel config spedito | `RenderingGen/renderinggen/config.yaml:141` | `native_avcc_sha256: []` |
| Il tetto di encode canonici concorrenti è 2 | `canonical_overlay.go:78-83` | `canonicalizeConcurrency = 2` |
| La lane x264 single-session è **misurata peggiore** | `canonical_profile.go:32-40` | 39,86 s contro 4,88 s NVENC + 0,93 s post-pass su 49 frame → **6,9×**, spenta di proposito |

Numeri coerenti: 0,93 s / 49 frame ≈ 19 ms/frame; 1104 frame × 19 ms ≈
**21 s**, stesso ordine del `15,7 s` misurato (clip con meno frame o contenuto
più semplice).

## Causa radice

Il profilo `VELOX_OVERLAY_VIDEO_ONLY_V3` non dichiara solo profilo e livello:
pretende l'**identità esatta dell'avcC** (SPS/PPS) e il timebase 1/90000, perché
l'assemblaggio finale fa `concat -c copy` e scrive solo l'avcC del primo
segmento (`refactored/internal/kernel/media/assembly_contract.go:88-106`).
NVENC emette un avcC diverso e un timebase 1/12288; di conseguenza:

1. il probe fallisce su `codec_config_sha256` (e/o sul timebase);
2. l'artefatto non è “già canonico”;
3. non essendoci allowlist, il probe viene nemmeno fatto e si paga l'encode
   x264 completo.

Il remux esiste proprio per il caso “avcC già accettato, container da
normalizzare”: costa millisecondi. Oggi è irraggiungibile perché nessun hash
NVENC è mai stato ammesso.

## Soluzione A (preferita) — allowlist NVENC + remux packet-copy

### Passo 1 — ottenere l'hash avcC reale dei byte NVENC

Il receipt di Chronon **non** espone l'extradata
(`renderinggen/internal/chronon/telemetry.go:367-374`), quindi va letto dai byte
grezzi con lo stesso hasher del profilo (`hashFFprobeExtradata`,
`media/probe.go:490`). Il modo più pulito è rendere permanente una riga di
debug nel pass canonico:

```go
// canonical_encode.go, dentro canonicalizeOutputMP4, prima della decisione:
if strings.EqualFold(os.Getenv("RENDERINGGEN_LOG_CANONICAL_SOURCE"), "1") {
    if source, probeErr := media.ProbeFile(ctx, path); probeErr == nil {
        log.Printf("canonical source probe: avcc=%s timescale=%d/%d fps=%d/%d profile=%s level=%s gop=%d closed=%t",
            source.CodecConfigSHA256,
            source.VideoTimeBaseNum, source.VideoTimeBaseDen,
            source.FPSNum, source.FPSDen, source.CodecProfile, source.VideoLevel,
            source.KeyframeInterval, source.ClosedGOP)
    }
}
```

Con `RENDERINGGEN_LOG_CANONICAL_SOURCE=1` nel drop-in del worker, un singolo
render stampa il valore; poi la variabile si toglie. In alternativa si può
rendere la riga permanente a livello `debug` (utile alla prossima
ricertificazione): è una probe in più solo quando il livello è debug.

Nota di implementazione: `canonical_encode.go` non importa `log` né `strings`;
aggiungerli agli import (o passare il logger del processor se si preferisce non
usare il logger standard). La variabile d'ambiente va letta una volta e documentata nel
`README` di deploy, non lasciata come scorciatoia permanente non tracciata.

Registrare nel ticket: hash, timescale, fps, GOP, colore, `ToolchainIdentity`
(versione NVENC/driver). **Se l'hash non è stabile tra due render identici, la
strada A è chiusa** (non si può allowlistare un valore che cambia).

### Passo 2 — aggiungere l'hash all'allowlist

In `/etc/renderinggen/renderinggen.yaml`:

```diff
 pipeline:
-  native_avcc_sha256: []
+  native_avcc_sha256:
+    - "<hash a 64 hex minuscole letto al Passo 1>"
```

La validazione rifiuta qualsiasi cosa che non sia 64 hex minuscole
(`internal/config/config_validate.go:189`), quindi un refuso fallisce al load
invece di diventare un wildcard.

```bash
sudo systemctl restart renderinggen-worker
journalctl -u renderinggen-worker -n 80 --no-pager -o cat | grep -i 'config\|native_avcc\|error'
```

### Passo 3 — verificare che il remux scatti

Con allowlist non vuota il codice **fa il probe** (`needsCanonicalEncode...`
torna false), poi:

1. `profile.ValidateProbe(existing)` — se l'artefatto NVENC passa già tutti i
   fatti V3 (fps 24, GOP 48 chiuso, PTS 0, timescale 90000, colore), **non
   ricodifica affatto**;
2. altrimenti `remuxCanonicalV3` riscrive solo il container (`-c copy`,
   timescale 90000) e valida il risultato contro il profilo completo;
3. se anche il remux non certifica, si ricade su x264 (nessuna regressione,
   solo nessun guadagno).

Misura su un render:

```bash
journalctl -u renderinggen-worker --since '5 minutes ago' --no-pager -o cat \
 | grep -E 'canonical source probe|canonical output emitted|wall='
```

Atteso: `wall` nell'ordine dei millisecondi/secondi bassi, non 15.000 ms.
Se compare ancora `wall=15...`, leggere il motivo: il remux è fallito e il
fallback x264 ha fatto il suo lavoro (comportamento corretto, guadagno zero).

### Passo 4 — ricertificare il contratto a valle (obbligatorio)

Accettare l'avcC NVENC **non** è solo una modifica di config: cambia
l'identità bitstream che l'assemblaggio può copiare. Verificare ogni gate che
oggi pinna l'hash x264:

| Gate | File | Cosa verificare |
|---|---|---|
| Negoziazione identità final job | `refactored/internal/platform/media/finaljob/identity.go:38-95` | negozia l'avcC dai byte sorgente e mantiene l'identità condivisa: un solo avcC per tutti i segmenti |
| Gate stock/preflight | `refactored/internal/app/wiring/scriptpreflight/stock_gate_pool_test.go` (e produttore) | se confronta con `CanonicalVideoExtradataSHA256`, va esteso all'hash NVENC **con test** |
| Mirror/assembly sections | `refactored/internal/platform/downloader/mirror_sections.go:341` | oggi richiede l'hash canonico: decidere se ammettere l'hash NVENC o lasciare il fallback |
| Revisione profilo | `refactored/internal/kernel/media/assembly_contract.go:98-106` | `CanonicalVideoProfileRevision` identifica la lane: se si ammette una seconda identità, la revisione/cache identity deve cambiare di conseguenza |

Prova end-to-end (obbligatoria prima di chiudere):

1. job di 3 clip con lo stesso payload;
2. final job `video.assemble.copy.v1` sul Master 51;
3. `ffprobe` di ogni segmento e del master: stesso `codec_config_sha256`,
   timebase 90000, GOP uniforme, PTS 0;
4. playback del master (nessun flash verde/arcobaleno, nessun
   `PACKET_COPY_FAILED`);
5. confronto byte-per-byte del primo GOP prima/dopo (il remux non deve toccare
   i pacchetti video).

Se il gate stock o il mirror rifiutano l'hash NVENC, **non** allargare il gate
senza un test che certifichi l'assemblaggio: la strada A resta aperta solo per
i job che non passano da quel gate.

## Soluzione B — ridurre il costo dell'encode x264 (solo se A è chiusa)

Non esiste un preset più veloce già certificato (`veryfast` è il compromesso
scelto) e `canonicalizeConcurrency=2` è già il tetto che evita una process storm
(`canonical_overlay.go:78-83`). Le uniche leve lecite sono:

- **non contendere la CPU**: se `embedding_server` satura i core (ticket 06), il
  pass x264 rallenta oltre il suo costo nominale; liberare CPU riduce il wall
  senza cambiare la ricetta;
- **evitare render inutili**: se il ticket 03 riduce il numero di clip, il costo
  canonico scende in proporzione. È l'unico modo “strutturale” di abbattere i
  9 minuti senza toccare il contratto;
- **non** riattivare `canonicalSingleSessionEnabled`: il commento in
  `canonical_profile.go:32-40` misura 6,9× di regressione. Qualsiasi proposta di
  riattivarlo deve portare un nuovo A/B, non un'opinione.

## Criteri di accettazione

**Strada A**

- [ ] Hash avcC NVENC stabile su due render identici (stesso driver/versione).
- [ ] Allowlist configurata; `wall` del pass canonico < 2.000 ms per clip da
      46 s (remux) oppure 0 (artefatto già canonico), contro i 15.667 ms attuali.
- [ ] Receipt canonico scritto e valido (`media.codec_config_sha256` = hash
      ammesso, `verification.status=pass`).
- [ ] Job di 3 clip + final job: `concat -c copy` riuscito, nessun
      `PACKET_COPY_FAILED`, stesso avcC su tutti i segmenti.
- [ ] Playback del master senza artefatti; primo GOP identico prima/dopo il
      remux.
- [ ] Gate che pinnavano l'hash x264 o sono stati estesi con test, o sono
      esclusi dal percorso (motivo scritto).

**Strada B**

- [ ] `embedding_server` non satura la CPU durante il finalize (ticket 06).
- [ ] Misura: `wall` del pass canonico invariato per ricetta, ma il wall del
      finalize scende per assenza di contesa. Se non scende, chiudere il
      ticket come “costo accettato” e non ritentare.

## Verifica

```bash
# 1) il pass canonico non è più il costo dominante
journalctl -u renderinggen-worker --since '15 minutes ago' --no-pager -o cat \
 | grep 'canonical output emitted'

# 2) il receipt descrive i byte finali
find /var/lib/renderinggen -name '*.receipt.json' -newermt '-1 hour' | head -3 \
 | xargs -r -n1 sh -c 'echo "== $0"; jq -r ".verification.status, .media.codec_config_sha256, .timing_ms.total_ms" "$0"'

# 3) identità negoziata nel final job
journalctl -u pipelinegen --since '15 minutes ago' --no-pager -o cat \
 | grep -i 'extradata\|identity\|packet copy\|PACKET_COPY_FAILED'
```

## Rischi

- **avcC NVENC non stabile** (driver/versione): la strada A va chiusa, non
  “aggiustata” con un hash wildcard.
- **Gate a valle non ricertificato**: rischio di stream con parametri incoerenti
  (il difetto green/rainbow descritto in `assembly_contract.go:88-96`). Per
  questo il Passo 4 è bloccante.
- **Cache identity**: artefatti vecchi e nuovi con avcC diversi nella stessa
  cache. Se si ammette una seconda identità, bumpare
  `CanonicalVideoProfileRevision` o includere l'hash nella chiave di cache.
- **Remux fallito silenzioso**: il fallback x264 è corretto ma nasconde il
  guadagno zero. Il log deve dire quale dei due percorsi è stato usato.

## Rollback

```bash
sudo sed -i '/native_avcc_sha256:/,/^$/d' /etc/renderinggen/renderinggen.yaml
# oppure ripristinare la riga: native_avcc_sha256: []
sudo systemctl restart renderinggen-worker
```

Il rollback riporta al comportamento attuale (encode x264 completo) senza
invalidare artefatti già pubblicati.

## Esito 2026-12-09 (probe e hash misurati)

**Implementato:** probe gated in
`RenderingGen/renderinggen/internal/processor/canonical_encode.go`, attivo solo
con `RENDERINGGEN_LOG_CANONICAL_SOURCE=1` (drop-in usato per la misura e poi
rimosso: lasciarlo acceso costerebbe un ffprobe per render).

**Hash NVENC stabile su 3 render identici** (ticket 01 batch, 1080p24):

```text
canonical source probe: avcc=fee62853c6f6e500c24bf2b83b4c0f7b4a9a143fc7b747da0f2410d7e4bddd4d
  timescale=1/12288 fps=24/1 profile=High level=4.0 gop=48 closed=true
```

Tre occorrenze identiche (13:20:48, 13:20:56, 13:21:01) → l'hash è stabile con
questo driver/versione.

**Pass canonico osservato (lane V1, clip 8–14 s):** `wall=3719 ms`, `6074 ms`,
`3939 ms` — ordine dei secondi bassi, non dei 15,7 s del longform.

**Allowlist NON attivata.** La strada A richiede la ricertificazione del Passo 4
(final job `video.assemble.copy.v1`, Master 51, playback, gate
identity/mirror/stock): non è eseguibile in questa finestra e il ticket la
dichiara bloccante. Inoltre `isCanonicalOverlayV3` limita il remux alla lane V3:
la lane V1 continuerebbe comunque a usare x264. Il contratto di bitstream resta
invariato.

**Criteri:** [x] hash stabile; [ ] allowlist + remux < 2 s (bloccato dalla
ricertificazione, motivo scritto); [ ] ricertificazione end-to-end. Il probe e
l'hash sono pronti per il passo successivo.

## Tentativo di ricertificazione 2026-12-09 — bloccato dai gate a valle

Prima di scrivere l'allowlist sono stati letti i gate che consumano l'avcC. Non
accettano una seconda identità: la confrontano con la costante unica.

| Gate | File | Regola |
|---|---|---|
| Assembly-ready facts | `internal/platform/media/assemblyready/facts.go:172-178` | `switch got { case CanonicalVideoExtradataSHA256: ... default: problema }` |
| Encoder Rust | `internal/platform/media/rustexec/video_processor.go:286` | `VideoExtradataSHA256 != CanonicalVideoExtradataSHA256` → `CANONICAL_VIDEO_EXTRADATA_MISMATCH` |
| Mirror sezioni | `internal/platform/downloader/mirror_sections.go:341` | mismatch → sezione scartata |
| Placement/certify | `internal/platform/media/finaljob/placement.go:241` | certifica con la costante canonica |
| Negoziazione identità | `internal/platform/media/finaljob/identity.go:66-100` | accetterebbe un'identità condivisa, ma solo se tutti i segmenti la portano |

Conseguenza: abilitare `native_avcc_sha256` con l'hash NVENC
(`fee62853…`) farebbe passare il remux nel worker ma **fallirebbe**
l'assembly-ready, il mirror e la certificazione del final job. La
ricertificazione non è una riga di config: richiede di cambiare
`CanonicalVideoExtradataSHA256` (o introdurre una seconda identità negoziata)
in tutti i gate, con test, e un final job funzionante.

Per questo l'allowlist è rimasta **vuota**: attivarla ora romperebbe i job V3
reali e potrebbe avvelenare la cache (stessa plan revision, avcC diverso).
Il percorso di remux resta coperto dai test esistenti, verdi:
`TestCanonicalizeOutputMP4AcceptsRecertifiedNVENCWithoutReencode`,
`TestProcessorOutputProfileCarriesRecertifiedAVCC`,
`TestCanonicalizeOverlayV3EmitsThePinnedStream`.

**Playback:** non eseguibile finché il final job remoto non produce un master
(vedi `docs/tickets/incident-2026-12-09/01-final-output-invalid-probe-ucciso.md`).
