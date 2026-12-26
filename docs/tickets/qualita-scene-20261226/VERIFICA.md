# VERIFICA — metodo e comandi (wave QS, 2026-12-26)

Tutti i numeri dei ticket sono riproducibili localmente. Non è stato necessario scaricare gli MP4: le scene sono nel campo `result.result.scenes[].text` del job, un dizionario `{lingua: testo}`.

## 1. Scaricare i job

```bash
cd refactored
scripts/with-velox-auth bash -c 'curl -sS \
  -H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN" \
  "http://127.0.0.1:8000/api/jobs?limit=1000"' > /tmp/jobs1000.json
```

Campione: 1.000 job, di cui 277 `script.generate` (74 `SUCCEEDED`). I 15 del 25–26/12 sono filtrati per `project` contenente `king_azoulay_downfall`, `garlasco_v8_ep`, `mafia_v8_ep` o `malanga_ep`.

## 2. Estrarre le scene

```python
import json
jobs = json.load(open('/tmp/jobs1000.json'))['jobs']
sel = [j for j in jobs if j.get('type') == 'script.generate'
       and j.get('status') == 'SUCCEEDED'
       and any(k in j.get('project','') for k in
               ('king_azoulay_downfall','garlasco_v8_ep','mafia_v8_ep','malanga_ep'))]
for j in sel:
    scenes = j['result']['result']['scenes']
    texts = [next(iter(s['text'].values())) if isinstance(s.get('text'), dict)
             else s.get('text','') for s in scenes]
```

## 3. Metriche

- `TTR = parole_distinte / parole_totali` su `[A-Za-zÀ-ÿ']+` minuscole.
- `rep4 = 1 - 4grammi_distinti / 4grammi_totali`.
- `incipit` = prime 6 parole minuscole di ogni scena, contate per frequenza.
- `overlay` = conteggio di `scene.overlay_categories` con valore `disabled`.
- ASR/troncature: regex `\b(Eh|Allora|Vabbè|dunque)\b`, `:\s+[A-ZÀ-È]`, `«[^»]*$`, `…`, `\.\.\.`.
- `Lo racconta` = conteggio letterale nei `source_text` dei payload rigenerati.

### Risultati chiave

```text
mafia_v8_ep01  scenes=87 words=2399 TTR=0.362 rep4=0.147 overlay=528/528
mafia_v8_ep02  scenes=87 words=2433 TTR=0.342 rep4=0.215 overlay=528/528
mafia_v8_ep03  scenes=87 words=2381 TTR=0.336 rep4=0.195 overlay=528/528
mafia_v8_ep04  scenes=87 words=2338 TTR=0.350 rep4=0.183 overlay=528/528
mafia_v8_ep05  scenes=87 words=2408 TTR=0.345 rep4=0.178 overlay=528/528
malanga_ep01   scenes=85 words=3529 TTR=0.298 rep4=0.246 overlay=506/506
malanga_ep03   scenes=85 words=3362 TTR=0.316 rep4=0.233 overlay=506/506
malanga_ep04   scenes=85 words=3371 TTR=0.311 rep4=0.228 overlay=506/506
malanga_ep05   scenes=85 words=3430 TTR=0.304 rep4=0.251 overlay=506/506
garlasco_ep01  scenes=83 words=1973 TTR=0.361 rep4=0.166 overlay=506/506
garlasco_ep02  scenes=79 words=2018 TTR=0.346 rep4=0.198 overlay=484/484
garlasco_ep03  scenes=81 words=1971 TTR=0.354 rep4=0.172 overlay=495/495
garlasco_ep04  scenes=83 words=2222 TTR=0.351 rep4=0.229 overlay=506/506
garlasco_ep05  scenes=79 words=1881 TTR=0.376 rep4=0.164 overlay=484/484
king_azoulay   scenes=54 words=2107 TTR=0.444 rep4=0.002 overlay=330/330
```

```text
incipit ×18/ep: "nella seconda metà del percorso l'intervento" (Mafia 5/5)
                "passando alla seconda parte dell'approfondimento su" (Malanga 3/3)
incipit ×4-5/ep: "apriamo la sezione con un contributo" (Garlasco 5/5)
```

