# 06 — `overlay_group_sfx` è nel payload, ma nessun longform l'ha ancora dimostrato

**Data:** 2026-12-12
**Priorità:** P1
**Area:** `refactored/` payload
`ops/jobs/belen_stefano_20261211/01-...generate.json`,
`internal/capabilities/scripts/overlayproject/sfx_projection.go`,
`internal/capabilities/scripts/runner_phase_audio.go`,
`docs/tickets/sfx-20261212/05-endpoint-verification-recipe.md`
**Stato:** APERTO — config presente, prova end-to-end mancante

## 1. Cosa è già a posto

- Il payload 01 contiene:

  ```json
  "audio": {
    "overlay_group_sfx": {
      "default":  { "mode": "none" },
      "images":   { "mode": "random", "family": "photo" },
      "entities": { "mode": "random", "family": "photo" },
      "phrases":  { "mode": "random", "family": "transition" }
    }
  }
  ```

- Il catalogo SFX è completo: 344/344 asset indicizzati, 0 path mancanti
  (`sfx-20261212/01`).
- Il fallback famiglia vuota e il cap 300 ms sono in `f796185a5`.
- La ricetta economica per verificare `sfx_cues` senza render completo è in
  `sfx-20261212/05`.

## 2. Cosa manca

Nessun job longform **completato** ha ancora dimostrato che:

1. il planner emette `sfx_cues > 0` per gli overlay (immagini, entità, frasi);
2. il mix finale le contiene davvero (non solo il piano);
3. il volume è udibile ma non clippa;
4. il job non fallisce per una famiglia vuota o un cue non materializzabile.

L'ultimo SUCCEEDED delle 09:32Z dura 2m37s e non è il longform definitivo. Gli
altri due job delle 10:07/10:16 sono falliti/cancellati prima del mix.

## 3. Procedura

### Passo A — Preflight del payload

```bash
cd refactored
jq -e '.items[0].audio.overlay_group_sfx != null
       and .items[0].audio.overlay_group_sfx.images.mode == "random"
       and .items[0].audio.overlay_group_sfx.entities.mode == "random"' \
  ops/jobs/belen_stefano_20261211/01-belen-stefano-storia-completa.generate.json
```

Atteso: exit 0. Poi preflight API (dopo il ticket 01).

### Passo B — Canary e conteggi

```bash
scripts/submit-and-poll.sh \
  ops/jobs/belen_stefano_20261211/01-belen-stefano-storia-completa.generate.json \
  produzioni-20261212 belen-sfx-r1 3600
```

Nel log del runner cercare:

```text
overlay plan compiled
sfx_cues=...
```

E nel risultato:

```bash
jq '{
  sfx_cues: (.audio.sfx_cues // .sfx_cues // 0),
  groups: [.overlay_plan.items[]? | select(.sound_effect != null)
           | .sound_effect.group] | group_by(.) | map({group: .[0], n: length}),
  missing: [.overlay_plan.items[]? | select(.sound_effect != null)
            | select(.sound_effect.asset_id == "")] | length
}' /tmp/canary-result.json
```

Soglie:

| Metrica | Atteso |
|---|---|
| `sfx_cues` | `> 0` (almeno 1 per gruppo presenti) |
| gruppi | `images`, `entities`, `phrases` se ci sono item |
| asset mancanti | `0` |
| `overlay_sfx_substituted` | `0` |

### Passo C — Prova audio

Estrarre il master e misurare il picco nella finestra di un overlay con cue:

```bash
ffmpeg -hide_banner -i final.mp4 -af "volumedetect" -f null - 2>&1 | grep -E 'mean_volume|max_volume'
```

Poi ascoltare 3 finestre: primo overlay immagine, una card entità a metà
video, una frase nel finale. Se il cue non si sente:

1. verificare `sfx_cues` nel piano;
2. verificare che il master audio non sia `-an` (il final job deve avere
   audio);
3. verificare il gain (`-10`/`-12` dB) e il trim (i whoosh hanno ~280 ms di
   silenzio iniziale: `DefaultClipStartSFXSourceInMS=280`);
4. verificare che `duration_ms` non sia esplicito >300 ms (rifiutato dal
   validatore).

### Passo D — Cooldown

Il piano può avere due overlay ravvicinati (es. `IMAGE_OVERLAY` +
`person_default` a 20,0 s). Se due SFX partono nello stesso frame:

- il lint del ticket 05 deve segnalare `GAP_VIOLATION` se
  `GapCooldownMS > 0`;
- in assenza di cooldown nel payload, impostare `GapCooldownMS: 800` nel
  profilo SFX e verificare che il piano lo rispetti.

Non aumentare il gain per "sentirle meglio": il problema è la
sovrapposizione, non il volume.

## 4. Criteri di accettazione

- [ ] Il canary 01 completa con `sfx_cues > 0`.
- [ ] Almeno un cue per `images`, uno per `entities`, uno per `phrases`.
- [ ] `overlay_sfx_substituted=0` e `missing=0`.
- [ ] Il master contiene i cue (verifica `volumedetect` + ascolto di 3
      finestre).
- [ ] Nessun clipping (`max_volume < -1 dB`).
- [ ] Job ID, conteggi e timestamp incollati nel ticket.

## 5. Rollback

Se il mix peggiora l'audio, rimettere `overlay_group_sfx` a
`{"default":{"mode":"none"}}` nel payload (non nel codice) e riaprire il
ticket con la misura. Non disattivare il catalogo SFX globale.

## 6. Dipendenze

- Ticket 01 (deploy pulito) e 02 (prefetch) per arrivare al mix.
- `sfx-20261212/01` (pool) e `05` (ricetta) — chiusi.
- `sfx-20261212/04`: il rebuild Chronon3d per il blur nativo è indipendente,
  ma se il render va in software backend il canary può stallare.
