# SG-02 — Verificare audio e video per ogni utilizzo della clip

**Stato:** IMPLEMENTATO E DEPLOYATO · revisione `2a4f0f758`; canarino funzionale ancora aperto

**Priorità:** P0

**Area:** Catalogo e FrameGate

**Dipendenze per la chiusura:** nessuna

[Indice della serie](00-INDEX.md) · Sessione, righe 42480 e 43316 · verifica statica del raccoglitore

## Problema e riproduzione

Villa ha richiesto 4.400 ms su 4.000 ms di audio e, in un altro tentativo, la finestra 42–9.542 ms su 9.500 ms. Il controllo del video da solo lascia scoperta la traccia audio. In più, CollectClipRequirements conserva per asset soltanto la finestra più lunga. Su una fonte di 14 s, i tagli 0–12 s e 11–15 s dimostrano il difetto. Il primo è il più lungo, il secondo è quello impossibile.

I tre file v15 contengono complessivamente 300 posizionamenti. Il file locale di misure copre 286 riferimenti, con 5 assenti per Villa, 7 per Argint e 2 per Subway. Questo dato riguarda la copia locale. Verificare sempre la disponibilità nel catalogo attuale.

## Dove intervenire

- [`clip_requirements.go`](../../../internal/kernel/script/clip_requirements.go)
- [`handler_preflight_framegate.go`](../../../internal/capabilities/script/handler_preflight_framegate.go)
- [`handler_preflight_stock.go`](../../../internal/capabilities/script/handler_preflight_stock.go)
- [`audio_prepare.go`](../../../internal/capabilities/scripts/clips/audio_prepare.go)
- [`resolved_scene.go`](../../../internal/capabilities/scripts/timeline/resolved_scene.go)

Vedere anche [quantizzazione e frame in coda](../postmortem-sessione-20261215/06-finaljob-frame-mancanti-coda-quantizzazione.md).

## Soluzione passo per passo

1. Separare la lettura dei dati per asset dalla lista ordinata degli utilizzi. Conservare per ciascuno episodio, scena, posizione, estremi, modalità audio e lingue. Includere intro e outro protette con il loro playback, post_segments e assegnazioni.

2. Recuperare una volta per asset e versione le misure video e audio, i timecode iniziali, FPS razionale, frame e SHA. Usare il catalogo PostgreSQL esistente. Se una misura obbligatoria manca, richiedere la misurazione tramite i servizi esistenti e dichiarare la verifica incompleta.

3. Tradurre gli estremi nella base temporale delle rispettive tracce. Controllare l’intervallo semiaperto di ogni taglio con le stesse conversioni di FrameGate e del compilatore audio. Per audio originale pretendere copertura su entrambe le tracce. Per silenzio esplicito verificare il solo video.

4. Conservare la deduplicazione delle letture, mai quella degli utilizzi. Propagare a Gate1 e Gate2 le posizioni reali, incluse quelle ripetute. Rifiutare cambi di SHA fra le due fasi.

5. Indicare la traccia limitante, il massimo utilizzabile e lo scarto in frame o campioni. Proporre il taglio corretto al generatore, lasciando invariati i tagli bloccati dall’utente.

## Prove da aggiungere

- Provare i due casi Villa, due intervalli di uguale durata con offset diversi e l’esempio 0–12 più 11–15 in entrambi gli ordini.
- Coprire 24 e 30000/1001 fps, tracce con inizio diverso, silenzio intenzionale, audio obbligatorio assente e misura mancante.
- Verificare una sola lettura del certificato per asset e un verdetto per ogni posizione.

Comandi di verifica dalla radice di PipelineGen dopo la modifica

```bash
go test ./internal/kernel/script ./internal/capabilities/script ./internal/capabilities/scripts/{clips,framegate,timeline} -count=1
```

## Stato dell’implementazione

Il raccoglitore mantiene ora tutte le finestre dichiarate per ogni asset. La validazione catalogo, il frame gate e il controllo tracce usano ciascun intervallo e riportano la scena. Il test HTTP verifica due usi della stessa clip con finestre diverse.

## Criteri di chiusura

- [x] Il preflight conserva e controlla entrambe le finestre.
- [x] Gli errori nominano la scena interessata.
- [ ] Il controllo include le misure audio fisiche oltre ai certificati video.
- [ ] Il payload Villa aggiornato viene verificato sul servizio rilasciato.
