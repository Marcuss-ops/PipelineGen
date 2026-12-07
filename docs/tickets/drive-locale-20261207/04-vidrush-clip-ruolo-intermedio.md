# 04 — Gli artefatti VidRush non-immagine restano deliverable e vanno su Drive

**Data:** 2026-12-07
**Priorità:** P2 (2 s per clip quando il provider esterno è attivo; oggi
`provider_policy` è spesso `disabled`, quindi il difetto è latente)
**Area:** `vidrush` materialization, `ArtifactDrivePolicy`
**Impatto:** ogni candidato VidRush che non sia un'immagine pubblicata
(es. clip da provider esterni) viene pubblicato su Drive in sincrono.
**Stato:** APERTO

## Causa

`internal/app/modules/vidrush/vidrush_materialization.go:207` applica
`artifact_role=intermediate` **solo** dentro
`if isPublishedImageCandidate(candidate)`. La funzione
(`internal/app/modules/vidrush/entity_image_provenance.go:130-137`)
riconosce solo `internet_images` e `image_generation`.

Qualunque altro candidato VidRush arriva al finalizer senza
`artifact_role`; `finalization.Role`
(`internal/capabilities/finalization/artifact_drive_policy.go:88-94`)
tratta un ruolo assente come `deliverable`, quindi la policy
`deliverables` lo pubblica comunque. È la scelta prudente, ma qui produce
un upload che nessuno legge: quei byte vengono consumati dal render locale o
dall'Objectstore.

## Fix

1. Classificare `RoleIntermediate` anche per gli artefatti VidRush
   non-immagine quando il payload non chiede una consegna esplicita
   (`RequireDrivePublication == false`). La classificazione deve stare nello
   stesso punto in cui oggi si marca l'immagine, non in un secondo ramo.
2. Se un provider specifico richiede Drive per contratto (es. un download
   link che il provider stesso espone), dichiararlo nel provider adapter,
   non lasciarlo al default.
3. Aggiungere un test che un candidato clip senza `RequireDrivePublication`
   produce una `Location{Provider: "objectstore"}` e zero chiamate
   `PublisherPort.Publish`.

## Criteri di accettazione

1. Con un provider clip attivo, `operation='drive_publish'` non cresce per
   gli artefatti VidRush non-immagine.
2. Overlay e final job consumano l'artefatto da Objectstore/CAS senza
   differenze di output.
3. Con `upload_to_drive: true` esplicito il comportamento storico resta
   invariato.

## Note

Il ticket [01](01-immagini-entita-upload-drive-sincrono.md) copre le
immagini: questo ticket copre la stessa policy per le altre famiglie di
artefatti. Conviene chiuderli con la stessa run di verifica.
