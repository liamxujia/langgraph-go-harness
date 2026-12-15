---
id: "state-node-and-edge"
number: "04"
unit: "2"
unit_title: "Seguire l’esecuzione di un grafo"
title: "Da un flusso fisso alla definizione del grafo: separare nodi, stato e collegamenti"
author: "Liam Xu"
language: "it"
status: "draft"
review_status: "translation-draft"
translated_from: "zh-CN"
code_status: "verified-local-example"
code_verified_at: "2026-11-29"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# Da un flusso fisso alla definizione del grafo: separare nodi, stato e collegamenti

Costruire un Agent Harness affidabile in Go · Articolo 04 · [Indice dell’unità](README.md) · [Originale in cinese](../zh/04-from-rungraph-to-langgraph.md)

Quando il costruttore modifica l’interfaccia dell’ordine di lavoro, prima invia le richieste al modello di simulazione. Il modello restituisce una richiesta di scrittura, contenente il percorso del file target e il codice da scrivere. Il costruttore invia tale richiesta all’utile per la scrittura del file; una volta completata la scrittura, si esegue il test. Se il test è riuscito, il task termina. Se invece il test fallisce, ma i tentativi di correzione non sono ancora esauriti, il costruttore riprende il codice appena scritto e lo invia nuovamente al modello, insieme alle informazioni riguardanti il fallimento del test. Nella precedente prova, sono stati testati entrambi i casi utilizzando lo stesso programma di gestione. Quando il modello restituisce correttamente il codice per la prima volta, il test viene eseguito con successo. Quando il modello richiede modifiche a `staff.html`, l’utile rifiuta di scrivere il codice, e il programma si ferma a quel punto.

Questi percorsi dipendono dallo `switch` in `runGraph`. Per generare un’anteprima dopo il superamento del test dobbiamo aggiungere l’operazione che la produce e modificare la transizione: il programma passa prima dall’anteprima e solo allora conclude il compito. Per ora il lavoro di ciascun passo, i collegamenti e i dati dell’esecuzione sono tutti nella stessa funzione.

In questo articolo descriveremo il processo con la struttura Go `GraphDefinition`. La chiamata al modello, la scrittura del file e il test corrispondono a tre nodi. Il grafo registra i loro nomi e le loro funzioni, e due archi fissi li collegano in sequenza. Dopo il test, una funzione di instradamento sceglie il percorso in base al risultato e al numero di correzioni. A ogni chiamata `runGraph` crea un nuovo `State` in cui conserva il risultato del test e il contatore delle correzioni per quel compito. Aggiungeremo anche l’anteprima al grafo per vedere il modulo d’ordine una volta superato il test.

## Dalla chiamata al modello alla scrittura del file

