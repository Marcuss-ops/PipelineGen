# 05 — Lo stroke del bounded box è troppo vistoso: va a 0

**Data:** 2026-12-10
**Priorità:** P3 (resa estetica)
**Area:** payload `output.source_frame.stroke`;
`RenderingGen/renderinggen/internal/overlay/semantic_frame.go`
**Stato:** RISOLTO nel payload demo (stroke rimosso).

---

## 1. Sintomo

Nel render con `source_frame.stroke = {width_px: 3, color: "#000000"}` il
perimetro nero della clip risulta una linea dura e antiestetica sopra il
bordo color crema; l'utente lo descrive come “una stroke intorno alla clip
brutta”. La richiesta è: **stroke 0 per la clip**.

## 2. Causa

`stroke` non è il bordo del card: è un contorno separato, disegnato **sopra**
la clip lungo il perimetro (con gli angoli arrotondati), in aggiunta al
`border` che invece crea il plate dietro la clip. Con un border crema da 8 px
e uno stroke nero da 3 px il risultato è una doppia linea (crema + nera) che
“scava” il card.

In `semantic_frame.go`:

- `border` → `style.background` (plate dietro la clip, padding = spessore);
- `stroke` → layer `source__stroke` (shape sul perimetro, sopra la clip);
- `shadow` → `style.shadow`.

## 3. Soluzione applicata

Rimuovere del tutto il blocco `stroke` dal payload (non basta `width_px: 0`:
il contratto richiede una larghezza positiva quando il blocco è presente).

```json
"source_frame": {
  "border": { "width_px": 6, "color": "#FFFFFF", "radius_px": 24 },
  "shadow": { "color": "#000000", "opacity": 0.5, "blur_px": 30,
              "offset_x_px": 0, "offset_y_px": 14 },
  "clip_radius_px": 18
}
```

Il `border` continua a dare il bounded box; lo `stroke` sparisce. Verifica
visiva: il perimetro della clip è pulito, senza linea nera. Il colore del
border è poi passato da crema a bianco perché il crema appariva senape (vedi
ticket 06).

## 4. Linee guida per i prossimi payload

- **Solo card colorato**: `border` + `shadow`, nessuno `stroke`.
- **Solo contorno sottile, senza plate**: `stroke` + `clip_radius_px`, nessun
  `border`.
- **Evitare border + stroke scuri**: si sommano e il card sembra bordato due
  volte.
- Lo `stroke` è utile quando il video è chiaro e il bordo del card è dello
  stesso tono; in tutti gli altri casi il border basta.

## 5. Criterio di accettazione

Il payload demo produce un frame in cui il perimetro della clip mostra un
solo bordo (bianco nella versione finale, vedi ticket 06), senza linea nera
sovrapposta; il piano non contiene `source__stroke`.
