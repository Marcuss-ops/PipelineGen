# 05 — Il selftest del deploy falliva per un manifest fixture incompleto

**Data:** 2026-12-11
**Priorità:** P1 (la verifica del deploy era rossa)
**Area:** `scripts/deploy/deploy_selftest.sh`
**Stato:** `CHIUSO-CODICE` in `ec003941c`

## 1. Sintomo

```text
== deploy selftest
  FAIL happy path exits 0
  PASS restart invoked exactly once
  PASS identity gate confirms running == built
  ...
== deploy selftest: 2 failure(s)
```

Il deploy vero funzionava; falliva la sua verifica.

## 2. Causa

`step_rust_identity` verifica i binari release-pinned contro
`bin/BRAINRUST_RELEASE.json`. Il fixture del selftest scriveva solo:

```json
{"source":"release"}
```

quindi `expected_semantic` era vuoto e il deploy usciva con
`release semantic-engine does not match the BrainRust manifest` **dopo** aver
superato restart e identity gate. Due casi (happy path e drain) fallivano per
la stessa ragione.

## 3. Soluzione applicata

Il fixture ora dichiara gli SHA reali dei binari del repo:

```bash
SEMANTIC_SHA="$(sha256sum "$SCRIPT_DIR/../../bin/semantic-engine" | cut -d' ' -f1)"
MUSCLES_SHA="$(sha256sum "$SCRIPT_DIR/../../bin/pipelinegen-muscles" | cut -d' ' -f1)"
printf '{"source":"release","binaries":{...}}' > "$RUST_MANIFEST"
```

Non è un'asserzione indebolita: è il fixture reso completo. La verifica degli
hash resta identica.

## 4. Verifica

```bash
bash scripts/deploy/deploy_selftest.sh
# == deploy selftest: 0 failure(s)
```

Output incollato il 2026-12-11: 10 PASS, 0 FAIL.

## 5. Criteri di accettazione

- [x] Il selftest esce 0.
- [x] Restart, ready, identity mismatch e restart refusal restano testati.
- [x] Nessuna asserzione è stata rimossa.

## 6. Lezione

Un fixture che omette un campo obbligatorio trasforma un test di regressione in
un falso rosso permanente. Quando un test di tooling fallisce, verificare prima
il fixture e poi il codice.
