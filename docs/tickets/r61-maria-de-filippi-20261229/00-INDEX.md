# R61 — Maria De Filippi (`run_76b998ae-b865-52a8-972d-d62f7b6a65db`) · Audit strutturale e piano ticket

**Ambito:** repository attivi in questo workspace:
- `PipelineGen` = `refactored/` (HEAD `8d79fa459` + working tree locale)
- `BrainRust` (HEAD `955ecfb`)
- `RenderingGen` (HEAD `ef57044`)
- `ChrononPlugin` / `ChrononTemplate` / `Chronon3d` (HEAD `2e597ce8f6`)

**Evidenza runtime analizzata:**
- Job API: R61 (`SUCCEEDED 100%`; run ID riportato qui sotto)
- Run / Plan ID: `run_76b998ae-b865-52a8-972d-d62f7b6a65db` (`plan_sha256`: `6760aad4322fc7e01182e9fe2a9d413454451bc4d0e9ab3090a464aa747e1668`)
- Overlay status locale: `/var/tmp/pipelinegen/pipelinegen-overlay-status/run_76b998ae-b865-52a8-972d-d62f7b6a65db.json`
- Riepilogo piano: `entity_image: 5`, `image: 9`, `map: 4`, `mixed_chain: 6`, `phrase_chain: 1`, `text_phrase: 15` (`image_items: 17`)
- **Nota critica:** R61 ha **superato** `editorial_gate.v1` in modalità `strict` ed è stato marcato `SUCCEEDED 100%`, pur producendo un video qualitativamente non pubblicabile (~4/10). Questo dimostra che il gate attuale non presidia i difetti semantici, geografici, di watermark, di contrasto, di layout e di composizione emersi nella revisione.

---

## Elenco ticket

| Ticket | Priorità | Area | Difetti R61 coperti | Repository principali |
|---|---|---|---|---|
| [P0-01](P0-01-prompt-leak-and-editorial-separation.md) | **P0** | Script, prompt leak, meta-narrazione, date incomplete, entità generiche | `[01:26]`, `[03:02]`, `[04:48]`, `[05:38]`, `[06:19]`, `[06:36]` (`società`), meta-narrazione 10:32, «28 agosto» senza anno | `refactored/` |
| [P0-02](P0-02-geocoding-disambiguation-and-roma-italy-map.md) | **P0** | Geocoding, disambiguazione geografica, mappe `country_feature` e lingua etichette | `[03:10]` Pavia nelle Filippine, `[08:22]` Roma → intera Italia, `[01:30]` etichette miste IT/EN | `refactored/`, `ChrononPlugin/` |
| [P0-03](P0-03-asset-watermark-quality-and-semantic-gate.md) | **P0** | Watermark commerciali, qualità asset, immagini fuori contesto e `gap_repair` | `[00:08]` Alamy su Costanzo, `[00:44]` copertina SPY, `[01:24]` ritaglio minuscolo, `[08:48]` grafico ascolti illeggibile (è `gap-repair:01`!), `[10:24]` foto uomo non contestualizzata | `refactored/` |
| [P0-04](P0-04-pre-render-and-post-render-qa-gates.md) | **P0** | Quality gate pre-render, layout validator e QA post-render | Perché R61 ha passato `editorial_gate.v1` strict nonostante tutti i P0 sopra; checklist automatica completa §5 | `refactored/`, `RenderingGen/` |
| [P0-05](P0-05-map-retirement-and-evidence-fail-closed.md) | **P0** | Mappe rimosse che ricompaiono, consenso esplicito, tombstone e soglia di evidenza | R61 ha 4 mappe sigillate; il payload R61 abilita le mappe; l'utente segnala 2 mappe legacy rimosse ancora visibili; con prove insufficienti deve esserci zero grafica | `refactored/`, `BrainRust/`, `ChrononPlugin/`, `Chronon3d/` |
| [P0-06](P0-06-semantic-person-identities-to-catalog-bindings.md) | **P0** | Identità PERSON riconosciute dal piano ma perse dal binding catalogo | R73 ha Maria/Costanzo nel semantic plan ma zero annotazioni PERSON e `entity_image_items=0`; gate fermato a 0 SHA | `refactored/` |
| [P1-01](P1-01-asset-dedup-logo-alpha-and-face-crop.md) | **P1** | Deduplicazione foto, ritagli volti, alpha loghi | `[00:10]`, `[01:38]`, `[08:16]` ritratto Maria ×3; `[03:20]`, `[06:30]` volto Costanzo tagliato; `[07:10]` logo *Amici* con rettangolo bianco | `refactored/`, `BrainRust/`, `RenderingGen/` |
| [P1-02](P1-02-destructive-and-misaligned-motion-presets.md) | **P1** | Preset distruttivi/fuori bordo, targhetta vuota, highlighter disallineato | `[03:04]` X nera sul volto (`brush_cross_out`), `[04:44]` ellisse fuori foto (`brush_circle_focus`), `[09:14]` targhetta vuota (`image_parallax_frame`), `[00:14]` (`doc_08`), `[10:08]` (`doc_07`) | `ChrononTemplate/`, `refactored/`, `RenderingGen/` |
| [P1-03](P1-03-typography-contrast-and-art-direction-coherence.md) | **P1** | Contrasto WCAG, lane `short_phrase` vs `long_phrase`, palette unica, blocchi di testo | `[02:22]` e `[07:48]` bianco su bianco (`short_phrase_web_highlight_*`), `[02:42]`/`[04:32]`/`[07:32]` blocchi da 5 righe, `[04:12]` frase minuscola, palette incoerente | `BrainRust/`, `ChrononTemplate/`, `refactored/` |
| [P1-04](P1-04-timeline-sync-date-labels-and-overlapping-items.md) | **P1** | Sync temporale, date senza etichetta, collisioni `entity_image`/`text_phrase`, blur sotto date | `[08:15]` Costanzo+Maria stesso ms (`494953`), `[07:48]` image+phrase sovrapposti, `[05:46]` `1989` su testo sfocato, `[08:02]`/`[09:48]` date nude, `[07:10]` *Amici* in ritardo ~2 min, `[05:45]`/`[08:18]` `1995` sfasato | `BrainRust/`, `refactored/` |
| [P1-05](P1-05-audio-verbatim-pronunciation-and-sync-qa.md) | **P1** | Trascrizione TTS, pronuncia, pause, livello e sync audio/immagine | Possibili «al 1000 1995», pausa dopo «non inventare», «attività visite televisive»; audio non ascoltato e da verificare | `refactored/`, `RenderingGen/` |
| [P1-06](P1-06-entity-image-variety-and-scene-coverage.md) | **P1** | Varietà immagini persona, riuso per scena, copertura minima e verifica identità | R79 riusa `entity-image-1216` in 5 scene per Maria; il gate verifica soltanto 2 SHA distinti globali | `refactored/` |

