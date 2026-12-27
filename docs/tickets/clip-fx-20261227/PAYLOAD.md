# Controlli per taglio

[Indice](00-INDEX.md) · [Schema attuale](../../operations/script-generate-payload-schema.md)

Oggi items[] consente random_light_leak_on_clip_start, audio.random_sfx_on_clip_start, audio.overlay_group_sfx.clips e audio.clip_start_sound_effects con clip_id e asset_id. Il limite SFX è 300 ms. CF-01 documenta il difetto del percorso locale.

## Proposta da implementare

Frammento di un elemento items[]. Non inviare al preflight corrente. Gli ID sono illustrativi da risolvere nei cataloghi attivi. Il blocco clip_effects è nuovo.

~~~json
{
  "clip_effects": {
    "seed": "episode-02-variant-B",
    "include_first": true,
    "sfx": {
      "enabled": true, "mode": "random", "probability": 1,
      "asset_ids": ["whoosh1", "whoosh2"],
      "min_ms": 100, "max_ms": 1000, "gain_db": -6
    },
    "transition": {
      "enabled": true, "mode": "random", "probability": 1,
      "types": ["light_leak"],
      "motion_ids": ["lightleak_anamorphic_pass", "lightleak_bokeh_pass", "lightleak_diagonal_sweep"],
      "min_ms": 200, "max_ms": 1000
    },
    "overrides": [
      {
        "scene_id": "scene-intro", "placement_index": 0,
        "sfx": {"enabled": true, "mode": "fixed", "asset_ids": ["whoosh1"], "duration_ms": 400},
        "transition": {"enabled": false}
      }
    ]
  }
}
~~~

Indice da zero nella scena, prima delle suddivisioni tecniche. enabled=false spegne il canale. probability=1 applica a ogni clip, 0.5 estrae anche su quali tagli intervenire. fixed richiede un solo ID. random estrae soltanto fra gli ID elencati. Senza seed generarne uno per nuova variante e salvarlo prima del primo tentativo. Un retry ripete le stesse scelte. Le eccezioni ereditano i campi omessi, le liste sostituiscono quelle globali. Il primo tipo supportato è light_leak. Altri tipi richiedono capacità certificate.
