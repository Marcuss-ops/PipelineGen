# 04 — Soglia di latenza ASR: 2,5 s era tarata su `whisper-small`

**Data:** 2026-12-10
**Priorità:** **P3** — non è un difetto funzionale, è un criterio di
accettazione non più valido dopo il passaggio a `large-v3-turbo`
**Area:** criteri di accettazione ASR / `docs/tickets/final-acceptance-20261210`
**Stato:** **CHIUSO (decisione)** — Opzione A: soglia 6,0 s

---

## 0. Decisione adottata (2026-12-10 11:50Z)

Adottata la soglia **6,0 s** per clip ≤ 90 s, `large-v3-turbo`, daemon caldo,
un solo slot. Motivi:

- la misura reale è 3,79–5,70 s (mediana 3,94 s) su tre run: 6,0 s lascia
  ~50% di margine senza coprire una regressione verso il bridge (14–24 s);
- 2,5 s era tarata su `whisper-small` e non descrive il modello configurato;
- l'alternanza di modello (Opzione B) richiede una misura di WER che oggi
  non esiste.

Nuovo criterio di accettazione:

> PASS: 0 errori, testo non vuoto, wall ≤ 6,0 s per clip ≤ 90 s
> (mediana su 3 run dopo un warm-up).

Questa sezione è la fonte autorevole: quando la suite viene rigenerata, la
soglia va riportata a 6,0 s.

---

## 1. Il fatto

La suite di accettazione finale prescrive:

> PASS: risposta valida con wall < 2,5 s (contro i 14–24 s del subprocess).

Misura reale sul daemon caldo, clip reale da 63 s, `large-v3-turbo`,
`compute_type=float16`, una sola inferenza alla volta:

| Run | wall | cue | caratteri |
|---|---|---|---|
| 1 (primo dopo warm-up) | 5,70 s | 11 | 815 |
| 2 | 3,79 s | 11 | 815 |
| 3 | 3,94 s | 11 | 815 |

Mediana **3,94 s**, zero errori, output identico. La soglia di 2,5 s non è
rispettata; la soglia era stata scritta quando il modello residente era
`whisper-small` (ticket `perf-extraction-20261210/08`).

## 2. Perché non è un bug

- Il tempo include l'estrazione audio FFmpeg (decode del clip + WAV 16 kHz
  mono) e l'inferenza: due fasi misurate insieme.
- `large-v3-turbo` è ~3–4× più pesante di `small` a parità di audio; il
  guadagno vero rispetto al bridge è **14–24 s → ~4 s**, non "sotto 2,5 s".
- Il test è single-request: con `VELOX_WHISPER_DAEMON_PARALLEL=1` le richieste
  concorrenti si accodano. Un job da 28 clip paga ~4 s per clip in sequenza
  (~110 s), non 28 × 2,5 s.

## 3. Opzioni

### Opzione A (raccomandata) — aggiornare il criterio a 6 s

La soglia deve descrivere il contratto reale: warm, clip ≤ 90 s,
`large-v3-turbo`, un solo slot.

```text
PASS: 0 errori, testo non vuoto, wall ≤ 6,0 s per clip ≤ 90 s
      (mediana su 3 run, dopo un warm-up)
```

Motivo: 6 s lascia margine a clip più lunghe e a un host con meno VRAM, senza
nascondere una regressione (il bridge parte da 14 s).

### Opzione B — tornare a `small` per i job sensibili alla latenza

Override esplicito, non default:

```bash
# nel drop-in del daemon
Environment="VELOX_WHISPER_MODEL=openai/whisper-small"
Environment="VELOX_WHISPER_EXPECTED_MODEL=openai/whisper-small"
sudo systemctl daemon-reload && sudo systemctl restart velox-whisper-daemon
```

Costo: qualità ASR inferiore (WER più alto su dialetti e nomi propri). Va
deciso con una misura di WER, che oggi non esiste (ticket 08).

### Opzione C — due lane

`small` per la trascrizione di servizio, `large` per i job editoriali. Richiede
due socket o un campo nel protocollo e raddoppia la VRAM: non farlo senza una
misura.

## 4. Cosa misurare prima di decidere

Su 5 clip italiane reali (pulita / rumorosa / dialettale):

```bash
for f in clip1.mp4 clip2.mp4 ...; do
  python3 - <<PY
import socket, json, time
p = "$f"; t0 = time.monotonic()
s = socket.socket(socket.AF_UNIX); s.connect("/run/velox-whisper/whisper.sock")
s.sendall((json.dumps({"op":"transcribe","path":p,"language":"it"})+"\n").encode())
r = json.loads(s.makefile().readline())
print(p, f"{time.monotonic()-t0:.2f}s", len(r.get("cues") or []), len(r.get("text") or ""))
PY
done
```

Confrontare `small` vs `large-v3-turbo` su: wall mediano, cue, testo. Il WER
richiede un transcript di riferimento: senza quello, la decisione è solo sulla
latenza.

## 5. Criteri di accettazione

- [x] La soglia scritta nella suite coincide con il modello configurato
      (6,0 s / `large-v3-turbo`).
- [x] La misura (3 run, clip reale) è allegata (sezione 1).
- [x] `VELOX_WHISPER_EXPECTED_MODEL` è allineato al modello in uso e il
      preflight passa (nessun override `small`).
- [x] Nessuna regressione: `whisper daemon miss = 0` nel Test 4 (18 clip,
      18 sidecar transcript consegnati, 0 righe di miss/fallback/errore).

## 6. Rollback

Nessun codice da ripristinare: è una decisione di soglia/modello. L'override
`VELOX_WHISPER_MODEL` è reversibile con un restart del daemon.