## 4. Payload rigenerati (stato attuale del working tree)

```bash
python3 - <<'PY'
import json, glob
for d in ('mafia_magistrati_pentiti_5ep_20261225','malanga_5ep_20261225'):
    segs = [s for f in glob.glob(f'ops/jobs/{d}/payloads/*.json')
            for it in json.load(open(f))['items']
            for s in it['script_params']['segments']]
    print(d, 'segments', len(segs),
          'with_ellipsis', sum('…' in s['source_text'] for s in segs),
          'topic_echo', sum(s.get('topic','').strip().rstrip('…')[:40].lower()
                            in s['source_text'].lower() for s in segs),
          'lo_racconta', sum('Lo racconta' in s['source_text'] for s in segs))
PY
```

Risultato misurato:

```text
mafia_magistrati_pentiti_5ep_20261225 segments=240 with_ellipsis=180 topic_echo=177 lo_racconta=190
malanga_5ep_20261225                  segments=230 with_ellipsis=127 topic_echo=162 lo_racconta=189
```

Interpretazione: i connettivi template sono spariti grazie alla wave QT-REG, ma il 75%/55% dei segmenti ha ancora una troncatura `…`, il 74%/70% ripete il topic dentro il `source_text`, e il 79%/82% finisce con `Lo racconta <canale>.`.

## 5. Verifica del codice morto

```bash
grep -n 'OPENERS\|CLOSERS' \
  ops/jobs/mafia_magistrati_pentiti_5ep_20261225/build_payloads.py \
  ops/jobs/malanga_5ep_20261225/build_payloads.py
```

Le costanti ci sono ancora (mafia `OPENERS_20` r.165, `CLOSERS_20` r.188; malanga `OPENERS` r.181, `CLOSERS` r.190, `OPENERS_20` r.241, `CLOSERS_20` r.287); `build_commentary()` (mafia r.291, malanga r.333) non le usa più, quindi sono solo rischio di regressione, non causa dei payload attuali.

## Stato dopo l'implementazione in repository (2026-12-26)

Tutti i 10 payload Mafia/Malanga + 1 King sono stati rigenerati con i builder SSOT.

| Misura | Prima | Dopo | Criterio |
|---|---:|---:|---|
| `…` in topic/source_text | 307 | 0 | ✅ |
| marcatori ASR grezzi | decine | 0 | ✅ |
| topic ripetuto dentro `source_text` | 339 | 0 | ✅ |
| `Lo racconta…` | 379 | 0 | ✅ |
| connettivi template | ~800 | 0 | ✅ |
| overlay attivi (`numbers/quotes/titles`) | 0 | 56/108/378 | ✅ |
| epiloghi con 0 numeri / massime | 10/10 | 0/11 | ✅ |
| `velox preflight --offline` | 10 ok / 5 bad | **11 ok / 0 bad** | ✅ |
| TTR pilota Mafia ep01 | 0,362 | 0,313 | ❌ target ≥0,40 |
| rep4 pilota Mafia ep01 | 0,147 | 0,154 | ❌ target ≤0,10 |

Nota onesta: le correzioni strutturali hanno eliminato ogni difetto deterministico (ASR, template, duplicazioni, epiloghi vuoti, overlay spenti), ma il **target statistico TTR/rep4 non è stato raggiunto** dalle voci generate in modo programmatico. Il riferimento King (0,444 / 0,057) usa 20 capitoli scritti a mano: portare Mafia/Malanga a quel livello richiede riscrittura editoriale degli `ACT_ANGLES`, non un'altra regola di codice. La degradazione è registrata come criterio non coperto, non come successo.

Comandi di verifica:
```bash
python3 ops/jobs/mafia_magistrati_pentiti_5ep_20261225/build_payloads.py
python3 ops/jobs/malanga_5ep_20261225/build_payloads.py
python3 ops/jobs/king_azoulay_downfall_20261225/build_payloads.py
bash scripts/ci/check-payload-templates.sh
go test ./... -count=1
python3 -m pytest ops/tools/tests/test_build_longform_story_payload.py -q
```
