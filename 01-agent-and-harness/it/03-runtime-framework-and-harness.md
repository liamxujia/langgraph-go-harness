---
id: "runtime-framework-and-harness"
number: "03"
unit: "1"
unit_title: "Come un Agent Harness esegue un compito"
title: "Come si dividono le responsabilità tra runtime, framework e Agent Harness"
author: "Liam Xu"
language: "it"
status: "draft"
review_status: "translation-draft"
translated_from: "zh-CN"
code_status: "verified-local-example"
code_verified_at: "2026-09-25"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# Come si dividono le responsabilità tra runtime, framework e Agent Harness

Costruire un Agent Harness affidabile in Go · Articolo 03 · [Indice dell’unità](README.md) · [Originale in cinese](../zh/03-runtime-framework-and-harness.md)

In il precedente articolo è stato diviso il processo di esecuzione del builder in chiamate a modelli, scrittura di file e test, e in base ai risultati dei test si sceglie tra completamento, riparazione o fallimento. In questo articolo, prima si sostituisce il modello simulato che "ripara dopo aver visto l'errore" con un modello che "ritorna il codice corretto fin dall'inizio", poi il modello chiede la scrittura di `staff.html` che è proibita in questa task, per osservare se la gestione del lavoro può continuare e dove viene rifiutata la richiesta di scrittura.

Quando si cambia il modello, `runGraph` deve sapere come inviare le richieste e come ottenere i request di scrittura. Quando i request del modello vengono scritti in `staff.html`, è necessario verificare se l'ingresso per scrivere il file rientra nei limiti consentiti da questa task. Due modifiche si trovano rispettivamente nelle convenzioni di chiamata del modello e nell'ingresso degli strumenti; il scheduler continua a scegliere il passo successivo in base agli strumenti e ai risultati dei test. seguendo questi codici, possiamo distinguere le responsabilità di runtime, del framework di sviluppo e di Harness.

## L’interfaccia del modello definisce gli ingressi e le uscite

Usa il tipo di funzione `Model` per indicare il modello:

```go
type Model func(ModelInput) WriteRequest
```

