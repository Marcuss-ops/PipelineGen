# V3 — «Figlio di Riina reagisce alla morte di De Gennaro»: reazione non disponibile

**Status:** ACCEPTED — titolo editoriale mantenuto nella consegna, nessuna reazione inventata; variante allineata pronta per la pubblicazione
**Priority:** P1 (accuratezza editoriale)
**Area:** Titolo / source_text / epilogo
**Observed:** 2026-12-04
**Payload:** `ops/jobs/de_gennaro_contorno_20261204/trilogy-20261204/v3-figlio-riina-reazione-20261204.generate.json`

## Problema

Il titolo richiesto è «Figlio Di Riina Reagisce Alla Morte Di De Gennaro!». La
sola intervista disponibile di Salvo Riina nel catalogo è il podcast
«Totò Riina, La Sua “Verità” … con SALVO RIINA | Lo Sperone Podcast EP.17»,
estratto il 3 dicembre 2026 da un video pubblicato il **18 settembre 2025**
(`yt_M-_6kuwXKZ4_*`, 23 clip). De Gennaro è morto il **21 novembre 2026**:
l'intervista precede la morte di oltre un anno.

Nel catalogo non risultano clip di una reazione pubblica di Salvo Riina alla
morte di De Gennaro. La query ANN «Riina figlio reazione morte De Gennaro»
restituisce le clip del caso De Gennaro e la clip
`yt_R4cvKf7y3e8_428_484_v1` sull'omicidio Graviano, non una reazione.

## Decisione

Il payload usa le dichiarazioni disponibili di Salvo Riina (famiglia, padre,
Falcone e Borsellino, antimafia, poteri occulti) e le affianca alle clip di
Gaspare Mutolo su Riina e al contesto della morte di De Gennaro. Il `style` e il
`source_text` vietano di inventare una reazione; gli epiloghi 2/18, 3/18 e 18/18
spiegano che l'intervista è precedente e che il titolo è una formula editoriale.

## Titolo allineato per la pubblicazione

`Salvo Riina e il silenzio sulla morte di De Gennaro: le sue parole, un anno prima`

La variante dichiara che l'intervista precede la morte (18 settembre 2025 contro
21 novembre 2026) e non promette una reazione che il catalogo non contiene. Il
video consegnato (V3, 36:05) non inventa alcuna reazione. Nessuna azione di
codice.

## Rischio residuo

Il titolo promette un contenuto che il materiale non contiene. La narrazione lo
dice, ma un utente che si ferma al titolo può fraintendere. Se l'operatore vuole
allineare titolo e contenuto, la variante minima è «Figlio di Riina: le sue
parole su De Gennaro e sulla morte del padre» oppure «Salvo Riina e il silenzio
sulla morte di De Gennaro».

## Verifica

`payloadlint -mode=compilation` e `POST /api/script/preflight` passano
(`ok:true`, 22 clip). La verifica del testo generato resta da fare sul job
renderizzato.
