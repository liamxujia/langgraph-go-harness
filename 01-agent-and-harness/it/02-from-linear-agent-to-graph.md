---
id: "from-linear-agent-to-graph"
number: "02"
unit: "1"
unit_title: "Come un Agent Harness esegue un compito"
title: "Il flusso di controllo di un agente come grafo: chiamate agli strumenti, diramazioni e cicli"
author: "Liam Xu"
language: "it"
status: "draft"
review_status: "translation-draft"
translated_from: "zh-CN"
code_status: "verified-local-example"
code_verified_at: "2026-09-25"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# Il flusso di controllo di un agente come grafo: chiamate agli strumenti, diramazioni e cicli

Costruire un Agent Harness affidabile in Go · Articolo 02 · [Indice dell’unità](README.md) · [Originale in cinese](../zh/02-from-linear-agent-to-graph.md)

Nell’ultimo articolo, il costruttore era già in grado di riparare gli interiori di ordine dell’app per ordinare caffè in base ai risultati dei test. In questo articolo continuiamo a utilizzare questo programma: le operazioni di chiamata al modello, la scrittura dei file e i test vengono rappresentati come fasi specifiche di esecuzione, mentre “ quale fase verrà eseguita dopo” viene descritto in modo chiaro.

In questo modo, lo stesso programma può essere eseguito in ordine, oppure, in caso di fallimento durante il test, può tornare ai passaggi di modifica necessari. Se si disegna i passaggi e le relazioni di transizione, si può vedere come le branch e i cicli presenti nel codice formano un diagramma di esecuzione.

## Quali passi compie il programma durante un’esecuzione

Un esecuzione corretta del processo di riparazione produce codice di interfaccia, che viene salvato in un file; successivamente si effettuano test. Quando i test rivelano problemi, il programma chiama nuovamente il modello, scrive il codice modificato e riprova.

