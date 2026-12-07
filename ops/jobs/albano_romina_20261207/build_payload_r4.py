#!/usr/bin/env python3
"""Build the r4 Al Bano / Romina payload (Giuseppe basso voice).

Base: the r3 six-scene payload (4 intro clips, 5 narration scenes + full
epilogue, 15 overlays/scene, image overlays, post-scene clips, BGM).

The r3 text was ~4,100 words, which at the requested 0.87x pace lands around
27-28 minutes. Each scene gets one closing paragraph on the meaning of the
facts already narrated, so the run lands in the requested 35-50 minute window
without inventing names, dates, places or numbers.
"""

from __future__ import annotations

import json
from datetime import datetime, timezone
from pathlib import Path

ROOT = Path(__file__).resolve().parents[3]
GENERATED = ROOT / "ops/jobs/generated"
BASE = GENERATED / "albano-romina-20261207-6scenes-r3-remy30.8c6d34da8236.json"
OUT = GENERATED / "albano-romina-20261207-6scenes-r4-giuseppe-basso.json"

RUN_ID = "albano-romina-20261207-6scenes-r4-giuseppe-basso"
MIN_DURATION_MS = 2_100_000  # 35 min
MAX_DURATION_MS = 3_000_000  # 50 min

# Closing paragraphs: meaning and context only, grounded in the facts already
# present in each r3 scene. No new names, dates, places, figures or quotes.
EXTRA = {
    "scene-1-incontro": (
        "Quello che colpisce, ripercorrendo quell'inizio, è la naturalezza con cui una "
        "vicenda privata si trasformò in un racconto pubblico. Il paese, il set, le canzoni "
        "e le fotografie finirono nello stesso orizzonte, e il pubblico imparò a riconoscere "
        "nei due giovani non soltanto una coppia di artisti, ma la prova che mondi lontani "
        "potevano incontrarsi. La Puglia contadina e la California del cinema non erano "
        "soltanto due geografie: erano due modi di immaginare il futuro. In Albano si poteva "
        "vedere la continuità di una famiglia e di un territorio; in Romina, la curiosità per "
        "ciò che stava oltre confine. La loro storia offriva a entrambi qualcosa che da soli "
        "non avrebbero avuto: una traduzione reciproca. Lui poteva raccontare il Sud a un "
        "pubblico internazionale senza rinunciare alle proprie radici; lei poteva portare "
        "nell'Italia del boom una familiarità con il mondo che non suonava come estraneità. "
        "La voce, in questo scambio, fu il primo linguaggio comune. Prima delle interviste, "
        "prima dei film, prima delle tournée, c'erano due timbri che si cercavano e che il "
        "pubblico riconobbe come complementari. La Libra, nata pochi anni dopo, appartiene "
        "alla stessa logica: prendere in mano le decisioni, non limitarsi a eseguire un "
        "copione scritto altrove. È un dettaglio che racconta il carattere del progetto più "
        "di qualunque dichiarazione. Da quel momento la coppia non fu soltanto un soggetto da "
        "fotografare, ma un'impresa che sceglieva repertorio, tempi e modi della propria "
        "presenza. E il matrimonio in piazza, con la gente arrivata anche dai paesi vicini, "
        "rese evidente che quella scelta riguardava una comunità intera. L'inizio, insomma, "
        "non fu una favola privata: fu una promessa pubblica, fatta di canzoni e di una vita "
        "che si sarebbe raccontata per decenni."
    ),
    "scene-2-duo": (
        "Il duo, visto da vicino, era un mestiere prima ancora che un'immagine. Le due voci "
        "non si limitavano ad alternarsi: si rispondevano, si coprivano, lasciavano spazio "
        "all'altra. È una differenza che il pubblico percepisce senza bisogno di spiegazioni. "
        "Una canzone cantata insieme può diventare una conversazione, e in quella "
        "conversazione ognuno conserva un carattere riconoscibile. Albano portava la spinta, "
        "la potenza, la capacità di chiudere una frase con decisione; Romina portava la luce, "
        "il contrasto, un modo di stare nella melodia che rendeva più leggero il peso della "
        "voce maschile. Il risultato non era la somma di due carriere, ma un equilibrio che "
        "sarebbe stato difficile ricostruire altrove. Le tournée e la televisione insegnarono "
        "al duo a misurarsi con pubblici diversi: chi conosceva ogni parola, chi arrivava per "
        "la prima volta, chi ascoltava in una lingua che non era la propria. La musica "
        "italiana di quegli anni viaggiava soprattutto attraverso i festival e i dischi, ma "
        "la coppia aggiunse un elemento visivo: due persone che si guardavano mentre "
        "cantavano, e che rendevano credibile sul palco ciò che raccontavano nel testo. "
        "Quella credibilità fu una risorsa anche quando il repertorio cambiò. Il duo poteva "
        "permettersi melodie semplici perché aveva una presenza scenica capace di sostenerle. "
        "E poteva permettersi di sperimentare perché il pubblico riconosceva comunque la "
        "voce comune. Ogni tappa internazionale, da questo punto di vista, non fu soltanto "
        "una conquista commerciale: fu la verifica che quel dialogo funzionava anche lontano "
        "da casa. Il successo arrivò perché la forma era chiara, ma la forma da sola non "
        "basta. Dietro c'erano prove, scelte di arrangiamento, una disciplina di lavoro che "
        "il pubblico non vede e che tiene insieme una carriera. Il duo visse di questa "
        "doppia natura: immagine immediata e costruzione paziente."
    ),
    "scene-3-sanremo": (
        "Sanremo, in quegli anni, era molto più di una gara. Era il momento in cui una "
        "canzone diventava un fatto collettivo: la si ascoltava una sera e il giorno dopo la "
        "si cantava ovunque. Per una coppia già conosciuta, salire su quel palco significava "
        "misurarsi con un rituale nazionale, non soltanto con una classifica. Felicità e Ci "
        "sarà appartengono a due momenti diversi di quella storia, ma entrambi mostrano la "
        "stessa capacità: trasformare una performance televisiva in un ricordo condiviso. Il "
        "piazzamento conta per la cronaca; la canzone conta per chi la ascolta anni dopo. Ed "
        "è quest'ultima parte che spiega la durata del duo. Accanto ai festival c'erano i "
        "dischi, i tour, i film costruiti sulle canzoni e una vita familiare che cresceva "
        "mentre il calendario professionale si riempiva. La macchina funzionava perché ogni "
        "elemento rimandava agli altri: una canzone portava a un film, un film a una "
        "tournée, una tournée a nuove canzoni. Ma quella stessa esposizione aveva un costo. "
        "Quando la vita privata diventa materiale pubblico, i confini si confondono, e le "
        "scelte personali vengono lette come parti di una narrazione. Negli anni d'oro questo "
        "meccanismo sembrava naturale, quasi una generosità del successo; più tardi avrebbe "
        "mostrato il suo lato più duro. Ripercorrere quel periodo significa quindi tenere "
        "insieme due immagini: la coppia che riempie i teatri e la famiglia che cerca di "
        "proteggere la propria intimità. La musica offriva una lingua comune anche quando "
        "la vita quotidiana chiedeva compromessi. Felicità, con il suo ritornello immediato, "
        "è rimasta il simbolo più semplice di quella fase; Ci sarà, più solenne, ne è stata "
        "la conferma. In mezzo ci sono gli album, le tournée e un pubblico che imparava le "
        "canzoni senza sapere nulla delle difficoltà dietro le quinte. Ed è forse questa "
        "distanza tra scena e retroscena il vero tema di quegli anni."
    ),
    "scene-4-crepa": (
        "C'è un punto in cui il racconto pubblico non riesce più a contenere il dolore "
        "privato. La scomparsa di Ylenia segna quel punto. Da allora ogni apparizione, ogni "
        "canzone e ogni silenzio vengono letti attraverso una domanda che non ha risposta. "
        "Non esiste una versione della storia che possa chiudere il caso, e nessuna "
        "narrazione può sostituire la ricerca di una figlia. Le scelte diverse di Albano e "
        "Romina vanno lette dentro questa impossibilità: parlare in pubblico o proteggere "
        "il silenzio non sono due modi di dimenticare, ma due modi di convivere con la stessa "
        "assenza. Il pubblico, abituato per anni a vedere la coppia sorridente, dovette "
        "imparare a distinguere la coppia artistica dalle persone. La fine della "
        "collaborazione, nel 1995, e la separazione legale negli anni successivi non furono "
        "un tradimento della storia precedente: furono il modo in cui due vite provarono a "
        "continuare dopo una frattura. L'ultima esibizione al Maracanã, davanti a Papa "
        "Giovanni Paolo II, resta un'immagine ambigua: un palcoscenico enorme, un pubblico "
        "immenso e, insieme, la sensazione di un commiato che forse nessuno stava "
        "guardando davvero. Da quel momento le carriere presero strade separate. Al Bano "
        "rimase dentro il circuito televisivo e teatrale; Romina costruì una vita nuova tra "
        "la televisione, la pittura e la memoria della figlia. Il racconto che il pubblico "
        "aveva amato non poteva più essere raccontato allo stesso modo. Eppure le canzoni "
        "continuarono a circolare, perché la loro forza non dipendeva dalla continuità della "
        "coppia. Questo capitolo è il più difficile da narrare senza scivolare nel "
        "dettaglio gratuito o nella sentenza. La cosa più onesta che si può fare è "
        "riconoscere ciò che è noto, rispettare ciò che non lo è e non pretendere che una "
        "storia pubblica spieghi una vita privata."
    ),
    "scene-5-ritorno": (
        "Tornare su un palco insieme, dopo tutto quello che era successo, non poteva "
        "significare ricominciare. Significava piuttosto riconoscere che una parte della "
        "propria storia apparteneva anche all'altra persona, e che quella parte poteva "
        "ancora essere condivisa davanti a un pubblico. La reunion di Mosca del 2013 va "
        "letta così: non come una riconciliazione sentimentale, ma come la riprova di un "
        "mestiere comune. Le due voci avevano continuato a esistere separatamente; rimetterle "
        "insieme richiedeva ascolto, misura e la capacità di lasciare spazio. Il pubblico "
        "rispose perché riconosceva non soltanto le canzoni, ma anche il modo in cui quelle "
        "canzoni erano nate. In sala c'erano persone che avevano seguito la coppia negli "
        "anni Ottanta e persone che l'avevano scoperta attraverso i genitori o i video. La "
        "stessa esibizione assumeva significati diversi a seconda di chi ascoltava. Questo "
        "è il punto in cui la storia smette di appartenere soltanto a due artisti e diventa "
        "un patrimonio condiviso. Al Bano e Romina hanno continuato a vivere vite separate: "
        "lui tra Cellino San Marco, la tenuta, i dischi e il teatro; lei tra gli Stati Uniti "
        "e la Puglia, tra la pittura e l'apicoltura. Ma il repertorio comune è rimasto "
        "disponibile, come una lingua che si può parlare di nuovo quando le circostanze lo "
        "permettono. Non è una soluzione dei conflitti del passato, e non cancella la "
        "scomparsa di Ylenia. È piuttosto la dimostrazione che una collaborazione artistica "
        "può sopravvivere alla fine di un matrimonio senza diventare una caricatura. Le "
        "tournée e le apparizioni televisive degli anni successivi hanno rinnovato quella "
        "possibilità, e hanno mostrato che il pubblico non chiedeva una favola: chiedeva di "
        "riascoltare quelle canzoni dalla voce di chi le aveva cantate per primo."
    ),
    "epilogo-finale": (
        "Resta da capire che cosa significhi, oggi, avvicinarsi a questa storia senza "
        "volerla semplificare. Non è soltanto la vicenda di due artisti che hanno venduto "
        "molti dischi: è anche il modo in cui una parte della musica italiana è entrata "
        "nelle case, nelle feste e nei ricordi di persone che non hanno mai conosciuto i "
        "protagonisti. Le canzoni hanno una vita propria, che continua anche quando gli "
        "autori smettono di essere una coppia. Ma quella vita non è indipendente dalla "
        "storia umana: ogni volta che Felicità o Sharazan vengono cantate, il pubblico "
        "porta con sé anche ciò che sa del resto. È una compresenza difficile da sciogliere, "
        "e forse è proprio questo che rende il caso interessante. La grande popolarità e il "
        "dolore privato non si annullano a vicenda. Il successo non ha protetto nessuno dalla "
        "perdita, e la perdita non ha cancellato la gioia che quelle canzoni avevano "
        "prodotto. Tenere insieme le due cose è l'unico modo di raccontare la storia senza "
        "mentire. Il resto appartiene al tempo: le nuove generazioni ascolteranno i brani "
        "senza conoscere tutte le date, oppure conosceranno le date e sentiranno le canzoni "
        "in modo diverso. In entrambi i casi, qualcosa passa. E forse l'eredità più vera non "
        "è una cifra né un primato, ma la possibilità di riconoscere una voce condivisa e "
        "di continuare a chiedersi che cosa le sia successo."
    ),
}


