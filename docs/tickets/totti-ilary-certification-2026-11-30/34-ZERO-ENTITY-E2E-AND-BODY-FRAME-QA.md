# Certificazione E2E a 0 entità (`entities: []`) e QA visiva dei frame corpo + intro mancanti

**Data:** 2026-12-02
**Priorità:** P1 — criteri di accettazione ancora non verificati end-to-end
**Stato:** APERTO

## Evidenza

1. **Caso 0 entità (`entities: []`)**: il fix su BrainRust (`0d79f54`, `Always serialize semantic entity projection`) e il rebuild di `refactored/bin/semantic-engine` sono stati testati solo a livello unitario; **non è stato ancora eseguito alcun job end-to-end completo** (generazione → overlay → render remoto Master 51 → pubblicazione Drive) con `entities: []` / 0 entità.
2. **Verifica visiva parziale sui master prodotti**:
   - Per `EN`, `ES` (R1), `IT`, `FR`, `DE` (R1) è stato ispezionato **solo il frame `t=3s` dell'intro** (`/var/tmp/totti-*-intro*.jpg`), confermando sottotitoli bruciati nitidi in `Montserrat` (con nota editoriale: Argos traduce letteralmente *"Per la curva."* in *"For the curve."* / *"Para la curva."* / *"Pour la courbe."* / *"Für die Kurve."*).
   - **Nessun frame delle scene 1–5** (corpo del video) è stato estratto o controllato per verificare leggibilità e assenza di artefatti su `image_chain`, `mixed_chain`, `phrase_chain`, `short_phrase`, mappe e immagini contestuali sui master multilang (incluso `ES r2` ripulito).
   - Per `pt-BR`, `pl`, `ru`, `tr`, `id` non esistono ancora frame verificati (e i master attuali hanno `subtitles.enabled = false`, vedi ticket 30).

## Attività richieste

- Eseguire **1 run E2E dedicato a 0 entità** (sequenziale, 1 job alla volta) verificando `SUCCEEDED`, gate strict, render remoto e pubblicazione su Drive.
- Campionare un contact sheet / set di frame (intro `t=3s` + almeno 1 frame per scena 1–5 su chain, mappe, `short_phrase`, immagini) sui master finali delle lingue certificate, in particolare:
  - `EN R20`, `ES R2`, `IT R1`, `FR R1`, `DE` (pulito 400–700 parole);
  - `pt-BR`, `pl`, `ru` (verifica cirillico su sottotitoli e overlay), `tr` (caratteri `ş/ğ/ı/İ`), `id` dopo i fix dei ticket 30–32.
- Valutare se correggere la traduzione letterale *"Per la curva"* sull'intro `yt_J7GpwFrGsiU_0_13_v1` (opzionale/editoriale).

## Criteri di accettazione

- Job E2E a 0 entità chiuso `SUCCEEDED` e archiviato con evidenza.
- Evidenza visiva (intro + campione corpo scene 1–5) confermata per le lingue consegnate.