![Dopo il fallimento della prima generazione, scrittura e test, il programma trasmette il codice attuale e i risultati di test alla seconda chiamata del modello, per poi scrivere e testare nuovamente fino al completamento](../assets/02-execution-trace.svg#it)

*Figura 1: Ordine di esecuzione effettivo. La colonna sinistra rappresenta la generazione iniziale, mentre la colonna destra mostra il riparaggio effettuato dopo il fallimento; i due quadrati `model` indicano due chiamate della stessa funzione del modello.*

Le chiamate “Generazione interfaccia” e “Modifica interfaccia” utilizzano la stessa funzione di modello. La prima input riguarda principalmente le esigenze; la seconda include anche il codice attuale e i messaggi di errore. Anche le operazioni di scrittura dei file e i test vengono eseguiti due volte; il contenuto dei file modificato durante le operazioni di correzione varia in base a ciò.

Abbiamo dato un nome fisso a tre operazioni: `model` indica la chiamata al modello, `write` indica la scrittura nel file, e `test` indica la compilazione e l'esecuzione dei test di interfaccia. Se seguite le freccie nel diagramma, potete leggere il registro di questa esecuzione: `model → write → test → model → write → test → done`.

Se il modello restituisce il codice corretto già la prima volta, il programma può terminare dopo il superamento dei test. Se invece non si riesce a risolvere il problema, è necessario segnalare il fallimento dopo aver esaurito i tentativi di riparazione. Il programma, quindi, sceglierà la prossima azione in base ai risultati dei test e al numero di riparazioni ancora necessarie.

## Rappresentare il passo successivo con un valore nel programma

Usiamo `Step` per indicare la posizione di esecuzione. I primi tre valori corrispondono alle operazioni operative, mentre i ultimi due valori indicano le uscite di successo e fallimento:

```go
type Step string

const (
	StepModel  Step = "model"
	StepWrite  Step = "write"
	StepTest   Step = "test"
	StepDone   Step = "done"
	StepFailed Step = "failed"
)
```

Il programma deve anche salvare le informazioni che verranno utilizzate in ogni passo successivo. Input del modello, contenuti da scrivere, risultati dei test e il numero di correzioni possono essere inseriti nella stessa struttura di dati `State`.

```go
type State struct {
	Input       ModelInput
	Request     WriteRequest
	Result      TestResult
	RepairCount int
}
```

Qui sono utilizzati i tre tipi dell'ultima pagina: [ModelInput](../code/control-flow/main.go#L60) conserva le richieste, il codice attuale e i risultati del test precedente, [WriteRequest](../code/control-flow/main.go#L20) conserva i percorsi dei file e il loro contenuto, [TestResult](../code/control-flow/main.go#L42) conserva se il test è riuscito o no e l’output del comando.

`State` raccoglie i dati ottenuti in questa fase del task. Ad esempio, il `WriteRequest` restituito dal modello indica di scrivere il codice di interfaccia in `order.go`. Il programma salva questa richiesta in `state.Request`, e durante la fase di scrittura legge `Path` e `Content` per aggiornare il file specificato.

Dopo la fine del test, il programma salva i risultati in `state.Result`. Se l'interfaccia ordine rifiuta la richiesta per mancanza di `id`, `Passed` nei risultati sarà `false` e `Output` conterrà informazioni sul fallimento. La valutazione successiva legge `Passed` e il numero di correzioni per decidere se terminare il task o chiamare nuovamente il modello. Quando è necessaria una correzione, `Output` entra nell'input del modello successivo.

Il programma attuale esegue un passo alla volta. Dopo che il passo precedente è scritto nel oggetto, il passo successivo viene letto, quindi è possibile aggiornare direttamente questo stato locale. Il prossimo test sovrascriverà il `Result` del precedente, e questo stato non conserva tutta la storia dei risultati. Per l'esecuzione sequenziale di questo articolo, il passo successivo legge sempre il valore più recente lasciato dal passo precedente.

Dopo, estrai il valore di verifica dopo il test in `afterTest`:

```go
func afterTest(state State, maxRepairs int) Step {
	if state.Result.Passed {
		return StepDone
	}
	if state.RepairCount >= maxRepairs {
		return StepFailed
	}
	return StepModel
}
```

Questa funzione legge i risultati ottenuti e restituisce la posizione di esecuzione per il passo successivo. Il test termina quando viene superato. Se non viene superato e il numero di correzioni esaurita, il programma termina con un errore. In tutti gli altri casi, si torna al passo del modello.

La valutazione del risultato dei test viene effettuata in modo specifico. Si suppone che l’ultima correzione permessa abbia avuto successo; anche se il numero di correzioni consentite è stato raggiunto, il programma deve accettare quel risultato. Il limite di correzioni permette di procedere con un’altra correzione, e i test già superati possono permettere la conclusione del ciclo di test.

## Eseguire ogni passo in base alla posizione corrente

Quello che gestisce l'esecuzione di questi passaggi è [`runGraph`](../code/control-flow/main.go#L128). Riceve [Model](../code/control-flow/main.go#L107), [Tools](../code/control-flow/main.go#L109) e il limite di riparazioni; i tre valori di ritorno sono lo stato alla fine, il registro del posizionamento di esecuzione e gli errori.

Vediamo prima i due passaggi di generazione e scrittura. Si mantengono il ciclo della funzione e la struttura `switch`, mentre le branch da discutere più tardi vengono omesse con commenti. I due blocchi di codice sono frammenti di una stessa funzione; la versione completa funzionante si trova nel link al codice sopra:

```go
func runGraph(model Model, tools Tools, maxRepairs int) (State, []Step, error) {
	state := State{Input: ModelInput{Requirement: "订单接口应接收页面提交的 product_id"}}
	var trace []Step
	if maxRepairs < 0 {
		return state, trace, errors.New("修复次数不能为负数")
	}
	next := StepModel
	for {
		trace = append(trace, next)
		switch next {
		case StepModel:
			state.Request = model(state.Input)
			next = StepWrite
		case StepWrite:
			if err := tools.Write(state.Request); err != nil {
				return state, trace, err
			}
			next = StepTest
		// StepTest、StepDone、StepFailed 和未知步骤分支见下段。
		}
	}
}
```

`next` era inizialmente `StepModel`. In ogni round, i posizioni che verranno eseguiti vengono inseriti in `trace`, per poi entrare nella corrispondente ramificazione. `trace` è l’elenco di passi salvato nella memoria durante questa chiamata; dopo la chiamata, il chiamante può utilizzarlo per vedere quali posizioni il programma ha effettivamente attraversato. L’apparizione di `write` nel registro indica soltanto che il programma è entrato nella fase di scrittura; se la scrittura è avvenuta con successo, è necessario guardare i errori restituiti. Le entrate attuale del modello, la richiesta da scrivere e il risultato del test più recente sono conservati in `state`; `trace` non salva questi dati, e `state` non conserva l’intera storia di ogni round.

Il passo del modello inserisce la richiesta di ritorno in `state.Request`, e solo dopo il successo di scrittura imposta `next` a `StepTest`. Se `tools.Write` restituisce un errore, la funzione restituisce immediatamente e non continua a testare codici che non sono stati aggiornati con successo.

Successivamente si procede con i test, la riparazione e le due uscite. La funzione mantiene la stessa struttura esterna; i modelli già spiegati e le branch di scrittura vengono invece rappresentati con delle annotazioni:

```go
func runGraph(model Model, tools Tools, maxRepairs int) (State, []Step, error) {
	// 初始状态、参数检查和 next := StepModel 见上段。
	for {
		// trace 记录见上段。
		switch next {
		// StepModel 与 StepWrite 见上段。
		case StepTest:
			result, err := tools.Test()
			if err != nil {
				return state, trace, err
			}
			state.Result = result
			next = afterTest(state, maxRepairs)
			if next == StepModel {
				code, err := tools.Read(state.Request.Path)
				if err != nil {
					return state, trace, err
				}
				state.RepairCount++
				state.Input.Code = code
				state.Input.TestOutput = result.Output
			}
		case StepDone:
			return state, trace, nil
		case StepFailed:
			return state, trace, errors.New("修复次数已用完；任务未完成")
		default:
			return state, trace, fmt.Errorf("未知步骤：%s", next)
		}
	}
}
```

Nella chiamata [`runTests`](../code/control-flow/main.go#L47) del file [`tools.Test`](../code/control-flow/main.go#L124) delle istruzioni di test, si esegue `go test`. Quando l'assertione di test fallisce, restituisce i risultati con `Passed=false` e `Output`; quando il comando non può essere avviato, restituisce `error` e l'esecuzione termina immediatamente. `afterTest` sceglie il passo successivo in base a `Passed` e al numero di correzioni rimaste. Per tornare alle istruzioni del modello per effettuare correzioni, il programma legge il file `order.go` appena scritto, inserisce il codice corrente e l'output fallito in `state.Input`, e aumenta il conto delle correzioni. All'estremità del ramo, `StepDone` restituisce il successo e `StepFailed` restituisce l'errore che indica che la task non è completata.

Il ciclo completo di generazione, scrittura, test e riparazione è mostrato nella [Prima Figura 2](../assets/01-builder-loop.svg#it). Qui si evidenzia separatamente il controllo `afterTest`: legge i risultati del test e il numero di riparazioni presenti in `State`, e restituisce un `Step` che indica il passo successivo.

![afterTest: in base al risultato del test e al numero di correzioni apportate, a sinistra del nodo si restituisce StepFailed, a destra si restituisce StepModel; quando il test è riuscito, si restituisce StepDone.](../assets/02-after-test-routing.svg#it)

*Figura 2: Routing delle condizioni dopo il test. `StepModel` indica il ritorno ai passi del modello esistente, senza creare un nuovo nodo di modello; fallimenti nella scrittura e l’impossibilità di avviare il comando restituiscono direttamente un errore, senza passare per questi tre uscite normali.*

L’ordine di esecuzione nel Figura 1 e il routing condizionale nella Figura 2 possono essere corrispondenti, punto per punto, al codice appena descritto:

| Le relazioni nel diagramma | Come funziona il programma |
|---|---|
| Node del modello di esecuzione | `case StepModel` chiama `model(state.Input)`, salvando la richiesta di scrittura restituita |
| Il modello viene poi salvato in un file. | Impostare `next` su `StepWrite`, e si entra nella branch di scrittura per la prossima fase |
| Eseguire il test dopo il successo della scrittura | `tools.Write` non ha restituito errore, quindi si imposta `next` su `StepTest` |
| Completare dopo superare il test | `afterTest` restituisce `StepDone`, la prossima round restituisce lo stato, il registro e `nil` |
| Risolvere dopo il fallimento del test | `afterTest` restituisce `StepModel`, il programma aggiunge le entrate del modello e aumenta il numero di riparazioni |
| Si interrompe quando si esaurisce il numero di riparazioni. | `afterTest` restituisce `StepFailed`, e nella prossima iterazione viene restituito un errore non completato |

## Dalle diramazioni esplicite a un grafo con un ciclo

Si suppone che sia permesso riparare al massimo due volte; insieme alla prima prova, in totale possono essere eseguiti tre test. Se ogni tentativo viene analizzato separatamente, si può disegnare un “albero” di tentativi: la prima prova viene considerata successiva se va a buon fine, altrimenti si passa alla seconda prova; se anche questa fallisce, si passa alla terza prova.

![L’espansione ad albero viene riparata al massimo due volte; ogni test successo avviene dal lato sinistro, mentre il fallimento porta al lato destro per la prossima riparazione](../assets/02-unrolled-repairs.svg#it)
*Figura 3: La struttura del albero dopo il ripristino massimo due volte. Per i tre test è stato utilizzato lo stesso programma di test, ma si è verificato il codice scritto in ogni fase.*

Ogni correzione permessa aggiunge un nuovo insieme di chiamate modello, scrittura e test nel albero. Se le operazioni ripetute vengono unificate in un unico `StepModel`, `StepWrite` e `StepTest`, e quando il test fallisce ma è ancora possibile correggere l'errore, `StepTest` torna a `StepModel`, si ottiene un grafo orientato ciclico. L'albero di Figura 3 non ha anelli, mentre nei grafi di Figura 4 i collegamenti retrorrotti utilizzano lo stesso insieme di posizioni di esecuzione:

![Modello, scrittura, test utilizzano lo stesso gruppo di nodi; quando il test fallisce ma è ancora riparabile, il modello viene riportato sul lato destro; quando si completa, termina verso il basso, e quando si esaurisce il numero di tentativi, viene segnalato il fallimento sul lato sinistro](../assets/02-cyclic-control-flow.svg#it)

*Figura 4: Flusso di controllo dopo la combinazione delle passaggi ripetuti. I bordi di ritorno permettono che lo stesso nodo del modello venga eseguito più volte; il numero di correzioni viene salvato in `State`.*

Dopo il riutilizzo del nodo, il numero di ripetizioni e il contesto devono ancora essere salvati. Nella figura c'è un solo nodo `model`, ma nei record di esecuzione possono esserci più righe `model`, dove ogni riga corrisponde a una chiamata effettiva. La prima volta potrebbe contenere solo le richieste, mentre la seconda include il codice corrente e l’output di fallimento. `State` permette alla seconda chiamata del modello di ricevere questa nuova input; `trace`, invece, ci permette di vedere che il programma effettivamente restituisce il modello dopo i test e che termina dopo la scrittura e i test. La stessa figura può gestire diversi risultati di esecuzione, e possiamo anche usare i record di esecuzione per distinguere i vari percorsi effettivamente percorsi.

## Raggruppare il ciclo di generazione del codice e dei test in un sottografo

Nella sviluppo successivo del menu, dele interfacce per gli ordini e delle pagine per i commessi, potrebbe essere necessario seguire una serie di passaggi come “generare o modificare il codice, scrivere i file, eseguire i test, riparare in base ai risultati negativi”. Questo processo ripetibile può essere racchiuso in un sottoprocesso, che poi riceve le esigenze da implementare, i file modificabili e i test da eseguire.

Ad esempio, questa chiamata richiede la correzione dell'interfaccia ordini, permettendo di scrivere in `order.go` e eseguire i test dell'interfaccia. In futuro, quando il proprietario del negozio desidera modificare sia il menù che i costi degli ordini, il flusso padre potrà avviare due operazioni di codifica e test separatamente: una per il file del menù e il test del menù, e l'altra per il file dell'interfaccia ordini e il test dei costi. Le due chiamate utilizzano le stesse regole di generazione, scrittura, test e correzione, ma i file trattati e i test sono diversi. Il sottografo qui rappresenta un processo di esecuzione ripetibile, ma non corrisponde a una funzionalità specifica del app di caffè.

![L'operazione padre chiama il diagramma di codifica e test, il diagramma non completato si ferma a sinistra del nodo di valutazione, dopo completamento continua a destra](../assets/02-subgraph-return.svg#it)
*Figura 5: Le regole di generazione, scrittura, test e riparazione vengono inserite in un nodo sottografico. Il flusso padre continua o si interrompe in base ai risultati forniti dal nodo sottografico.*

Dopo che il processo padre invia una chiamata, aspetta che il subprocesso restituisca i risultati. Quando il subprocesso completa la codifica e i test, il processo padre ottiene le informazioni sul file modificato e i risultati dei test, per poi procedere con i passaggi di sviluppo successivi. Quando si esauriscono i tentativi di correzione, il subprocesso restituisce un messaggio di fallimento, e il processo padre interrompe il task in base a questo. All’interno del subprocesso, è necessario conservare le informazioni di input, i risultati dei test e il numero di correzioni effettuate; il ciclo viene semplicemente inserito all’interno di confini chiari per le chiamate.

LangGraph permette di combinare sottogrammi in un diagramma padre. Quando i diagrammi padre e figlio condividono campi di stato, il sottografo compilato può essere utilizzato direttamente come nodo; quando le strutture di input e output sono diverse, è possibile convertire l'input nel nodo del diagramma padre, chiamare il sottografo e poi convertire il risultato. I dettagli sui confini di stato saranno spiegati nella implementazione successiva. [Documentazione sottogrammi LangGraph](https://docs.langchain.com/oss/python/langgraph/use-subgraphs)

## Dal flusso di controllo al motore di esecuzione del grafo

A questo punto, nel procedimento compaiono tre elementi che interagiscono tra loro:

| Concetto | Cosa conservare o eseguire nel caso attuale |
|---|---|
| State, stato | Salva i dati di input del modello, le richieste da scrivere, il risultato del test più recente e il numero di correzioni apportate, in modo che i passaggi successivi possano utilizzare le informazioni lasciate in precedenza. |
| Nodo, nodi | I nodi del modello generano richieste di scrittura, i nodi di scrittura aggiornano i file, i nodi di test eseguono comandi e raccolgono i risultati. |
| Edge, bordo | Dopo la richiesta di generazione del modello, si passa alla scrittura dei dati; una volta completata la scrittura dei file, si procede con il test. I risultati del test determinano se il modello viene completato, restituito o se si segnala un fallimento. |

Il Graph API di LangGraph descrive queste tre relazioni attraverso State, Node e Edge. Nelle utilizzazioni comuni di StateGraph, il nodo legge lo stato e restituisce una modifica; durante l'esecuzione, le modifiche vengono combinate secondo le convenzioni, e poi i nodi successivi vengono selezionati tramite edge fisse o edge condizionali. [LangGraph Graph API](https://docs.langchain.com/oss/python/langgraph/graph-api)

In questo programma in Go, un `switch` eseguito in ordine utilizza funzioni che implementano operazioni dei nodi e regole di transizione, aggiornando direttamente lo stato locale. Sebbene sia in grado di mostrare branch e cicli, non ha ancora implementato la registrazione dei nodi, l'unificazione degli aggioramenti dello stato, il gestione parallela o la persistenza. In futuro, il costruttore dovrà modificare sia l'interfaccia degli ordini che i menu e le pagine del commesso; quando queste attività richiedono gli stessi passaggi, riporteremo gradualmente le regole nel runtime del grafo.

Il prossimo articolo [《Le responsabilità del sistema agente: esecuzione, framework e Harness》](03-runtime-framework-and-harness.md) seguirà lo stesso modifica del file, analizzando separatamente cosa restituisce il modello, cosa esegue l'strumento e come viene selezionato il passo successivo durante l'esecuzione, per poi osservare nuovamente le richieste di file rifiutate.

[README associato: flusso di controllo e percorsi di esecuzione](../code/control-flow/README.md) elenca il modo di esecuzione e i risultati dei test per ciascun percorso.
