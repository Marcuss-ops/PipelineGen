# Controlli per taglio

[Indice](00-INDEX.md) · [Schema attuale](../../operations/script-generate-payload-schema.md)

Il blocco `clip_effects` è implementato e validato: può essere inviato al
preflight corrente. I vecchi campi `audio.random_sfx_on_clip_start`,
`audio.overlay_group_sfx.clips` e `audio.clip_start_sound_effects` restano
supportati per compatibilità, ma hanno ancora il limite SFX di 300 ms e non
sono il canale consigliato per i nuovi effetti. CF-01 documenta il difetto del
percorso locale, ora coperto dal gate.

## Frammento di un elemento `items[]`

Gli ID sotto sono reali: sono i cinque AAC della cartella Drive `New Sounds`,
indicizzati nel catalogo SFX canonico il 27 dicembre 2026. Dettagli e durate in
[`ops/reports/new-sounds-sfx-catalog-20261227.md`](../../../ops/reports/new-sounds-sfx-catalog-20261227.md).

~~~json
{
  "clip_effects": {
    "seed": "episode-02-variant-B",
    "include_first": true,
    "sfx": {
      "enabled": true, "mode": "random", "probability": 1,
      "asset_ids": [
        "1bhqYP5ictexA0Z6zehBjV9IA30mgU5Y9",
        "1qtleqepPsV9Bj3ZWJ07UbqSMijm01nZm",
        "1RS6CdQxuSnsSZZW8dbkqHSEvlAcN-WZe",
        "1xRxE2yFpKu75dJeFC5L3ENLcaX0LzziI",
        "1Xxsi56Zb11BIf8kcmsxGwWe11jmSYGUq"
      ],
      "min_ms": 100, "max_ms": 1000, "gain_db": -6, "fade_out_ms": 40
    },
    "transition": {
      "enabled": true, "mode": "random", "probability": 1,
      "types": ["light_leak", "flash", "dip_to_black"],
      "motion_ids": ["lightleak_anamorphic_pass", "lightleak_bokeh_pass", "lightleak_diagonal_sweep"],
      "min_ms": 200, "max_ms": 1000
    },
    "overrides": [
      {
        "scene_id": "scene-intro", "placement_index": 0,
        "sfx": {"enabled": true, "mode": "fixed", "asset_ids": ["1RS6CdQxuSnsSZZW8dbkqHSEvlAcN-WZe"], "duration_ms": 383},
        "transition": {"enabled": false}
      }
    ]
  }
}
~~~

Indice da zero nella scena, prima delle suddivisioni tecniche.
`enabled=false` spegne il canale. `probability=1` applica a ogni clip, 0.5
estrae anche su quali tagli intervenire. `mode=fixed` richiede esattamente un
ID certificato; `mode=random` estrae soltanto fra gli ID elencati, e un ID
fuori catalogo viene rifiutato invece di cadere su un suono diverso. Senza
seed ne viene generata una per nuova variante e va salvata prima del primo
tentativo: un retry ripete le stesse scelte. SFX e transizioni usano seed
indipendenti. Le eccezioni ereditano i campi omessi, le liste sostituiscono
quelle globali. Tipi supportati (insieme chiuso): `light_leak`, `flash`, `dip_to_black`.
`light_leak` usa le motion certificate in `motion_ids`; `flash` e
`dip_to_black` sono overlay full-canvas senza asset (picco bianco o nero sul
taglio). `motion_ids` è valido solo con il tipo `light_leak`; un tipo
sconosciuto viene rifiutato al preflight. Il planner sceglie la famiglia in
modo deterministico dal seed `clip_effects.transition`, quindi un retry ripete
la stessa scelta.

`gain_db` è applicato all'evento SFX del piano (non viene sostituito dal
default di politica) e per gli asset con lead-in silenzioso la finestra parte
dal transiente. `fade_out_ms` è facoltativo (0–1000 ms, default 40, 0
disattiva). La durata SFX resta adattiva entro 100–1000 ms e non attraversa il
taglio successivo; le light leak sono validate entro 200–1000 ms.

## Trim sorgente dichiarato (CF-03)

Per i silenzi ai bordi delle clip il payload può dichiarare un asset già
tagliato. Il swap avviene prima del freeze del piano; la durata e
l'audio certificate devono corrispondere al nuovo `asset_id`.

~~~json
{
  "clip_silence_edges": {
    "mode": "edges",
    "threshold_db": -45,
    "min_ms": 350,
    "margin_ms": 100,
    "trimmed_sources": {
      "original_clip_asset_id": {
        "asset_id": "pretrimmed_clip_asset_id",
        "duration_us": 11250000
      }
    }
  }
}
~~~

`mode=off|report` con `trimmed_sources` viene rifiutato, così come una
dichiarazione inutilizzata o una durata non positiva. Il risultato riporta
`applied_trimmed_sources` con origine, destinazione, durata e scena.
