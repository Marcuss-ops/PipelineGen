# BrainRust: test canonici e binding delle etichette percentuali

**Priorità:** P1  
**Stato:** FIX MIRATI E BINARI DEPLOYATI — suite completa bloccata dal ticket 15
**Repository:** `../BrainRust`

## Problemi riprodotti

La suite del 14/12 ha trovato due problemi distinti prima del rebuild dei binari:

1. Due fixture di `canonical_render_segments` richiedevano il profilo H.264
   High 4.0 ma usavano x264 `ultrafast`, che con FFmpeg 7 produceva
   Constrained Baseline. Il validatore applicativo rifiutava correttamente il
   bitstream.
2. `percentage_labels_keep_the_attached_population_or_group` falliva quando
   Visualner non emetteva un'entità per “gruppo di controllo”. La logica
   ricadeva sull'entità precedente (“problema”), benché la frase della
   popolazione fosse presente nel testo.
3. I test UD multilingui fallivano per il russo e l'indonesiano. In russo
   Visualner classificava il sostantivo-predicato “Рост” come `PERSON`; in
   indonesiano `Berat` era un aggettivo `amod` del soggetto. Il resolver non
   attribuiva la misura a `Марко Росси` / `Marco Rossi`.

## Correzione

- Le fixture canoniche usano `superfast`, lasciando invariati i requisiti
  High 4.0, risoluzione, frame rate e contenuto. Le fixture di input possono
  restare `ultrafast` perché non sono sottoposte al contratto di output.
- Il diagnostico di violazione canonica include i campi ffprobe effettivi.
- Per le etichette percentuali, se manca l'entità viene accettata soltanto una
  frase preposizionale breve (2–5 parole), copiata dalla sorgente e contenuta
  interamente nel limite della claim. Predicati e testo arbitrario non vengono
  usati come etichette.
- Nel sottoalbero UD del predicato, il token radice non viene considerato
  proprietario di sé stesso: i candidati soggetto sono le entità collegate
  sottostanti. La risoluzione resta fail-closed quando più proprietari
  grammaticali sono possibili.
- Per un predicato-aggettivo `amod`, il resolver può seguire il suo head UD
  soltanto se quello coincide con un'entità di tipo ammesso dall'ontologia.

## Criteri di accettazione

- [x] Le fixture di render generano un output che rispetta il profilo canonico.
- [x] Il test del gruppo di controllo passa anche quando non è rilevato come
  entità.
- [x] Le forme nominali/aggettivali russe e indonesiane legano la misura al
  soggetto UD senza accettare il falso entity span del predicato.
- [ ] La suite completa `pipelinegen-muscles` + `semantic-engine` passa con i
  modelli indicati da `VISUALNER_MODEL_DIR`; al momento si ferma sul ticket 15,
  che non coinvolge i file modificati in questa correzione.
- [x] Il build locale installa binari BrainRust con SHA e commit registrati nel
  manifest PipelineGen.
- [x] Manifest e checkout BrainRust live corrispondono al commit
  `3884343f8fdf506784536bdcc5230935f7cd75ee`; `make verify-rust-binary` passa.

Comando di test completo:

```bash
VISUALNER_MODEL_DIR="$PWD/.tmp/udpipe-models" \
  cargo test --locked -p pipelinegen-muscles -p semantic-engine
```

I test mirati `canonical_render_segments` (4/4), `entity_attributes_52` UD
(15/15), `language_certification_52` (8/8) e `charts_numeric` (18/18) sono
passati. I test di `pipelinegen-muscles` sono passati: 178 unitari, 4 render,
4 preflight e 8 audio plan (1 ignored). `cargo fmt --all -- --check` è verde.
La suite completa ha superato `pipelinegen-muscles` (178 unitari, 4 render,
4 preflight, 8 audio plan con 1 ignored) e le suite semantic precedenti al
ticket 15; il comando si interrompe su `mvp_semantic_contract`.

Build release del 2026-12-14 da BrainRust
`3884343f8fdf506784536bdcc5230935f7cd75ee`: `semantic-engine` SHA-256
`edc495e46e930b8ef79f17c8e698eea40480d4000e73c267b51a28d105dac99b`;
`pipelinegen-muscles` SHA-256
`95a3c30b8604f59e65e8606ac44c9c1003858a894920c9be7e34f098b624e14e`.
`make verify-rust-binary` conferma manifest e binari freschi.

## Limite operativo

Il manifest e il checkout live sono ora allineati e i due binari distribuiti
hanno gli SHA elencati sopra. La suite completa resta rossa esclusivamente sul
contratto della fixture italiana dettagliato nel ticket 15; non è dichiarata
verde. Il deploy prova la versione live, non un risparmio prestazionale: manca
ancora il benchmark controllato prima/dopo.
