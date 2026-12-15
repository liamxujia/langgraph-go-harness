---
id: "super-step"
number: "08"
unit: "2"
unit_title: "Seguire l’esecuzione di un grafo"
title: "Super-step: letture parallele, applicazione delle modifiche e turno successivo"
author: "Liam Xu"
language: "it"
status: "draft"
review_status: "translation-draft"
translated_from: "zh-CN"
code_status: "verified-local-example"
code_verified_at: "2026-12-09"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# Super-step: letture parallele, applicazione delle modifiche e turno successivo

Costruire un Agent Harness affidabile in Go · Articolo 08 · [Indice dell’unità](README.md) · [Originale in cinese](../zh/08-super-step.md)

Il costruttore è pronto per effettuare il controllo dei campi e il controllo dello stato di risposta per la stessa versione dell'interfaccia ordine. Entrambi i processi non richiedono i risultati dell'altro e possono iniziare da un medesimo input. Dopo il passaggio del test, ci aspettiamo di vedere i report dei due controlli sotto il form di ordinazione. Per generare questo preview, quando il costruttore dovrebbe inviare il report a `preview`?

L’ultimo rapporto ha già definito come aggiungere nuovi dati, ora bisogna determinare quando avverrà l’aggiunta. Se il primo controllo modifica immediatamente State, i controlli successivi potrebbero leggere un nuovo rapporto; se tutti i aggiornamenti vengono raccolti e poi combinati, i due controlli leggeranno lo stato all’inizio di questa fase. Questa differenza nell’ordine di esecuzione cambierà le informazioni che i nodi possono utilizzare.

## Suddividere l’esecuzione del grafo in turni

Guarda prima il `firstGraph` definito in precedenza. Per completare una generazione, una scrittura e un test lungo `model → write → test`, sono necessarie tre fasi. Quando il test è riuscito, nella quarta fase si esegue `preview` per ottenere una preview, poi si arriva a `END`. Se il test fallisce e c'è ancora la possibilità di correzioni, nella quarta fase si torna al `model`. [Definizione della figura e percorso di test](04-from-rungraph-to-langgraph.md)

In questo articolo, `demoRound` inizia con le verifiche, mostrando solo il caso in cui entrambe le verifiche sono superate. La prima fase include la verifica dei campi dell'ordine e la verifica dello stato della risposta. Entrambi i `Reports` letti sono liste vuote, e ciascuno invia un rapporto tramite `Update.Reports`. Alla fine del turno, il Reducer di `Reports` aggiunge i due rapporti alla lista.

Nel secondo turno viene utilizzato il nodo `preview` precedente. Legge i report di controllo dal `State.Reports` unificato e li inserisce sotto il formulario di ordine.

