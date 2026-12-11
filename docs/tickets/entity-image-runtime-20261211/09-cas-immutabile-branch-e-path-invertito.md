# 09 — CAS immutabile: il fix è su un branch, e il controllo del path è invertito

**Data:** 2026-12-11
**Priorità:** P0 (la verifica può riscrivere un oggetto CAS già certificato)
**Area:** `internal/capabilities/scripts/vidrush/vidrush_image_validation.go`,
`internal/platform/cas/store.go`, branch `codex/belen-cas-reverify`
**Stato:** `APERTO — branch non merged; fix del path da correggere`
**Evidenza:** HEAD `63eff86500`; `git merge-base --is-ancestor bb7bd4e49 HEAD`
→ **NO**; `git log 63eff8650..codex/belen-cas-reverify` → 6 commit, tip
`bb7bd4e49`; `vidrush_image_validation.go:267-297` (main) chiama
`CanonicalizeVidRushImageFile(path)`; `platform/cas/store.go:244` layout
`root/<sha[0:2]>/<sha[2:4]>/<sha>`.

## 1. Cosa dice il report e cosa è vero

Il report del 2026-12-11 dice: "Il fix CAS `bb7bd4e49` è già live e la CAS è
pulita (0 / 2290 corrotti)". Sul repository attivo questo **non è vero**:

- `63eff86500` è `main`; `bb7bd4e49` **non è un suo antenato**;
- il fix vive sul branch `codex/belen-cas-reverify`, che è `main` + 6 commit:
  `ccd5a1e8d`, `290627cc5`, `62ac0ef46`, `5ec899844`, `7edff5d78`,
  `bb7bd4e49`;
- il Worker live può essere stato costruito da quel branch, ma non c'è uno
  SHA di `main` che lo provi. Finché il branch non è merged, il prossimo build
  da `main` reintroduce il bug.

Quindi la frase corretta è: **il fix esiste su un branch, non su main; e il
controllo del path è sbagliato anche su quel branch.**

## 2. Il bug su main (verificato)

`VerifyVidRushImageFile` (`vidrush_image_validation.go:267-297`) fa:

```go
policy = normalizeVidRushImagePolicy(policy)
if err := CanonicalizeVidRushImageFile(path, policy); err != nil {
    return scriptports.VerifiedArtifact{}, err
}
info, err := os.Stat(path)
...
data, err := os.ReadFile(path)
...
```

`CanonicalizeVidRushImageFile` (`:298`) legge il file, decodifica, ricodifica
in JPEG/PNG, scrive un temp nella **stessa directory** e fa `os.Rename` sopra
il path originale. Non c'è alcun controllo che il path sia un oggetto CAS.
Quindi ogni verifica di un'immagine già archiviata può:

1. cambiare i byte (ricodifica JPEG quality 90, PNG per trasparenza);
2. cambiare lo SHA del contenuto;
3. invalidare il verdetto e il `content_sha256` del catalogo;
4. produrre il caso `materialization bytes differ from verdict bytes`
   (ticket 04).

Il commento della funzione dice "normalizes an acquired image in-place before
it crosses the common finalizer boundary": è corretto per un file di staging,
non per un oggetto CAS immutabile.

## 3. Il bug sul branch (verificato): path invertito

Il branch `bb7bd4e49` aggiunge:

```go
func isCASContentAddressPath(path string) bool {
    base := filepath.Base(filepath.Clean(path))
    if len(base) != 64 { return false }
    for _, char := range base {
        if !((char >= '0' && char <= '9') || (char >= 'a' && char <= 'f')) {
            return false
        }
    }
    parent := filepath.Base(filepath.Dir(path))
    grandparent := filepath.Base(filepath.Dir(filepath.Dir(path)))
    return parent == base[:2] && grandparent == base[2:4]
}
```

Il layout canonico è `root/<sha[0:2]>/<sha[2:4]>/<sha>`
(`internal/platform/cas/store.go:244`). Quindi:

- `parent` = `sha[2:4]`;
- `grandparent` = `sha[0:2]`.

La condizione corretta è:

```go
return grandparent == base[:2] && parent == base[2:4]
```

Con la condizione invertita, un path CAS reale
(`cas/5a/50/5a50...`) restituisce **false**, quindi
`CanonicalizeVidRushImageFile` non rifiuta l'oggetto e continua a mutarlo; un
path inventato (`cas/50/5a/5a50...`) restituisce **true**, quindi un file non
CAS nella forma sbagliata viene protetto e la verifica fallisce. È un fix che
non protegge nulla nel caso reale.

## 4. Fix completo, passo per passo

### 4.1 Portare il branch su main (fast-forward) e correggere il path

Il branch è lineare su `main` (`git log 63eff8650..codex/belen-cas-reverify`
mostra 6 commit, il reverse è vuoto). Non serve un merge complicato:

