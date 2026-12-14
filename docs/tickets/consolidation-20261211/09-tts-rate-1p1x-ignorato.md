# 09 — `tts_rate: "1.1x"` veniva ignorato dalla stima durata

**Data:** 2026-12-11
**Priorità:** P1
**Area:** `internal/capabilities/scripts/duration_estimate.go`
**Stato:** `RISOLTO` in `ec003941c`

## 1. Sintomo

Nel payload Belén/Stefano:

```json
"tts": {"rate": "1.1x"}
```

La stima pre-render usava sempre la velocità 1.0: il gate accettava un piano
che, a 1.1x, durava ~9% in meno del previsto; il controllo post-TTS poteva
quindi rifiutare un audio già pagato.

## 2. Causa

Il parser accettava solo un float nudo (`1.1`). Con il suffisso `x` il campo
veniva scartato e si ricadeva sul default.

## 3. Soluzione

`parseTTSRate` normalizza:

- `"1.1x"` → `1.1`
- `"1,1x"` → `1.1`
- `"90%"` → `0.9` (percentuale = velocità relativa, non moltiplicatore)
- valori fuori `[0.5, 2.0]` → errore esplicito.

La stima divide i WPM per il moltiplicatore, non li moltiplica.

## 4. Verifica

```bash
go test ./internal/capabilities/scripts -run 'TestEstimate|TestParseTTSRate' -count=1
```

Casi coperti:

- `1.1x` abbassa la durata attesa dell'8–10%;
- `0.9x` la alza;
- un `rate` invalido produce errore, non default silenzioso;
- la soglia `min/target > 0.70` resta invariata.

## 5. Criteri di accettazione

- [x] `tts_rate` con suffisso `x` è applicato.
- [x] Un rate invalido fallisce il preflight.
- [x] Test verdi.
- [ ] Prova su un job reale (ticket 07).

## 6. Esito (2026-12-13)

**Stato:** RISOLTO in `ec003941c`, antenato di `HEAD` (`61fdbe67a`). Il test che
chiude è verde:

```bash
cd refactored
go test ./internal/capabilities/scripts/ -run TestEstimateAppliesThePayloadRateMultiplier -count=1
# ok
```

Il ticket non richiede altro per la parte codice; la prova su un job reale
resta nel ticket 07 di questa wave.

## 6. Nota

La stessa classe di bug (unità implicite) può colpire `speed`, `pitch` e
`volume`. Quando si aggiunge un campo numerico al payload, il parser deve
accettare l'unità esplicita o rifiutarla, mai ignorarla.
