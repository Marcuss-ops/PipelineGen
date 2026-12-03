#!/usr/bin/env python3
"""Pulp Podcast — Gaspare Mutolo (Pulp #29) e Sigfrido Ranucci (Pulp #53).

One POST /api/clips/process job per source video, each publishing into its own
subfolder under the Drive folder "Ranucci" (Saggezza):

  Saggezza/Ranucci/18NBP_I8weV1Fd6zaHC4P7F7GSzxS5PnF
    ├─ eBbnEeqUz9s - Gaspare Mutolo (Pulp 29)      1h4C4ldJ_qdqRLar-nNgY5QZEhe1zJ4tD
    └─ 8mJGpfxSrPM - Sigfrido Ranucci (Pulp 53)    1D7-ku5KfYSjyb7YWRNw_dpjZLciZ7Udz

Contract notes (internal/capabilities/youtube/dto/types.go):
  * destination fields are nested under `destination`; top-level group /
    folder_id / ... are rejected by ExtractRequest.UnmarshalJSON;
  * `destination.folder_id` + `create_subfolder:false` publishes flat into
    that subfolder (the per-video split is one folder per job);
  * segment times accept MM:SS or HH:MM:SS (pkg/textutil.ParseTimestamp);
  * clip ids are deterministic (yt_<videoID>_<startSec>_<endSec>_v1), so a
    re-run UPSERTs instead of duplicating assets.

Usage (token injected by scripts/with-velox-auth):
  scripts/with-velox-auth python3 ops/jobs/pulp_ranucci_20261203/run.py
  ... --source mutolo|ranucci   # one video only
  ... --build-only              # write payloads, no submission
  ... --no-wait                 # submit only, exit after ACK
"""

from __future__ import annotations

import argparse
import json
import os
import sys
import time
import urllib.error
import urllib.request
from pathlib import Path

BASE = os.environ.get("VELOX_BASE_URL", "http://127.0.0.1:8000").rstrip("/")
TOKEN = os.environ.get("VELOX_ADMIN_TOKEN", "").strip()
JOB_DIR = Path(__file__).resolve().parent
RANUCCI_FOLDER_ID = "18NBP_I8weV1Fd6zaHC4P7F7GSzxS5PnF"

