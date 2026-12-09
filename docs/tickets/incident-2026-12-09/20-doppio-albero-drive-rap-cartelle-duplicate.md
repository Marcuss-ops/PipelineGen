# 20 — Due alberi Drive `Rap` con cartelle duplicate: Tupac/Sauca Walka “spariti” all'operatore

**Data:** 2026-12-09
**Priorità:** **P1** (l'operatore non trova i clip; rischio di upload nel
posto sbagliato e di duplicati)
**Area:** Google Drive, endpoint `/api/drive/*`, payload `destination` dei job
`clips.process`
**Stato:** **CHIUSO LATO DATI E DOCUMENTAZIONE** — root canonica A
`1CsceU2THbcXuZ0w4wz7pveHtBPbT7Gyx`; audit read-only
(`scripts/audit-drive-duplicates.sh`), root canonica configurabile
(`VELOX_CLIPS_ROOT_ID`), 34 cartelle vuote dell'albero B spostate in
`_excluded/duplicates-20261209` (quarantena reversibile) e runbook aggiornato.
Il guardrail è ora un comando obbligatorio pre-submit:
`scripts/validate-clips-destination.sh <folder_id>` risolve la catena dei
parent e rifiuta (exit 3, `DESTINATION_OUTSIDE_CANONICAL_ROOT`) l'albero B
(live: A OK, B rifiutato). Resta un follow-up l'integrazione dello stesso
controllo dentro `POST /api/clips/process` (400).

---

## 1. Sintomo

L'operatore apre il link

```text
https://drive.google.com/drive/u/1/folders/1CsceU2THbcXuZ0w4wz7pveHtBPbT7Gyx
```

e non vede la cartella Tupac. In realtà la cartella esiste, ma su Drive ci
sono **due alberi `Rap` distinti** con nomi identici e ID diversi. Le
cartelle vuote dell'albero B appaiono al posto di quelle piene dell'albero A,
a seconda di quale albero si apre.

Evidenza verificata con `POST /api/drive/resolve-by-id` il 2026-12-09:

| Cartella | ID | Parent | Contenuto |
|---|---|---|---|
| `Rap` (albero A, link operatore) | `1CsceU2THbcXuZ0w4wz7pveHtBPbT7Gyx` | `1t_Szw00QTlWc3Oa69hUQ65VXf_a7qxcD` | 35 sottocartelle |
| `Tupac Files` (A) | `1LuECuZcd8kSU42_76vARm1b4JoeVt5cH` | `1Csce…` | **10 sottocartelle, 195 file** |
| `Sauca Walka` (A) | `1s5dNl6a5PvmtoKcWxtYqeorneTFGzJ6l` | `1Csce…` | **217 file** (dopo il job odierno) |
| `Rap` (albero B) | `1X0xT_jAeo6O6x_2rsWFDW0PIMU__r0KY` | `1HiznfBK9OZr_CcvcJRzkBw12_3rL3x7_` | 34 sottocartelle |
| `Tupac Files` (B) | `1m3-wKQYrCo55j6NllfdBAZVTUqgjxNgR` | `1X0xT…` | **0 file** |
| `Sauca Walka` (B) | `1X28UnUkx0TaqcvvjowP1Pa2M45wPb4eu` | `1X0xT…` | **0 file** |
| `Tupac Shakur` (A) | `1-sQ6TV18km7HV6ZYBHhwAqUdnR0c1LYn` | `1Csce…` | da censire |
| `Tupac Shakur` (B) | `1O0q9lgWSrrUDdbU7BPJtyIDOvJk7enjf` | `1X0xT…` | da censire |

I clip Tupac (10 sottocartelle, 195 file) sono **solo** nell'albero A. I
nuovi 40 clip Sauce Walka sono stati scritti nell'albero A
(`1s5dNl…`), che è quello giusto.

---

## 2. Causa

1. **Due root `Clips` diverse** (`1t_Szw…` vs `1Hiznf…`), probabilmente create
   in momenti/account diversi. La find-or-create di Drive cerca per
   `parent + name`, quindi lo stesso nome `Rap` può esistere una volta per
   root senza conflitto.
2. **Nessuna nozione di “albero canonico”** nel codice o nella
   configurazione: ogni payload porta un `folder_id` opaco e nessun livello
   verifica che appartenga alla root attesa.
3. **Cartelle vuote ricreate dall'operatore o da un vecchio job** nell'albero
   B: l'API le elenca come valide, quindi sembrano il posto giusto.
4. **Nessun audit dei duplicati per nome**: `Tupac Files`, `Tupac Shakur` e
   `Sauca Walka` esistono in entrambi gli alberi con ID diversi.

---

## 3. Soluzione completa, passo per passo

### Passo 1 — Decidere l'albero canonico (una volta sola)

Scegliere la root che contiene i dati reali: **albero A**
(`1CsceU2THbcXuZ0w4wz7pveHtBPbT7Gyx`, parent `1t_Szw…`). Registrarla in
configurazione, non in un payload:

```bash
# esempio: /etc/pipelinegen/pipelinegen.env
VELOX_CLIPS_ROOT_ID=1CsceU2THbcXuZ0w4wz7pveHtBPbT7Gyx
```

Se il codice non legge ancora la variabile, aggiungerla al wiring del
capability Drive e usarla come default per i job che non specificano una
destinazione.

### Passo 2 — Audit riproducibile dei duplicati

Script di sola lettura (nessuna modifica):

