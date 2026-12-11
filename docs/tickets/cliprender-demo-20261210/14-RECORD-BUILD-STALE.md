# 14 — Il record di build del ticket 07 era stale

**Data:** 2026-12-11
**Priorità:** P3 (documentazione)
**Area:** `docs/tickets/cliprender-demo-20261210/07-ROUNDED-CLIP-MASK-DROPPED-ON-GPU-NATIVE.md`
**Stato:** **RISOLTO** il 2026-12-11.

## Sintomo

Il §0.3 del ticket 07 registrava come binario installato:

```
SHA-256: 4bf0c462…
```

ma `/usr/local/bin/chronon3d_cli` aveva SHA-256 `dd7a2519…`. L'epoch esposto da
`/health` (`sha256:dd7a2519…`) corrispondeva al binario reale, quindi la prova
del render era valida; era il record cartaceo a essere vecchio.

## Causa

Dopo la build registrata nel ticket, il binario è stato ricostruito almeno una
volta (la sessione ha iterato sul fix e sui contatori della maschera) senza
aggiornare il §0.3.

## Risoluzione applicata

Il §0.3 ora distingue:

- SHA-256 della build registrata il 2026-12-10: `4bf0c462…`
- SHA-256 del binario installato e verificato: `dd7a2519…`
- commit sorgente: `41b605b00` (Chronon3d, pushato il 2026-12-11)

## Regola per il futuro

Nel §0.3 di un ticket di render registrare sempre tre cose separate:

1. SHA del commit sorgente;
2. SHA-256 del binario compilato;
3. SHA-256 del binario **installato** (e l'epoch che `/health` espone).

Se i tre non coincidono, il ticket deve dire perché (rebuild successivo,
hotfix, binario precedente) invece di lasciare un solo hash ambiguo.

## Comando di verifica

```bash
sha256sum /usr/local/bin/chronon3d_cli
scripts/with-velox-auth bash -c \
  'curl -sS http://127.0.0.1:8000/health -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" | jq -r .renderer_epoch'
```
