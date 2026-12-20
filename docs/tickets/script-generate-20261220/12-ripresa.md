# SG-12 — Riprendere dagli artefatti validi e distinguere le revisioni

**Stato:** APERTO

**Priorità:** P1

**Area:** Checkpoint e idempotenza

**Dipendenze per la chiusura:** [SG-11](11-errori-terminali.md)

[Indice della serie](00-INDEX.md) · Sessione, righe 42127–43292 e 49035–50098

## Problema e riproduzione

Per correggere una finestra di Villa si sono create più revisioni e cartelle. Una nuova revisione del payload è diversa dalla ripresa dello stesso job. PipelineGen dispone già di checkpoint e di un manifesto di submit. Misurare quali artefatti siano stati davvero riutilizzati, senza dedurre dal contatore del voiceover che ogni traccia sia stata sintetizzata di nuovo.

## Dove intervenire

- [`artifact_checkpoint.go`](../../../internal/capabilities/scripts/artifact_checkpoint.go)
- [`artifact_checkpoint_resume.go`](../../../internal/capabilities/scripts/artifact_checkpoint_resume.go)
- [`runner_scene_text_pret_ts_checkpoint.go`](../../../internal/capabilities/scripts/runner_scene_text_pret_ts_checkpoint.go)
- [`localized_render_variant.go`](../../../internal/capabilities/scripts/localized_render_variant.go)
- [`submit-and-poll.sh`](../../../scripts/submit-and-poll.sh)
- [`final-job-artifact-first-recovery.md`](../../../docs/operations/final-job-artifact-first-recovery.md)

Estende la [protezione dalle riesecuzioni](../risoluzione-20261216/08-P1-riesecuzioni-duplicate-guardrail.md).

## Soluzione passo per passo

1. Definire l’identità dell’episodio indipendentemente dal tentativo. Conservare revisione, hash del payload, chiave di idempotenza, job precedente e motivo della modifica. Non cambiare il nome del progetto per aggirare le protezioni sulla ripetizione.

2. Per payload identico recuperare job e manifesto esistenti e riprendere il polling. In caso di risposta persa dopo il submit riconciliare la chiave prima di inviare una seconda richiesta. Un annullamento esplicito resta terminale.

3. Per una revisione diversa confrontare gli input di ogni artefatto con le impronte già previste dal sistema. Includere testo, lingua, voce, velocità e modello per il TTS. Per i video includere byte sorgente, posizione, estremi, didascalie, effetti e profilo di render.

4. Riutilizzare soltanto artefatti compatibili e verificati, rispettando l’ambito del progetto. Verificare presenza e integrità dei byte nello storage. Se il riuso tra revisioni non è supportato, introdurre il collegamento esplicito al predecessore verificato, senza mutare la richiesta originale.

5. Propagare l’invalidazione ai discendenti. Un trim dell’intro modifica la sua resa e i tempi successivi, quindi timeline, overlay temporizzati, mix e master. Una correzione al testo invalida la voce di quella scena e le dipendenze relative.

6. Registrare per ogni artefatto il motivo del riuso o del ricalcolo. Separare la ripubblicazione di un MP4 valido dal rifacimento del master.

## Prove da aggiungere

- Correggere il solo trim su un episodio con 43 tracce vocali valide. Con cache abilitata aspettarsi zero nuove sintesi se tutti gli input vocali sono invariati.
- Cambiare il testo di una scena e poi rimuovere un artefatto dalla cache. Ricalcolare solo quanto necessario in ciascun caso.
- Simulare arresti dopo submit, dopo upload e prima della registrazione locale. Verificare una sola consegna logica.

Comandi di verifica dalla radice di PipelineGen dopo la modifica

```bash
go test ./internal/capabilities/scripts -run 'Checkpoint|Resume|Fingerprint|Artifact' -count=1
bash scripts/tests/submit-and-poll_test.sh
```

## Criteri di chiusura

- [ ] Le revisioni sono tracciabili e una ripresa non crea duplicati.
- [ ] I contatori di cache provano il riuso e le invalidazioni attese.
- [ ] Nessun artefatto scaduto, mancante o incompatibile entra nel master.