# (start, end, name, vector_description, summary)
SOURCES = [
    {
        "slug": "mutolo",
        "id": "eBbnEeqUz9s",
        "title": "Cosa Nostra con l’ex Sicario di Totò Riina Gaspare Mutolo | Pulp Podcast #29",
        "channel": "Pulp Podcast",
        "destination_folder_id": "1h4C4ldJ_qdqRLar-nNgY5QZEhe1zJ4tD",
        "destination_folder_name": "eBbnEeqUz9s - Gaspare Mutolo (Pulp 29)",
        "hooks": [
            ("00:00", "00:10", "Hook: La confessione dei 29 omicidi",
             "Gaspare Mutolo, confessione omicidi, 29 vittime, sicario Cosa Nostra, Totò Riina",
             "Gaspare Mutolo ammette di aver commesso personalmente tra i 28 e i 29 omicidi, oltre ad altri in concorso."),
            ("00:10", "00:24", "Hook: L'ordine di Totò Riina sui giubbotti antiproiettile a Napoli",
             "Totò Riina, Napoli, camorra, giubbotti antiproiettile, ordini esecuzione, spari al petto",
             "Mutolo riferisce l'ordine spietato di Totò Riina di sparare al petto per uccidere sul colpo durante la faida napoletana."),
            ("00:27", "00:41", "Hook: Il sequestro di Silvio Berlusconi fermato nel garage",
             "Sequestro Silvio Berlusconi, Milano 2, Gaspare Mutolo, Ninni Badalamenti, garage, rapimento annullato",
             "Gaspare Mutolo rivela di essere stato già appostato in un garage pronto a rapire Silvio Berlusconi prima dello stop improvviso."),
            ("05:36", "05:50", "Hook: La testata all'Ucciardone per difendere Totò Riina",
             "Carcere Ucciardone, Palermo, Gaspare Mutolo, Totò Riina, rissa ora d'aria, testata, fedeltà",
             "Mutolo racconta di aver colpito con una testata un detenuto che aveva litigato con Totò Riina durante l'ora d'aria."),
            ("12:52", "13:06", "Hook: Il giuramento con la santina e il codice sulle donne",
             "Affiliazione Cosa Nostra, santina bruciata, Marano di Napoli, Lorenzo Nuvoletta, codice d'onore, donne",
             "Durante la pungitura a Marano di Napoli, a Mutolo viene spiegato che mancare di rispetto a una donna comporta lo strangolamento."),
            ("34:17", "34:31", "Hook: Il rifiuto di tradire Rosario Riccobono davanti a Riina",
             "Gaspare Mutolo, Totò Riina, Rosario Riccobono, Partanna Mondello, tradimento, fedeltà mafiosa",
             "Mutolo riferisce di aver detto a Riina di essere pronto a buttarsi a mare pur di non tradire il suo capo Rosario Riccobono."),
            ("48:15", "48:28", "Hook: L'accordo tra Marcello Dell'Utri e la mafia per salvare Berlusconi",
             "Marcello Dell'Utri, Silvio Berlusconi, patto mafia, sequestro annullato, Cosa Nostra, Milano",
             "Secondo Mutolo, il sequestro di Silvio Berlusconi saltò perché Marcello Dell'Utri scese a patti con i boss siciliani."),
            ("63:04", "63:18", "Hook: Perché Gaspare Mutolo decise di pentirsi",
             "Gaspare Mutolo, collaboratore di giustizia, Giovanni Falcone, Paolo Borsellino, pentimento, disumanità mafia",
             "Gaspare Mutolo spiega di aver iniziato a collaborare con Falcone e Borsellino dopo aver capito che la mafia aveva perso ogni umanità."),
            ("105:36", "105:49", "Hook: La scomparsa dei fascicoli processuali in Cassazione",
             "Corte di Cassazione, Roma, processi scomparsi, cancellieri corrotti, mafia, magistratura",
             "Gaspare Mutolo denuncia la sparizione pilotata di fascicoli processuali negli uffici della Cassazione a Roma."),
            ("109:24", "109:38", "Hook: Il rimprovero della figlia sulle bambole dal carcere",
             "Gaspare Mutolo, figlia, carcere, paternità, regali, Fedez, pentimento familiare",
             "Mutolo commuove Fedez raccontando la frase della figlia che avrebbe preferito avere un padre presente piuttosto che tante bambole dal carcere."),
        ],
        "clips": [
            ("03:57", "04:55", "L'ingresso nella cella di Totò Riina all'Ucciardone",
             "Carcere Ucciardone, Totò Riina, Rocco Semilia Testa di Ferro, Gaspare Mutolo, carisma mafioso, detenzione",
             "Grazie alla fama di detenuto omertoso, Mutolo viene accolto nella cella di Totò Riina restando immediatamente colpito dal suo carisma."),
            ("05:08", "06:05", "La difesa di Totò Riina durante l'ora d'aria e l'isolamento",
             "Totò Riina, Gaspare Mutolo, Ucciardone, rissa passeggio, testata, isolamento, celle di punizione",
             "Dopo aver visto Riina in difficoltà in un alterco verbale, Mutolo aggredisce l'avversario finendo in isolamento e guadagnandosi la fiducia del boss."),
            ("12:52", "13:46", "Il rito della pungitura a Marano e l'alleanza con Michele Zaza",
             "Affiliazione Cosa Nostra, santina, Marano di Napoli, Salvatore Zaza, Michele Zaza, Lorenzo Nuvoletta, codice d'onore",
             "Mutolo descrive il suo rito di affiliazione a Marano di Napoli e la nascita dell'asse tra i corleonesi e i contrabbandieri napoletani."),
            ("13:55", "14:48", "Gli omicidi a Napoli e gli ordini spietati di Totò Riina",
             "Omicidi Napoli, Totò Riina, Stefano Giaconia, giubbotti antiproiettile, esecuzioni mafiose, camorra",
             "Mutolo racconta le missioni di fuoco a Napoli e le istruzioni di Riina di sparare al petto e alla testa per uccidere sul colpo."),
            ("22:45", "23:43", "La grazia concessa al vecchio boss Vincenzo Nicoletti",
             "Vincenzo Nicoletti, Pallavicino, Rosario Riccobono, codice d'onore, agguato risparmiato, vecchia mafia",
             "Mutolo rievoca l'episodio in cui lui e Riccobono decisero di risparmiare l'anziano boss ferito Vincenzo Nicoletti fuori da un bar di Pallavicino."),
            ("24:06", "25:00", "Il conteggio delle 29 vittime e il primo omicidio",
             "29 omicidi, Gioacchino Mansueto, Salvatore Lo Piccolo, Ucciardone, vendetta, esecuzione mafiosa",
             "Mutolo quantifica in 29 gli omicidi commessi personalmente e descrive il primo delitto eseguito insieme a Salvatore Lo Piccolo."),
            ("33:56", "34:53", "Il rifiuto di tradire Rosario Riccobono",
             "Gaspare Mutolo, Rosario Riccobono, Totò Riina, latitanza, lealtà, Partanna Mondello",
             "Invitato da Riina a prendere le distanze da Riccobono, Mutolo si rifiuta nettamente dichiarandosi pronto a morire piuttosto che tradirlo."),
            ("39:13", "40:12", "Il Papello, il 41-bis e le stragi del 1993",
             "Papello, trattativa Stato-mafia, articolo 41-bis, legge Rognoni-La Torre, stragi 1993, via dei Georgofili",
             "Spiegazione delle richieste contenute nel Papello di Riina per abolire il 41-bis e i sequestri patrimoniali, sfociate negli attentati del 1993."),
            ("46:55", "47:51", "L'organizzazione del sequestro di Silvio Berlusconi a Milano 2",
             "Sequestro Silvio Berlusconi, Milano 2, Stefano Bontate, Gaetano Badalamenti, Gaspare Mutolo, gruppo fuoco",
             "Mutolo racconta i preparativi operativi a Milano per rapire Silvio Berlusconi su mandato di Stefano Bontate e Gaetano Badalamenti."),
            ("48:06", "49:04", "Lo stop al rapimento dopo l'accordo con Marcello Dell'Utri",
             "Ninni Badalamenti, Silvio Berlusconi, Marcello Dell'Utri, Vito Ciancimino, Palermo, accordo mafia imprenditoria",
             "Dopo otto giorni di appostamento, l'ordine di sequestro viene revocato grazie all'intesa raggiunta tramite Marcello Dell'Utri."),
            ("50:55", "51:54", "Da Sicilia Libera a Forza Italia: il nuovo referente politico dei clan",
             "Forza Italia, Sicilia Libera, Leoluca Bagarella, Marcello Dell'Utri, Salvo Lima, cugini Salvo, Prima Repubblica",
             "Dopo la fine della DC e l'omicidio di Salvo Lima, i boss abbandonano il progetto separatista di Bagarella per convogliare i voti su Forza Italia."),
            ("59:47", "60:41", "Il Maxiprocesso di Palermo e la fiducia nella Cassazione di Carnevale",
             "Maxiprocesso Palermo, Alfonso Giordano, Corrado Carnevale ammazzasentenze, Corte di Cassazione, condanne mafia",
             "Mutolo spiega perché i boss affrontarono serenamente il primo grado del Maxiprocesso, confidando nell'annullamento in Cassazione da parte di Corrado Carnevale."),
            ("63:04", "63:55", "La decisione di collaborare con Falcone e Borsellino",
             "Gaspare Mutolo, Giovanni Falcone, Paolo Borsellino, pentimento, confronto Totò Riina, disumanità Cosa Nostra",
             "Mutolo respinge l'accusa di essersi pentito per paura del carcere, spiegando di aver rotto con Cosa Nostra per il disgusto verso le stragi interne."),
            ("82:03", "82:59", "La massoneria siciliana e il sequestro di Luciano Cassina",
             "Massoneria Sicilia, Cavalieri del Santo Sepolcro, conte Arturo Cassina, Luciano Cassina, sequestro 1971, Totò Riina",
             "Mutolo definisce i massoni come i mediatori tra mafia e istituzioni, ricordando il sequestro di Luciano Cassina organizzato da Riina nel 1971."),
            ("108:49", "109:43", "Il messaggio a Fedez sulla paternità e il ricordo della figlia",
             "Gaspare Mutolo, Fedez, paternità, figlia, detenzione, famiglia, separazione",
             "In chiusura di puntata, Mutolo condivide con Fedez un consiglio intimo sulla presenza paterna ripensando alle parole della propria figlia."),
        ],
    },
    {
        "slug": "ranucci",
        "id": "8mJGpfxSrPM",
        "title": "Chi sono i “padroni”? con Sigfrido Ranucci | Pulp Podcast #53",
        "channel": "Pulp Podcast",
        "destination_folder_id": "1D7-ku5KfYSjyb7YWRNw_dpjZLciZ7Udz",
        "destination_folder_name": "8mJGpfxSrPM - Sigfrido Ranucci (Pulp 53)",
        "hooks": [
            ("00:13", "00:27", "Hook: L'attentato contro Ranucci per fermare un'inchiesta",
             "Sigfrido Ranucci, attentato, bomba, indagini, inchiesta Report, camorra, interessi imprenditoriali",
             "Sigfrido Ranucci rivela che gli sviluppi investigativi collegano l'ordigno esploso sotto casa sua al tentativo di fermare un'inchiesta."),
            ("02:20", "02:35", "Hook: L'invidia di Ranucci per l'intervista a Giorgia Meloni",
             "Sigfrido Ranucci, Giorgia Meloni, intervista Pulp Podcast, Report, giornalismo, Palazzo Chigi",
             "Ranucci ammette di provare invidia per l'intervista ottenuta dal podcast con Giorgia Meloni, che evita invece le domande di Report."),
            ("12:38", "12:51", "Hook: Il record delle 240 querele subite da Ranucci",
             "Sigfrido Ranucci, 240 querele, atti di citazione, Silvio Berlusconi, libertà di stampa, processi",
             "Ranucci dichiara di aver accumulato fino a 240 tra querele e atti di citazione, superando i procedimenti lamentati da Berlusconi."),
            ("14:37", "14:51", "Hook: Il record europeo di minacce ai giornalisti in Italia",
             "Ossigeno per l'Informazione, 716 minacce, giornalisti italiani, record europeo, intimidazioni, libertà di stampa",
             "Citando il rapporto Ossigeno, Ranucci denuncia il primato europeo dell'Italia con 716 episodi di minacce contro i cronisti."),
            ("19:42", "19:56", "Hook: La pensionata di Riccione che scatenò la fake news sul Covid",
             "Fake news Covid-19, laboratorio Wuhan, TG Leonardo RAI, Riccione, disinformazione social, paziente zero",
             "Ranucci svela che la diffusione virale del vecchio servizio RAI sul coronavirus di Wuhan partì da una donna di 76 anni di Riccione."),
            ("27:33", "27:48", "Hook: Chi c'è davvero dietro la pagina social Esperia",
             "Esperia, Pietro Dettori, Davide Casaleggio, fiduciaria Milano, Zavalani, Palazzo Chigi, proprietà media",
             "Ranucci rivela gli assetti societari schermati da una fiduciaria dietro la pagina Esperia, tra ex uomini di Casaleggio e staff governativo."),
            ("32:48", "33:02", "Hook: Il Mossad e il caso Eternit nei file Epstein",
             "Epstein Files, Mossad, strage Eternit, Casale Monferrato, Stephan Schmidheiny, Cassazione, amianto",
             "Dalle email collegate ai file Epstein emerge il coinvolgimento del Mossad da parte dei vertici Eternit per evitare la condanna in Cassazione."),
            ("35:18", "35:32", "Hook: Fedez racconta di essere stato spiato dal Mossad",
             "Fedez, Mossad, intercettazioni, SIAE, Soundreef, spionaggio, diritto d'autore",
             "Fedez rivela di essere stato intercettato tramite servizi legati al Mossad durante la sua battaglia contro il monopolio della SIAE."),
            ("48:17", "48:31", "Hook: La morte improvvisa di Carmine Gallo prima del processo",
             "Carmine Gallo, Equalize, Protocollo Farfalla, Falange Armata, morte sospetta, servizi segreti, dossieraggio",
             "Fedez e Ranucci discutono della morte improvvisa dell'ex superpoliziotto Carmine Gallo una settimana prima di testimoniare."),
            ("51:01", "51:15", "Hook: Fedez scopre in diretta di essere nei dossier di Equalize",
             "Equalize, Carmine Pazzali, accessi abusivi banche dati, Fedez, dossieraggio, spionaggio Milano",
             "Sigfrido Ranucci conferma in diretta a Fedez che anche il suo nome compare negli archivi violati dal gruppo Equalize."),
            ("63:04", "63:18", "Hook: L'eugenetica dell'operaio nei magazzini Amazon di Bezos",
             "Jeff Bezos, Amazon, controllo lavoratori, gamification, telecamere magazzini, diritti sindacali",
             "Ranucci descrive il sistema di sorveglianza e competizione algoritmica imposto agli operai nei centri logistici di Jeff Bezos."),
            ("70:13", "70:28", "Hook: L'esplosione della bomba sotto casa di Sigfrido Ranucci",
             "Sigfrido Ranucci, 16 ottobre, ordigno esplosivo, attentato casa, auto distrutte, Roma",
             "Sigfrido Ranucci rievoca gli istanti in cui un ordigno esplose davanti al cancello di casa sua distruggendo due automobili."),
        ],
        "clips": [
            ("02:20", "03:17", "L'intervista a Giorgia Meloni e l'inchiesta sul padre",
             "Sigfrido Ranucci, Giorgia Meloni, Franco Meloni, clan Senese, narcotraffico, intervista Pulp Podcast, referendum",
             "Ranucci commenta l'intervista di Fedez a Giorgia Meloni, sottolineando come la Premier sfugga alle domande di Report anche sulle vicende legate al padre."),
            ("05:34", "06:27", "Da Tangentopoli alle riforme sulla giustizia di Berlusconi",
             "Tangentopoli, Bettino Craxi, Silvio Berlusconi, Cesare Previti, Oscar Luigi Scalfaro, riforma Castelli, leggi ad personam",
             "Ricostruzione storica della reazione della classe politica dopo Tangentopoli, dal veto di Scalfaro su Previti alle riforme per depotenziare i magistrati."),
            ("08:03", "08:59", "Gli effetti della Riforma Cartabia: improcedibilità e anonimato",
             "Riforma Cartabia, improcedibilità, Corte d'Appello, Corte di Cassazione, oblio giudiziario, prescrizione processuale",
             "Ranucci analizza le conseguenze dell'improcedibilità introdotta dalla legge Cartabia, che estingue i processi oltre i termini garantendo l'anonimato agli imputati."),
            ("12:38", "13:31", "Le 240 querele temerarie e il processo con Giancarlo Giorgetti",
             "Sigfrido Ranucci, 240 querele, querele temerarie, Tribunale Varese, Giancarlo Giorgetti, Attilio Fontana, RAI",
             "Con 240 procedimenti subiti e la fedina penale ancora pulita, Ranucci cita il processo a Varese nato dalla denuncia del ministro Giorgetti."),
            ("14:01", "14:56", "I 30 giornalisti uccisi in Italia e il record di intimidazioni",
             "Giornalisti uccisi Italia, Ilaria Alpi, Miran Hrovatin, scorta giornalisti, rapporto Ossigeno, 716 minacce, libertà di stampa",
             "Bilancio drammatico sulla libertà di informazione in Italia: 30 cronisti assassinati dal dopoguerra, 29 sotto scorta e il primato europeo per minacce."),
            ("19:42", "20:36", "Come nacque a Riccione la bufala sul laboratorio di Wuhan",
             "Disinformazione Covid-19, laboratorio Wuhan, TG Leonardo 2015, Riccione, Mark Zuckerberg, algoritmi social",
             "L'inchiesta di Report sul 'paziente zero' della fake news sul coronavirus cinese: una pensionata di Riccione che condivise un vecchio servizio RAI del 2015."),
            ("22:03", "22:57", "I finanziamenti dell'oligarca russo Malofeev alle destre europee",
             "Konstantin Malofeev, oligarca russo, Vladimir Putin, embargo Crimea, fondazioni ultracristiane USA, Giorgio Mottola, estrema destra Europa",
             "Ranucci spiega come l'oligarca russo Malofeev aggirò l'embargo dopo la Crimea triangolando fondi attraverso fondazioni americane verso movimenti sovranisti europei."),
            ("27:17", "28:09", "La proprietà schermata della pagina social Esperia",
             "Esperia, fiduciaria Milano, Grande Oriente d'Italia, Pietro Dettori, Davide Casaleggio, Zavalani, Palazzo Chigi, Wired",
             "L'indagine sull'assetto proprietario di Esperia rivela quote intestate tramite fiduciaria a Pietro Dettori, Zavalani e alla compagna del social media manager di Palazzo Chigi."),
            ("30:42", "31:38", "Chi è Peter Thiel: Palantir, sorveglianza e cattura di Bin Laden",
             "Peter Thiel, Palantir, sorveglianza digitale, intelligence USA, Osama Bin Laden, LinkedIn, PayPal, tracciamento dati",
             "Ritratto di Peter Thiel, fondatore di Palantir e pioniere dell'analisi predittiva dei dati usata dalle polizie e dall'intelligence americana."),
            ("32:48", "33:42", "I file Epstein e il ruolo del Mossad nel processo Eternit",
             "Epstein Files, Mossad, caso Eternit, Casale Monferrato, Stephan Schmidheiny, Corte di Cassazione, risarcimenti amianto",
             "Dalle carte legate a Jeffrey Epstein emerge l'intervento dei servizi israeliani del Mossad per evitare la condanna definitiva del magnate Eternit in Cassazione."),
            ("35:04", "35:49", "Fedez racconta lo spionaggio del Mossad ai tempi della SIAE",
             "Fedez, SIAE, Soundreef, inchiesta L'Espresso, Mossad, intercettazioni illegali, diritto d'autore",
             "Fedez rievoca lo scandalo emerso da un'inchiesta dell'Espresso in cui i vertici SIAE ammisero di aver incaricato il Mossad di spiare lui e i fondatori di Soundreef."),
            ("40:47", "41:44", "Il consorzio mafioso lombardo nel caso Hydra e i subappalti",
             "Processo Hydra, Lombardia, consorzio mafioso, ATI criminale, subappalti, morti sul lavoro, concorrenza sleale",
             "Ranucci analizza il modello imprenditoriale delle mafie unite nel processo Hydra in Lombardia e l'impatto devastante su appalti e sicurezza sul lavoro."),
            ("43:32", "44:23", "Il pentito di Hydra Gioacchino Amico e i contatti politici",
             "Gioacchino Amico, collaboratore di giustizia, processo Hydra, clan Senese, Fratelli d'Italia, inchiesta Report",
             "Tommaso Ricciardelli e Ranucci citano le rivelazioni del pentito Gioacchino Amico sui tentativi di avvicinare collaboratrici di esponenti di Fratelli d'Italia."),
            ("48:17", "49:16", "La morte di Carmine Gallo tra Equalize e Falange Armata",
             "Carmine Gallo, Equalize, Falange Armata, Protocollo Farfalla, servizi segreti, testimone chiave, decesso",
             "Approfondimento sulla tempistica sospetta della morte di Carmine Gallo, avvenuta pochi giorni prima della sua deposizione sui legami tra servizi segreti e Falange Armata."),
            ("50:52", "51:43", "I dossier illegali di Equalize su Fedez e il caso Tavaroli",
             "Equalize, accessi abusivi banche dati, Fedez, dossieraggio, Giuliano Tavaroli, Telecom Pirelli, Marco Tronchetti Provera",
             "Ranucci conferma a Fedez la presenza del suo nome negli archivi violati da Equalize, paragonando il sistema allo scandalo Telecom-Tavaroli."),
            ("57:04", "57:55", "La dipendenza tecnologica europea: il caso Albanese e gli F-35",
             "Francesca Albanese, ONU, Gaza, Donald Trump, blocco carte credito, caccia F-35, Groenlandia, NATO, sovranità tecnologica",
             "Ranucci illustra la sudditanza tecnologica e finanziaria dell'Europa verso gli USA attraverso le sanzioni subite da Francesca Albanese e i limiti operativi degli F-35."),
            ("63:04", "63:54", "Jeff Bezos e il controllo algoritmico sugli operai Amazon",
             "Jeff Bezos, Amazon, controllo dipendenti, gamification, telecamere, dossieraggio sindacale, automazione robot",
             "Ritratto critico del modello lavorativo di Amazon, basato su telecamere, gamification competitiva, monitoraggio delle pause e sostituzione robotica."),
            ("65:52", "66:45", "La svolta del Washington Post di Bezos sotto Donald Trump",
             "Jeff Bezos, Washington Post, Donald Trump, Arabia Saudita, censura vignetta Pulitzer, licenziamenti giornalisti, intelligenza artificiale",
             "Ranucci racconta il cambio di linea del Washington Post dopo gli accordi tra Bezos e Trump, tra censure editoriali, licenziamenti e articoli scritti con l'IA."),
            ("70:13", "71:10", "Il racconto dell'attentato con ordigno davanti casa di Ranucci",
             "Sigfrido Ranucci, 16 ottobre, ordigno esplosivo, Roma, auto GPL, attentato casa, figlia Ranucci",
             "La cronaca dettagliata dell'esplosione avvenuta il 16 ottobre davanti all'abitazione di Ranucci e il rischio sfiorato per la presenza di due auto a gas."),
            ("74:54", "75:50", "La pista investigativa dietro la bomba: camorra, politica e deep state",
             "Attentato Ranucci, Procura di Roma, camorra, deep state, inchiesta Report, intimidazione mafiosa",
             "Ranucci spiega che gli ultimi sviluppi investigativi collegano l'attentato al tentativo di bloccare un'inchiesta su intrecci tra camorra, politica e deep state."),
            ("78:40", "79:33", "Fedez risponde alla causa milionaria di Paolo Zampolli",
             "Fedez, Paolo Zampolli, Epstein Files, New York Times, ICE, causa milionaria, Cipriani Milano, Pulp Podcast",
             "Nella scena post-credit Fedez replica duramente alla causa milionaria intentata da Paolo Zampolli dopo la puntata dedicata ai suoi legami negli Epstein Files."),
        ],
    },
]


