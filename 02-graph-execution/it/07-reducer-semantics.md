---
id: "reducer-semantics"
number: "07"
unit: "2"
unit_title: "Seguire l’esecuzione di un grafo"
title: "Come un Reducer unisce le modifiche allo stato: sovrascrittura, aggiunta e conflitti"
author: "Liam Xu"
language: "it"
status: "draft"
review_status: "translation-draft"
translated_from: "zh-CN"
code_status: "verified-local-example"
code_verified_at: "2026-09-30"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# Come un Reducer unisce le modifiche allo stato: sovrascrittura, aggiunta e conflitti

Costruire un Agent Harness affidabile in Go · Articolo 07 · [Indice dell’unità](README.md) · [Originale in cinese](../zh/07-reducer-semantics.md)

Il costruttore ha testato di nuovo l’interfaccia dell’ordine corretta e ha ottenuto nuovi risultati. A questo punto, il `Result` in State dovrebbe conservare il risultato più recente, e i vecchi risultati falliti possono essere sovrascriviti. Lo stesso codice interfaccia deve anche superare la verifica dei campi e la verifica dello stato della risposta. Per vedere entrambi i risultati nella previsualizzazione del form di ordinazione, il costruttore deve conservare entrambi i report.

Dopo aver scritto il rapporto di controllo dei campi in una lista, utilizzando il rapporto di controllo dello stato di risposta per sovrascriverlo, si può vedere solo l'ultimo elemento. Al contrario, se si aggiungono tutti i risultati dei test, i router successivi non possono più essere determinati direttamente con `Result.Passed`. Le informazioni che il campo conserva determinano come ricevere le aggiornamenti.

## Dalla sovrascrittura di un risultato all’aggiunta di rapporti

