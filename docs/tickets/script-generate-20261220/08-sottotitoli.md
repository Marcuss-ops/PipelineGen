# SG-08 — Verificare trascrizioni, lingue e traduttore prima del render

**Stato:** APERTO

**Priorità:** P1

**Area:** Tracce di testo

**Dipendenze per la chiusura:** [SG-02](02-finestre-audio-video.md)

[Indice della serie](00-INDEX.md) · Sessione, righe 5676–7360, 40424–41266 e 47053–48138

## Problema e riproduzione

Sauce Walka si è fermato al rendering localizzato perché mancava il traduttore Argos per una traccia inglese. Subway presentava file video disponibili con tracce di parlato mancanti. Oggi l’elenco source.clip_ids imposta NeedSpeech, mentre alcuni riferimenti fissi o post_segments lo lasciano falso. Il controllo dei sottotitoli salta gli elementi con NeedSpeech falso. Occorre confrontare questa decisione con la richiesta reale del renderer.

## Dove intervenire

- [`clip_requirements.go`](../../../internal/kernel/script/clip_requirements.go)
- [`handler_preflight.go`](../../../internal/capabilities/script/handler_preflight.go)
- [`runner_fixed_render.go`](../../../internal/capabilities/scripts/runner_fixed_render.go)
- [`localized_render_enqueuer.go`](../../../internal/app/wiring/localizedrender/localized_render_enqueuer.go)
- [`ensure_translated_subtitle.go`](../../../internal/capabilities/assets/texttracks/ensure_translated_subtitle.go)

## Soluzione passo per passo

1. Derivare per posizione il bisogno di testo come fonte del copione, l’uso dell’audio originale e la richiesta di sottotitoli impressi. Sono requisiti distinti. Risolvere lingua sorgente e lingue di destinazione con le stesse impostazioni della scena finale.

2. Per ogni lingua richiesta controllare traccia, stato, contenuto dei cue e intersezione col taglio. Riutilizzare ProbeClipSubtitleWindow. Se la traccia richiesta è già utilizzabile, evitare traduzioni e riconoscimento vocale superflui.

3. In assenza di traccia verificare se occorre importare i cue della fonte allineandoli ai tagli, trascrivere l’audio o tradurre. Controllare il servizio reale e la coppia linguistica necessaria. Verificare il funzionamento con l’identità del servizio in esecuzione.

4. Tenere il preflight in sola lettura. Affidare la preparazione mancante al percorso texttracks già esistente, con deduplicazione per asset, lingua e versione. Ripetere la verifica a preparazione conclusa.

5. Segnalare in modo distinto assenza di parlato, traccia vuota, lingua mancante e servizio non disponibile. Evitare di disabilitare i sottotitoli o di togliere riferimenti dal copione per far passare il controllo.

## Prove da aggiungere

- Provare clip fissa con sottotitoli inglesi e Argos assente, traccia inglese già pronta senza Argos, sola traccia in un’altra lingua e cue tutti fuori finestra.
- Provare immagini di supporto mute con sottotitoli disattivati e intervista che richiede una trascrizione per il copione.
- Verificare due usi dello stesso asset con lingue o intervalli differenti. La preparazione non deve duplicare il lavoro.

Comandi di verifica dalla radice di PipelineGen dopo la modifica

```bash
go test ./internal/kernel/script ./internal/capabilities/script ./internal/capabilities/assets/texttracks ./internal/app/wiring/localizedrender -count=1
```

## Criteri di chiusura

- [ ] Un requisito mancante blocca prima della sintesi con asset, lingua e rimedio.
- [ ] Un caso senza dipendenza di traduzione funziona con Argos spento.
- [ ] La lingua e lo stato dei sottotitoli dell’output coincidono con quelli richiesti.