def split_vector(vector: str) -> list[str]:
    seen: set[str] = set()
    out: list[str] = []
    for part in vector.split(","):
        token = part.strip()
        if not token or token.lower() in seen:
            continue
        seen.add(token.lower())
        out.append(token)
    return out


def segment(src: dict, row: tuple[str, str, str, str, str], category: str) -> dict:
    start, end, name, vector, summary = row
    return {
        "start": start,
        "end": end,
        "name": name,
        "category": category,
        "source_title": src["title"],
        "source_channel": src["channel"],
        "summary": summary,
        "topics": split_vector(vector),
    }


def build_segments(src: dict) -> list[dict]:
    segments = [segment(src, row, "hook") for row in src["hooks"]]
    segments.extend(segment(src, row, "podcast") for row in src["clips"])
    return segments


def build_payload(src: dict) -> dict:
    return {
        "url": f"https://www.youtube.com/watch?v={src['id']}",
        "strategy": "verify",
        "concurrency": 3,
        "force_keyframes": True,
        "keep_audio": True,
        "write_summary": True,
        "require_transcript_ready": True,
        "destination": {"folder_id": src["destination_folder_id"], "create_subfolder": False},
        "segments": build_segments(src),
    }


def http(method: str, path: str, body: dict | None = None,
         headers: dict | None = None, timeout: int = 180) -> dict:
    data = None
    hdrs = {"X-Velox-Admin-Token": TOKEN}
    if body is not None:
        data = json.dumps(body).encode()
        hdrs["Content-Type"] = "application/json"
    hdrs.update(headers or {})
    req = urllib.request.Request(BASE + path, data=data, headers=hdrs, method=method)
    try:
        with urllib.request.urlopen(req, timeout=timeout) as resp:
            raw = resp.read().decode()
    except urllib.error.HTTPError as exc:
        detail = exc.read().decode(errors="ignore")
        raise SystemExit(f"HTTP {exc.code} {method} {path}: {detail}") from None
    return json.loads(raw) if raw.strip() else {}


