# 07 — Una sola autorità per il profilo avcC fra cinque componenti

**Priorità:** P0 (encode ripetuti su metà dei segmenti)
**Stato:** APERTO — cross-repo
**Repository:** PipelineGen, RenderingGen, Chronon3d, VeloxEditiingg, BrainRust
**File PipelineGen:** `internal/platform/media/finaljob/segment_prepare.go`,
`internal/capabilities/scripts/finaljob/final_job_plan_prepare.go`,
`internal/kernel/media/*`
**File RenderingGen:** `canonical_encode.go`
**File Chronon3d:** encoder/muxer nativi
**File worker:** certificazione packet-copy

## 1. Evidenza

La misura del job `9c79a502` (audit Drive → locale, 2026-12-07) riporta 73
segmenti preparati in 206,1 s: 36 ricodificati, 35 da cache, 1 derivato via
remux, 1 packet copy. Quasi metà dei segmenti richiede ancora una ricodifica.

La causa non è un singolo bug: cinque componenti hanno una propria idea di
"profilo canonico" (SPS/PPS, livello, time base, GOP, B-frame). Se il renderer
produce un profilo che l'assemblatore non riconosce, il Producer ricodifica
byte già definitivi.

## 2. Principio

Il profilo avcC può avere implementazioni in linguaggi diversi, ma **una sola
definizione** e gli stessi golden test. Oggi la definizione è duplicata:
PipelineGen ha `kernelmedia.DefaultAssemblyMediaContract`, RenderingGen ha il
suo encoder, Chronon3d il suo muxer, il worker il suo pin.

## 3. Soluzione completa

### Fase A — Un contratto macchina-leggibile

Creare un file versionato, ad esempio `contracts/canonical-video-profile.v1.json`:

```json
{
  "profile_id": "assembly_video_v1",
  "codec": "h264",
  "profile": "high",
  "level": "4.0",
  "width": 1920,
  "height": 1080,
  "pixel_format": "yuv420p",
  "fps_num": 24,
  "fps_den": 1,
  "gop_frames": 48,
  "bframes": 0,
  "closed_gop": true,
  "time_base_num": 1,
  "time_base_den": 90000,
  "extradata_sha256": "7201ce80a2b2b32a0c1a89501851099f267c1767d59ff799db744f72032aae5a",
  "sps_pps_hex": "…",
  "golden_clip_sha256": "…"
}
```

Il campo `extradata_sha256` è già la firma condivisa; il file aggiunge i
parametri che oggi vivono solo nel codice.

### Fase B — Generare o validare i binding

- PipelineGen: `internal/kernel/models` o `internal/kernel/media` carica il
  JSON all'avvio e fallisce se il contratto non è quello atteso.
- RenderingGen: genera l'encoder dallo stesso JSON; un test golden confronta
  l'`extradata_sha256` del primo frame con il campo del contratto.
- Chronon3d: il muxer verifica i campi prima di scrivere.
- Worker: il pin `CanonicalVideoExtradataSHA256` deriva dal contratto, non da
  una costante separata.
- BrainRust: il filtro/encoder usa gli stessi parametri.

### Fase C — Golden test condivisi

Un unico corpus di clip (almeno 3: progressivo, con B-frame, con audio) e un
test per componente che produce l'`extradata_sha256`. I tre valori devono
coincidere con il contratto. Il corpus può vivere in `contracts/testdata/` o
in un artifact versionato.

### Fase D — Fast path

Quando il renderer produce già il profilo finale:

1. RenderingGen dichiara `profile_id` e `extradata_sha256` nel certificato.
2. Il Producer confronta con il contratto e con la richiesta del piano.
3. Se coincidono, il segmento va in packet copy, non in ricodifica.
4. Se non coincidono, il Producer ricodifica **una volta** e registra
   `encode_reason=profile_mismatch`.

Metriche: `segment_prepare_total{path=copy|cache|encode|remux}` e
`segment_encode_reason_total`.

## 4. Test di accettazione

| Test | Risultato richiesto |
|---|---|
| RenderingGen → extradata | uguale al contratto |
| Chronon3d → extradata | uguale al contratto |
| Worker pin | derivato dal contratto |
| Payload con clip già canonica | packet copy, 0 encode |
| Payload con clip non canonica | 1 encode, reason registrata |
| Job di 73 segmenti | encode < 36, con contatore per motivo |

## 5. Comandi di verifica

```bash
# PipelineGen
cd refactored
go test ./internal/platform/media/finaljob/ ./internal/capabilities/scripts/finaljob/ -count=1
go test ./internal/kernel/media/... -count=1

# RenderingGen / Chronon3d / worker: test golden del rispettivo repository
```

## 6. Rischi e rollback

- **Rischio:** il contratto JSON diverge dal codice di un componente non
  aggiornato. Mitigazione: versione nel file e fail-closed se la versione non è
  supportata; rollout per componente.
- **Rischio:** un encoder hardware (NVENC) non produce lo stesso avcC di
  libx264. Mitigazione: il contratto ammette solo i profili con golden test
  verificati; NVENC resta una lane separata finché non produce la stessa firma.
- **Rollback:** il contratto è un file; ripristinare la versione precedente e
  le costanti.

## 7. Dipendenze

- Ticket 04 (decisione anticipata della lane) usa questo contratto.
- Ticket 03 (rimozione remux) beneficia di una firma unica.
- Accesso ai repository RenderingGen, Chronon3d, worker e BrainRust.
