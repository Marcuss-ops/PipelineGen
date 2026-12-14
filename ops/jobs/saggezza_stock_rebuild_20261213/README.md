# Rebuild stock `Clips/Saggezza` — 2026-12-13

L'audit (`../saggezza_stock_audit_20261213/`) ha trovato **vuote** le sei cartelle
stock del 2026-12-11: 876 clip pubblicate, zero `clip_*.mp4` su Drive. Questa run
le ricostruisce.

## Strategia

- Payload copiati dai file del 2026-12-11 (`build_payloads.py`), cambia solo
  `drive_folder_id`.
- Ognuno pubblica in una **sottocartella datata `20261213-stock`** creata oggi.
  Motivo: `reconcilePublishedDestination` rimuove dalla destinazione della run
  gli artefatti pipeline-owned fuori dal piano nuovo, quindi una run stock non va
  mai pubblicata in una cartella che contiene clip preesistenti.
- Nessun `copyright`: il contratto stock non ha il campo.

## Gruppi e destinazioni

| Gruppo | Sorgenti × clip × durata | Payload | Destinazione |
|---|---|---|---|
| Fedez / Ferragni | 11 × 12 × 4 s = 132 | `fedez.stock-run.json` | `1Cu_IFaMtY6IyUSb4LB4Epq0ezCEiBrPI` |
| Briatore / Gregoraci | 14 × 12 × 4 s = 168 | `briatore.stock-run.json` | `1nvlxzOp5ZSi41tFu585rnpiwLG-QcE2u` |
| Bonolis / Bruganelli | 14 × 12 × 4 s = 168 | `bonolis.stock-run.json` | `1P9xGw7CffzJ7MbwZwVKm7tvGxTVoD1j3` |
| Costanzo / De Filippi | 12 × 12 × 4 s = 144 | `costanzo.stock-run.json` | `1YjLG-01dvTxNtrFY8G8giKSvAEh-86V9` |
| Berlusconi | 12 × 12 × 4 s = 144 | `berlusconi.stock-run.json` | `1IhbZCs_OXEYH2f4XBN3JWmhZHP8HSNwI` |

Gerry Scotti è a parte, con la specifica 10 × 12 × 5 s:
`../gerry_scotti_stock_20261213/`.

## Esecuzione

```bash
cd refactored
./scripts/with-velox-auth bash ops/jobs/saggezza_stock_rebuild_20261213/run_all.sh
# ripresa, saltando i gruppi già finiti:
./scripts/with-velox-auth bash -c 'ONLY="briatore bonolis" bash ops/jobs/saggezza_stock_rebuild_20261213/run_all.sh'
```

Log: `run_all.log` (una riga per submit e una per esito). Non usare una variabile
chiamata `GROUPS`: in bash è un array riservato e il valore viene ignorato.

## Esito

| Gruppo | Job | Stato | Clip su Drive |
|---|---|---|---:|
| Fedez / Ferragni | `job_1797173887277824635_aaf08f25` | SUCCEEDED | 132 |
| Briatore / Gregoraci | `job_1797175655222022466_45d0f695` | SUCCEEDED | 168 |
| Bonolis / Bruganelli | `job_1797176459937619067_c1ff85fe` | SUCCEEDED | 168 |
| Costanzo / De Filippi | `job_1797177024295119820_12d1be10` | SUCCEEDED | 144 |
| Berlusconi | `job_1797178118971312615_0103d195` | SUCCEEDED (dopo un retry) | 144 |

Totale 756 clip, più le 120 di Gerry Scotti: **876**, lo stesso numero del batch
del 2026-12-11. Nessun duplicato `(1)` in nessuna cartella.

Berlusconi al primo tentativo (`job_1797177606264359454_6901ba8c`) è fallito con
`stock.publish: ArtifactPreparation failed: durable state save for chunk 7:
database is locked`. Il retry con lo stesso payload è passato in 5 minuti: è un
lock SQLite transitorio, non un difetto del payload.

Fedez ha due run: la seconda (`job_1797175001616063543_a6a917e0`, SUCCEEDED) è
partita perché l'Idempotency-Key non ha deduplicato. Stessi planner id, quindi i
file sono stati sovrascritti: la cartella ha 132 `clip_*.mp4` e nessun duplicato
`(1)`, ma 4 JSON di metadata invece di 2.