[`ModelInput`](../code/control-flow/main.go#L60) contiene le richieste, il codice attuale e i risultati dei test, [`WriteRequest`](../code/control-flow/main.go#L20) contiene il percorso e il contenuto del file target. Una funzione, utilizzando questa forma di input/output, può essere passata come `Model` al programma di esecuzione. Questa è la convenzione di chiamata tra il programma attuale e il modello, che può anche essere definita come contratto del modello.

Il modello `repair` utilizzato nell’ultimo articolo correggerà l’interfaccia in base ai risultati dei test. Per osservare l’effetto del modello di sostituzione, in questo articolo si utilizza il modello `correct` che restituisce correttamente il codice fin dall’inizio. [`selectModel`](../code/control-flow/main.go#L172) mappa il nome del modello al corrispondente modello simulato. Le funzioni e la struttura `switch` sono rimaste intatte per mostrare chiaramente il confronto tra `correct` e `outside` di questo articolo; per tutti gli altri modelli si veda il codice completo:

```go
func selectModel(mode string) (Model, error) {
	switch mode {
	// repair 和 broken 模式见完整源码。
	case "correct":
		return func(ModelInput) WriteRequest {
			code := strings.ReplaceAll(initialOrder,
				`const productField = "id"`,
				`const productField = "product_id"`)
			return WriteRequest{Path: "order.go", Content: code}
		}, nil
	case "outside":
		return func(ModelInput) WriteRequest {
			return WriteRequest{Path: "staff.html", Content: initialOrder}
		}, nil
	default:
		return nil, fmt.Errorf("未知模拟模型：%s", mode)
	}
}
```

`selectModel` restituisce una funzione. La branca `correct` sostituisce i nomi dei campi nel codice iniziale e poi restituisce la richiesta scritta in `order.go`. La branca `outside`, invece, richiede intenzionalmente di essere scritta in `staff.html` per verificare se lo strumento rifiuta percorsi fuori limiti.

Nel modello `repair` dell’articolo precedente, il codice viene modificato solo dopo ricevere “缺少 id” (mancanza di id); il modello `correct` restituisce per la prima volta `order.go` corretto, mentre il modello `outside` intenzionalmente restituisce la richiesta scritta in `staff.html`. La funzione di avvio `run` sceglie prima il modello in base al nome, poi passa la funzione restituita a `runGraph`. `runGraph` riceve questa funzione e, quando esegue le operazioni del modello, chiama uniformemente `model(state.Input)`. Non è necessario creare branch di esecuzione diverse per `repair`, `correct` o `outside`. Al termine dei test, la funzione di routing `afterTest` si basa solo su `state.Result.Passed` e il numero di correzioni, scegliendo se completare, richiamare nuovamente il modello o segnalare che non è stato completato.

Il contratto di modello attuale supporta soltanto la richiesta di scrittura di un file alla volta. In futuro, quando si utilizzerà l’API del modello reale, sarà necessario gestire i fallimenti delle chiamate API, il flusso di output e anche i casi in cui vengono inviate più richieste di strumenti contemporaneamente. I messaggi returnati dall’API del modello devono essere convertiti in dati comprensibili per il programma; questa conversione sarà svolta dal “adapter” del modello, che verrà descritto in seguito.

## Le interfacce degli strumenti definiscono l’accesso al progetto

Dopo che il modello invia la richiesta, le operazioni sui file e i comandi di test vengono eseguiti dall'strumento. La capacità del programma attuale di scrivere file, leggere file secondo percorsi e eseguire test può essere rappresentata tramite l'interfaccia `Tools`:

```go
type Tools interface {
	Write(WriteRequest) error
	Read(path string) (string, error)
	Test() (TestResult, error)
}
```

`Read` riceve la percorso, in modo che il chiamante possa scegliere chiaramente di leggere `order.go` o `menu.html`. Il programma di esecuzione utilizza questi tre metodi, senza dover ricomporre nuovamente il percorso del progetto in ogni chiamata. `Tools` è un interfaccia che definisce i tre metodi necessari per il chiamante; `LocalTools` è il tipo specifico per salvare il percorso del progetto aperto. Implementa le stesse firme di `Write`, `Read` e `Test`, quindi può essere passato a `runGraph` tramite `Tools`:

```go
type LocalTools struct{ Project *os.Root }

func (t LocalTools) Write(request WriteRequest) error {
	return writeFile(t.Project, request)
}
func (t LocalTools) Read(path string) (string, error) {
	code, err := t.Project.ReadFile(path)
	return string(code), err
}
func (t LocalTools) Test() (TestResult, error) {
	return runTests(t.Project.Name())
}
```

Quando si chiama `LocalTools.Write`, la richiesta viene inviata a `writeFile`; quando si chiama `LocalTools.Read("order.go")`, il metodo legge l'interfaccia degli ordini nel progetto corrente; quando si chiama `LocalTools.Test`, il metodo avvia i comandi di test nel percorso del progetto. Questi sono i metodi definiti in `LocalTools` nel linguaggio Go: il modello suggerisce solo i contenuti da modificare, mentre le operazioni di lettura/scrittura e i test vengono eseguiti dal codice presente nei metodi.

![runGraph utilizza l'interfaccia Tools per scrivere, leggere o testare metodi, mentre LocalTools trasferisce le chiamate alle operazioni dei file del progetto e ai comandi di test](../assets/03-tool-dispatch.svg#it)

*Figura 1: Correlazione tra i metodi utilizzati e le operazioni effettive. Le tre colonne rappresentano diverse chiamate, ma non indicano che vengono eseguite contemporaneamente; in questo esempio, il codice viene letto quando è necessario riparare qualcosa.*

L’interfaccia `Tools` specifica quali metodi e i loro parametri, ma non indica quali file possono essere modificati. Quando la richiesta di scrittura viene inviata a `LocalTools.Write`, questo deve verificare i percorsi tramite `writeFile` chiamato, per poi decidere se scrivere nel file.

## Il motore di esecuzione fa avanzare il programma da un passo al successivo

Nella sezione precedente abbiamo risolto il problema di "come chiamare i modelli e gli strumenti", ma ora dobbiamo organizzare l'ordine di chiamata. `runGraph` memorizza il punto di esecuzione in `next`, attiva la branca `switch` appropriata e, in base ai risultati restituiti, sceglie i passaggi successivi.

Dopo il test, `afterTest` è stato spiegato nella precedente sezione: legge `state.Result.Passed` e il numero di correzioni, restituendo lo stato di completamento, fallimento o il punto di esecuzione del modello. La funzione non deve leggere le richieste degli ordini né verificare se il numero del caffè è corretto. Il `TestSubmitOrder` attuale invia `product_id=americano`, controlla che la risposta sia HTTP 200 e che il corpo sia `americano`; `afterTest` riceve soltanto questi risultati aggregati di successo o fallimento.

È possibile distinguere due posizioni di chiamata. [`order_test.go`](../code/control-flow/testdata/order_test.go.txt) effettua l'ordine e verifica la risposta HTTP per determinare se il comportamento dell'interfaccia soddisfa i requisiti; [`runTests`](../code/control-flow/main.go#L47) avvia `go test`, raccoglie l’output del comando e i risultati di esito in `TestResult`, per poi passarli al programma di orchestrazione. `Tools.Test` è l'ingresso per le chiamate ai comandi di test, mentre le specifiche assunzioni di business sono scritte nei file di test eseguiti.

![runGraph chiama lo strumento di test, go test esegue le verifiche di business, e runTests raccoglie i risultati; successivamente, dopoTest seleziona se il test è completato, corretto o fallito. Il comando non riesce a avviarsi e restituisce direttamente un errore](../assets/03-test-result-routing.svg#it)

*Figura 2: Il test di business determina se l’interfaccia soddisfa i requisiti, `runTests` raccoglie i risultati di esecuzione e l’output, `afterTest` sceglie la prossima azione in base a essi. La comando non può essere avviata senza restituire errori.*

Dopo aggiungeremo un test per "i ordini non pagati non possono entrare nella fila di produzione", e il file di test includerà nuove operazioni e asserzioni per gli ordini. `afterTest` potrà ancora utilizzare i risultati di successo o fallimento, permettendo di scegliere completamento, riparazione o arresto. Il `runGraph` attuale salva il `State`, chiama il modello e gli strumenti, e poi, in base ai risultati di `afterTest`, passa al passo successivo, mostrando l'**esecuzione e la programmazione** responsabili durante il runtime. Il programma che concentra le regole per le fasi di esecuzione, la selezione dei nodi successivi e la trasmissione dello stato è quello che si definisce runtime.

## Il framework fornisce le convenzioni di chiamata e gli adattatori

`Model` fa sì che `repair`, `correct` e `outside` abbiano lo stesso formato di input/output, mentre `Tools` definisce i metodi necessari per `runGraph`. Al avvio, si può utilizzare `correct` per superare il test iniziale; oppure `outside` per vedere come `LocalTools.Write` rifiuti la richiesta di scrittura in `staff.html` attraverso `writeFile`. `runGraph` non cambia l'ordine delle chiamate in base a questi modelli, e queste convenzioni tipologiche evitano di dover implementare codice di gestione separato per ogni modello.

Quando si utilizza un modello reale, è possibile aggiungere un adattatore di modello. Il costruttore può preparare gli input del modello in base alle esigenze del proprietario, al codice del progetto attuale e ai output di test, e dichiarare uno strumento di scrittura di file, specificando il nome dell'operazione e la struttura dei parametri che definiscono i due campi `path` e `content`. L'adattatore è responsabile della conversione di queste informazioni in richieste che possano essere ricevute dall'API del modello target, e poi della conversione delle risposte in `WriteRequest` comprensibile dal costruttore.

Ad esempio per le chiamate di funzione tramite l'API di OpenAI, nell'`output` delle risposte potrebbero esserci elementi con `type` = `function_call`, che contengono il nome della funzione, i parametri in formato JSON e l'identificatore di chiamata. L'adattatore deve verificare il nome della funzione, analizzare i parametri e inserire `path` e `content` nei campi `WriteRequest.Path` e `WriteRequest.Content` rispettivamente. [Documentazione delle chiamate di funzione di OpenAI](https://developers.openai.com/api/docs/guides/function-calling)

Se il nome della funzione non è supportato, i parametri non possono essere interpretati o manca la percorso, l'adattatore deve restituire un errore invece di passare la richiesta al tool del file per continuare il processo. Una risposta può contenere più chiamate a funzioni; quando si ha una risposta flessibile, i parametri JSON di una stessa chiamata potrebbero arrivare in parti. L'adattatore deve raccogliere questi frammenti per chiamata e, solo dopo aver ricevuto tutti i parametri, deve interpretare e verificare la richiesta completa di scrittura, senza passare direttamente i frammenti ricevuti in transito al tool del file. Di conseguenza, le convenzioni di chiamata dei modelli reali includono anche errori API, più richieste di tool e le richieste che vengono assemblate e completate durante la output flessibile. [Descrizione delle chiamate flessibili di funzioni di OpenAI](https://developers.openai.com/api/docs/guides/function-calling#streaming)

Tipi di messaggio, dichiarazioni degli strumenti, adattatori di modelli e funzioni che assemblano modelli e strumenti per creare processi eseguibili possono diventare componenti di sviluppo riutilizzabili. Ad esempio, la funzione che crea il processo può ricevere `Model`, `Tools` e i limiti di riparazione, per poi assemblarli e restituire un programma eseguibile. [`run`](../code/control-flow/main.go#L196) è una funzione di avvio di una task, che seleziona il modello, prepara il progetto e i file di test, e poi passa `LocalTools` e i limiti di riparazione a `runGraph` per l'esecuzione. Quello che prepara è il menu fisso e i file di test di questo esempio, non l'ingresso di un framework per la riutilizzabilità di diverse task.

![Modo modello in entrata per main e limite di riparazione, run seleziona modelli, crea progetti, prepara menu e file di test, infine passa il modello e LocalTools a runGraph](../assets/03-run-assembly.svg#it)

*Figura 3: Come `run` prepara una missione e chiama `runGraph`. Nella figura è mostrato solo il flusso principale di preparazione; per i messaggi di errore di ogni passo, si veda il codice sorgente completo.*

Esso organizza le entrate e uscite del modello, i metodi di utilizzo degli strumenti, nonché il modo in cui il modello e gli strumenti entrano nel processo di esecuzione. Questi standard e componenti possono essere utilizzati da diversi task. I sviluppatori possono collegare i modelli e gli strumenti specifici seguendo questi standard, senza dover riordinare nuovamente l’ordine delle chiamate per ogni combinazione. Gli strumenti di sviluppo che derivano da questi standard di chiamata e dai componenti riutilizzabili sono proprio il Framework di cui si parla qui.

## L’Harness applica i vincoli del compito durante l’esecuzione

Dopo aver definito il modo comune di chiamata per i modelli e gli strumenti, è necessario specificare cosa può fare un compito. In questo esempio è possibile aggiornare `menu.html` e `order.go` del progetto, quindi la funzione di scrittura confronta la richiesta di percorso con questi due valori consentiti prima di chiamare `project.WriteFile`:

```go
func writeFile(project *os.Root, request WriteRequest) error {
	if request.Path != "menu.html" && request.Path != "order.go" {
		return fmt.Errorf("不允许修改文件：%s", request.Path)
	}
	return project.WriteFile(request.Path, []byte(request.Content), 0o644)
}
```

Qui viene confrontata la percorso relativo completo. La richiesta del modello simulato deve scrivere in `staff.html`, mentre in questa task è permesso modificare solo `menu.html` e `order.go`, quindi `writeFile` restituisce "non è possibile modificare il file" prima della scrittura. Anche se un file si trova all'interno del directory del progetto, questo non può eludire l'ambito permesso di questa task.

Per i percorsi già permessi, `os.Root` impedisce anche le operazioni su file al di fuori del directory del progetto. Le operazioni chiamate a `Root` vengono eseguite dalla libreria standard di Go, e il confronto dei percorsi in `writeFile` sono regole aggiunte dal costruttore per questa task. Il primo limita i directory accessibili, mentre il secondo limita i file che possono essere modificati in quel directory. In questo esempio, `LocalTools.Read` può leggere i file all'interno del progetto specificati dall'chiamante, mentre `LocalTools.Write` accetta solo i due percorsi di scrittura sopra menzionati. Il costruttore può indicare nell'input del modello "Questa volta si modifica solo `order.go`", ma ogni richiesta di scrittura effettiva deve passare attraverso `LocalTools.Write`, che chiama `writeFile` per verificare il percorso. [Operazioni su file nei range di directory di Go](https://pkg.go.dev/os#Root)

Il numero di riparazioni è un altro limite del task. Il programma di avvio prende il limite massimo da `-max-repairs` e lo passa a `runGraph`; dopo ogni fallimento del test, `afterTest` confronta il numero utilizzato con il limite massimo per decidere se chiamare nuovamente il modello. L'ambito dei percorsi viene eseguito all'ingresso di scrittura, e il limite di riparazioni viene determinato durante la selezione del passo successivo.

Al avvio, `run` sceglie il modello di simulazione in base a `-model`, crea un progetto temporaneo e scrive i file di test, poi passa `LocalTools` e il limite di riparazione a `runGraph`. `runGraph` restituisce stato, traccia di esecuzione e errori, e `main` stampa questi risultati. Un sistema che collega modelli, strumenti, stato delle task e ambiente di esecuzione, permettendo a questi componenti di funzionare insieme secondo i requisiti della missione, viene definito in questa serie come Agent Harness. [LangChain Agent Harness descrizione](https://docs.langchain.com/oss/python/langchain/overview)

In questo programma, `Model` e `Tools` determinano come chiamare i componenti; `runGraph` organizza l'ordine di esecuzione; `writeFile` nega i percorsi non consentiti; `afterTest` impedisce le correzioni che superano i limiti. Il costruttore organizza questi elementi per formare un piccolo Harness. Successivamente, quando il proprietario effettua il controllo, è necessario salvare la versione da verificare e ricevere la decisione del proprietario; solo dopo l'accettazione della versione si entra nel processo di pubblicazione successivo.

## La relazione tra LangGraph e LangChain

Runtime, Framework e Harness sono nomi di ruolo utilizzati per osservare un insieme di programmi; non è possibile determinare in base ai nomi quali pacchetti dipendono da altri. Ad esempio, nell'implementazione ufficiale, LangGraph fornisce la capacità di eseguire grafici; l'Agent di LangChain si basa su LangGraph e utilizza le sue capacità di esecuzione persistente e intervento umano. I lettori possono utilizzare direttamente LangGraph, oppure usare queste capacità tramite l'Agent di LangChain. [Panoramica su LangGraph](https://docs.langchain.com/oss/python/langgraph/overview)

Questi nomi non costituiscono categorie esclusive. Ad esempio, LangChain fornisce componenti e metodi di chiamata del livello di framework; il suo `create_agent` è anche chiamato ufficialmente il minimo Harness configurabile, poiché ha combinato modelli, strumenti, prompt e middleware in un Agent eseguibile. Quando si discute di programmi in linguaggio Go, indiciamo anche quale codice specifico promuove le azioni, adatta i modelli o applica i limiti delle task, in modo che le responsabilità corrispondano al comportamento effettivo. [Panoramica su LangChain](https://docs.langchain.com/oss/python/langchain/overview)

## Seguire una chiamata per distinguere tre responsabilità

Ora è possibile associare una modifica del file a un codice specifico:

| Posizione di esecuzione | Codice attuale | Le cose di cui si è responsabili |
|---|---|---|
| Preparazione del compito | `run` | Scegliere il modello, aprire il progetto, impostare il limite massimo di riparazione |
| Modalità di chiamata dei componenti di accordo | `Model`、`Tools` | Definire le entrate e uscite del modello, nonché i metodi per chiamare le operazioni di scrittura e lettura dei file e i comandi di test; le affermazioni di business in `order_test.go` |
| Passi per il progresso | `runGraph`、`afterTest` | Chiamare la fase corrente, decidere la fase successiva in base ai risultati |
| Controllare la scrittura effettiva | `writeFile` | Verifica l’ambito di permesso, poi aggiorna il file del progetto |
| Ottenere i risultati del test | [`runTests`](../code/control-flow/main.go#L47) | Compilare interfacce, eseguire test, raccogliere output |

Questa divisione del lavoro ci indica dove avverranno le modifiche: sostituire `repair` con `correct`, `runGraph` non deve essere modificato. Quando si utilizza il modello reale, l’attuale `Model` restituisce solo `WriteRequest`, e non è possibile segnalare errori di chiamata all’API del modello, quindi è necessario estendere le convenzioni di chiamata; l’adattatore si occupa di convertire le richieste e le risposte dell’API nei dati utilizzati da queste convenzioni. Per i file che possono essere scritti con le modifiche, è necessario modificare le regole di percorso di `writeFile`. Il numero di correzioni viene fornito dai parametri di avvio, mentre se è ancora possibile continuare a correggere dipende da `afterTest`. La selezione del modello, l’ordine di esecuzione e i permessi degli strumenti possono quindi essere regolati separatamente.

Modificando l'interfaccia di questo ordine, si può vedere come il modello invia richieste di scrittura, come gli strumenti modificano i file e eseguono test, e come `runGraph` avanza in base ai risultati. Successivamente, inizieremo con State, Node e Edge, trasformando il processo attuale che si basa su variabili locali in regole di esecuzione di grafici manipolabili.

## Codice degli esempi

- [Articolo 01: Scrittura dei file, test e riparazioni](../code/first-builder/README.md)
- [Parte 02–03: Flusso di controllo e responsabilità di esecuzione](../code/control-flow/README.md)