---

## Nota sugli audio/pronuncia (da verificare separatamente)

I tre inciampi segnalati nella trascrizione/audio (`«al 1000 1995»`, pausa `«non inventare. una sequenza»`, `«attività visite televisive»`) non sono visibili dal solo campionamento visivo dei frame e vanno verificati direttamente sul file TTS/allineamento word-level. Il ticket [P0-01](P0-01-prompt-leak-and-editorial-separation.md) elimina comunque alla radice le frasi meta-editoriali e le date incomplete che alimentavano quei segmenti.

---

## Ordine di esecuzione consigliato

1. **P0-05**: ritirare persistentemente le due mappe legacy e rendere la mappa opt-in esplicita; poi **P0-01** (separazione brief/narrazione + blocco meta-narrazione + blocco `società` ORG) e **P0-02** (stop `country_feature = "Italy"` su pin città + coerenza geografica + etichette in lingua).
2. **P0-03 + P0-06** (blocco stock/watermark anche sul replay catalogo, raccordo PERSON→catalogo, ritiro `entity-image-3511` e gate qualità/risoluzione/pertinenza anche su `gap_repair`).
3. **P1-04** (fix bug strutturale in `coalesce.rs` che sovrappone due `entity_image` allo stesso ms + etichette evento su date + sync strict) e **P1-02** (rimozione `brush_cross_out` dal pool auto + clamp ellissi + no caption box vuota + metriche highlight reali).
4. **P1-03** (contrasto WCAG calcolato + blocco `short_phrase_*` su frasi lunghe + palette unica) e **P1-01** (dedup/cooldown foto + crop face-aware + controllo alpha loghi).
5. **P0-04** (estensione gate pre-render + validator geometria in `RenderingGen` + campionamento post-render) come chiusura strutturale, prima di rieseguire il canary.

## Regole di chiusura

- Ogni modifica richiede un test automatizzato che **fallisce prima** e **passa dopo**.
- Nessun `--no-verify`, nessuna disabilitazione dei gate `strict`, nessuna soglia abbassata per far passare il canary.
- Un ticket è `CHIUSO` solo con: commit nel repo corretto + servizio/binario aggiornato + run di verifica senza il difetto.
