# OPS-01 · `submit-and-poll.sh` perde manifest, job id e polling se la cartella del manifest non esiste

**Stato:** CHIUSO-CODICE
**Priorità:** P1
**Area:** operatività / submit-and-poll / recovery job
**Origine:** 2026-12-27

## Evidenza

Durante il rilancio LIGHT dei due video è stato invocato:

```bash
VELOX_MANIFEST=ops/jobs/light_rerender_20261227/mayweather_ep02_light.submit.json \
scripts/with-velox-auth scripts/submit-and-poll.sh <payload.light.json> <project> \
  light-20261227-mayweather_ep02-noov-light 14400 \
  --allow-server-revision --ack-project-success "Nuova variante LIGHT..."
```

La directory `ops/jobs/light_rerender_20261227/` non esisteva. Il job è stato
correttamente creato via API (`job_1798360007845103747_310dcae8` e
`job_1798360008799979449_7b2ca844`, verificati in `data/jobs/jobs.db.sqlite`),
ma lo script è terminato subito dopo con:

```text
_: line 97: ops/jobs/light_rerender_20261227/mayweather_ep02_light.submit.json.tmp.162446: No such file or directory
```

Conseguenze:

- il manifest non è stato scritto (né job id né payload sha);
- la risposta JSON del submit non è stata stampata all'operatore;
- il polling non è partito, quindi nessun monitoraggio automatico del job;
- con `set -e` l'errore è fatale dopo che il job è già stato accettato dal
  server: il retry con la stessa idempotency key è possibile solo se
  l'operatore conosce il job id o interroga il DB.

Il punto difettoso è in `scripts/submit-and-poll.sh:471-477`:

```bash
if [[ -n "$manifest" ]]; then
  tmp="$manifest.tmp.$$"
  jq -n --arg project "$project" ... > "$tmp"
  mv -f "$tmp" "$manifest"
fi
```

## Soluzione strutturale file per file

### 1. `scripts/submit-and-poll.sh`

Prima del submit, validare e preparare la directory del manifest; in caso di
errore nella scrittura non deve andare perso il job id già ottenuto.

Aggiungere vicino al controllo del payload (dopo riga 101, dove si controlla
`[[ -r "$PAYLOAD" ]]`):

```bash
if [[ -n "$MANIFEST" ]]; then
  manifest_dir="$(dirname "$MANIFEST")"
  if ! mkdir -p "$manifest_dir"; then
    echo "manifest: impossibile creare la cartella $manifest_dir" >&2
    exit 2
  fi
fi
```

E proteggere la scrittura del manifest dopo il submit (righe 471-477) in modo
che un errore non fermi il polling:

```bash
if [[ -n "$manifest" ]]; then
  tmp="$manifest.tmp.$$"
  if jq -n --arg project "$project" --arg key "$idem" --arg job "$job_id" \
      --arg payload "$payload" --arg sha "$payload_sha" \
      --arg at "$(date -u +%Y-%m-%dT%H:%M:%SZ)" \
      "{project: \$project, idempotency_key: \$key, job_id: \$job, payload: \$payload, payload_sha256: \$sha, created_at: \$at}" \
      >"$tmp" && mv -f "$tmp" "$manifest"; then
    :
  else
    rm -f "$tmp"
    echo "manifest: scrittura fallita per $manifest (job_id=$job_id continua il polling)" >&2
  fi
fi
```

Inoltre stampare il job id appena ottenuto **prima** del blocco manifest, così
anche in caso di errore l'operatore può riprendere il polling:

```bash
printf '%s\n' "$response" | jq --arg project "$project" --arg key "$idem" \
  ". + {project: \$project, idempotency_key: \$key}"
```

### 2. `scripts/tests/submit-and-poll_test.sh`

Aggiungere il caso 13 dopo il test del manifest esistente (riga ~300):

```bash
# 13. Un manifest in una directory inesistente non deve perdere il job id.
nested="$TMP/newdir/sub/manifest.json"
rm -rf "$TMP/newdir" "$TMP/state/generate_called" "$TMP/state/polls"
out="$(run_poll key-manifest-nested 10 0 "$nested" 2>&1)" \
  || fail "nested manifest run failed: $out"
[[ -s "$nested" ]] || fail "nested manifest not written"
[[ "$(jq -r '.job_id' "$nested")" == "job-test" ]] || fail "nested manifest job_id wrong"
grep -q 'job-test' <<<"$out" || fail "job id not printed: $out"
```

Il test deve verificare che la directory venga creata, che il manifest contenga
il job id e che il polling prosegua fino a `SUCCEEDED`.

### 3. Documentazione operativa

In `refactored/docs/operations/` aggiungere una nota in coda al paragrafo su
`VELOX_MANIFEST` (o al README di `submit-and-poll.sh`) che specifichi:
la cartella padre viene creata automaticamente; in caso contrario lo script
esce con codice 2 **prima** del submit e non brucia idempotency key.

## Prova di chiusura

Eseguita il 2026-12-27:

```text
bash -n scripts/submit-and-poll.sh
bash -n scripts/tests/submit-and-poll_test.sh
bash scripts/tests/submit-and-poll_test.sh
OK: submit-and-poll tests passed
```

Il test aggiunto (`key-manifest-nested`) verifica che la directory annidata venga creata, che il manifest contenga `job-test` e che il job id venga stampato prima del polling. La stampa del job id è stata spostata prima della scrittura del manifest, e un errore di scrittura non interrompe più il polling.


1. `bash scripts/tests/submit-and-poll_test.sh` verde.
2. `VELOX_MANIFEST=/tmp/nonexistent/sub/m.json scripts/with-velox-auth scripts/submit-and-poll.sh <payload> <project>` crea la cartella, salva il manifest e continua a fare polling.
3. In caso di directory non creabile, lo script esce prima del submit con
   messaggio esplicito (nessun job orfano).