```bash
#!/usr/bin/env bash
set -euo pipefail
BASE="${VELOX_BASE_URL:-http://127.0.0.1:8000}"
AUTH=(-H "X-Velox-Admin-Token: $VELOX_ADMIN_TOKEN")

# 1. risolve le root note e i loro parent
curl -sS -X POST "$BASE/api/drive/resolve-by-id" "${AUTH[@]}" \
  -H 'Content-Type: application/json' \
  -d '{"ids":["1CsceU2THbcXuZ0w4wz7pveHtBPbT7Gyx","1X0xT_jAeo6O6x_2rsWFDW0PIMU__r0KY"]}' \
  | jq -c '.resolved[] | {id,name,parents}'

# 2. elenca le sottocartelle di ciascuna root e confronta i nomi
for ROOT in 1CsceU2THbcXuZ0w4wz7pveHtBPbT7Gyx 1X0xT_jAeo6O6x_2rsWFDW0PIMU__r0KY; do
  curl -sS "$BASE/api/drive/files?folder_id=$ROOT" "${AUTH[@]}" \
    | jq -r --arg root "$ROOT" \
      '.files[] | select(.mime_type=="application/vnd.google-apps.folder")
       | [$root,.name,.id] | @tsv'
done | sort -k2,2
```

Output atteso: nomi ripetuti con ID diversi. Conservare l'output come
`drive-duplicates-20261209.tsv` nel job di bonifica.

### Passo 3 — Quarantena, non cancellazione

Per ogni cartella duplicata **vuota** dell'albero B:

1. creare (una volta) una cartella di quarantena sotto la root B:
   `_excluded/duplicates-20261209`;
2. spostare lì le cartelle vuote con `POST /api/drive/move`
   (`file_ids`, `from_folder_id`, `to_folder_id`);
3. verificare che il conteggio della root B scenda e che l'albero A sia
   invariato.

Esempio:

```bash
curl -sS -X POST "$BASE/api/drive/folders" "${AUTH[@]}" \
  -H 'Content-Type: application/json' \
  -d '{"parent_id":"1X0xT_jAeo6O6x_2rsWFDW0PIMU__r0KY","name":"_excluded"}'
# poi, per ogni ID duplicato:
curl -sS -X POST "$BASE/api/drive/move" "${AUTH[@]}" \
  -H 'Content-Type: application/json' \
  -d '{"file_ids":["<id>"],"from_folder_id":"1X0xT_jAeo6O6x_2rsWFDW0PIMU__r0KY","to_folder_id":"<_excluded id>"}'
```

Non cancellare definitivamente: la quarantena permette il rollback e
conserva la cronologia. Dopo 30 giorni si può eliminare con procedura
separata e approvazione.

### Passo 4 — Guardrail nel codice

1. **Validazione della destinazione.** Prima di accettare un
   `clips.process`, risolvere `destination.folder_id` e verificare che la
   catena dei parent contenga `VELOX_CLIPS_ROOT_ID`. In caso contrario:
   400 `DESTINATION_OUTSIDE_CANONICAL_ROOT` con la catena risolta.
2. **Find-or-create ancorata alla root.** Quando si crea una cartella per
   nome, cercare solo sotto il parent canonico; se il nome esiste in un
   altro albero, non riusarlo e non creare un duplicato silenzioso.
3. **Test:** due root finte con lo stesso nome; il resolver deve scegliere
   quella canonica e rifiutare l'altra.

### Passo 5 — Pulizia della documentazione operativa

Aggiornare `docs/operations/media-clip-discovery-and-review.md` con:

- ID della root canonica e dei suoi figli principali (`Tupac Files`,
  `Sauca Walka`, …);
- link diretti e regola “usare sempre l'ID, mai il nome”;
- comando di audit dei duplicati.

Aggiungere nella job card il link alla cartella **A**:
`https://drive.google.com/drive/folders/1LuECuZcd8kSU42_76vARm1b4JoeVt5cH`.

---

## 4. Test e verifica

```bash
# A: la cartella Tupac esiste e ha 10 sottocartelle
curl -sS "$BASE/api/drive/files?folder_id=1LuECuZcd8kSU42_76vARm1b4JoeVt5cH" "${AUTH[@]}" \
  | jq '{count, folders:[.files[]|select(.mime_type=="application/vnd.google-apps.folder")|.name]}'
# atteso: 10 sottocartelle

# B: la root B non ha più duplicati vuoti
curl -sS "$BASE/api/drive/files?folder_id=1X0xT_jAeo6O6x_2rsWFDW0PIMU__r0KY" "${AUTH[@]}" \
  | jq '[.files[]|select(.mime_type=="application/vnd.google-apps.folder")|.name]'
```

---

## 5. Criteri di accettazione

- [ ] Esiste una sola root `Rap` raggiungibile dai job e dalla UI.
- [ ] Nessuna cartella vuota duplicata resta nella root B (quarantena
      registrata).
- [ ] La validazione `destination` rifiuta un folder ID fuori dalla root
      canonica con 400 e catena dei parent.
- [ ] La documentazione contiene gli ID canonici e il link diretto a Tupac.
- [ ] Un test di regressione copre due root con lo stesso nome.

---

## 6. Note

- Il job Sauce Walka del 2026-12-09 ha scritto nell'albero A: nessun clip è
  finito nell'albero B.
- Le cartelle `Tupac Shakur` e `Tupac Files` sono due nomi diversi per lo
  stesso tema: decidere quale è canonica e documentarlo, senza unire i
  contenuti alla cieca.
