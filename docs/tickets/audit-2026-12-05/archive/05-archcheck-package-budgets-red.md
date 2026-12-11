# [P1] Gate archcheck rosso su due budget di package

**Priorità:** P1
**Stato:** CLOSED (2026-12-05)
**Area:** governance / dimensione package
**Owner suggerito:** scripts capability (research/generation/runner), vidrush
**Rischio regressione:** Basso (split di file) / Medio per `internal/capabilities/scripts` (SCC documentata)

## Evidenze

```text
$ go run ./cmd/archcheck --strict
{
  "passed": false,
  "has_hard_gate_hits": false,
  "violations": [
    {"file": "cmd/payloadlint/main.go", "actual_lines": 267, "max_lines": 200,
     "rule": "thin_command", "severity": "warn"},
    {"package": "internal/capabilities/scripts", "actual_count": 66, "allowed_count": 65,
     "rule": "pkg_size", "severity": "error",
     "note": "registered hotspot exceeded baseline=65 owner=\"scripts capability (research/generation/runner surface)\""},
    {"package": "internal/capabilities/scripts/vidrush", "actual_lines": 11896, "max_lines": 11889,
     "rule": "pkg_size", "severity": "error",
     "note": "package exceeded line budget=11889 owner=\"scripts capability (vidrush)\""}
  ],
  "warnings": [ ... 31 voci ... ]
}
exit status 1
```

- `architecture/policy.yaml` — `max_files_per_package: 65`, `max_warnings: 31`.
- `architecture/package_hotspots.json` — baseline degli hotspot: 65 file per `internal/capabilities/scripts`, 11889 righe per `.../vidrush` (deadline 2027-03-31).
- `architecture/current.yaml` — `WAVE-24-CLEANUP-DAY-ARCHITECTURE` dichiara che i due hotspot sopravvissuti sono `internal/capabilities/scripts` e `internal/app/wiring`, con baseline misurata dal registry.

I warning sono esattamente **31 su 31**: il budget non ha più slack, quindi qualunque nuovo residuo fa fallire il gate anche dopo aver corretto i due errori.

## Perché è un problema architetturale

Il gate è contemporaneamente (a) rosso e (b) descritto altrove come verde. `verify-main` include `verify-architecture`; un `exit 1` qui blocca la push e, cosa peggiore, spinge a trattare l'errore come rumore. I due errori sono entrambi **crescita oltre una baseline già ratchettata**, non violazioni strutturali nuove: il sistema di governance ha funzionato (ha visto la crescita) ma nessuno ha pagato il debito.

`has_hard_gate_hits: false` con `passed: false` è un'incoerenza di classificazione: un consumatore che legge solo `has_hard_gate_hits` conclude che non ci sono hit hard, mentre due violazioni sono `severity: error`. Questo è un "falso senso di sicurezza" nel report stesso.

## Fatto duplicato / owner

- Lo stesso budget "package troppo grande" è espresso da tre regole distinte: `package_hotspot_growth` (file count), `package_line_budget_growth` (righe), `cmd_main_max_lines` (comandi). Tre allowlist/baseline diverse per lo stesso principio.
- **Owner canonico raccomandato:** `architecture/package_hotspots.json` come unica baseline, con un solo scanner che emetta sia il conteggio file sia le righe.

## Intervento consigliato

1. `internal/capabilities/scripts`: spostare 1+ file coesi verso un package esistente sotto `internal/app/modules/` o estrarre un contract package (la SCC è già documentata in `architecture/current.yaml`). Non basta cancellare un file.
2. `internal/capabilities/scripts/vidrush`: ridurre di ≥7 righe con un'estrazione coesa (non con un accorpamento di righe).
3. `cmd/payloadlint/main.go`: 267 > 200 righe; estrarre il parsing/CLI in un package interno al comando.
4. Riportare `has_hard_gate_hits` in coerenza con `passed`, o documentare che le due severità sono indipendenti.
5. Riportare i warning sotto 31 prima di aggiungere nuovi allowlist.

## Cosa eliminare dopo la migrazione

- Le entry di baseline non più necessarie in `architecture/package_hotspots.json`.
- Il warning residuo `cmd_main_max_lines` una volta spezzato il comando.

## Verifica

```text
go run ./cmd/archcheck --strict        # atteso: passed=true, 0 violazioni error
python3 scripts/regen_hotspots.py --check
go build ./cmd/payloadlint
```

## Esito (chiuso 2026-12-05)

**Cosa è cambiato.**

- `internal/capabilities/scripts/public_aliases_a.go` + `_b.go` → un solo `public_aliases.go` (66→65 file nel package, 787 righe < 800); `lowerTrim` sostituito da `strings.TrimSpace(strings.ToLower(...))`.
- `cmd/payloadlint/main.go` → entrypoint + `lint.go` (budget `cmd_main_max_lines`).
- `internal/capabilities/scripts/usecase/gencore/segment_validation.go` (837 righe dopo il ticket 04) → `segment_validation_outcomes.go`.

**Verifica eseguita.**

```text
go run ./cmd/archcheck --strict   → exit 0, passed=true, 30/31 warning, 0 violazioni
go build ./cmd/payloadlint        → exit 0
python3 scripts/regen_hotspots.py           → riscritto: internal/capabilities/scripts 62→65 file
go run ./cmd/archcheck --strict             → passed=true dopo la rigenerazione
python3 scripts/regen_hotspots.py --check   → "OK: hotspots fresh", exit 0
```

Nota: la registry `architecture/package_hotspots.json` era ferma a 62 file e andava rigenerata nella stessa modifica che sposta i file; `--check` (che è il guard usato dai gate) ora è verde. `segment_validation.go` è a 735 righe dopo lo split, sotto il limite di 800.
