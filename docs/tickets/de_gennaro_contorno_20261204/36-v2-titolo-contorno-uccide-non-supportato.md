# V2 — «Contorno mentre uccide De Gennaro»: nessun video del fatto

**Status:** ACCEPTED — titolo editoriale mantenuto nella consegna, narrazione vincolata ai fatti; variante allineata pronta per la pubblicazione
**Priority:** P1 (accuratezza editoriale / rischio diffamatorio)
**Area:** Titolo / source_text / epilogo
**Observed:** 2026-12-04
**Payload:** `ops/jobs/de_gennaro_contorno_20261204/trilogy-20261204/v2-contorno-nuovi-video-20261204.generate.json`

## Problema

Il titolo richiesto è «Nuovi Video di Totuccio Contorno Mentre Uccide De
Gennaro CAMBIANO TUTTO!». Nel catalogo **non esiste alcuna clip** che mostri
Contorno uccidere De Gennaro, né un video del genere è menzionato dalle fonti.
De Gennaro è morto il 21 novembre 2026 nella sua tenuta in Maremma; Contorno è
un pentito, arrestato nel 1989 a San Nicola l'Arena in un covo armato, non per
l'omicidio di De Gennaro.

I «nuovi video» richiamati dalla cronaca sono le **intercettazioni ambientali**
acquisite dall'inchiesta di Caltanissetta (microspia nel Centro Studi Americani
di via Caetani, conversazioni con Donatella Peruzzi) e i documenti ritrovati
dopo il furto della borsa. Le clip del payload sono:

- intercettazioni e ammissioni: `7BVZlFKYz3k_main_07/08/09/10`, `THUUsopcG8Q_3064/3335/3462`;
- carte e inchiesta: `7BVZlFKYz3k_main_01/05`, `THUUsopcG8Q_3245`, `R4cvKf7y3e8_1427`;
- storia di Contorno: `R4cvKf7y3e8_121/316/715/826/1137`, `3By8Vxp5VXM_1095`;
- Maxiprocesso: `pR91fQFxIy8_1301`.

## Decisione

Il titolo resta quello richiesto, ma il payload:

- nel `style` vieta di affermare che esista un video di Contorno che uccide De
  Gennaro e qualifica il titolo come formula editoriale;
- nel `source_text` chiarisce che i nuovi materiali sono audio e documenti;
- nell'epilogo 1/18 e 16/18 spiega esplicitamente la differenza tra titolo e
  contenuto.

## Titolo allineato per la pubblicazione

`Nuovi video su Contorno e De Gennaro: le intercettazioni che cambiano il caso`

È la variante minima già indicata sopra: rimuove «mentre uccide» e descrive i
materiali reali (intercettazioni e documenti). Il video consegnato (V2, 35:29)
non afferma mai che esista una ripresa dell'omicidio. Nessuna azione di codice.

## Rischio residuo

La formula «mentre uccide» può essere letta come accertamento di un fatto.
L'epilogo la corregge, ma il titolo resta un'affermazione non supportata. Se
l'operatore vuole ridurre il rischio, la variante minima è «Nuovi video su
Contorno e De Gennaro cambiano tutto» oppure «Le intercettazioni che cambiano
il caso De Gennaro».

## Verifica

`payloadlint -mode=compilation` e `POST /api/script/preflight` passano
(`ok:true`, 22 clip). La verifica del testo generato resta da fare sul job
renderizzato.
