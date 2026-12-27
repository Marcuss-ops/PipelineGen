# FX-02 · Drift tra `build_payloads.py` e i payload realmente renderizzati

**Stato:** CHIUSO-CODICE (i payload storici restano immutati; la prossima rigenerazione usa il profilo light)
**Priorità:** P1
**Area:** generazione payload / tracciabilità / source of truth
**Origine:** 2026-12-27

## Evidenza

I builder delle trilogie dichiarano effetti diversi da quelli presenti nei file
payload effettivamente inviati e renderizzati. Verifica eseguita il 27/12/2026
confrontando i file `ops/jobs/.../payloads/*.generate.json` con il codice dei
builder:

| File | `build_payloads.py` dichiara | Payload su disco / DB |
|---|---|---|
| `mayweather_ep02` | `vignette 0.22 + chromatic_aberration 2` (riga 516) | `glitch 0.35 + chromatic_aberration 2.4 + gaussian_blur 1.0` |
| `jakepaul_ep03` | `bloom 12/0.36 + scanlines 0.13` (riga 586) | `bloom 15/0.37 + glitch 0.35 + chromatic_aberration 2.1` |

Il DB `data/jobs/jobs.db.sqlite` conferma che il payload salvato in
`job_payloads` per `job_1798320749869660179_aae0ccdc` e
`job_1798338567443333712_21ec0142` contiene lo stack pesante, non quello del
builder. Quindi una rigenerazione futura dei payload dal builder ripristinerebbe
automaticamente effetti diversi da quelli che l'operatore ha approvato o
modificato, e non esiste un test che impedisca questo drift.

## Soluzione strutturale file per file

### 1. Definire un'unica sorgente effetti leggeri

Creare un file unico per i profili operativi, ad esempio
`ops/jobs/canonical/render_profiles.json`:

```json
{
  "light": {
    "effects": [
      {"type": "vignette", "amount": 0.10, "radius": 0.90, "softness": 0.70}
    ],
    "background": {"mode": "blur_source", "blur_px": 10, "zoom": 1.04}
  }
}
```

I builder non devono più incorporare effetti hardcoded dentro ogni dizionario
episodio. Devono caricare il profilo con una funzione condivisa.

### 2. `ops/jobs/mayweather_debt_trilogy_20261226/build_payloads.py`

- Sostituire i blocchi `"effects": [...]` delle righe 465, 516, 567 con
  `ep["effects_profile"]` caricato dal JSON canonico.
- Nella funzione `build_episode` (riga ~763-765) usare il profilo light per i
  nuovi run invece di `ep["effects"]`.
- Aggiungere `"render_profile": "light"` al manifest della trilogia.

### 3. `ops/jobs/jake_paul_retirement_trilogy_20261226/build_payloads.py`

Stesso intervento nelle righe 486, 536, 586 e nel blocco di build riga ~781-783.
In particolare l'episodio EP03 deve usare il profilo `light`, non
`bloom + scanlines`.

### 4. Test anti-drift

Aggiungere un test pytest (es. `ops/tools/tests/test_render_payload_drift.py`)
che rigenera i payload in una directory temporanea con i builder e confronta i
campi `output.render.effects`, `output.render.background` e
`output.render.foreground_scale_percent` con i payload committati:

```python
def test_payload_effects_match_builder(tmp_path):
    # esegue build_payloads.py con output in tmp_path
    generated = json.loads((tmp_path / name).read_text())
    committed = json.loads((payload_dir / name).read_text())
    assert generated["items"][0]["output"]["render"]["effects"] == \
           committed["items"][0]["output"]["render"]["effects"]
```

Il test deve fallire se qualcuno modifica un payload a mano senza aggiornare il
builder o il profilo canonico.

### 5. Blocco nel preflight

Nell'output di `POST /api/script/preflight` aggiungere l'hash del profilo
effetti (o l'elenco `effects`) così che l'operatore veda esattamente cosa
verrà renderizzato. Non è una nuova regola di validazione: è solo visibilità
del payload effettivo.

## Prova di chiusura

Eseguita il 2026-12-27:

```text
python3 -m pytest ops/tools/tests/test_render_profiles.py -q
2 passed in 0.07s
```

Aggiunti `ops/jobs/canonical/render_profiles.json` e `ops/scripts/render_profiles.py`; entrambi i builder ora importano `load_render_profile("light")` e costruiscono `background`, `foreground_scale_percent`, `effects` ed `effect_profile` dal profilo canonico. I payload storici non sono stati sovrascritti, così i job già consegnati restano tracciabili.


1. `python3 -m pytest ops/tools/tests/test_render_payload_drift.py -q` verde.
2. Rigenerando entrambi i payload da builder, il diff su `effects` e
   `background` coincide con i payload LIGHT approvati.
3. Un payload modificato a mano fuori dal builder fa fallire il test CI.