def load(path: Path) -> dict | None:
    try:
        return json.loads(path.read_text())
    except (OSError, json.JSONDecodeError):
        return None


def save(path: Path, body: object) -> None:
    path.write_text(json.dumps(body, indent=2, ensure_ascii=False) + "\n")


def poll(src: dict, job_id: str, timeout: int, interval: int) -> dict:
    deadline = time.time() + timeout
    last = None
    log_path = JOB_DIR / "poll.log"
    while time.time() < deadline:
        body = http("GET", f"/api/jobs/{job_id}/full")
        status = body.get("status") or (body.get("job") or {}).get("status") or "UNKNOWN"
        line = (
            f"{time.strftime('%H:%M:%S')} {src['slug']} {status} "
            f"{body.get('progress')} {body.get('current_detail', '')}"
        )
        if line != last:
            with log_path.open("a") as fh:
                fh.write(line + "\n")
            last = line
        save(JOB_DIR / f"job.{src['slug']}.latest.json", body)
        if status in {"SUCCEEDED", "INDEX_PENDING", "FAILED", "CANCELLED", "DEAD_LETTER"}:
            return body
        time.sleep(interval)
    return {"status": "TIMEOUT", "job_id": job_id}


def write_results(src: dict, body: dict) -> dict:
    items = (body.get("result") or {}).get("items") or []
    rows = [
        {
            "asset_id": item.get("id"),
            "name": item.get("name"),
            "start": item.get("start"),
            "end": item.get("end"),
            "duration_seconds": item.get("duration_seconds"),
            "status": item.get("status"),
            "local_path": item.get("local_path"),
            "size_bytes": item.get("size_bytes"),
            "content_sha256": item.get("content_sha256"),
            "drive_file_id": item.get("drive_file_id"),
            "drive_link": item.get("drive_link"),
            "drive_folder_id": item.get("drive_folder_id"),
        }
        for item in items
    ]
    result = {
        "video_id": src["id"],
        "video_url": f"https://www.youtube.com/watch?v={src['id']}",
        "title": src["title"],
        "job_id": body.get("id") or (body.get("job") or {}).get("id"),
        "job_status": body.get("status") or (body.get("job") or {}).get("status"),
        "destination_folder_id": src["destination_folder_id"],
        "destination_folder_name": src["destination_folder_name"],
        "requested": len(build_segments(src)),
        "processed": sum(1 for r in rows if r["status"] == "processed"),
        "failed": sum(1 for r in rows if r["status"] not in ("processed", "skipped")),
        "with_drive_file": sum(1 for r in rows if r["drive_file_id"]),
        "assets": rows,
    }
    save(JOB_DIR / f"results.{src['slug']}.json", result)
    return result


