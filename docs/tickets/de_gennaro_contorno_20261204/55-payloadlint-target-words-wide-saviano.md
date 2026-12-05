# Payloadlint `TARGET_WORDS_WIDE` sul payload Saviano

**Status:** ACCEPTED — warning noto, nessuna azione per questa consegna
**Priority:** P3 (advisory)
**Area:** Payload / payloadlint / target parole
**Observed:** 2026-12-04
**Payload:** `ops/jobs/de_gennaro_contorno_20261204/saviano-reazione-20261204/saviano-reagisce-contorno-de-gennaro-20261204.generate.json`

## Warning

```text
TARGET_WORDS_WIDE: target_words=3100 is more than twice the 1310 supplied
segment words
```

## Numeri

- 16 micro-descrizioni × 25 parole = **400**
- 18 parti epilogo × 150 parole = **2.700**
- target aggregato = **3.100**
- `source_text` (brief) = **1.310** parole
- testo effettivamente generato: epilogo **1.697** + micro-descrizioni **468**
  = **2.165** parole

Il target è circa 2,4× il brief; anche il testo generato resta circa 1,65× il
brief. Il warning è quindi corretto e noto.

## Perché è stato accettato

- Il `source_text` è un brief, non il corpus completo: le clip e le
  trascrizioni portano l'evidenza, il brief fissa i vincoli.
- Il target serve a spingere la copertura dell'epilogo; la durata finale
  (36:02) resta dentro 35–50 minuti.
- Il payload è già stato consegnato con questo warning; non è un errore di
  validazione e non blocca il job.

## Rischio

Il modello può riempire il target con ripetizioni o metadiscorso: il ticket 53
(«La narrazione deve…», «È fondamentale…») è un sintomo di questo. Se si alza
il target o si accorcia il `source_text`, il rischio aumenta.

## Azione

- Mantenere il warning documentato nel README come accettato.
- Se si prepara una v3, ridurre il target aggregato o usare un modello più
  grande, poi rieseguire `payloadlint`.
- Non trasformare `TARGET_WORDS_WIDE` in errore `-strict` finché non si misura
  la distribuzione reale del corpus: oggi è un segnale, non un fallimento.

## Aggiornamento — 2026-12-05 (payload rigenerato)

Dopo la riscrittura dei brief (ticket 53) `payloadlint -mode=compilation`
riporta:

```text
TARGET_WORDS_WIDE: target_words=3100 is more than twice the 1404 supplied segment words
```

Il rapporto scende da 2,4× a 2,2×: i 18 `source_text` dell'epilogo sono ora
fatti dichiarativi (media 39,8 parole) invece di istruzioni. Il warning resta
corretto e accettato: il target 150 per parte è una spinta editoriale, il
minimo 80 è il vincolo. Con il background di piano nel prompt (ticket 51) e
l'espansione soft-target, il modello ha materiale per avvicinarsi al target
senza riempire con metadiscorso. Nessuna azione: non trasformare il warning in
errore `-strict`.
