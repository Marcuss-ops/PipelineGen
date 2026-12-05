# [P1] `features.drive_enabled` (default `false`) non ha consumer

**Priorità:** P1
**Stato:** CLOSED (2026-12-05)
**Area:** 2 — contratti e validazione / feature flag
**Owner suggerito:** composition root (`internal/app/wiring`) + `internal/platform/config`
**Rischio regressione:** **Alto** — applicare il default attuale (`false`) spegnerebbe Drive in produzione

## Evidenze

- `internal/platform/config/types_misc.go:109` — `DriveEnabled bool \`yaml:"drive_enabled" env:"VELOX_FEATURE_DRIVE_ENABLED" default:"false"\``
- Consumer di produzione: **zero**.

```text
$ rg -n 'Features\.DriveEnabled' -g '*.go' -g '!*_test.go' internal cmd
(nessun risultato)

$ rg -n 'DriveEnabled' -g '*.go' internal cmd
internal/app/wiring/composition_freeze_test.go:78
internal/app/wiring/wire_test.go:51,108,164,223
internal/app/wiring/buildbundle/test_helpers_test.go:47
internal/platform/config/types_misc.go:109
```

- Gli altri flag dello stesso blocco **sono** applicati: `YouTubeEnabled` (6 usi), `ClipRenderEnabled` (7), `ScriptClipsEnabled` (5), `StockPipelineEnabled` (4), `VoiceoverEnabled` (2), `ImagesEnabled` (2).
- Le cartelle Drive sono consumate senza alcun gate: `internal/app/wiring/localized_render_wire.go:60`, `internal/app/wiring/buildbundle/build_bundles_core.go:242`, `internal/app/modules/vidrush/vidrush_materialization.go:100`, ecc.

## Perché è un problema architetturale

Il blocco `features` è un contratto operativo: ogni flag è cablato come closure nel composition root (vedi `internal/capabilities/assets/youtube/module.go:100`, `.../stock/module.go:97`, `.../cliprender/module.go:102`, che **richiedono** una `EnabledFunc`). `DriveEnabled` è l'unico che non partecipa: non esiste un modulo Drive che riceva la closure.

Due letture sono possibili, entrambe problematiche:

1. **Il flag è morto** → un operatore che imposta `VELOX_FEATURE_DRIVE_ENABLED=false` (o che si fida del default `false`) crede di aver spento Drive, ma upload e publisher continuano a girare.
2. **Il flag è inteso come gate futuro** → allora il default `false` è una trappola: il giorno in cui viene cablato, tutte le installazioni che non lo impostano perdono Drive.

In entrambi i casi il default dichiarato contraddice il comportamento reale (Drive è sempre attivo), che è il tipo di divergenza contratto/runtime che questo audit deve segnalare.

## Fatto duplicato / owner

- Fatto: "Drive è abilitato". Oggi è rappresentato da: presenza delle credenziali, `cfg.Drive.*` non vuoti, `root.Drive != nil`, e un flag dichiarato ma ignorato.
- **Owner canonico raccomandato:** composition root, con una sola funzione `driveEnabled(cfg)` che combina credenziali + flag, e default coerente (`true` se il flag resta).

## Intervento consigliato

1. Decidere se il flag serve:
   - **No** → rimuoverlo (campo + chiavi nei config di esempio).
   - **Sì** → cablarlo in `internal/app/wiring` e cambiare il default a `true`, perché il comportamento attuale è "sempre attivo".
2. Se cablato: quando `false`, il wiring non deve costruire publisher/uploader e deve restituire un errore tipizzato su chi prova a usarli (fail-closed, non no-op).
3. Aggiungere un test di composizione che asserisca la corrispondenza flag ↔ wiring (il pattern esiste già per YouTube/stock/cliprender).

## Cosa eliminare dopo la migrazione

- Il letterale `DriveEnabled: false` ripetuto nei test di wiring, se il campo sparisce.
- La chiave `drive_enabled` nei file `config.example.yaml` / `config.production.example.yaml` se il flag viene ritirato.

## Verifica

```text
go test ./internal/app/wiring/ -run 'Drive|Feature' -count=1
go test ./internal/platform/config/ -run 'Feature' -count=1
```

## Esito (chiuso 2026-12-05)

**Cosa è cambiato.** Flag rimosso del tutto (config tipizzata, `config.example.yaml`, `config.production.example.yaml`, wiring e test), invece di cablarlo: nessun percorso di produzione lo leggeva, e un default `false` documentato ma inerte è peggio di un flag assente. `CanonicalDefaults` e i test di wiring sono aggiornati.

**Verifica eseguita.**

```text
go test ./internal/platform/config/ ./internal/app/wiring/ -count=1   → ok
TestConfigExamples_DoNotExposeKeysWithoutConsumers                   → verde
```