Come il codice restituito dal modello arriva nelle mani dello strumento di file? Prima guardiamo `runGraph` dell'unità precedente. Il chiamante invia la funzione del modello, i file e lo strumento di test, insieme al numero massimo di correzioni consentite. Alla fine della funzione, il stato della missione e il percorso percorso vengono restituiti al chiamante. Se si verifica un errore durante il processo, il chiamante può anche ricevere il motivo dell'errore. [Funzione completa](../../01-agent-and-harness/code/control-flow/main.go#L128) · [Esempio per l'esecuzione delle sezioni 02–03](../../01-agent-and-harness/code/control-flow/README.md#运行与结果)

`runGraph` salva i dati da passare al passo successivo in `state`, e usa `next` per determinare a quale ramo entrare nel ciclo successivo. All'inizio di ogni ciclo, il programma aggiunge prima `next` alla registra di traccia `trace`, poi entra in `switch`. Nella prima ciclo, il valore di `next` è `StepModel`. Di seguito sono elencati i due rami: la chiamata al modello e la scrittura dei file.

```go
case StepModel:
	state.Request = model(state.Input)
	next = StepWrite
case StepWrite:
	if err := tools.Write(state.Request); err != nil {
		return state, trace, err
	}
	next = StepTest
```

La prima riga di assegnazione salva la richiesta di scrittura restituita dal modello in `state.Request`. La riga successiva cambia `next` in `StepWrite`. Durante il ciclo successivo, il programma entra nella fase di scrittura: lo strumento per i file può così leggere il percorso del file e il codice dalla richiesta appena ricevuta. Se lo strumento rifiuta la scrittura, `runGraph` viene restituito direttamente dalla fase di scrittura. Solo quando la scrittura avviene con successo, il programma esegue `next = StepTest`.

Disegna questi due rami in un grafico, il chiamare il modello e scrivere il file sono due nodi, `next = StepWrite` corrisponde a un legame che va da `model` a `write`. Per la prima generazione del codice si percorre questo legame, e anche per le correzioni successive si percorre questo legame, quindi nel grafico è necessario definirlo una sola volta. Per quanto riguarda la versione di codice che verrà scritta in `order.go`, il nodo di scrittura può essere letto dal `state.Request` attuale. [State del builder](../../01-agent-and-harness/code/control-flow/main.go#L90)

Arrivato al branch di test, il prossimo passo è vedere i risultati di questo test. `runGraph` registra prima i risultati in `state.Result`, poi chiama `afterTest`. Se il test è riuscito, il task termina. Se il test fallisce, la funzione deve verificare se si è esauriti tutti i punti di correzione, per decidere se tornare al modello per continuare le correzioni o terminare con il fallimento. [Codice del branch di test](../../01-agent-and-harness/code/control-flow/main.go#L146)

## Registrare i nodi e i collegamenti in Go

Successivamente, utilizzando la struttura `GraphDefinition` in linguaggio Go, descriviamo il processo che abbiamo visto in `runGraph`. Turi utilizza una tabella per memorizzare i nomi dei nodi e le funzioni corrispondenti. Le funzioni presenti nel tabellone utilizzano lo stesso signature: ricevono lo stato attuale `State` e restituiscono `Update` per indicare i cambiamenti che si sono verificati in questo passaggio. Qui viene utilizzato il formato semplificato `State`, che include i risultati dei test, il numero di correzioni apportate e i report dei nodi. [Definizione di State e Update](../code/graph-semantics/main.go#L18)

```go
const (
	START = "START"
	END   = "END"
)

type EdgeSpec struct {
	From string
	To   string
}

type Node func(State) Update
type Route func(State) string

type GraphDefinition struct {
	Nodes  map[string]Node
	Edges  []EdgeSpec
	Routes map[string]Route
}
```

`Nodes` permette di trovare le funzioni per i nodi di scrittura con il nome `"write"`. In `Edges`, un legame fisso richiede solo due nomi: `From` è il punto di partenza e `To` è il punto di arrivo. Per testare come scegliere il nodo successivo in base ai risultati, i suoi nomi e la funzione di routing vengono inseriti in `Routes`. La funzione di routing riceve lo stato attuale e restituisce il nome del nodo successivo.

Ad esempio, con `model → write`, mentre si scrive nelle `Edges`, i `model` e i `write` ai due estremi devono avere le funzioni corrispondenti nei `Nodes`. Le `START` e le `END` sono eccezioni: la prima viene utilizzata solo come punto di partenza, mentre la seconda solo come punto di arrivo, e non è necessario registrare funzioni per entrambe. Anche i nomi restituiti dai test di routing seguono questa regola, potendo riferirsi a nodi lavorati registrati o a `END`.

Con questi tre campi, è possibile scrivere il processo per modificare l'ordine tramite il costruttore. Questa volta aggiungiamo anche un nodo per visualizzare il modulo di richiesta di ordine. Il `firstGraph` seguente riceve quattro funzioni di nodi e il limite massimo di correzioni, e restituisce la definizione di questo grafico. [firstGraph codice sorgente](../code/graph-semantics/main.go#L49)

```go
func firstGraph(model, write, test, preview Node, maxRepairs int) GraphDefinition {
	return GraphDefinition{
		Nodes: map[string]Node{
			"model": model, "write": write, "test": test, "preview": preview,
		},
		Edges: []EdgeSpec{
			{From: START, To: "model"},
			{From: "model", To: "write"},
			{From: "write", To: "test"},
			{From: "preview", To: END},
		},
		Routes: map[string]Route{
			"test": func(state State) string { return routeAfterTest(state, maxRepairs) },
		},
	}
}
```

Seguendo i primi tre bordi fissi, da `START` si arriva in ordine a `model`, `write` e `test`. A `test`, la funzione di routing guarda prima `state.Result.Passed`. Se il test è riuscito, viene restituito `preview`; dopo la generazione del preview, il quarto bordo fisso punta da `preview` a `END`. Se il test fallisce, quando le possibilità di correzione si esauriscono, viene restituito direttamente `END`, mentre se ci sono ancora possibilità, viene restituito `model`. Pertanto, anche l'ultima correzione, se supera il test, può generare un preview. [Codice della funzione di routing](../code/graph-semantics/main.go#L79)

`Nodes["preview"]` la funzione restituisce l’HTML di un modulo di ordine. Nel modulo c’è un pulsante “Americano 18 euro”, che utilizza gli stessi metodi e nomi dei campi dell’unità precedente. Quando si clicca sul pulsante, il browser invia a `/orders` `product_id=americano`. [Codice sorgente del nodo preview](../code/graph-semantics/main.go#L156)

Il programma di esempio chiama prima il nodo del modello simulato, stampa il rapporto del nodo e i bordi fissi nel grafico, poi passa tre stati al percorso di test. Solo quando il percorso è selezionato come `preview`, il programma richiede la funzione del nodo con quel nome, la chiama e stampa il risultato restituito. Il modello, la scrittura e il test continuano a utilizzare nodi simulati; qui si osservano i risultati di test fissi per vedere le tre destinazioni. [Codice di esempio](../code/graph-semantics/main.go#L168) · [Esempio `graph` per eseguire questo articolo](../code/graph-semantics/README.md#运行)

```text
节点 model：模拟模型调用
START -> model
model -> write
write -> test
preview -> END
test 失败，修复 0 次 -> model
test 失败，修复 1 次 -> END
test 通过 -> preview
<form action="/orders" method="post"><button name="product_id" value="americano">美式 18 元</button></form>
```

Dopo quella riga che ha superato il test c'è il form. Le due strade sul diagramma finiscono entrambe a `END`, e se è stato superato il test viene registrato in `state.Result.Passed`. [Entrata e fine di LangGraph](https://docs.langchain.com/oss/python/langgraph/graph-api#end-node)

![Entrare in ordine da START: model, write e test. Quando il test è riuscito, passare prima per preview e poi per END; se fallisce e si esauriscono tutti i riparamenti, andare direttamente a END, e se è ancora possibile riparare, tornare indietro verso il lato destro fino a model](../assets/04-first-graph.svg#it)

_Figura 1: La chiamata al modello, la scrittura dei file e i test sono rappresentati da un quadrato ciascuno. La funzione di routing all’interno del rombo sceglie il livello di visualizzazione, la correzione o la fine in base ai risultati dei test e al numero di correzioni apportate._

Per selezionare la funzione di routing `preview`, è necessario prima leggere il risultato del test che ha avuto successo. Supponiamo che l'interfaccia ordini sia stata riparata una volta, il nodo di test deve aggiornare lo stato con `Result` da fallimento a successo, e `RepairCount` dovrebbe rimanere 1. Come può il nodo di test restituire solo il nuovo risultato del test? Nella prossima parte spiegheremo il ruolo di `Update` con questa aggiornamento. [Articolo 05](05-state-and-update.md)