```bash
cd refactored
git status --short          # deve essere pulito, o mettere da parte le modifiche
git switch main
git merge --ff-only codex/belen-cas-reverify
```

Il working tree condiviso ha modifiche non committate da altre sessioni: non
forzare il merge sopra di esse. Se `git status` non è pulito, usare uno
worktree dedicato (`git worktree add /tmp/pg-cas-merge main`) e fare lì il
merge, poi riportare i file sul checkout attivo.

Poi correggere `isCASContentAddressPath`:

```go
func isCASContentAddressPath(path string) bool {
    base := filepath.Base(filepath.Clean(path))
    if len(base) != 64 {
        return false
    }
    for _, char := range base {
        if !((char >= '0' && char <= '9') || (char >= 'a' && char <= 'f')) {
            return false
        }
    }
    parent := filepath.Base(filepath.Dir(filepath.Clean(path)))
    grandparent := filepath.Base(filepath.Dir(filepath.Dir(filepath.Clean(path))))
    // CAS layout is root/<sha[0:2]>/<sha[2:4]>/<sha>
    // (internal/platform/cas/store.go:244).
    return grandparent == base[:2] && parent == base[2:4]
}
```

Se non si vuole fare il merge completo, il minimum è:

1. portare `VerifyVidRushImageFile` alla forma del branch (nessuna scrittura
   sul path sorgente; conversione su temp e ritorno del temp path);
2. aggiungere `isCASContentAddressPath` corretto;
3. mantenere `CanonicalizeVidRushImageFile` come shim di sola validazione che
   rifiuta i path CAS.

Il merge completo è preferibile: i 6 commit includono anche
`62ac0ef46`/`7edff5d78` (riacquisizione delle materialization Drive-only) e
`ccd5a1e8d`/`290627cc5` (verifica dello snapshot CAS), che sono la stessa
classe di bug.

### 4.2 Usare il resolver CAS canonico, non un controllo manuale

Il controllo `parent`/`grandparent` funziona solo se il path è esattamente
`<root>/<2>/<2>/<sha>`. Un path Windows, un symlink o un root diverso lo
ingannano. Dove il `cas.Store` è disponibile, usare il suo resolver:

```go
// internal/platform/cas/store.go
func (s *Store) IsContentAddressPath(path string) bool {
    if s == nil { return false }
    clean := filepath.Clean(path)
    base := filepath.Base(clean)
    if len(base) != 64 { return false }
    want := filepath.Join(s.root, base[0:2], base[2:4], base)
    return filepath.Clean(want) == clean
}
```

`isCASContentAddressPath` resta come fallback per i call site che non hanno
lo store (test, adapter). La regola è: **il path è CAS se e solo se coincide
con il path canonico calcolato dal root**, non se "assomiglia" alla forma.

### 4.3 `VerifyVidRushImageFile` non deve mai scrivere sul sorgente

Forma attesa (dal branch, da mantenere):

```go
func VerifyVidRushImageFile(candidate scriptpkg.SegmentAssetCandidate, path string, policy VidRushImagePolicy) (scriptports.VerifiedArtifact, error) {
    policy = normalizeVidRushImagePolicy(policy)
    info, err := os.Stat(path)
    if err != nil { return scriptports.VerifiedArtifact{}, err }
    if info.Size() <= 0 || info.Size() > policy.MaxBytes {
        return scriptports.VerifiedArtifact{}, ErrVidRushImageTooLarge
    }
    data, err := os.ReadFile(path)
    if err != nil { return scriptports.VerifiedArtifact{}, err }
    mime := http.DetectContentType(data)
    verifiedPath := path
    if mime != "image/jpeg" && mime != "image/png" {
        canonical, canonicalMIME, canonicalErr := canonicalizeVidRushImageBytes(data, policy)
        if canonicalErr != nil { return scriptports.VerifiedArtifact{}, canonicalErr }
        tmp, createErr := os.CreateTemp("", "vidrush-canonical-*")
        if createErr != nil { return scriptports.VerifiedArtifact{}, createErr }
        verifiedPath = tmp.Name()
        if _, writeErr := tmp.Write(canonical); writeErr != nil {
            _ = tmp.Close(); _ = os.Remove(verifiedPath)
            return scriptports.VerifiedArtifact{}, writeErr
        }
        if closeErr := tmp.Close(); closeErr != nil {
            _ = os.Remove(verifiedPath)
            return scriptports.VerifiedArtifact{}, closeErr
        }
        data, mime = canonical, canonicalMIME
    }
    verified, err := VerifyVidRushImageBytes(candidate, data, mime, policy)
    if err != nil {
        if verifiedPath != path { _ = os.Remove(verifiedPath) }
        return scriptports.VerifiedArtifact{}, err
    }
    verified.LocalPath = verifiedPath
    verified.Candidate.LocalPath = verifiedPath
    return verified, nil
}
```

