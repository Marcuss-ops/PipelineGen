# 08 — Hash `avcC`: il dump testuale inganna, usare `-show_data_hash`

**Data:** 2026-12-10
**Priorità:** P1 di misura — ha già prodotto conclusioni sbagliate sui ticket NVENC
**Area:** probe `avcC`, gate `CANONICAL_VIDEO_EXTRADATA_MISMATCH`,
certificazione NVENC
**Stato:** **RISOLTO** — metodo corretto documentato e verificato su x264 e NVENC

---

## 1. Fatto misurato

Lo stesso file, `/tmp/x264-test.mp4`, produce due hash diversi a seconda di come
si legge l'extradata:

| Metodo | Lunghezza | SHA-256 |
|---|---:|---|
| `ffprobe -show_data_hash sha256` | 49 byte | `7201ce80a2b2b32a0c1a89501851099f267c1767d59ff799db744f72032aae5a` |
| Parser manuale del dump `extradata=` | 48 byte | `d1c37575716597ee2cb98d97631add649324bf86f6c0b44e1e0b0dbbd74f5bf0` |

Il parser manuale perde **il primo byte** (`0x01`, `configurationVersion`
dell'`avcC`). Il dump testuale ha la forma:

```text
extradata=00000000: 0164 0028 ffe1 001e 6764 0028 ...
```

Un parser che fa `line.startswith("extradata=")` e poi `continue` salta la
prima riga di hex e perde il byte iniziale. Il risultato è un hash stabile ma
**non** quello del bitstream: `d1c37575…` per tutte le clip x264.

Lo stesso errore ha prodotto `a195a7e2…` / `ab5156a8…` per NVENC. Rimisurati
con il metodo corretto, i valori reali sono `3bfc8edd…` (constqp) e
`02dd5a97…` (vbr).

## 2. Perché è pericoloso

Il gate di produzione
(`internal/platform/media/rustexec/video_processor.go`,
`verifyCanonicalVideoOutput`) usa il probe Rust
(`BrainRust/pipelinegen-muscles/src/probe.rs::hash_ffprobe_extradata`), che
decodifica l'hexdump JSON **inclusa la prima riga** e produce `7201ce80…`.
Il gate è quindi corretto; era sbagliata solo la misura esterna. Un ticket che
confronta l'hash sbagliato può:

- dichiarare non canonico un output che il gate accetta;
- dichiarare “quasi uguale” un encoder che in realtà non lo è;
- far attribuire a un flag una differenza che è solo un byte perso.

## 3. Metodo corretto

### 3.1 Comando autoritativo (raccomandato)

```bash
ffprobe -v error -select_streams v:0 \
  -show_streams -show_data_hash sha256 -of json FILE.mp4 \
| python3 -c 'import sys,json; print(json.load(sys.stdin)["streams"][0]["extradata_hash"])'
```

Restituisce `SHA256:<hex>`; togliere il prefisso per confrontarlo con le
costanti del contratto.

### 3.2 Se serve il dump testuale

Usare il JSON e includere la prima riga:

```python
import json, subprocess, hashlib
dump = json.loads(subprocess.check_output([
    "ffprobe", "-v", "error", "-select_streams", "v:0",
    "-show_streams", "-show_data", "-of", "json", path,
], text=True))["streams"][0]["extradata"]
raw = bytearray()
for line in dump.splitlines():
    if ":" not in line:
        continue
    payload = line.split(":", 1)[1].lstrip()
    for word in payload.split("  ")[0].split():
        raw += bytes.fromhex(word)
print(len(raw), hashlib.sha256(raw).hexdigest())
```

La riga `extradata=00000000: 0164 ...` deve essere trattata come **payload**,
non saltata.

## 4. Verifica di non regressione

```bash
# clip canonica x264: deve dare 7201ce80…
ffprobe -v error -select_streams v:0 -show_streams -show_data_hash sha256 \
  -of json /tmp/x264-test.mp4

# frammento NVENC certificato: deve dare fee62853…
ffprobe -v error -select_streams v:0 -show_streams -show_data_hash sha256 \
  -of json data/final-job-fragments/sources/04/04339909e1777520c52b90f4509f5397f94a55196d026a0adb5c27078b7f1bd4.mp4
```

Esito misurato il 2026-12-10: `7201ce80…` e `fee62853…`, come atteso.

## 5. Criteri di accettazione

- [x] La clip canonica x264 misura `7201ce80…` con `-show_data_hash`.
- [x] Il frammento NVENC certificato misura `fee62853…` con `-show_data_hash`.
- [x] Il parser JSON del probe Rust include il primo byte e concorda con
  `-show_data_hash`.
- [x] I ticket 06 e 00-INDEX non usano più gli hash falsi.
- [x] Il metodo è documentato qui e collegato dal ticket 06.

## 6. Rollback

Nessun codice di produzione modificato: è una correzione di metodo e di
documentazione. Il gate Rust resta invariato.
