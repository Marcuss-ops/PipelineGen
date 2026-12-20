# P0 — Identità della finestra nei checkpoint dei render

**Aperto** · [Indice audit](AUDIT-DOPPI-PROCESSI.md)

Estende [SG-12](12-ripresa.md). [Il runner](../../../internal/capabilities/scripts/runner_fixed_render.go#L57-L82) invia SourceInMS, SourceOutMS, MaxDurationMS e PlacementIndex. Il [mapper](../../../internal/app/wiring/localizedrender/localized_render_request.go#L360-L395) usa la finestra e costruisce VariantKey. Il [fingerprint del checkpoint](../../../internal/capabilities/scripts/artifact_checkpoint_dual_write.go#L163-L212) omette quei quattro campi diretti. La [lettura](../../../internal/capabilities/scripts/artifact_checkpoint_resume.go#L135-L178) cerca per run, scena, clip e lingua. Il ramo staged alle righe 71–84 assegna il fingerprint corrente dopo il controllo variante codec. Due tagli ugualmente lunghi possono risultare indistinguibili se il resto degli input coincide. Nessun caso di MP4 errato osservato in questa verifica.

## Correzione
1. Costruire una scena con lo stesso clip ID due volte e intervalli 0–5 e 5–10 s. Mantenere identici testo, lingua, sorgente e stile. Confrontare chiave, fingerprint, staged e risultato dopo restart in entrambi gli ordini.
2. Usare RenderUnitKeyWithWindow e finestra effettiva normalizzata in lettura, scrittura, lookup staged e rimozione. Includere limite effettivo, placement e modalità che modificano i byte. Separare identità logica del posizionamento e contenuto condivisibile. In caso di errore di serializzazione disattivare riuso per quell'unità anziché usare digest ridotto.
3. Verificare il fingerprint salvato prima di assegnare quello corrente. Se staged è incompatibile, cercare un checkpoint valido della variante richiesta prima di rigenerare. Mantenere verifica SHA, profilo, GOP e invalidazione esplicita. Aumentare versione dei checkpoint. Migrare solo record dimostrabilmente equivalenti.
4. Test cold/warm, arresto dopo render e prima di upload, cambio di solo offset, stile e limite, identico replay e due inserimenti concorrenti. Accettare con contenuti corretti per entrambi i tagli, zero nuovi render per replay identico valido e rigenerazione limitata alla variante mancante.