LangGraph definisce questo ciclo di esecuzione come Super-step. I nodi in uno stesso Super-step possono lavorare in parallelo; le modifiche allo stato prodotte in questo ciclo vengono utilizzate nei cicli successivi. Il motore di runtime di base divide ogni passo in tre fasi: selezione del lavoro da eseguire, esecuzione del lavoro e aggiornamento dello stato. [LangGraph runtime](https://docs.langchain.com/oss/python/langgraph/pregel)

![I rapporti di Ruchen sono vuoti, e per due controlli è stato restituito un rapporto ciascuno. Dopo la combinazione alla fine del ciclo, il preview del ciclo successivo è elencato sotto il form con due rapporti.](../assets/08-super-step.svg#it)

_Figura 1: Due verifiche vengono eseguite nella prima fase di lettura degli input, e l’aggiornamento avviene alla fine del turno. Nella seconda fase, il `preview` del lettore combina i risultati._

Questa figura rappresenta il momento in cui lo stato è visibile. Anche se la verifica dei campi viene completata prima, il rapporto risultante non diventa un nuovo input per la verifica dello stato della risposta nel corso successivo. Se la verifica dello stato della risposta richiede effettivamente i risultati della verifica dei campi, allora i due processi devono essere collegati in modo che avvengano in sequenza.

## Osservare quali valori legge ciascuna delle due funzioni

Per stampare questa distinzione, continuiamo a utilizzare i report fissi, senza avviare i test reali dell'interfaccia ordini. State e Update seguono la definizione del [Articolo 05](05-state-and-update.md#state-replacement): il `Reports` di quest’ultimo conserva i report esistenti, mentre il `Reports` di State porta solo il report aggiunto in questa volta. Ogni funzione di controllo riceve State e restituisce Update, che può essere rappresentato dal tipo di funzione seguente:

```go
type Check func(State) Update
```

Nel contesto di [`demoRound`](../code/graph-semantics/main.go), due controlli stampano innanzitutto il numero di rapporti letti, per poi restituire ciascuno un nuovo rapporto. `snapshot` è l’input ricevuto da questa chiamata:

```go
checkField := func(snapshot State) Update {
	fmt.Printf("字段检查：读到 %d 条报告\n", len(snapshot.Reports))
	return Update{Reports: []string{"订单字段检查：通过"}}
}
checkStatus := func(snapshot State) Update {
	fmt.Printf("响应状态检查：读到 %d 条报告\n", len(snapshot.Reports))
	return Update{Reports: []string{"响应状态检查：通过"}}
}
```

## Eseguire due verifiche in concorrenza con le goroutine

Se si chiama direttamente `checkField(state)`, il chiamante deve aspettare che restituisca il risultato prima di eseguire la riga successiva. Go può essere utilizzato `go` La frase inizia un… **goroutine** Lasciare che la funzione venga eseguita in modo indipendente, mentre il chiamante continua il proprio processo. In questo modo, dopo la verifica dei campi di avvio `runRound`, è possibile procedere con la verifica dello stato di risposta. [Le istruzioni “go” nelle specifiche del linguaggio Go](https://go.dev/ref/spec#Go_statements)

`runRound(state, checkField, checkStatus)` assegna due funzioni di controllo alla stessa round. `checks ...Check` è un modo di parametri variabili in Go, che permette di passare zero o più funzioni di controllo. Nella funzione, `checks` è un sottoposto `[]Check`, e il ciclo avvia una goroutine per ogni elemento di controllo.

```go
func runRound(state State, checks ...Check) (State, []Update, error) {
	updates := make([]Update, len(checks))
	var wg sync.WaitGroup
	wg.Add(len(checks))
	for i, check := range checks {
		snapshot := state
		snapshot.Reports = append([]string(nil), state.Reports...)
		go func() {
			defer wg.Done()
			updates[i] = check(snapshot)
		}()
	}
	wg.Wait()
	next, err := applyRoundUpdates(state, updates)
	return next, updates, err
}
```

`runRound` copia lo stato iniziale del round e l'elenco di report per ogni controllo. I campi di controllo scrivono il `Update` restituito in `updates[0]`, mentre i controlli dello stato di risposta scrivono in `updates[1]`. Solo quando entrambi i controlli sono terminati, `wg.Wait()` restituisce e `runRound` chiama `applyRoundUpdates` per unire questi due aggiornamenti. [Funzione di unione precedente](07-reducer-semantics.md#merge-round-updates)

`demoRound` inizia da `State{}`, passando due funzioni di controllo a `runRound`:

```go
state := State{}
next, updates, err := runRound(state, checkField, checkStatus)
if err != nil {
	panic(err)
}
fmt.Printf("轮末：收集 %d 个 Update，合并后有 %d 条报告\n", len(updates), len(next.Reports))
```

Questa volta l'esperimento di supporto eseguito, lo stato di risposta controlla prima il numero di report che ha letto. [Metodo di esecuzione](../code/graph-semantics/README.md#运行)

```text
响应状态检查：读到 0 条报告
字段检查：读到 0 条报告
轮末：收集 2 个 Update，合并后有 2 条报告
```

`for range` inizia prima l'ispezione dei campi basata sul indice di taglia, poi l'ispezione dello stato di risposta. Le due goroutine si eseguono separatamente e anche l'ispezione dello stato di risposta più tarda potrebbe essere stampata per prima, proprio come l’output sopra. Indipendentemente da chi stampa per primo, entrambe le ispezioni mostrano un rapporto di zero righe all'inizio del turno. Solo quando entrambe le aggiornamenti vengono combinati in `next.Reports`, il programma stampa la riga “Fine del turno”.

## Passare il nuovo stato al turno successivo

Dopo il primo round di ritorno a `next`, `demoRound` chiama di nuovo `runRound`, passando `next` alla funzione Go `previewOrderForm` associata a `preview`. Questa funzione trasforma ogni rapporto in un `<li>` e restituisce un HTML contenente il form e la lista in `Update.Reports`. [Codice sorgente della funzione di preview](../code/graph-semantics/main.go#L156)

```go
final, _, err := runRound(next, previewOrderForm)
if err != nil {
	panic(err)
}
fmt.Println(final.Reports[len(final.Reports)-1])
```

Alla fine del secondo turno, i primi due elementi di `final.Reports` sono ancora i report di controllo, mentre l'ultimo è il preview appena generato. Il programma stampa quest'ultimo:

```html
<form action="/orders" method="post"><button name="product_id" value="americano">美式 18 元</button></form>
<ul><li>订单字段检查：通过</li><li>响应状态检查：通过</li></ul>
```

Durante due chiamate a `runRound`, `demoRound` specifica direttamente i nodi della corsa. Confrontiamo lo stato letto nelle due corsie e le aggiornamenti restituiti:

| Riepilogo delle fasi di esecuzione | Nodo di questa round | Il nodo legge `Reports` | In questa round restituito l'Update | Il `Reports` unificato | Nella prossima fase dei nodi |
| -------- | ---------------------- | -------------------- | ----------------- | ------------------ | ---------- |
| Primo turno | Verifica dei campi, verifica dello stato della risposta | Entrambi sono liste vuote. | Aggiungere un rapporto per ogni nuovo elemento. | Due rapporti di ispezione | `preview` |
| Seconda fase | `preview` | Due rapporti di ispezione | Un preview di HTML | Due rapporti e una anteprima | Nessuno |

## Che cosa succede se si aggiorna lo stato appena termina ogni nodo

Confrontando, segue un modo diverso di chiamata. `state` è lo stesso stato vuoto, e le due funzioni di controllo usano ancora le definizioni precedenti:

```go
state = applyUpdate(state, checkField(state))
state = applyUpdate(state, checkStatus(state))
```

Dopo la prima riga, `state.Reports` contiene un rapporto. Nella seconda riga viene chiamata di nuovo la verifica dello stato di risposta, e il numero letto sarà 1. Entrambi i risultati potrebbero comunque rimanere nella lista, ma gli input del secondo lavoro sono cambiati.

Questo metodo di scrittura è adatto per i processi in cui il secondo passo richiede il risultato del primo passo. Utilizzandolo per simulare “due nodi che leggono gli input nello stesso turno”, ciò non corrisponde alle regole previste. I test di verifica registrano separatamente il numero di dati letti dai nodi in entrambi i casi: dopo la raccolta nello stesso turno, si ottiene `0、0`; applicando le modifiche successive, si ottiene `0、1`. È possibile confrontare soltanto il numero totale dei risultati finali, ma non è possibile rilevare questa differenza.

Anche se si applica un blocco al letto e scrittura dello stato condiviso, non appena il primo nodo restituisce il risultato, lo stato viene modificato e i nodi successivi possono vedere il nuovo report. Qui due goroutine leggono separatamente lo stato iniziale, e solo dopo che entrambe terminano viene applicata la modifica, quindi i dati visualizzati dalle due verifiche sono identici. La snapshot contiene solo `State`. Se le verifiche devono anche leggere il codice dal disco, entrambe le verifiche devono utilizzare la stessa versione del file.

## Se l’unione fallisce, l’anteprima non viene generata

Entrambe le ispezioni hanno fornito un rapporto, e `applyRoundUpdates` può aggiungere entrambi nei `Reports`. Se entrambi i `Update` contengono anche un `Result`, potrebbe verificarsi un conflitto, poiché il `Result` accetta una sola modifica per round.

In questo momento entrambe le verifiche sono state completate, ma `next` restituito da `runRound` è ancora nello stato iniziale, e nessun rapporto nuovo viene scritto. `demoRound`, dopo aver ricevuto un errore, esegue `panic(err)`, e l'esecuzione completa fallisce alla fine del primo turno; il `preview` del secondo turno non viene avviato. `END` è il punto finale indicato dal bordo nella figura precedente, e la combinazione degli errori non attiva un percorso che porta a `END`.

In LangGraph versione Python, lo stesso conflitto fa sì che `graph.invoke(...)` lanci l'errore `InvalidUpdateError` al chiamante. Anche se il chiamante cattura l'eccezione, questa esecuzione si ferma alla fine del turno. Le due funzioni di controllo in questo articolo restituiscono ciascuna un singolo `Reports`; alla fine del turno, entrambi i report vengono aggiunti allo stato per essere letti durante il `preview` del turno successivo. [Conflitto di scrittura nel turno di LangGraph](https://docs.langchain.com/oss/python/langgraph/errors/INVALID_CONCURRENT_GRAPH_UPDATE)

I nodi che vengono utilizzati in queste due run sono direttamente specificati da `demoRound`. Per far sì che il runtime selezioni i nodi successivi lungo i bordi del grafico, è necessario prima confermare che tutti i nodi indicati dai bordi siano registrati. Nella prossima sezione, questa verifica viene effettuata durante la fase di compilazione del grafico. 《Definire e compilare un grafico》

## Codice degli esempi

- [Articoli 04–08: Definizione di diagramma, aggiornamento locale, routing, unione e round di esecuzione](../code/graph-semantics/README.md)
- [Parte 02–03: Scrittura di file reali e traccia di test di interfaccia](../../01-agent-and-harness/code/control-flow/README.md)
