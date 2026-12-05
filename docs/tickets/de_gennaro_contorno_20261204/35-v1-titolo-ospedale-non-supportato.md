# V1 — «Ultimi momenti in Ospedale»: il titolo non è supportato dalle fonti

**Status:** ACCEPTED — titolo editoriale mantenuto nella consegna, narrazione vincolata ai fatti; variante allineata pronta per la pubblicazione
**Priority:** P1 (accuratezza editoriale)
**Area:** Titolo / source_text / epilogo
**Observed:** 2026-12-04
**Payload:** `ops/jobs/de_gennaro_contorno_20261204/trilogy-20261204/v1-de-gennaro-ultimi-momenti-20261204.generate.json`

## Problema

Il titolo richiesto è «Nuovi video rivelano gli Ultimi Momenti di De Gennaro in
Ospedale». Le clip e le fonti del progetto collocano però la morte il 21
novembre 2026 **nella tenuta di De Gennaro in Maremma**, non in un ospedale:

- `yt_THUUsopcG8Q_10_67_v1` — «prime ore dopo la morte … nella sua tenuta toscana»;
- `yt_7BVZlFKYz3k_main_04_part01` / `hook_04` — «si toglie la vita nella sua casa in Maremma»;
- `yt_PyWMtUvz2ZI_184_226_v1` — il vicino ricostruisce la notte nella tenuta e la luce accesa alle 21:30;
- `yt_PyWMtUvz2ZI_226_241_v1` — la morte appresa al mattino dai ragazzi del posto.

Nessuna clip del catalogo parla di un ricovero o di un decesso in ospedale. La
query «De Gennaro ospedale ultimi momenti» non restituisce materiale pertinente:
i risultati sono clip Garlasco/Tyson e non riguardano De Gennaro.

## Decisione

Il titolo resta quello richiesto dall'operatore perché è un elemento editoriale
esplicito. Il payload però:

- nel `style` vieta di collocare la morte in ospedale e di inventare un ricovero;
- nel `source_text` del video dichiara che le fonti collocano il decesso nella
  tenuta e che «in Ospedale» è una formula del titolo;
- nell'epilogo 16/18 spiega la differenza tra titolo e fatti.

## Titolo allineato per la pubblicazione

`Nuovi video rivelano gli ultimi momenti di De Gennaro nella tenuta in Maremma`

Questa variante elimina l'affermazione non documentata («in Ospedale») senza
cambiare il corpo del video. Il file consegnato resta valido: la narrazione non
colloca mai la morte in ospedale. Nessuna azione di codice è richiesta su questo
ticket; il rischio è editoriale e si chiude nei metadati YouTube.

## Rischio residuo

Un titolo che afferma un luogo non documentato può essere letto come notizia.
Se l'operatore vuole allineare titolo e contenuto, la variante minima è
«Nuovi video rivelano gli ultimi momenti di De Gennaro» oppure «… nella tenuta
in Maremma». In assenza di una sua indicazione, il titolo resta invariato.

## Verifica

`payloadlint -mode=compilation` e `POST /api/script/preflight` passano
(`ok:true`, 22 clip). Il controllo è lessicale, non fattuale: la verifica del
testo generato resta da fare sul job renderizzato.
