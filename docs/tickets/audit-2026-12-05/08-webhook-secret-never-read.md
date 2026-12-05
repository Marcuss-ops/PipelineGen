# [P1] `security.webhook_secret` validato al boot ma nessun receiver lo legge

**Priorità:** P1
**Stato:** CLOSED (2026-12-05)
**Area:** 2 — contratti e validazione / 6 — falsa sicurezza
**Owner suggerito:** `internal/platform/config` + chi possiede il contratto webhook
**Rischio regressione:** Basso se si rimuove; Medio se si introduce un receiver (nuova superficie HTTP)

## Evidenze

- `internal/platform/config/types_security.go:6` — `WebhookSecret string \`yaml:"webhook_secret" env:"VELOX_WEBHOOK_SECRET" default:""\``
- `internal/platform/config/config.go:287` — rifiuta il boot se il valore è un placeholder:

```go
if IsPlaceholderValue(c.Security.WebhookSecret) {
    return fmt.Errorf("refusing to start: security.webhook_secret is a placeholder value. Replace before booting …")
}
```

- Consumer effettivo: **nessuno**.

```text
$ rg -n 'Security\.WebhookSecret|WebhookSecret' -g '*.go' internal cmd
internal/platform/config/types_security.go:6
internal/platform/config/config.go:287
```

- Non esiste una route webhook: `rg -n 'webhook' architecture/routes.yaml docs/api/ACTIVE_API_GENERATED.md` → nessun risultato.
- La firma **outbound** usa un segreto diverso e ha i suoi consumer: `Security.DeliveryHMACSecret` → `internal/app/wiring/registry_internal_modules.go:82`, `.../build_outbox_handlers.go:75`, `internal/capabilities/jobs/handlers/delivery.go:484`.

## Perché è un problema architetturale

Il boot **fallisce** se `webhook_secret` contiene un placeholder, quindi il sistema tratta il valore come una credenziale di sicurezza obbligatoria. Ma nessun percorso lo usa: non c'è un receiver inbound, e il segreto outbound è `delivery_hmac_secret`.

Il risultato è un **falso senso di sicurezza**: un operatore che vede il boot rifiutarsi per un placeholder conclude che il segreto protegge qualcosa. In realtà `VELOX_WEBHOOK_SECRET` non entra in nessuna verifica. Inoltre il fallimento al boot è un costo operativo reale (deploy bloccato) per una protezione inesistente.

## Fatto duplicato / owner

- Ci sono due segreti webhook-like: `webhook_secret` (inbound, nessun consumer) e `delivery_hmac_secret` (outbound, plumbato). Nomi vicini, semantica opposta.
- **Owner canonico raccomandato:** `security.delivery_hmac_secret` (+ `_previous`) per la firma outbound; se un giorno servirà un receiver, introdurre un nome esplicito (`inbound_webhook_signing_secret`) e un handler registrato, non riciclare questo.

## Intervento consigliato

1. Se non esiste un receiver inbound (stato attuale): **rimuovere** `WebhookSecret`, il controllo placeholder e la chiave dai config di esempio. Il rifiuto al boot deve restare solo per segreti realmente usati.
2. Se il receiver è previsto: implementarlo come route registrata, con verifica HMAC in tempo costante, replay window e test negativo su body manomesso — e a quel punto il controllo al boot ha senso.
3. Documentare nel `CANONICAL.md` quale segreto copre quale direzione.

## Cosa eliminare dopo la migrazione

- `WebhookSecret` e il relativo blocco in `config.go:287`.
- Ogni menzione di "webhook secret" nei file di esempio che non corrisponda a un consumer.

## Verifica

```text
go test ./internal/platform/config/ -run 'Security|Placeholder' -count=1
rg -n 'webhook_secret' config*.yaml internal/ | wc -l   # atteso coerente con la decisione
```

## Esito (chiuso 2026-12-05)

**Cosa è cambiato.** `security.webhook_secret` rimosso dalla config e dai due esempi insieme al check di placeholder che lo validava al boot: un segreto che nessun receiver legge non è una superficie di sicurezza, è una falsa promessa. Il rifiuto dei placeholder resta per i segreti che hanno davvero un consumer.

**Verifica eseguita.**

```text
go test ./internal/platform/config/ ./internal/app/wiring/ -count=1   → ok
```
