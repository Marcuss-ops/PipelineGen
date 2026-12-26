# Wave QS — Qualità delle scene già prodotte · 2026-12-26

**Stato:** CHIUSI 5/5 — QS-03 chiuso il 2026-12-26 con il pilota Mafia ep01 a TTR 0,440 / rep4 0,054. Analisi sui 15 job `script.generate` `SUCCEEDED` del 25–26/12, letti dall'API live (`/api/jobs?limit=1000`, campo `result.result.scenes[].text`) e confrontati con i builder e il codice del gate in `refactored/`.
**Scopo:** chiudere i 4 difetti di qualità editoriale emersi dal riesame dei 14 job italiani + King Azoulay, più l'osservazione trasversale sugli overlay. Complementa (non duplica) la wave [QT-REG 2026-12-26](../qualita-testi-20261226/00-INDEX.md): quella wave ha già rimosso i connettivi template dai payload rigenerati, ma **non** ha rimosso l'ASR grezzo, la ripetizione del topic, l'annuncio meccanico della clip e gli epiloghi moraleggianti.
**Area:** `ops/jobs/{garlasco_recent_5ep_20261225,mafia_magistrati_pentiti_5ep_20261225,malanga_5ep_20261225,king_azoulay_downfall_20261225}`, `ops/scripts/longform_text_contract.py`, `internal/capabilities/scripts/usecase/gencore`, `docs/operations/script-generate-payload-schema.md`.

[Indice generale](../00-INDEX.md)

## Base fattuale comune (misurata, non stimata)

| Serie | Ep. | Scene | Parole | TTR | rep 4-grammi | Incipit identico più frequente | Overlay `disabled` |
|---|---:|---:|---:|---:|---:|---|---:|
| Mafia v8 | 5 | 87/ep | 2.381–2.433 | 0,336–0,362 | 14,7–21,5% | `nella seconda metà del percorso l'intervento` ×18/ep | 528/528 |
| Malanga | 3 | 85/ep | 3.362–3.529 | 0,298–0,316 | 22,8–24,6% | `passando alla seconda parte dell'approfondimento su` ×18/ep | 506/506 |
| Garlasco v8 | 5 | 79–83/ep | 1.881–2.222 | 0,346–0,376 | 16,4–22,9% | `apriamo la sezione con un contributo` ×4–5/ep | 484–506/484–506 |
| King Azoulay (EN) | 1 | 54 | 2.107 | 0,444 | 0,2% | nessuno (tutti gli incipit distinti) | 330/330 |

Fonte: job id `job_1798244952144773678_1c9778c4` (King), `job_1798237697821769322_5e0069f7` … `job_1798231142698918612_9dbb45df` (Garlasco), `job_1798219181185147297_ec66a917` … `job_1798206550207851547_93221ab3` (Mafia), `job_1798219946485088943_c8866851` / `job_1798205067817808910_99b90c3e` / `job_1798201711057086358_6e150773` / `job_1798190507382133364_e942ed9d` (Malanga). Il metodo di calcolo è riportato in [VERIFICA.md](VERIFICA.md).

## Ticket

| ID | Problema | Priorità | Stato |
|---|---|---|---|
| [QS-01](QS-01-template-openers-closers.md) | Openers/closers fissi e costanti morte nei builder: il template può tornare | P1 | CHIUSO |
| [QS-02](QS-02-raw-asr-nel-voiceover.md) | ASR grezzo, troncato e duplicato dentro `source_text` e voiceover | P0 | CHIUSO |
| [QS-03](QS-03-narrazione-senza-valore.md) | La VO annuncia la clip e non aggiunge contesto, conflitto o posta | P0 | CHIUSO — TTR 0,440 / rep4 0,054 |
| [QS-04](QS-04-epiloghi-generici.md) | Epiloghi moraleggianti, astratti e senza fatti nuovi | P1 | CHIUSO |
| [QS-05](QS-05-overlay-disabilitati.md) | Tutti gli `overlay_categories` sono `disabled`: zero grafiche informate | P2 | CHIUSO |

## Soluzione

Un unico documento, diviso per ticket, con causa radice, file da toccare, codice da scrivere, test e criteri di accettazione:

- [SOLUZIONI-STRUTTURALI.md](SOLUZIONI-STRUTTURALI.md) — §QS-01, §QS-02, §QS-03, §QS-04, §QS-05.

## Legami con le wave precedenti

- [QT 2026-12-24](../qualita-testi-20261224/00-INDEX.md) — QT-01/02/03/04/05 chiusi; qui si verifica cosa è rimasto fuori dal loro perimetro.
- [QT-REG 2026-12-26](../qualita-testi-20261226/00-INDEX.md) — gate anti-connettivi e metadati clip già attuati; QS-01 ne chiude il residuo (costanti morte), QS-02/03/04 affrontano i difetti che il gate non copre.

## Ordine di esecuzione

1. QS-02 (il danno più udibile: ASR troncato e duplicato nel TTS).
2. QS-03 (ristrutturazione in atti con bridge brevi: è il salto di qualità).
3. QS-04 (epiloghi specifici).
4. QS-01 (bonifica residua del codice morto + regression test).
5. QS-05 (solo dopo che i fatti sono verificabili: le grafiche derivano dai fatti, non li inventano).

## Stato finale — 2026-12-26

QS-01, QS-02, QS-03, QS-04, QS-05 **chiusi**. Il pilota Mafia ep01 è stato rigenerato dopo aver passato `turn`/`stakes` a `act_beat` ed eliminato le rotelle di anchor: TTR 0,440 e rep4 0,054 sul `source_text`, target raggiunti. Malanga ep01: 0,399 / 0,091. 11/11 preflight OK, 0 ellipsi/ASR/echo/template, epiloghi concreti, overlay derivati. `make verify-main`, pytest e `check-tickets` verdi. Nessun restart di servizio eseguito.