def main() -> None:
    base = json.loads(BASE.read_text(encoding="utf-8"))
    item = base["items"][0]
    params = item["script_params"]

    total = 0
    for segment in params["segments"]:
        extra = EXTRA.get(segment["id"])
        if extra:
            segment["source_text"] = segment["source_text"].rstrip() + "\n\n" + extra
        words = len(segment["source_text"].split())
        segment["target_words"] = words
        total += words

    params["target_words"] = total
    params["min_words"] = int(total * 0.95)
    params["min_duration_ms"] = MIN_DURATION_MS
    params["max_duration_ms"] = MAX_DURATION_MS

    base["correlation_id"] = RUN_ID
    item["id"] = RUN_ID
    item["output"]["render"]["drive_subfolder_name"] = RUN_ID

    OUT.write_text(json.dumps(base, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    print(f"wrote {OUT.relative_to(ROOT)}")
    print(f"generated_at {datetime.now(timezone.utc).isoformat()}")
    print(f"segments {len(params['segments'])} total_words {total} min_words {params['min_words']}")
    for segment in params["segments"]:
        print(f"  {segment['id']}: {segment['target_words']} words")
    print(f"window {MIN_DURATION_MS // 60000}-{MAX_DURATION_MS // 60000} min at {item['output']['tts_rate']}")


if __name__ == "__main__":
    main()
