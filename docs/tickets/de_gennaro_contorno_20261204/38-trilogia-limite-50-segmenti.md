# Trilogia 2026-12-04 — limite di 50 segmenti e durata V3

**Status:** ACCEPTED — vincolo di formato confermato; compensato nei payload consegnati, nessun errore di validazione
**Priority:** P2 (vincolo di formato)
**Area:** Script generation / durata / segment cap
**Observed:** 2026-12-04
**Payloads:** `ops/jobs/de_gennaro_contorno_20261204/trilogy-20261204/v{1,2,3}-*.generate.json`

## Vincolo

`gencore.PayloadValidator` impone un massimo di **50 segmenti** per item
(`maxSegmentsCap`, ticket 26). La struttura richiesta per questa trilogia è:

- 16 clip con audio originale;
- 16 micro-descrizioni da 15–35 parole (una dopo ogni clip);
- 18 parti di epilogo finale.

Totale: `16 + 16 + 18 = 50`. Non c'è spazio per altre coppie clip/descrizione
senza eliminare parti di epilogo.

## Conseguenza sulla durata

Le clip di V1/V2 includono tagli lunghi (174 s, 163 s, 297 s) e raggiungono
20–21 minuti di audio originale; con 120 parole per parte di epilogo la durata
stimata è 38–39 minuti.

Le clip di Salvo Riina e Gaspare Mutolo sono invece tutte da 45–60 secondi:
16 clip valgono circa 14,4 minuti. Con 18 parti da 120 parole il video
resterebbe sotto i 35 minuti. Per questo V3 usa **180 parole per parte di
epilogo** (3.240 parole, circa 21 minuti di parlato): la stima risale a
39,6 minuti, dentro la forbice 35–50.

## Alternative scartate

1. **24 coppie + 2 parti di epilogo** — 50 segmenti, ma l'epilogo finale
   diventerebbe irrisorio e il formato non sarebbe più una compilation con
   epilogo lungo.
2. **Epilogo da 250+ parole per parte** — rischio di underproduction del modello
   (ticket 23: un target 425/min 400 produsse 332 parole).
3. **Estrarre clip più lunghe dai due podcast** — richiede un job di estrazione
   e indicizzazione prima della compilation; non è stato fatto in questa sede.

## Decisione

Il cap di 50 segmenti resta un contratto del payload: `gencore` non deve
accettare un item che lo supera, e i tre montaggi consegnati (50 segmenti
esatti) dimostrano che la struttura 16+16+18 è sostenibile. Il limite non è un
defect di codice e non va alzato per compensare una durata.

Le due vie per un prossimo montaggio più lungo restano:

1. clip stock più lunghe (30–60 s) al posto dei tagli da 4 s (ticket 52);
2. montaggio multi-clip per scena lato Master, che non consuma segmenti
   `script_params` (il piano remoto può già emettere più placement per scena).

## Verifica

- `payloadlint -mode=compilation`: 3 envelope, 0 errori.
- `POST /api/script/preflight`: `ok:true`, 22 asset per video, `verified:true`.
- Stime dal manifest: V1 38,9 min; V2 38,0 min; V3 39,6 min.
- La durata reale sarà certificata dal render; se V3 scende sotto 35 minuti,
  la correzione è aumentare le parti di epilogo o estrarre clip più lunghe.