def main() -> int:
    parser = argparse.ArgumentParser()
    parser.add_argument("--source", choices=["mutolo", "ranucci", "all"], default="all")
    parser.add_argument("--build-only", action="store_true")
    parser.add_argument("--no-wait", action="store_true")
    parser.add_argument("--timeout", type=int, default=10800)
    parser.add_argument("--interval", type=int, default=20)
    args = parser.parse_args()

    sources = [s for s in SOURCES if args.source in ("all", s["slug"])]
    payloads = {}
    for src in sources:
        payload = build_payload(src)
        payloads[src["slug"]] = payload
        save(JOB_DIR / f"payload.{src['slug']}.json", payload)
        print(
            f"built {src['id']}: {len(payload['segments'])} segments "
            f"({len(src['hooks'])} hook + {len(src['clips'])} clip) -> "
            f"{src['destination_folder_name']}"
        )

    if args.build_only:
        return 0

    if not TOKEN:
        print("VELOX_ADMIN_TOKEN missing — run under scripts/with-velox-auth", file=sys.stderr)
        return 2

    for src in sources:
        slug = src["slug"]
        submission_path = JOB_DIR / f"submission.{slug}.json"
        submission = load(submission_path) or {}
        job_id = submission.get("job_id")
        if job_id:
            existing = load(JOB_DIR / f"job.{slug}.latest.json") or {}
            if (existing.get("status") or "") in {"SUCCEEDED", "INDEX_PENDING"}:
                print(f"skip {slug}: already {existing.get('status')} ({job_id})")
                continue
        if not job_id:
            ack = http(
                "POST",
                "/api/clips/process",
                payloads[slug],
                {"Idempotency-Key": f"pulp-ranucci-20261203-{src['id']}-v1"},
            )
            job_id = ack.get("job_id")
            if isinstance(job_id, dict):
                job_id = job_id.get("id")
            if not job_id:
                raise SystemExit(f"no job_id in ACK for {slug}: {ack}")
            save(
                submission_path,
                {
                    "video_id": src["id"],
                    "job_id": job_id,
                    "requested": len(payloads[slug]["segments"]),
                    "destination_folder_id": src["destination_folder_id"],
                    "ack": ack,
                },
            )
            print(f"submitted {slug}: {job_id} ({len(payloads[slug]['segments'])} clips)")

        if args.no_wait:
            continue

        body = poll(src, job_id, args.timeout, args.interval)
        status = body.get("status") or (body.get("job") or {}).get("status")
        print(f"{slug}: {status} ({job_id})")
        result = write_results(src, body)
        print(json.dumps({k: result[k] for k in (
            "requested", "processed", "failed", "with_drive_file")}, indent=2))

    manifest = {
        "date": "2026-12-03",
        "project": "Ranucci",
        "kind": "youtube_clip.extract",
        "destination_folder_id": RANUCCI_FOLDER_ID,
        "destination_folder_name": "Ranucci",
        "sources": [],
    }
    for src in sources:
        res = load(JOB_DIR / f"results.{src['slug']}.json") or {}
        manifest["sources"].append(
            {
                "slug": src["slug"],
                "video_id": src["id"],
                "title": src["title"],
                "url": f"https://www.youtube.com/watch?v={src['id']}",
                "destination_folder_id": src["destination_folder_id"],
                "destination_folder_name": src["destination_folder_name"],
                "hook_segments": len(src["hooks"]),
                "clip_segments": len(src["clips"]),
                "requested": res.get("requested"),
                "processed": res.get("processed"),
                "failed": res.get("failed"),
                "with_drive_file": res.get("with_drive_file"),
                "job_id": res.get("job_id"),
                "job_status": res.get("job_status"),
            }
        )
    for key in ("requested", "processed", "failed", "with_drive_file"):
        manifest[key] = sum((s.get(key) or 0) for s in manifest["sources"])
    save(JOB_DIR / "manifest.json", manifest)
    print(json.dumps(manifest, indent=2))
    return 0 if manifest["failed"] == 0 else 1


if __name__ == "__main__":
    raise SystemExit(main())
