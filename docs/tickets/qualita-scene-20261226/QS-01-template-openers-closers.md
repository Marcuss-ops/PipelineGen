# QS-01 — Openers/closers fissi e costanti morte nei builder

**Stato:** CHIUSO — costanti rimosse e CI `check-payload-templates.sh` verde [QT-REG](../qualita-testi-20261226/00-INDEX.md); i connettivi sono spariti sia dai payload rigenerati sia dal codice dei builder.
**Priorità:** P1 (regressione latente; non più visibile nei 10 payload rigenerati, ma ancora visibile nei 14 job già consegnati).
**Area:** `ops/jobs/mafia_magistrati_pentiti_5ep_20261225/build_payloads.py`, `ops/jobs/malanga_5ep_20261225/build_payloads.py`, `ops/jobs/garlasco_recent_5ep_20261225/payloads/*.json`, `internal/capabilities/scripts/usecase/gencore/script_quality_gate.go`.

## Sintomo

I 14 job consegnati il 25/12 aprono le scene con formule fisse già classificate come difetto QT-01/QT-02 e chiuse il 24/12. Le formule non sono scrittura: sono un `format()` con `{n}`, `{src}`, `{topic}` che produce la stessa frase prima di ogni clip.

## Evidenza

**Evidenza:** misurata su `result.result.scenes[].text` dei 15 job; metodo in [VERIFICA.md](VERIFICA.md).

| Serie | Incipit più frequente (prime 6 parole) | Occorrenze |
|---|---|---:|
| Mafia v8 (5 ep) | `nella seconda metà del percorso l'intervento` | 18 per episodio, 5/5 ep |
| Malanga (3 ep analizzati) | `passando alla seconda parte dell'approfondimento su` | 18 per episodio, 3/3 ep |
| Garlasco v8 (5 ep) | `apriamo la sezione con un contributo` | 4–5 per episodio, 5/5 ep |
| King Azoulay (EN) | nessun incipit ripetuto | 0 |

Esempi verbali dai job:

- `mafia_v8_ep01-c01`: «Nel capitolo 1, ripreso da Roberto Saviano Official, il focus si sposta su … Nel merito: … Ascoltiamo ora la clip 1 originale per valutare direttamente ogni parola.»
- `malanga_ep01`: «Passando alla seconda parte dell'approfondimento su …» ×18.
- `garlasco_ep01-c01`: «Nel capitolo 1, tratto da Bugalalla Crime, l'attenzione si concentra su …».

### Stato del codice oggi

- Le liste `OPENERS/CLOSERS/OPENERS_20/CLOSERS_20/ANGLE_FRAMES_20` e il default globale `DISABLED` sono stati **cancellati** dai builder Mafia, Malanga e King.
- Al loro posto ci sono `ACT_ANGLES`/`angle_notes` e `make_acts()`, con numeri d'ancoraggio letti dai metadati dei clip.
- `bash scripts/ci/check-payload-templates.sh` fallisce se ricompare una formula fissa o una costante rimossa; sui file attuali esce verde.
- I 15 job storici restano evidenza: non riscriviamo il passato, blocchiamo la riintroduzione.

## Causa radice

I builder one-off nascono con una tabella di frasi preformattate per raggiungere 38–40 capitoli e ~40 minuti senza scrivere 40 beat distinti. La wave QT-REG ha riscritto `build_commentary()` ma non ha cancellato le tabelle: basta un `git checkout` parziale o un nuovo builder copiato da questi per riportare il difetto. Il gate Go copre i connettivi noti (`templateConnectorPatterns`, `maxConnectorTemplateRatio = 0.15`) ma non dichiara che le formule sorgente sono vietate nel codice dei builder.

## Soluzione completa

Vedi [SOLUZIONI-STRUTTURALI.md — §QS-01](SOLUZIONI-STRUTTURALI.md#qs-01--eliminare-le-formule-e-bloccarne-la-riintroduzione). Sintesi: cancellare le 6 liste, spostare la descrizione dell'episodio in `angle_notes` già esistenti (Malanga) o in una tabella `ACTS` (Mafia), e aggiungere un test che fallisce se ricompare un pattern template in qualunque payload sotto `ops/jobs/*20261225/payloads`.

## Acceptance

- `grep -n 'OPENERS\|CLOSERS' ops/jobs/{mafia_magistrati_pentiti_5ep_20261225,malanga_5ep_20261225}/build_payloads.py` → 0 righe.
- Su tutti i payload rigenerati: `connector_ratio = 0`, `repeatedIncipitInSegments ≥6` = 0, test Go `gencore` + `payloadcheck` verdi.
- Un payload di prova con «Nel capitolo 1, ripreso da…» viene rifiutato da `velox preflight --offline --json` con errore esplicito (già vero oggi: va conservato come regression test).
- I 15 job storici restano come evidenza; non vengono riscritti a posteriori.
