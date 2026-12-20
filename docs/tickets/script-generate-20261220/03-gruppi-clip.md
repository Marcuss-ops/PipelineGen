# SG-03 — Compilare gruppi di clip con audio e finestre indipendenti

**Stato:** PARZIALE · proiezione post-segmento e audio idempotente verificati localmente; serve un nuovo canarino

**Priorità:** P0

**Area:** Montaggio e audio

**Dipendenze per la chiusura:** [SG-01](01-durata-sorgente.md), [SG-02](02-finestre-audio-video.md)

[Indice della serie](00-INDEX.md) · Sessione, righe 38372–39339 e 41290–42456

## Problema e riproduzione

Con 119 estratti, alternare una descrizione e un segmento per ogni clip superava il limite osservato di 100 segmenti. Il raggruppamento successivo ha prodotto un errore su clip-group-003, con 12.800 ms richiesti su una clip di 8.000 ms. Riprodurre la trasformazione che perde la finestra individuale confrontando dati in ingresso, scena e intento audio. Il log da solo non identifica il passaggio responsabile.

Il canarino Villa v18 ha confermato le correzioni in `271026340` per ID checkpoint e policy audio, poi ha scoperto che l’audio compile riproiettava la scena post-segmento già presente nel risultato e generava un ID duplicato. `FinalJobAudioInput` ora salta gli ID già proiettati; i test completi dei pacchetti `scripts` e `finaljob` passano localmente. v18 è stato annullato; il prossimo canarino verificherà la consegna finale.

## Dove intervenire

- [`scene_fixed_sections.go`](../../../internal/capabilities/scripts/workunits/scene_fixed_sections.go)
- [`final_job_source.go`](../../../internal/capabilities/scripts/finaljob/final_job_source.go)
- [`resolved_scene.go`](../../../internal/capabilities/scripts/timeline/resolved_scene.go)
- [`audio_prepare.go`](../../../internal/capabilities/scripts/clips/audio_prepare.go)
- [`handler_preflight_editorial.go`](../../../internal/capabilities/script/handler_preflight_editorial.go)

Precedente sul [limite dei segmenti](../sauce-walka-series-20261213/07-segment-cap-blocks-longer-cuts.md).

## Soluzione passo per passo

1. Nella costruzione dell’episodio scegliere 3–6 estratti di apertura e rimuovere dal corpo i tagli già usati, salvo ripetizioni editoriali esplicite. Applicare alla sola intro il requisito attuale di una finestra comune.

2. Ordinare gli altri estratti per fonte e timecode. Creare gruppi di 1–4 elementi compatibili per fonte e contenuto. Collegare ciascun gruppo all’ID di un singolo raccordo narrato tramite media_plan.post_segments. Non usare come durata di ogni clip la somma del gruppo.

3. Verificare prima della generazione che gli ID di raccordo esistano e siano univoci, che le posizioni siano ordinate e che il numero di segmenti narrati rientri nel limite effettivo. Se il materiale è incompatibile riportare quanti gruppi eccedono.

4. In finalJobPostSegmentAudioScene separare la durata fisica da clip.DurationMs, che rappresenta il taglio. Calcolare un intento audio per posizione e l’offset cumulativo con gli stessi tempi del video. Controllare che FinalJobAudioInput e la timeline risolta includano la stessa sequenza una sola volta.

5. Per il formato precedente con più clip e una sola durata, definire la semantica supportata. Rifiutare all’ingresso le richieste ambigue con indicazione del gruppo da convertire.

## Prove da aggiungere

- Un raccordo seguito da 12.800, 8.000 e 4.000 ms deve produrre 24.800 ms di originali, con offset relativi 0, 12.800 e 20.800.
- Provare una fonte ripetuta con due tagli, gruppo da cinque, raccordo inesistente, ultima clip mancante e zero descrizioni.
- Costruire il caso con 119 clip, controllare il numero di raccordi, i limiti e la presenza dell’ultimo estratto prima dell’epilogo.

Comandi di verifica dalla radice di PipelineGen dopo la modifica

```bash
go test ./internal/capabilities/scripts/{finaljob,workunits,timeline,clips} ./internal/capabilities/script -count=1
```

## Stato dell’implementazione

La proiezione audio dei post_segments non copia più il tempo di riproduzione richiesto nel campo che indica la durata fisica del file (`02436e1f3`). Le clip dei post-segmenti entrano ora nel render fan-out prima della barriera di pubblicazione e conservano posizione e finestra (`1409a8baa`). Le suite `scripts` e `finaljob` passano. Il canarino Villa verifica la consegna reale; restano i test di gruppi con durate indipendenti, offset cumulativi e limiti di segmenti.

## Criteri di chiusura

- [ ] Nessun taglio eredita durata o audio di un altro.
- [ ] Tutte le posizioni compaiono in ordine e la somma dei tempi coincide con il montaggio.
- [ ] Il limite di segmenti viene rispettato senza cancellare materiale o aumentarlo globalmente.