Punti da non perdere:

- un JPEG/PNG già valido **non viene ricodificato**: si verificano i byte
  esistenti;
- un WebP/GIF viene convertito in un temp, mai nel file originale;
- il temp viene rimosso se la verifica fallisce;
- il chiamante usa `verified.LocalPath`, non il path di input, per il
  finalizer.

### 4.4 `CanonicalizeVidRushImageFile` come shim

```go
func CanonicalizeVidRushImageFile(path string, policy VidRushImagePolicy) error {
    if isCASContentAddressPath(path) {
        return fmt.Errorf("vidrush image: refusing to mutate immutable CAS object %q", path)
    }
    data, err := os.ReadFile(path)
    if err != nil { return err }
    _, _, err = canonicalizeVidRushImageBytes(data, policy)
    return err
}
```

Non deve più scrivere. I chiamanti che si aspettavano la normalizzazione
in-place devono usare `canonicalizeVidRushImageBytes` e gestire il temp.

### 4.5 Test obbligatori

File: `internal/capabilities/scripts/vidrush/vidrush_image_validation_test.go`
(o il file di test già esistente per `VerifyVidRushImageFile`).

| Test | Input | Atteso |
|---|---|---|
| `TestIsCASContentAddressPathShardedLayout` | `cas/5a/50/<sha>` | `true` |
| `TestIsCASContentAddressPathRejectsInvertedLayout` | `cas/50/5a/<sha>` | `false` |
| `TestIsCASContentAddressPathRejectsMalformedHash` | 63 hex / `g` | `false` |
| `TestIsCASContentAddressPathRejectsOutsideRoot` | `/tmp/<sha>` | `false` |
| `TestVerifyVidRushImageFileDoesNotMutateCAS` | oggetto CAS reale | SHA e mtime invariati |
| `TestCanonicalizeVidRushImageFileRefusesCAS` | oggetto CAS | errore, nessuna scrittura |
| `TestVerifyVidRushImageFileConvertsWebPToTemp` | WebP | `LocalPath != input`, input invariato |

Il test SHA/mtime deve essere esplicito:

```go
before, _ := digest.SHA256File(path)
beforeInfo, _ := os.Stat(path)
_, err := VerifyVidRushImageFile(candidate, path, DefaultVidRushImagePolicy())
if err != nil { t.Fatal(err) }
after, _ := digest.SHA256File(path)
afterInfo, _ := os.Stat(path)
if before != after || !beforeInfo.ModTime().Equal(afterInfo.ModTime()) {
    t.Fatal("CAS object mutated by verification")
}
```

### 4.6 Verifica sul branch e sul deploy

```bash
cd refactored
git merge-base --is-ancestor bb7bd4e49 HEAD && echo "CAS branch in main"
go test ./internal/capabilities/scripts/vidrush -run 'CAS|Canonical|VerifyVidRushImageFile' -count=1
go test ./cmd/admin/internal/entityimages/... -count=1
```

Sul Worker, dopo il deploy:

```bash
sha256sum data/cas/5a/50/<sha>   # prima
# eseguire una verifica/lettura dell'asset
sha256sum data/cas/5a/50/<sha>   # dopo: identico
```

La prova "0 / 2290 corrotti" del report resta valida solo se la CAS non è
stata riscritta. Dopo il merge, ripetere il conteggio e allegarlo al ticket.

## 5. Criteri di accettazione

1. `git merge-base --is-ancestor bb7bd4e49 HEAD` esce 0 sullo SHA distribuito.
2. `isCASContentAddressPath` restituisce `true` sul layout reale
   `<root>/<2>/<2>/<sha>` e `false` sul layout invertito (test 4.5).
3. `VerifyVidRushImageFile` non modifica SHA/mtime di un oggetto CAS.
4. I 6 test di 4.5 sono verdi.
5. Il conteggio CAS corrotti resta 0 dopo un run che verifica immagini già
   pubblicate.

## 6. Rischi e rollback

- Il merge porta 6 commit, non solo il fix CAS: leggere i messaggi e i test
  (`62ac0ef46`, `7edff5d78`) prima del deploy. Non è un cherry-pick cieco.
- La conversione su temp consuma spazio in `/tmp`: il temp va rimosso anche
  sul path di errore; la retention non deve cancellarlo prima del finalizer.
- Rollback: `git revert` del merge o ripristino del file. La CAS non va
  "riparata" con una riscrittura: i byte originali sono l'autorità.

## 7. Dipendenze

- **04**: il mismatch `content_sha256` tra verdetto e materialization è lo
  stesso problema visto dal catalogo.
- **03**: il filtro di riuso deve accettare i verdetti deterministici, ma
  solo su byte integri.
- **12**: il canary deve verificare SHA/mtime prima e dopo.
