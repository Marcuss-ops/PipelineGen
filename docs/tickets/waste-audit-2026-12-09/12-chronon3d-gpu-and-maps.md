# 12 — Chronon3d: lavoro GPU e composizioni mappa CPU

**Priorità:** P1 (quando le mappe sono usate; P2 per il render grafico generale)
**Stato:** APERTO — richiede un profilo del render graph
**Repository:** Chronon3d, ChrononPlugin, PipelineGen (consumer)
**Riferimenti:** ticket
`pipeline-speed-optimization-2026-12-02/06-DYNAMIC-MAP-CPU-RENDER-AND-JOBID-CACHE-BUST.md`

## 1. Candidati GPU (da verificare, non cinque bug accertati)

| # | Candidato | Verifica |
|---|---|---|
| 1 | Foreground e background sfocato decodificano due volte la stessa sorgente | contatore decoder per frame |
| 2 | Blur a risoluzione piena | tempo GPU del nodo blur, qualità percepita |
| 3 | Grid + scanlines + blending in shader separati | numero di pass e banda |
| 4 | Texture/superfici allocate per frame | allocazioni GPU per frame |
| 5 | Frame compositato torna in RAM prima dell'encoder | copie GPU→CPU per frame |

Regola: non aggiungere un secondo renderer "fast". Migliorare il render graph
esistente, riducendo nodi e trasferimenti per i casi equivalenti.

## 2. Candidati mappa (misure storiche, non benchmark controllato)

| Composizione | Tempo storico |
|---|---:|
| Territory flood fill | 78,2 s |
| Territory glow reveal | 45,0 s |
| Territory tactical fill | 40,9 s |
| Radar location reveal | 26,2 s |
| Area glow pulse | 21,6 s |

Le durate e le caratteristiche sono diverse: non sono confrontabili fra loro.
Seed stabile e normalizzazione delle etichette invisibili sono già affrontati.

## 3. Soluzione completa

### Fase A — Profilo

Per ogni composizione:

1. eseguire 3 render della stessa scena con lo stesso payload;
2. raccogliere: tempo totale, tempo per nodo, pass GPU, allocazioni, copie
   GPU→CPU;
3. salvare il profilo come artifact (non nel repository, se grande).

Senza questo profilo, qualsiasi ottimizzazione è una scommessa.

### Fase B — Decoder condiviso

Se foreground e background usano lo stesso timestamp:

- decodificare una volta;
- passare la stessa texture ai due rami;
- sincronizzare la durata della texture con il frame corrente.

Test: due rami, un solo decode; output identico a prima (confronto frame).

### Fase C — Blur a risoluzione ridotta

- downsample del solo ramo background;
- blur;
- upsample e composita;
- il soggetto e i sottotitoli restano a risoluzione piena.

Test: SSIM/PSNR sul frame finale sopra una soglia concordata; nessuna
regressione visibile sui sottotitoli.

### Fase D — Shader fusion

Solo quando l'ordine degli effetti permette un risultato equivalente:

- grid + scanlines + blending in un solo pass;
- test golden su 10 frame rappresentativi;
- se il risultato non è identico, non fondere.

### Fase E — Fondale cartografico statico

- generare il fondale una volta per scena;
- riusarlo per le scene che condividono stile e area;
- pin, glow e movimento camera restano compositati dal motore esistente;
- se la mappa è statica dopo l'animazione iniziale, riusare il frame finale.

Non accorciare arbitrariamente le mappe richieste dall'utente.

### Fase F — ChrononPlugin

Verificare se le composizioni pesanti possono migrare sul percorso GPU
condiviso. Non duplicare il motore: estendere il render graph.

## 4. Test di accettazione

| Test | Risultato richiesto |
|---|---|
| Render di una mappa | tempo p50/p95 misurato prima/dopo |
| Due rami stesso timestamp | un decode |
| Blur ridotto | qualità sopra soglia |
| Shader fusion | frame golden identici o migliori |
| Fondale statico | 1 generazione per N scene |
| Nessun nuovo renderer | un solo motore |

## 5. Comandi di verifica

```bash
# Chronon3d: suite e benchmark del render graph
cd Chronon3d
go test ./... -count=1
go test ./... -run '^$' -bench . -benchmem

# PipelineGen: render della stessa scena con payload identico
cd refactored
scripts/submit-and-poll.sh <payload-mappa>.json <project> <key> 1800
```

Confrontare i frame con `ffmpeg -i before.mp4 -i after.mp4 -lavfi ssim -f null -`.

## 6. Rischi e rollback

- **Rischio:** ottimizzazione visivamente percepibile. Mitigazione: test
  golden e soglia di qualità.
- **Rischio:** due percorsi GPU/CPU divergono. Mitigazione: un solo motore e
  test di parità.
- **Rollback:** le ottimizzazioni sono nodi del grafo; disattivare il nodo
  ottimizzato e tornare al percorso precedente.

## 7. Dipendenze

- Profilo del render graph.
- Host GPU disponibile per il benchmark.
- Ticket 07 per il profilo video condiviso.
