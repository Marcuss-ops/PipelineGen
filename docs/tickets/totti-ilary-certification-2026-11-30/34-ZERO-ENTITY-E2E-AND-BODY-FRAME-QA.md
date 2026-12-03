# Certificazione E2E a 0 entità (`entities: []`) e QA visiva dei frame corpo + intro mancanti

**Data:** 2026-12-02
**Priorità:** P1 — criteri di accettazione ancora non verificati end-to-end
**Stato:** IN CORSO — PL R7 e DE R8 sono conformi e pubblicati; restano il job E2E a 0 entità e la QA dei frame corpo delle altre lingue

## Evidenza

1. **Caso 0 entità (`entities: []`)**: il fix su BrainRust (`0d79f54`, `Always serialize semantic entity projection`) e il rebuild di `refactored/bin/semantic-engine` sono stati testati solo a livello unitario; **non è stato ancora eseguito alcun job end-to-end completo** (generazione → overlay → render remoto Master 51 → pubblicazione Drive) con `entities: []` / 0 entità.
2. **Verifica visiva parziale sui master prodotti**:
   - Per `EN`, `ES` (R1), `IT`, `FR`, `DE` (R1) è stato ispezionato **solo il frame `t=3s` dell'intro** (`/var/tmp/totti-*-intro*.jpg`), confermando sottotitoli bruciati nitidi in `Montserrat` (con nota editoriale: Argos traduce letteralmente *"Per la curva."* in *"For the curve."* / *"Para la curva."* / *"Pour la courbe."* / *"Für die Kurve."*).
   - **Nessun frame delle scene 1–5** (corpo del video) è stato estratto o controllato per verificare leggibilità e assenza di artefatti su `image_chain`, `mixed_chain`, `phrase_chain`, `short_phrase`, mappe e immagini contestuali sui master multilang (incluso `ES r2` ripulito).
   - Frame intro a `t=3s` di PL (polacco), RU (cirillico) e TR (diacritici) verificati: sottotitoli leggibili.
   - ID R6 (`job_1796210282121182876_503ee55c`) è `SUCCEEDED` con policy `strict`, 5 scene a 408/407/575/533/497 parole, 76 overlay e mappa Roma; Drive pubblicato: [video ID R6](https://drive.google.com/file/d/17_fj91-YFwNsNHB9sWVkNJ73nMOpNG2j/view?usp=drivesdk). SHA-256 `e31609c76e6c84e6f16458b06c2d6c177cef1142d96a349b99fa549f36771a42`.
   - Contact sheet ID R6 (`/var/tmp/id-r6-qa/contact-sheet.jpg`) controllato: intro t=3s con sottotitolo leggibile; un frame del corpo per ciascuna scena 1–5 non mostra difetti evidenti. QA body visiva delle altre lingue ancora da completare.
   - Primo tentativo ID R6 (`job_1796209997092807501_f1b69534`) era fallito per pressione VRAM; Chronon3d inattivo occupava 10,6 GiB. Restart ha sbloccato la generazione. Il fix lifecycle è ancora da verificare nel test Vulkan dedicato.
   - La build non ha ancora eseguito un job E2E dedicato a zero entità; frame corpo scene 1–5 ancora da campionare.

## Attività richieste

- Eseguire **1 run E2E dedicato a 0 entità** (sequenziale, 1 job alla volta) verificando `SUCCEEDED`, gate strict, render remoto e pubblicazione su Drive.
- Campionare un contact sheet / set di frame (intro `t=3s` + almeno 1 frame per scena 1–5 su chain, mappe, `short_phrase`, immagini) sui master finali delle lingue certificate, in particolare:
  - `EN R20`, `ES R2`, `IT R1`, `FR R1`, `DE` (pulito 400–700 parole);
  - `pt-BR`, `pl`, `ru` (verifica cirillico su sottotitoli e overlay), `tr` (caratteri `ş/ğ/ı/İ`), `id` dopo i fix dei ticket 30–32.
- Valutare se correggere la traduzione letterale *"Per la curva"* sull'intro `yt_J7GpwFrGsiU_0_13_v1` (opzionale/editoriale).

## Criteri di accettazione

- Job E2E a 0 entità chiuso `SUCCEEDED` e archiviato con evidenza.
- Evidenza visiva (intro + campione corpo scene 1–5) confermata per le lingue consegnate.

### Stato al 2026-12-02 11:27 UTC

- ID R6 chiusa e archiviata con contatto visivo locale e file Drive sopra.
- DE R4 (`job_1796211038012588171_95f7ff76`) è partito in strict con target 700 e min/max 400–700 per ogni scena; TTS rileva `501/530/395/438/491`, una scena è sotto 400, e il renderer ha risolto uno dei pin `Roma` in Texas. Run da escludere dalla certificazione.
- Esito DE R4: job `SUCCEEDED` lato render remoto ma non conforme a parole/mappe; video Drive ancora `pending`, quindi nessun frame QA DE R4 accettato.
- DE R5 (`job_1796211751127335930_c84fbb0b`) ha superato il budget parole ma è fallito al gate audio `max_gap` prima della fase mappe.
- DE R6 (`job_1796212045820788517_12625b0e`) è `SUCCEEDED`, strict e pubblicato su Drive; 2.642 parole, TTS `513/443/584/484/562`, intro `de` localizzata.
- DE R6 non è certificabile per il falso pin `Dauer`; il fix `Roma`→`Rom` ha funzionato e i pin `Rom`/`Curva Sud` sono italiani. Video Drive `1TZxON9UgWkZYIhMqTL2ngVSjDXTL1mcp`.
- Restano: eliminare i falsi pin `Derby` (PL) e `Dauer` (DE), eseguire un job E2E strict con `entities: []`, e completare la QA dei frame intro/corpo per i master finali. ID R6 ha già intro e scene 1–5 controllati.

### Stato al 2026-12-02 11:59 UTC

- **Falsi pin chiusi:** BrainRust `bfabb9e` (esclusione `derby`/`dauer`), `78be68d` (esclusione `sportarena`), build/deploy `13a26f91b`. Nessuno di questi termini compare più nelle mappe.
- **PL R7** (`job_1796213118825707318_4c99b86c`) e **DE R8** (`job_1796214734393528033_5dd1ef99`) sono `SUCCEEDED`, pubblicati su Drive e conformi su parole e mappe. Il blocker che impediva a DE di essere "pulito" non esiste più.
- **Residuo reale del ticket:** (a) un job E2E dedicato con `entities: []`; (b) contact sheet intro + scene 1–5 per i master delle lingue diverse da ID. Entrambi richiedono job live sul runtime, non sono verificabili nel repository. ID R6 resta l'unica lingua con QA completa già archiviata.
