---
id: "edges-and-command"
number: "06"
unit: "2"
unit_title: "Seguire l’esecuzione di un grafo"
title: "Collegare i nodi con Edges e restituire modifiche e destinazione con Command"
author: "Liam Xu"
language: "it"
status: "draft"
review_status: "translation-draft"
translated_from: "zh-CN"
code_status: "verified-local-example"
code_verified_at: "2026-11-29"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# Collegare i nodi con Edges e restituire modifiche e destinazione con Command

Costruire un Agent Harness affidabile in Go · Articolo 06 · [Indice dell’unità](README.md) · [Originale in cinese](../zh/06-edges-and-command.md)

Il costruttore scrive l’interfaccia dell’ordine nei file, e poi esegue i test. Il primo test fallisce: l’output indica “缺少 id” (mancanza di id). Questa volta è possibile correggere il problema; il costruttore dovrebbe quindi tornare al nodo del modello per richiedere la correzione. In che modo viene gestito il percorso che va dalla scrittura ai test, e poi dal test al modello?

## Determinare il passo successivo con archi fissi e condizionali

Il collegamento fra due nodi si chiama arco. Dopo la scrittura riuscita del file si esegue sempre il test: possiamo quindi collegare `write` a `test` al momento di costruire il grafo. È un **arco fisso**. Nell’esempio Go, `firstGraph` inserisce `{From: "write", To: "test"}` in `GraphDefinition.Edges`, fissando sia il nodo di partenza sia quello di arrivo. [L’arco fisso nel grafo](../code/graph-semantics/main.go#L54)

L’arco da seguire in uscita da `test` dipende dal risultato. Se il test riesce, si passa a `preview`. Se fallisce e rimane un tentativo di correzione, si torna a `model`. Esauriti i tentativi, si arriva a `END`. È un **arco condizionale**. Nell’esempio Go la funzione di instradamento è registrata in `Routes["test"]`. Il chiamante le passa lo `State` in cui è già stato scritto il risultato del test e la funzione sceglie la destinazione. [Registrazione della funzione](../code/graph-semantics/main.go#L60) · [Decisione dopo il test](../code/graph-semantics/main.go#L79)

La funzione registrata in `Routes["test"]` chiamerà `routeAfterTest(state, maxRepairs)`. `state` è lo stato inviato e `maxRepairs` è il limite massimo di riparazioni impostato durante la costruzione.

```go
func routeAfterTest(state State, maxRepairs int) string {
	if state.Result.Passed {
		return "preview"
	}
	if state.RepairCount >= maxRepairs {
		return END
	}
	return "model"
}
```

In termini di LangGraph, una connessione preimpostata come `write → test` è un arco normale, mentre una connessione che richiede lo scopo attraverso una funzione di routing per leggere lo stato e scegliere il passo successivo è un arco condizionale. [Archi di LangGraph](https://docs.langchain.com/oss/python/langgraph/graph-api#edges)

## Quali risultati dei test riceve la funzione di instradamento

Il messaggio "缺少 id" all'inizio è il risultato ottenuto dopo l'esecuzione effettiva del test dell'interfaccia ordine. Se il builder non riesce nemmeno a avviare `go test`, bisogna far riparare l'interfaccia ordine dal modello? Negli esempi Go utilizzate per i test, la branca di test di `runGraph` ottiene i risultati in questo ordine e sceglie il passo successivo. [Branca di test di runGraph](../../01-agent-and-harness/code/control-flow/main.go#L146)

```go
result, err := tools.Test()
if err != nil {
	return state, trace, err
}
state.Result = result
next = afterTest(state, maxRepairs)
```

Quando il rapporto di test dell'interfaccia ordine è "缺少 id", `tools.Test()` inserisce l’output in `result.Output`, impostando `result.Passed` su `false`. Il comando di test è già stata eseguita e ha fornito i risultati, quindi qui `err` è `nil`. `runGraph` scrive questi risultati nello stato e li passa a `afterTest` per il controllo. In un altro caso, se il builder non trova il comando `go` nell'ambiente di esecuzione, `tools.Test()` restituisce un errore di avvio. `runGraph` restituisce direttamente in `if`, e il percorso si ferma a `test`, senza utilizzare alcuna opportunità di correzione. [Come gli strumenti di test restituiscono risultati ed errori](../../01-agent-and-harness/code/control-flow/main.go#L47)

Nell’esempio di diagramma, i risultati dei test per la “缺少 id” vengono inseriti in anticipo in `State`, a partire dal passaggio di determinazione del routing. Il numero di correzioni applicate è 0, che è inferiore al limite massimo di 1; quindi `routeAfterTest(state, 1)` restituisce `"model"`. Il costruttore deve anche registrare questa correzione. Nell’esempio di flusso di controllo, questa responsabilità spetta all’utente che effettua l’invocazione. Dopo che `afterTest` seleziona il modello, `runGraph` legge i file da correggere e poi esegue `state.RepairCount++`. [Come preparare la correzione per runGraph](../../01-agent-and-harness/code/control-flow/main.go#L153)

## Restituire il numero di correzioni e la destinazione con un solo Command

La funzione che decide se tentare una correzione può restituire al chiamante sia la destinazione sia il nuovo contatore. A questo scopo l’esempio Go definisce `Command`: `Goto` contiene la destinazione e `Update` ha lo stesso tipo dell’aggiornamento parziale restituito dal nodo di test. Il programma `demoRoute` chiama direttamente `decideAfterTest`, passando lo `State` con il risultato del test e il limite di correzioni, e riceve un `Command`. [Campi di Update](05-state-and-update.md#state-replacement) · [Sorgente di decideAfterTest](../code/graph-semantics/main.go#L94)

```go
type Command struct {
	Update Update
	Goto   string
}

func decideAfterTest(state State, maxRepairs int) Command {
	next := routeAfterTest(state, maxRepairs)
	if next != "model" {
		return Command{Goto: next}
	}
	repairCount := state.RepairCount + 1
	return Command{Update: Update{RepairCount: &repairCount}, Goto: next}
}
```

Quando il primo test fallisce, `next` diventa `model`; la funzione inserisce il nuovo valore 1 in `Update.RepairCount`. In questo caso, il valore nel stato originale rimane ancora 0. I seguenti righe provengono da `demoRoute`: vediamo quando il chiamante scriverà 1 nel stato. [Codice sorgente di demoRoute](../code/graph-semantics/main.go#L205)

```go
state := State{Result: TestResult{Passed: false, Output: "缺少 id"}}
command := decideAfterTest(state, 1)
repairState := applyUpdate(state, command.Update)
fmt.Printf("开始修复：goto=%s，修复次数=%d\n", command.Goto, repairState.RepairCount)
```

```text
开始修复：goto=model，修复次数=1
```

Il valore `model` proviene da `command.Goto`, mentre il valore 1 è il valore scritto da `applyUpdate` in `repairState.RepairCount`. In questo modo, il costruttore registra questa tentativa prima di organizzare la riparazione del modello. Il programma di sperimentazione stampa questi due valori e poi confronta i due risultati usando i test predefiniti. [Eseguire l'esperimento route](../code/graph-semantics/README.md#运行)

Può essere messo insieme a precedenti condizioni. `decideAfterTest` chiama prima `routeAfterTest` per ottenere il nome del passo successivo. Se il risultato è `model`, `decideAfterTest` inserisce il nuovo numero di correzioni e la destinazione nel `Command`, restituendolo a `demoRoute`. I nodi di LangGraph possono anche aggiornare lo stato e il passo successivo tramite `Command` al runtime. [Command di LangGraph](https://docs.langchain.com/oss/python/langgraph/graph-api#update-and-goto)

## Dopo un tentativo di correzione, il test può riuscire o fallire

Ora torniamo a `repairState`. Una possibilità di riparazione è stata utilizzata e il nuovo test potrebbe produrre due risultati. Supponiamo che il test continui a segnalare "缺少 id". L'esperimento trasmette il risultato di questo fallimento a `applyUpdate`, poi `decideAfterTest` legge lo stato aggiornato.

```go
failed := TestResult{Passed: false, Output: "仍缺少 id"}
failedState := applyUpdate(repairState, Update{Result: &failed})
exhausted := decideAfterTest(failedState, 1)
```

`failedState.RepairCount` è già 1, quindi `exhausted.Goto` è `END`. Partendo dallo stesso `repairState`, supponendo che l'interfaccia riparata abbia superato i test.

```go
passed := TestResult{Passed: true, Output: "ok"}
passedState := applyUpdate(repairState, Update{Result: &passed})
completed := decideAfterTest(passedState, 1)
```

Questa volta `completed.Goto` è `preview`, dopo di cui è possibile terminare la task seguendo il percorso fisso `preview → END`. Unendo questi due risultati con la decisione iniziale di avviare la correzione, si può vedere quando verrà aggiornata la contabilità.

| Stato dopo il test (massimo un riparaggio) | `Command.Goto` | `Command.Update.RepairCount` | Numero di riparazioni effettuate dopo l’applicazione |
| ---------------------------- | -------------- | ------------------------ | ---------------- |
| Primo fallimento, 0 riparazioni effettuate | `model` | Indicare il nuovo valore 1 | 1 |
| Anche dopo la riparazione non funziona ancora; è stata riparata 1 volta. | `END` | `nil` | 1 |
| Risolto, approvato. Risolto 1 volta. | `preview` | `nil` | 1 |

Solo la prima riga deve essere riparata. Le ultime due righe omettono `Update.RepairCount`, e il chiamante mantiene il valore originale di 1. Anche se i numeri di riparazioni sono esauriti, è possibile generare una preview per le interfacce che hanno superato il test.

## Entrambi i percorsi arrivano a END. Come sapere se il test è riuscito?

Guarda la riga in cui il test è passato. La rotta di test sceglie `preview`, il nodo di preview genera il form di ordine, e poi si può terminare. Pertanto, `firstGraph` registra `preview → END` come un legame fisso, mentre se si può entrare in `preview` dipende dalla rotta di test. Se durante la costruzione del grafo di LangGraph viene registrato un altro legame fisso `test → preview`, quando il test fallisce, anche se `Command` sceglie `model`, durante l'esecuzione verranno organizzati sia la correzione che il preview. [Il legame fisso registrato nel grafo](../code/graph-semantics/main.go#L54) · [Le descrizioni di LangGraph sui legami fissi e Command](https://docs.langchain.com/oss/python/langgraph/graph-api#update-and-goto)

Quando il test è passato, il percorso è `test → preview → END`. L' `Update` restituito dal nodo di preview contiene solo `Reports`. Applicare questa aggiornamento a `passedState`, il formo verrà aggiunto alla lista dei report, e `Result.Passed` rimane `true`. [L'aggiornamento restituito dal nodo di preview](../code/graph-semantics/main.go#L156)

Se anche dopo la riparazione il problema persiste, il percorso è `test → END`. `failedState.Result.Passed` corrisponde a `false`; inoltre, in `Result.Output` rimane indicato “manca ancora l’id”. Entrambi i percorsi vengono rappresentati da `END`. L’utente può ottenere informazioni su se il test è stato riuscito o fallito, e su ciò che è stato segnalato in caso di fallimento, da `Result`, che rappresenta il percorso finale.

Se i campi dell'ordine e lo stato di risposta vengono verificati da due nodi separatamente, ogni nodo potrebbe restituire un rapporto. Come può il chiamante inserire entrambi i rapporti in `Reports`? [Prossimo articolo](07-reducer-semantics.md) parla di queste due verifiche.
