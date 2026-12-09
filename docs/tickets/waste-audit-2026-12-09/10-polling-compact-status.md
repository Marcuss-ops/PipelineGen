# 10 — Polling: stato compatto, non un nuovo backoff

**Priorità:** P2 (solo payload; il numero di richieste è già limitato)
**Stato:** **PREMESSA CORRETTA** — il backoff esiste già; resta l'endpoint
compatto, che è lato Master
**File:** `internal/platform/remotejob/client.go`
**Script:** `scripts/submit-and-poll.sh`
**Verificato:** 2026-12-09

## 1. Cosa diceva l'audit

> Nel client remotejob trovo polling di default ogni 3 secondi. […] Il problema
> nasce quando ogni lettura ricostruisce documenti pesanti […] 100 richieste in
> 5 minuti, 400 in 20, 1.200 in 60. […] Manca un backoff quando lo stato non
> cambia.

Il primo fatto è vero (`New` imposta `PollInterval: 3 * time.Second`,
`client.go:201`). Il secondo è falso: il client ha già un backoff esponenziale
e un tetto sul gap quando il job è partito.

## 2. Verifica nel codice

### 2.1 Backoff già presente

```go
// client.go:498-501 — il primo intervallo è 1/8 di quello configurato
next := interval / 8
if next < 10*time.Millisecond {
    next = 10 * time.Millisecond
}

// client.go:533-535 e 590-592 — raddoppio fino al tetto
if next *= 2; next > interval {
    next = interval
}
```

Quindi, con `PollInterval = 3s`, la sequenza è 375 ms → 750 ms → 1,5 s → 3 s e
resta a 3 s. Il numero di 100 richieste in 5 minuti è **il tetto progettato**,
non un'assenza di backoff.

### 2.2 Tetto opposto, deliberato

```go
// client.go:596-611
const startedPollInterval = time.Second
func boundPollGap(next time.Duration, startedAt time.Time) time.Duration {
    if startedAt.IsZero() || next <= startedPollInterval {
        return next
    }
    return startedPollInterval
}
```

Quando il Master riporta `STARTED`, il gap viene **ridotto** a 1 s. Il commento
cita la misura r75: `poll_lag` 1,93 s su 11 poll con tetto 3 s. È una scelta
inversa rispetto al backoff, fatta per non far sembrare più lungo un render di
quanto sia.

**Conseguenza:** il criterio proposto dall'audit ("≤ 20 richieste in 5 minuti",
cioè un tetto di 15 s) peggiorerebbe `poll_lag` fino a 15 s sul percorso caldo.
Non è un'ottimizzazione, è un cambio di prodotto. Va deciso con una misura, non
applicato perché "meno richieste è meglio".

### 2.3 Retry transiente

Il percorso `ErrRemoteTransient` ha già il proprio backoff (375 ms → … →
`interval`, `client.go:521-536`) e non cambia il job id. Anche questo smentisce
"Manca un backoff".

## 3. Cosa resta davvero

### 3.1 Endpoint di stato compatto (lato Master)

Il documento completo viene ricostruito a ogni poll. La risposta compatta deve
contenere solo ciò che serve a decidere "aspetto o fallisco":

```json
{
  "job_id": "...",
  "state": "RUNNING",
  "stage": "RENDERING",
  "progress": {"done": 12, "total": 40},
  "updated_at": "RFC3339",
  "counters": {"segments_ready": 12, "segments_failed": 0},
  "error_code": ""
}
```

Regola: niente array di asset, piani compilati, log o manifest. Il documento
completo resta su `?include=report` o alla conclusione.

**Questo è l'unico lavoro del ticket, e non è in questo repository**: il
Producer è il client, l'endpoint è del Master. Nel repository PipelineGen si
può solo aggiungere il client che preferisce la forma compatta e ricade sulla
piena se il Master non la espone.

### 3.2 Cosa non fare

- **Non** alzare il tetto a 15 s. Il tetto a 3 s è la latenza massima di
  osservazione di un job in coda; `boundPollGap` a 1 s è la latenza di
  osservazione di un job partito. Entrambi sono stati scelti da misure.
- **Non** introdurre WebSocket, SSE o un broker per eliminare 100 richieste in
  5 minuti. Sarebbe un servizio in più per un carico che non è dimostrato
  essere un problema.
- **Non** toccare `submit-and-poll.sh` e `remotejob.Client` insieme: sono due
  relazioni diverse (operatore → Producer, Producer → Master) e una modifica
  condivisa confonderebbe la diagnosi.

## 4. Criteri di accettazione (rivisti)

| Criterio | Come si verifica | Stato |
|---|---|---|
| Il client non polla più spesso di `PollInterval` a stato invariato | `TestBoundPollGapCapsTheStartedWait` + lettura di `next *= 2` | **PASS** |
| Un job `STARTED` è osservato almeno ogni 1 s | `boundPollGap` | **PASS** |
| Un errore transiente non cambia job id e fa backoff | `client_test.go` percorso transiente | **PASS** |
| La risposta di polling non contiene asset/piano/log | ispezione dell'endpoint Master | **APERTO — altro repo** |
| Il client usa la forma compatta quando disponibile | nuovo test `httptest` con due forme | **APERTO — dipende dal Master** |
| `poll_lag` non peggiora | misura r75 vs nuova misura | **DA MISURARE** |

## 5. Comandi di verifica

```bash
cd refactored

# Il backoff e il tetto esistono
rg -n 'next \*= 2|startedPollInterval|boundPollGap' internal/platform/remotejob/client.go

# I test del polling
go test ./internal/platform/remotejob/ -run 'Test.*Poll|Test.*BoundPollGap|Test.*Queue' -count=1 -v

# Costo reale della risposta (misura, non stima)
curl -sS -o /dev/null -w '%{time_total} %{size_download}\n' \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" \
  "${VELOX_BASE_URL:-http://127.0.0.1:8000}/api/jobs/<job-id>"
```

Se la risposta è < 20 KB e la query < 20 ms, il guadagno è nel payload e il
backoff è già sufficiente: il ticket si chiude come "nessuna modifica
necessaria" e l'endpoint compatto resta un lavoro del Master.

## 6. Rischi e rollback

- **Rischio:** si "ottimizza" il polling alzando il tetto e si peggiora la
  latenza di osservazione. Mitigazione: la misura di `poll_lag` è il criterio,
  non il numero di richieste.
- **Rischio:** la forma compatta omette un campo che un client usa.
  Mitigazione: versione della risposta e fallback alla forma piena.
- **Rollback:** nessuna modifica locale prevista.

## 7. Dipendenze

- Master per l'endpoint compatto.
- Ticket 11 per distinguere attesa da contesa: senza quella misura, un polling
  più lento sembra un job più lento.
