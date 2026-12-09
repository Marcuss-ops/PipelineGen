# Pacchetto di ricertificazione `avcC` — seconda identità certificata (NVENC fixed-GOP)

**Data:** 2026-12-09
**Ticket:** [02 — doppia codifica NVENC → x264](02-canonical-x264-dopo-nvenc.md)
**Stato:** **pacchetto pronto nel codice e nei test**; allowlist del worker **non
attivata** (l'attivazione richiede la prova end-to-end sul Master 51, §6).
**Ambito:** `refactored/` (gate e test). La configurazione del render worker è
riportata come diff da applicare, non applicata da questo repository.

## 1. Cosa cambia

Prima di questo pacchetto esisteva **una** identità `avcC` ammessa
(`7201ce80…`, libx264) e ogni sorgente che ne portava un'altra veniva
ricodificata. La seconda identità (`fee62853…`, `h264_nvenc` con GOP fisso) era
già **misurata e stabile** su tre render identici, ma nessun gate la accettava:
abilitare l'allowlist del worker avrebbe fatto passare il remux e poi fallire
assembly-ready, mirror e certificazione del final job.

Ora esiste un **registro chiuso** di identità certificate
(`internal/kernel/media/certified_video_identity.go`):

| Lane | `avcC` SHA-256 | Revisione | Note |
|---|---|---|---|
| libx264 (canonica) | `7201ce80a2b2b32a0c1a89501851099f267c1767d59ff799db744f72032aae5a` | `velox-avc1-high40-ref1-bt709-v1` | ricetta `canonical_video.go`, timebase 1/90000 |
| NVENC fixed-GOP | `fee62853c6f6e500c24bf2b83b4c0f7b4a9a143fc7b747da0f2410d7e4bddd4d` | `velox-avc1-high40-nvenc-fixedgop-v1` | High 4.0, 24/1, GOP 48 chiuso, `bf=0`, timebase emesso 1/12288 |

Il registro non è un wildcard: `IsCertifiedVideoExtradata` accetta **solo** quei
due hash (case/whitespace normalizzati) e `CertifiedVideoIdentityFor` restituisce
anche la revisione che deve accompagnare l'hash in un certificato.

## 2. La regola che separa i gate

Ci sono due domande diverse, e il pacchetto le tiene separate:

1. **Questa sorgente porta un bitstream certificato?** → chiedi
   `kernelmedia.IsCertifiedVideoExtradata`. Accetta entrambe le lane. È la
   domanda di assembly-ready, preflight stock, publisher del render, stream wire
   V3, inventario operatore, copy-eligibility del cutter.
2. **L'output appena prodotto dal nostro encoder x264 è quello canonico?** →
   confronta con `CanonicalVideoExtradataSHA256`. Accettare la lane NVENC qui
   significherebbe accettare una regressione della ricetta come se fosse
   un'encode canonica. Questi gate restano pinzati, con commento e test.

La sicurezza contro il difetto verde/arcobaleno non viene dal fatto che tutti i
video del mondo condividano un hash, ma dalla regola già esistente: **un solo
`avcC` per assemblaggio**, negoziato dai byte
(`SegmentPreparer.NegotiateVideoSegmentIdentity`). Un piano misto libx264+NVENC
resta fail-closed e ricade sulla lane canonica.

## 3. Matrice dei gate

### Gate che accettano la seconda identità (sorgente)

| Gate | File | Comportamento | Test |
|---|---|---|---|
| Contratto di assemblaggio | `internal/kernel/media/assembly_contract.go` (`ValidateExact`) | un contratto che dichiara `fee62853…` valida; un terzo hash no | `TestCertifiedNVENCContractValidates` |
| Assembly-ready facts | `internal/platform/media/assemblyready/facts.go` | `extradata` NVENC non è una deficienza; il rifiuto nomina entrambe le lane | `TestCertifiedNVENCFactsAreAssemblyReady` |
| Preflight binding stock | `internal/capabilities/script/handler_preflight_extradata.go` | NVENC = nessun problema; hash estero = 422 con i due hash certificati | `TestScriptPreflightAcceptsCertifiedNVENCStockExtradata`, `TestScriptPreflightRejectsIncompatibleStockExtradata` |
| Pool stock | `internal/app/wiring/scriptpreflight` (usa i facts) | una riga NVENC conta come certificata | `TestScriptStockFoldersGateRejectsUncertifiedCatalogRows` |
| Publisher `clip.render` | `internal/capabilities/cliprender/adapters/cliprender_publisher.go` | il contratto V1 può portare l'una o l'altra lane | suite del package |
| Stream wire V3 | `internal/capabilities/scripts/finaljob/final_job_overlay_stream_wire.go` | relaya `copy_ready=true` solo con hash **e** revisione coerenti; hash NVENC + revisione x264 → `copy_ready=false` | `TestFinalJobOverlayStreamWireRelaysCertifiedNVENCLane` |
| Inventario operatore | `internal/platform/postgres/media/operator_inventory_queries.go` | `video_extradata_sha256 IN (…)` costruito dal registro | `TestOperatorAssemblyReadySQLMirrorsTheContract`, `TestAssemblyReadyFromMetadataJSON` |
| Copy-eligibility del cutter | `internal/capabilities/mediaexec/cut_mode_resolver.go` | una sorgente NVENC può essere stream-copiata; un hash estero normalizza | `TestResolveCutMode_CopyEligibleCertifiedNVENCSource` |
| Negoziazione handoff | `internal/platform/media/finaljob/identity.go` | già guidata dai byte; il test ora parte dal certificato NVENC | `TestNegotiateVideoSegmentIdentityTrustsTheRenderCertificate` |
| Cache overlay | `internal/capabilities/scripts/renderqueue/overlay_render_cache.go` | la lane resta una sola per cache; l'override esplicito NVENC è ammesso e fa parte della chiave | `TestOverlayRenderCacheLaneOverrideAndEpoch` |

### Gate che restano pinzati alla lane canonica (output encoder)

| Gate | File | Perché |
|---|---|---|
| Verifica encode canonica | `internal/platform/media/rustexec/video_processor.go` | certifica l'output di `CutAndNormalize` (libx264): deve fallire se la ricetta non ha prodotto il record canonico |
| Cut batch stock | `internal/platform/media/rustexec/video_processor_cut.go` | stesso motivo: il cutter chiede byte x264 freschi, non copia una sorgente |
| Mirror sezioni | `internal/platform/downloader/mirror_sections.go` | la sezione è appena stata ricodificata con `CanonicalVideoEncoderArgs` |
| Join overlay locale | `internal/platform/media/overlayjoin/segmented.go` | i parti sono prodotti localmente; il join non è un handoff negoziato |
| Cache lane di default | `internal/capabilities/scripts/renderqueue/overlay_render_cache.go` | default canonico; la seconda lane si abilita esplicitamente perché la chiave non aliasing |

## 4. Come si verifica il pacchetto

```bash
cd refactored
export GOCACHE=$PWD/.gocache-verify GOFLAGS=-buildvcs=false

go test ./internal/kernel/media/ \
        ./internal/platform/media/assemblyready/ \
        ./internal/capabilities/mediaexec/ \
        ./internal/platform/media/finaljob/ \
        ./internal/capabilities/script/ \
        ./internal/capabilities/scripts/ \
        ./internal/app/wiring/scriptpreflight/ \
        ./internal/capabilities/cliprender/adapters/ \
        ./internal/capabilities/scripts/renderqueue/ \
        ./internal/platform/postgres/media/ -run 'AssemblyReady|NVENC|Extradata|OverlayStream|CutMode|NegotiateVideoSegmentIdentity|OperatorAssemblyReadySQL|OverlayRenderCacheLane'

go build ./...
```

Il registro è verificato anche per forma: due hash da 64 hex minuscole, distinti,
ognuno con la propria revisione, nessun altro valore accettato
(`TestCertifiedVideoIdentitiesAreClosedAndPaired`).

## 5. Attivazione (fuori da questo repository, in quest'ordine)

1. **Worker RenderingGen** — aggiungere l'hash misurato all'allowlist:

   ```diff
    pipeline:
   -  native_avcc_sha256: []
   +  native_avcc_sha256:
   +    - "fee62853c6f6e500c24bf2b83b4c0f7b4a9a143fc7b747da0f2410d7e4bddd4d"
   ```

   La validazione (`internal/config/config_validate.go`) rifiuta tutto ciò che
   non è 64 hex minuscole: un refuso fallisce al load, non diventa un wildcard.

2. **Riavvio worker** e verifica che il remux scatti:

   ```bash
   sudo systemctl restart renderinggen-worker
   journalctl -u renderinggen-worker --since '5 minutes ago' --no-pager -o cat \
     | grep -E 'canonical source probe|canonical output emitted|wall='
   ```

   Atteso: `canonical output emitted` con `wall` nell'ordine dei millisecondi o
   secondi bassi, non `wall=15…`. Se compare ancora il fallback x264, leggere il
   motivo: il remux è fallito e il fallback ha fatto il suo lavoro (guadagno
   zero, nessuna regressione).

3. **Cache overlay (opzionale)** — se si vogliono riusare anche gli artefatti
   NVENC:

   ```bash
   VELOX_OVERLAY_CACHE_BITSTREAM_LANE=fee62853c6f6e500c24bf2b83b4c0f7b4a9a143fc7b747da0f2410d7e4bddd4d
   ```

   La lane è nella chiave: righe NVENC e righe x264 non possono aliasing.

4. **Nessuna migrazione** è necessaria per il catalogo: `operatorAssemblyReadySQL`
   legge il registro, quindi una riga già misurata con l'hash NVENC entra
   nell'inventario assembly-ready senza riscrittura. Le righe **non misurate**
   restano escluse.

## 6. Prova end-to-end obbligatoria prima di chiudere il ticket

Questa parte non è eseguibile da questo checkout (Master 51, playback e job
reale). Va eseguita e allegata al ticket:

- [ ] Job di 3 clip con lo stesso payload e final job `video.assemble.copy.v1`.
- [ ] `ffprobe` di **ogni** segmento e del master: stesso `codec_config_sha256`
      (uno dei due certificati), timebase 90000, GOP uniforme, PTS 0.
- [ ] Nessun `PACKET_COPY_FAILED`; receipt canonico con
      `verification.status=pass` e `media.codec_config_sha256` = hash NVENC.
- [ ] Playback del master: nessun flash verde/arcobaleno, nessuna incoerenza di
      colore.
- [ ] Primo GOP identico prima/dopo il remux, byte-per-byte: il remux deve
      toccare il container, non i pacchetti video.
- [ ] `wall` del pass canonico < 2.000 ms per clip da 46 s (remux) oppure 0
      (artefatto già canonico), contro i 15.667 ms del ticket.
- [ ] Un piano misto (clip NVENC + stock/libx264) ricade sulla lane canonica e
      non produce un master con due `avcC`.

Solo dopo questi punti l'allowlist può restare accesa in produzione.

## 7. Rollback

```bash
# worker
sudo sed -i '/native_avcc_sha256:/,/^$/d' /etc/renderinggen/renderinggen.yaml
# oppure ripristinare: native_avcc_sha256: []
sudo systemctl restart renderinggen-worker
```

Nel Producer nessun rollback di codice è necessario per i dati già prodotti: il
registro accetta entrambe le lane, la cache è separata per lane e la negoziazione
continua a preferire l'identità condivisa. Se si vuole tornare a rifiutare la
seconda lane, si rimuove la voce dal registro e si eseguono i test: ogni gate la
rifiuterà nello stesso commit.

## 8. Rischi e limiti noti

- **Hash legato al driver/versione NVENC.** Un aggiornamento può cambiare
  SPS/PPS. Va rimisurato con `RENDERINGGEN_LOG_CANONICAL_SOURCE=1` su due render
  identici; se non è stabile, la strada A si chiude, non si aggiunge un
  wildcard.
- **La revisione è parte del certificato.** Hash giusto + revisione sbagliata
  resta `copy_ready=false`: è il caso che il test dello stream wire copre.
- **Cache identity.** La chiave del frammento include già l'identità
  (`fragmentCacheKey`), quindi non serve bumpare
  `CanonicalVideoProfileRevision`; la cache overlay usa la lane esplicita.
- **Nessuna attivazione automatica.** Il pacchetto non modifica
  `RenderingGen/renderinggen/config.yaml`: l'allowlist resta vuota finché la
  prova end-to-end non è allegata al ticket.