I esperimenti precedenti hanno definito tre stati: `Result` conserva i risultati degli ultimi test, `RepairCount` conserva il numero di riparazioni, e `Reports` conserva i report di controllo. I nodi restituiscono i risultati di questa volta tramite `Update`, per i tipi di dati vedi [State e Update](05-state-and-update.md#state-replacement).

Per `Result`, l’aggiornamento completo viene eseguito in una sola volta. Ad esempio, se il valore precedente era `TestResult{Passed: false, Output: "缺少 id"}`, mentre il nuovo valore è `TestResult{Passed: true, Output: "ok"}`, dopo l’applicazione dell’aggiornamento, lo stato rimane solo il secondo valore. Questo corrisponde all’uso del “risultato dei test più recenti”.

Per `Reports`, vogliamo mantenere la lista precedente e aggiungere i contenuti nuovi. Il metodo `applyUpdate` della sezione 05 ha implementato questa regola usando `append`. I valori vecchi dei campi di ricezione e la funzione che calcola il nuovo valore sono chiamati Reducer. Scrivendo le regole in forma di relazione, possono essere lette separatamente come:

```text
覆盖：新测试结果 = 本次交回的测试结果
追加：新报告列表 = 已有报告列表 + 本次新增报告
```

LangGraph imposta il Reducer per ciascun stato; quando non è specificato esplicitamente, si utilizza la sovrapposizione. Pertanto, un campo di lista non viene automaticamente aggiunto solo perché il tipo è una lista; è necessario dichiarare chiaramente il modo di fusione. [Descrizione del Reducer di LangGraph](https://docs.langchain.com/oss/python/langgraph/graph-api#reducers)

`Reports` contiene già un record di “iniziare il controllo”. Di seguito vengono inviati due report simulati con `Update`, ciascuno per il controllo dei campi ordine e per il controllo dello stato della risposta.

```go
state := State{Reports: []string{"开始检查"}}
updates := []Update{
	{Reports: []string{"订单字段检查：通过"}},
	{Reports: []string{"响应状态检查：通过"}},
}
```

## Che cosa succede se due nodi scrivono nello stesso campo a valore singolo

Supponendo che il controllo dei campi dell'ordine sia avvenuto con successo, il controllo dello stato di risposta fallisce. Se entrambi i nodi scrivono le proprie conclusioni in `Result`, quale dovrebbe essere mantenuto?

Se le modifiche vengono applicate in modo sequenziale, l’ultima modifica determinerà il valore finale. Tuttavia, la sequenza all’interno della lista non indica quale regola deve essere seguita per verificare se “l’intero interfaccia funziona correttamente”. Anche se si utilizza un meccanismo di protezione per evitare che due modifiche vengano eseguite contemporaneamente, non viene comunque specificato quale conclusione dovrebbe essere adottata.

Questo è diverso da quando il medesimo nodo di test viene riparato una volta prima e una volta dopo. Il secondo caso avviene in due fasi successive: la seconda fase rappresenta davvero il test aggiornato; i risultati della prima fase appartengono alla stessa operazione, senza alcuna relazione di “la fase successiva è più recente della fase precedente”. Per ora, si considera come “fase” tutti quei lavori che vengono raccolti e combinati insieme. Nella prossima sezione verrà spiegato come vengono suddivise le fasi durante il funzionamento del sistema.

In LangGraph, se non viene specificato un Reducer per un campo, due nodi che aggiornano lo stesso campo nello stesso turno provocano il `INVALID_CONCURRENT_GRAPH_UPDATE`. [Conflitto di aggiornamento nello stesso turno di LangGraph](https://docs.langchain.com/oss/python/langgraph/errors/INVALID_CONCURRENT_GRAPH_UPDATE)

L’esempio di Go permette anche a `Result` e `RepairCount` di ricevere al massimo un aggiornamento per ogni round. I report delle due verifiche possono essere salvati come campi, e in questo esempio vengono aggiunti separatamente alla stessa lista `Reports`.

Se si vuole un riepilogo automatico, ogni rapporto può contenere il nome della verifica con `Name` e `Passed` per indicare se è stato superato. Solo quando sia la verifica dei campi dell'ordine che lo stato della verifica di risposta siano superati, si considera che l'operazione è riuscita.

<a id="merge-round-updates"></a>

## Come si combinano gli aggiornamenti di un turno

Nell’esempio di Go è definito `applyRoundUpdates`, che applica gli `Update` restituiti dai nodi del round al copia `next` del `State` all'inizio del round. Quando la fusione avviene con successo, la funzione restituisce `next`. Se entrambi i nodi scrivono `Result` o `RepairCount`, restituisce lo stato originale e l'errore. [Codice sorgente della funzione di fusione](../code/graph-semantics/main.go#L112)

```go
func applyRoundUpdates(state State, updates []Update) (State, error) {
	next := state
	next.Reports = append([]string(nil), state.Reports...)
	resultWritten, repairCountWritten := false, false
	for _, update := range updates {
		if update.Result != nil {
			if resultWritten {
				return state, errors.New("同一轮有多个节点写入 Result")
			}
			next.Result = *update.Result
			resultWritten = true
		}
		if update.RepairCount != nil {
			if repairCountWritten {
				return state, errors.New("同一轮有多个节点写入 RepairCount")
			}
			next.RepairCount = *update.RepairCount
			repairCountWritten = true
		}
		next.Reports = append(next.Reports, update.Reports...)
	}
	return next, nil
}
```

Due variabili booleanhe indicano se è stato effettuato un inserimento per il campo corrispondente in questa round. Quando si avvia ogni chiamata, entrambe sono `false`, e non impediscono che la prossima round aggiorni nuovamente lo stesso campo. Anche se il valore restituito dal secondo nodo in questa round è identico a quello del primo, in questo esempio viene rifiutato il secondo inserimento: la regola si basa sul numero di inserimenti, non sulla differenza dei valori.

Funzione di esempio `demoReducer` trasmette il `state` preparato in precedenza e due rapporti a `applyRoundUpdates`. Dopo il successo della fusione, stampa `next.Reports`. [Codice sorgente di esempio](../code/graph-semantics/main.go#L225)

```go
next, err := applyRoundUpdates(state, updates)
if err != nil {
	panic(err)
}
fmt.Printf("合并：%s\n", strings.Join(next.Reports, " | "))
```

L’“verifica iniziale” iniziale rimane nell’ultimo elemento della lista; le due modifiche vengono aggiunte successivamente, così che il risultato è:

```text
合并：开始检查 | 订单字段检查：通过 | 响应状态检查：通过
```

Prepara due nuove aggiornamenti per `Result`. Per l'esperimento, i testi `A` e `B` vengono distinti; qui non ci interessa il risultato specifico di entrambi i test, ma osserva cosa succede quando si scrive un campo contemporaneamente. La chiamata seguente continua a passare la `state` inizialmente solo con "inizio ispezione".

```go
a, b := TestResult{Output: "A"}, TestResult{Output: "B"}
_, err = applyRoundUpdates(state, []Update{{Result: &a}, {Result: &b}})
fmt.Printf("冲突：%v\n", err)
```

`applyRoundUpdates` scrive `a` in `next.Result` e imposta `resultWritten` a `true`. Quando si tratta di `b`, si scopre che in questa round è già stato scritto `Result`, quindi restituisce lo stato originale e l'errore. `demoReducer` riceve questo errore con `err` e lo stampa.

```text
冲突：同一轮有多个节点写入 Result
```

## L’ordine di aggiunta influisce sulla lista risultante

Nell'esperimento di Go, `updates[0]` è il rapporto del campo ordine e `updates[1]` è il rapporto dello stato di risposta. `applyRoundUpdates` esamina l'insieme da capo a capo, aggiungendo ogni rapporto all'estremità finale della lista. La seconda chiamata passa `[]Update{updates[1], updates[0]}`, quindi questa volta viene aggiunto prima il rapporto dello stato di risposta. [Codice per lo scambio delle due aggiornamenti](../code/graph-semantics/main.go#L236)

```text
交换更新顺序：开始检查 | 响应状态检查：通过 | 订单字段检查：通过
```

Durante la composizione, chiamiamo il nodo di controllo del campo ordine `a_fields`, il nodo di controllo dello stato di risposta `z_status`, e li colleghiamo separatamente dal medesimo punto di partenza. Quando LangGraph si prepara per il turno di lavoro, genera per ogni controllo **percorso di task** in base al metodo di trigger e al nome del nodo. Quando entrambi i controlli sono completati, durante l'esecuzione vengono aggiornati seguendo questi due percorsi. Entrambi i nodi sono triggerati da edge fisse, e nel percorso solo i nomi dei nodi differiscono, quindi il rapporto di `a_fields` viene aggiunto prima in ordine alfabetico. [Posizione in cui viene generato il percorso di task durante l'esecuzione](https://github.com/langchain-ai/langgraph/blob/1.3.0/libs/langgraph/langgraph/pregel/_algo.py#L461) · [Posizione in cui vengono aggiornati gli applicazioni alla fine del turno](https://github.com/langchain-ai/langgraph/blob/1.3.0/libs/langgraph/langgraph/pregel/_algo.py#L241)

Nello stesso grafico, si cambia solo l'ordine di completamento dei due nodi, mentre l'ordine dei due rapporti rimane invariato. I nomi dei nodi vengono sostituiti con `z_fields` e `a_status`, e si fa in modo che il controllo dello stato di risposta venga completato prima, mentre il rapporto dello stato di risposta viene mostrato prima. L'interfaccia pubblica di LangGraph non garantisce che le aggiornamenti paralleli siano ordinati secondo i nomi dei nodi. Se la pagina richiede che il rapporto sui campi dell'ordine venga sempre mostrato per primo, il costruttore deve specificare chiaramente questo ordine durante la visualizzazione. [LangGraph Parallel Branches and Result Order](https://docs.langchain.com/oss/python/langgraph/graph-api-control-flow#run-graph-nodes-in-parallel)

## Che cosa succede aggiungendo una lista vuota o ripetendo un rapporto

Partendo dallo stesso stato dei tre rapporti esistenti, l'esperimento chiama `applyUpdate` due volte. Una volta con una lista vuota, l'altra volta con il rapporto di controllo dei campi degli ordini già registrati. [Codice sorgente delle due chiamate](../code/graph-semantics/main.go#L241)

```text
追加空列表后 3 条；重复追加字段报告后 4 条
```

In entrambe le chiamate sono state mantenute le tre relazioni originali. Dopo la seconda chiamata, "Controllo campi ordine: approvato" appare due volte, poiché `append` aggiunge elementi uno per uno, anche se il contenuto delle relazioni è identico.

Ora, i rapporti delle due verifiche possono essere combinati come previsto, e i conflitti nei campi singoli vengono anche indicati con un fallimento esplicito. Tuttavia, durante l'esecuzione della seconda verifica, si dovrebbe aver visto il rapporto restituito dalla prima verifica? [Prossimo articolo](08-super-step.md) descriverà, in una sola sessione completa, la sequenza di lettura degli input, la raccolta delle aggiornamenti e la generazione del nuovo stato dei nodi.

[README associato: Esperimenti di copertura, aggiunta e conflitto](../code/graph-semantics/README.md#运行) elenca i risultati di esecuzione per la fusione dei report, lo scambio dell’ordine, le aggiornamenti vuote e le aggiunte ripetute.
