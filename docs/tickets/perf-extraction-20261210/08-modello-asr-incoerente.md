# 08 — Identità ASR incoerente: registry `whisper-small` vs documentazione `large-v3-turbo`

**Data:** 2026-12-10
**Priorità:** **P1** — una regressione di qualità ASR può passare inosservata
**Area:** `internal/kernel/models/registry.go`,
`scripts/services/model_registry_generated.py`,
`scripts/systemd/pipelinegen.service.d/whisper.conf`,
`scripts/services/whisper_daemon.py`
**Stato:** APERTO

---

## 1. Il problema

Tre fonti dicono cose diverse:

| Fonte | Modello | Note |
|---|---|---|
| `internal/kernel/models/registry.go:160-175` | `openai/whisper-small` | `Enabled: false`, commento "lightweight Whisper small build" |
| `scripts/services/model_registry_generated.py:84` | `openai/whisper-small` | generato dal registry |
| `scripts/systemd/pipelinegen.service.d/whisper.conf:21-26` | `openai/whisper-large-v3-turbo` | commento: "small silently pins production to the smallest model" |
| Daemon live (2026-12-10 10:02) | `openai/whisper-small` | `model 'openai/whisper-small' resident in 3.1s` |

Il daemon e il bridge usano `WHISPER_MODEL_NAME`, quindi oggi **producono
trascrizioni con small**. Se il contratto di prodotto è large-v3-turbo (come
dice `whisper.conf` e come serve per l'italiano e i dialetti), la qualità è
degradata in modo silenzioso. Se invece small è la scelta voluta, la
documentazione e il commento dell'unit sono fuorvianti e `Enabled: false` è
un errore.

## 2. Impatto

- **Qualità.** Whisper small ha un WER sensibilmente più alto di
  large-v3-turbo, soprattutto su audio rumoroso, dialetti e nomi propri. Le
  traduzioni a valle ereditano l'errore.
- **Latenza.** Small è più veloce: un test di latenza fatto con small non è
  confrontabile con il contratto large. Il ticket 01 misura i tempi, ma senza
  questa decisione il numero non significa nulla.
- **Preflight.** `Enabled: false` può far saltare la validazione del modello
  nel registry: un modello "disabilitato" usato in produzione è una
  contraddizione che il preflight dovrebbe intercettare.

## 3. Soluzione

### Passo 1 — Decidere l'identità canonica

Criteri:

- `config.yaml` usa `source_priority: whisper_first` e materializza `it,en`:
  la trascrizione è il prodotto, non un fallback. Questo favorisce
  large-v3-turbo.
- La A4000 ha 16 GB; large-v3-turbo float16 occupa ~2–3 GB, compatibile con
  Ollama e Chronon3d se non si alza `VELOX_WHISPER_DAEMON_PARALLEL` oltre 1.
- La latenza misurata con large su 60 s è ~1–3 s a modello caldo; il cold start
  è il costo che il daemon elimina.

Raccomandazione: **large-v3-turbo** come canonico, small solo come override
esplicito di benchmark.

### Passo 2 — Allineare il registry SSOT

In `internal/kernel/models/registry.go`:

```go
Whisper = Model{
    ID:         "openai/whisper-large-v3-turbo",
    Revision:   "2026-06-26-v1", // o la revisione che il fetch verifica
    License:    "MIT",
    Role:       RoleTranscription,
    Enabled:    true,
    Languages:  99,
}
```

Regenerare il mirror:

```bash
cd refactored
go run ./cmd/model-registry-gen --generate
git diff -- scripts/services/model_registry_generated.py
```

Il mapping CT2 esiste già in `scripts/tools/transcribe_detect_lang.py`
(`openai/whisper-large-v3-turbo` → `large-v3-turbo`). Verificare che i pesi
siano in `HF_HOME=~/AI_MODELS/huggingface` o che il preflight li scarichi.

### Passo 3 — Aggiornare unit e commenti

- Se si sceglie large: rimuovere dal commento di `whisper.conf` l'affermazione
  che il registry è large (ora sarà vero) e aggiungere la revisione.
- Se si sceglie small: correggere il commento e rimuovere il warning
  "silently pins production to the smallest model"; aggiungere il motivo
  (VRAM/latenza) e la data della decisione.
- In entrambi i casi, niente `VELOX_WHISPER_MODEL` nell'unit: il default deve
  venire dal registry, così una sola fonte decide.

### Passo 4 — Preflight che fallisce su mismatch

In `scripts/tools/whisper_preflight.py` aggiungere:

```python
expected = os.environ.get("VELOX_WHISPER_EXPECTED_MODEL", "").strip()
if expected and WHISPER_MODEL_NAME != expected:
    print(json.dumps({"error": f"ASR identity mismatch: registry={WHISPER_MODEL_NAME} expected={expected}"}))
    sys.exit(2)
```

e impostare `VELOX_WHISPER_EXPECTED_MODEL=openai/whisper-large-v3-turbo`
nell'unit (o nel drop-in di pipelinegen). Questo impedisce che un cambio
accidentale del registry degradi la produzione senza un errore di boot.

### Passo 5 — Misura di qualità e latenza

Su 5 clip italiane reali (mix audio pulito/rumoroso/dialettale):

- WER manuale o confronto con un transcript di riferimento;
- tempo di trascrizione a modello caldo;
- VRAM (`nvidia-smi`) durante 6 richieste concorrenti.

Confrontare small vs large-v3-turbo e allegare la tabella. Se large non entra
in VRAM con Ollama+Chronon, la decisione è small **documentata**, non
silenziosa.

## 4. Criteri di accettazione

- [ ] `registry.go`, `model_registry_generated.py`, l'unit e il log del daemon
      nominano lo **stesso** modello.
- [ ] `Enabled: true` per il modello scelto.
- [ ] Il preflight fallisce con un messaggio chiaro se il registry non
      corrisponde al modello atteso.
- [ ] La misura di qualità/latenza è allegata al ticket.
- [ ] Un job da 6 clip usa il modello scelto (log del daemon) e non produce
      trascrizioni vuote.

## 5. Rollback

`VELOX_WHISPER_MODEL=openai/whisper-small` nel drop-in e restart del daemon:
override esplicito, senza toccare il registry. Il preflight con
`VELOX_WHISPER_EXPECTED_MODEL` va aggiornato di conseguenza, altrimenti
fallisce (è il comportamento voluto: un override consapevole deve essere
dichiarato).

## 6. Rischi

- **VRAM.** Large-v3-turbo + Ollama + Chronon3d possono superare i 16 GB se
  Chronon carica più contesti. Misurare prima di dichiarare la lane.
- **Qualità vs latenza.** Large è più lento; il daemon lo rende sostenibile,
  ma un job da 28 clip con un solo slot serializza ~28–84 s. È accettabile
  rispetto ai 14–24 s/clip del cold start.
- **Revisione.** Il registry oggi non pinna una revisione per Whisper. Se si
  aggiunge, aggiornare il fetch e la verifica del checksum, altrimenti il
  campo è decorativo.
