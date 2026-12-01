# Motion documentary forza il fill nero e posiziona male il marker

**Data:** 2026-12-01  
**Priorità:** P1 — colore caller ignorato e marker fuori canvas  
**Stato:** FIX DEPLOYATO — suite overlay verde

## Sintomi e prove

Nel frame r9 `scene-01-a` compare una barra gialla tagliata nell’angolo alto sinistro. I motion documentary scrivono inoltre fill nero sul layer testuale.

## Cause

1. `RenderingGen/renderinggen/internal/overlay/documentary_phrase_motion.go` assegna `text.Style.Fill = "#000000"`, sovrascrivendo il colore del caller.
2. Il calcolo del marker tratta `text.Position` come coordinate assolute. Per layer `ScreenSpace` il testo centrato usa coordinate locali attorno a `[0,0]`, perciò il marker finisce fuori posizione.

## Impatto

Il testo può restare nero anche con uno stile esplicito e i marker possono risultare fuori frame o tagliati. Il difetto è specifico ai motion documentari; non si deve certificare una motion solo perché appare nel piano.

## Mitigazione r10

Selezionare `phrase_motion_family: modern_apple` per evitare i motion documentari in questa consegna. Il payload deve comunque essere verificato sul video renderizzato.

## Correzione richiesta

Rispettare il fill già risolto dal caller (usare nero soltanto quando manca un colore esplicito) e convertire le coordinate del testo nel medesimo spazio di riferimento usato dal marker.

## Chiusura

Renderizzare casi documentari con fill chiaro e marker; confrontare coordinate e bounds nel frame e verificare che nessun marker sia tagliato.

## Risoluzione

RenderingGen mantiene il fill del caller e usa il nero soltanto come default quando il fill manca. Converte nel centro canvas soltanto layer ScreenSpace con offset `[0,0]`. Test per fill e posizionamento marker aggiunti; `go test ./internal/overlay -count=1` è passato. Il worker usa il nuovo binario.
