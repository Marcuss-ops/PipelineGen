# 04 — 138 MB di asset store e sei binari da 86 MB nel working tree

**Data:** 2026-12-11
**Priorità:** P2 (igiene, rischio di commit enorme)
**Area:** `ops/assets-store/`, `ops/jobs/belen_stefano_20261210/`
**Stato:** `CHIUSO-CODICE` in `ec003941c`

## 1. Sintomo

```text
?? ops/assets-store/                                       138 MB
?? ops/jobs/belen_stefano_20261210/pipelinegen-before-*     6 × 86 MB
```

Un `git add -A` avrebbe aggiunto ~654 MB al repository.

## 2. Causa

La sessione Belén/Stefano ha lasciato sul disco:

- lo store locale degli asset entità (input di diagnosi, non stato del repo);
- sei snapshot del binario Producer usati per confrontare i fix.

Nessuno dei due è un artefatto sorgente: sono input/evidence di una diagnosi.

## 3. Soluzione applicata

In `ec003941c`, `.gitignore`:

```gitignore
ops/assets-store/
ops/jobs/*/pipelinegen-*
```

Verifica:

```bash
git check-ignore -v ops/assets-store/entities
git status --short   # nessuna delle due voci
```

## 4. Procedura per il futuro

1. Gli snapshot di binario vanno in `/var/tmp/velox-diagnosis-<data>/`, non in
   `ops/`.
2. Se servono come prova, registrare SHA-256 e provenienza in un `.jsonl`, non
   i byte.
3. Prima di ogni commit:

```bash
git diff --cached --stat | sort -k3 -n | tail
```

## 5. Criteri di accettazione

- [x] Le due voci non compaiono più in `git status`.
- [x] `git check-ignore` le riconosce.
- [x] Nessun file > 10 MB nel commit `ec003941c`.

## 6. Rollback

Se un domani uno snapshot serve davvero, `git add -f` sul singolo path dopo
averlo documentato; non rimuovere la regola generale.
