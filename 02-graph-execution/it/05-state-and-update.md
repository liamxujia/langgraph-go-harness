---
id: "state-and-update"
number: "05"
unit: "2"
unit_title: "Seguire l’esecuzione di un grafo"
title: "Come un nodo legge State e restituisce le modifiche con Update"
author: "Liam Xu"
language: "it"
status: "draft"
review_status: "translation-draft"
translated_from: "zh-CN"
code_status: "verified-local-example"
code_verified_at: "2026-09-30"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# Come un nodo legge State e restituisce le modifiche con Update

Costruire un Agent Harness affidabile in Go · Articolo 05 · [Indice dell’unità](README.md) · [Originale in cinese](../zh/05-state-and-update.md)

Dopo una correzione dell’interfaccia ordine, il costruttore ha ripetuto i test e ha ottenuto un risultato positivo. A questo punto, nello stato è registrato `RepairCount=1`, ma il risultato del test più recente mostra ancora le informazioni di fallimento prima della correzione. I passaggi di test devono sostituire i risultati vecchi con quelli nuovi, in modo che i controlli successivi sappiano che l’interfaccia è stata approvata.

Il [`runGraph`](../../01-agent-and-harness/code/control-flow/main.go#L128) del builder salva il risultato del test con `state.Result = result`, mentre il numero di riparazioni `state.RepairCount` rimane ancora 1. Ora, per estrarre le fasi di test in nodi indipendenti, quali valori dovrebbero restituire i nodi affinché l'utente di chiamata aggiorni solo `Result`?

<a id="state-replacement"></a>

## Che cosa si perde restituendo l’intero stato

Per poter osservare in modo concentrato il processo di aggiornamento, si conservano innanzitutto i risultati dei test e il numero di correzioni effettuate nel State originale, e poi viene aggiunta una lista con i report di verifica. Le input del modello e le richieste di file rimangono nel completo builder precedente; in questo esperimento non sono necessarie.

```go
type TestResult struct {
	Passed bool
	Output string
}

type State struct {
	Result      TestResult
	RepairCount int
	Reports     []string
}
```

Supponiamo che un nodo di test restituisca `State{Result: result}`; il chiamante utilizza questo valore di risultato per sostituire il vecchio State. In tal caso, `RepairCount` diventa 0, ovvero il valore nullo per `int` nel linguaggio Go. Anche i valori esistenti, come `Reports`, vengono persi. Il nodo, in realtà, voleva soltanto aggiornare il risultato del test, ma ha comunque coperto dati che non aveva gestito.

Permettere ai nodi di copiare l’intero stato di input prima di apportare modifiche, può evitare questo errore nel caso specificato. Tuttavia, se due nodi partono da lo stesso stato precedente e restituiscono una copia completa di quel stato, il mittente delle chiamate deve comunque determinare quali campi siano risultati nuovi e quali siano semplicemente i valori vecchi portati dai nodi. Restituire tutti i campi non è sufficiente per indicare chiaramente quali modifiche sono state apportate.

Pertanto, definiamo separatamente un tipo per il valore di ritorno dei nodi, chiamato Update, che significa aggiornamento:

```go
type Update struct {
	Result      *TestResult
	RepairCount *int
	Reports     []string
}
```

`State.Result` conserva il risultato di test attuale. `Update.Result` è un puntatore a `TestResult`. In linguaggio Go, il valore nullo di un puntatore è `nil`, che indica che non punta a nessuna variabile. Se nel `Update` restituito dal nodo viene omesso `Result`, il puntatore è `nil` e l’utente dell’appello conserva il risultato di test originale. Se il puntatore punta a un nuovo risultato di test, l’utente dell’appello sostituisce il risultato vecchio con questo nuovo risultato.

`Update.RepairCount` utilizza `*int`, perché il valore 0 rappresenta anch’esso un numero valido di riparazioni effettuate. Supponiamo che al momento siano state effettuate 1 riparazioni; quando il nodo restituisce `Update{}`, `RepairCount` diventa `nil`, mentre l’utente che invoca il servizio conserva il valore originale di 1. Se il nodo vuole zeroizzare il contatore, può scrivere prima `zero := 0`, per poi restituire `Update{RepairCount: &zero}`. In questo caso, il puntatore punta sulla variabile `zero`; l’utente che invoca il servizio legge il suo valore pari a 0 e lo inserisce nella prossima stato.

`Reports` utilizza per ora un altro regolamento: contiene i report aggiunti in questa volta, mentre il caller li inserisce dopo la lista originale. Pertanto, una lista vuota indica che non ci sono nuovi report, e la cancellazione della lista richiede una definizione separata dell'operazione. Nelle sezioni dedicate ai Reducer verrà spiegato perché i campi necessitano di regole diverse.

## Come restituire il risultato del test al chiamante

Il costruttore chiama [`runTests`](../../01-agent-and-harness/code/control-flow/main.go#L47) per eseguire `go test`, ottenendo i risultati dei test dell'interfaccia di ordine. Il esperimento seguente assegna direttamente un risultato passato `passed`, e si vede come cambia lo stato quando il nodo restituisce solo `Update{Result: &passed}`.

[`demoUpdate`](../code/graph-semantics/main.go#L194) trasmette lo stato originale e questa aggiornamento a `applyUpdate`, ottenendo lo stato successivo `after`. Successivamente, l'esperimento parte dallo stesso `after` e confronta i risultati con la omissione di `RepairCount` e con il suo impiego a 0.

```go
func demoUpdate() {
	before := State{Result: TestResult{Passed: false, Output: "缺少 id"}, RepairCount: 1}
	passed := TestResult{Passed: true, Output: "ok"}
	after := applyUpdate(before, Update{Result: &passed})
	fmt.Printf("更新：原结果=%q，新结果=%q，修复次数=%d\n", before.Result.Output, after.Result.Output, after.RepairCount)
	unchanged := applyUpdate(after, Update{})
	zero := 0
	reset := applyUpdate(after, Update{RepairCount: &zero})
	fmt.Printf("省略 RepairCount：%d；显式写入 0：%d\n", unchanged.RepairCount, reset.RepairCount)
}
```

Dopo l’esecuzione si ottiene:

```text
更新：原结果="缺少 id"，新结果="ok"，修复次数=1
省略 RepairCount：1；显式写入 0：0
```

`before` conserva ancora l'output di fallimento precedente, mentre i risultati dei test in `after` sono stati approvati. Il `RepairCount` nei due stati è 1, poiché questa Update non lo ha modificato. La riga seconda verifica il motivo per cui è stato selezionato `*int`. Quando si omette `RepairCount`, il chiamante mantiene il valore originale di 1. Quando viene passato `&zero`, il chiamante legge 0 esplicitamente fornito dal nodo e imposta il numero di riparazioni a 0.

`Result` segue lo stesso accordo. Il nodo viene restituito come `&TestResult{Passed: false}`, che indica che il test è fallito. L’utente che chiamò sostituisce l’intero `TestResult`, quindi nel nuovo risultato `Passed` è `false`, l’`Output` omesso diventa una stringa vuota e anche l’output originale viene sostituito.

I nodi di LangGraph restituiscono anche i risultati attraverso l'invio di aggiornamenti locali, senza essere obbligati a restituire lo stato completo ogni volta. L’aggiornamento del dizionario può essere espresso direttamente con "presenza o assenza di questo campo"; le nostre strutture Go utilizzano campi opzionali per mostrare lo stesso tipo di differenza. [Esempio di aggiornamento dello stato di LangGraph](https://docs.langchain.com/oss/python/langgraph/use-graph-api)

## Il chiamante applica l’aggiornamento

Ecco il contenuto di `applyUpdate`. Riceve lo stato originale e una modifica, e restituisce lo stato aggiornato:

```go
func applyUpdate(state State, update Update) State {
	next := state
	next.Reports = append([]string(nil), state.Reports...)
	if update.Result != nil {
		next.Result = *update.Result
	}
	if update.RepairCount != nil {
		next.RepairCount = *update.RepairCount
	}
	next.Reports = append(next.Reports, update.Reports...)
	return next
}
```

`next := state` Copia prima i campi esistenti. Successivamente, due verifiche gestiscono solo le modifiche realmente avvenute: se `Result` ha un valore, viene sostituito il risultato del test; se `RepairCount` ha un valore, viene sostituita la contabilità. Infine, il rapporto corrente viene aggiunto a `next.Reports`, e viene restituito lo stato successivo.

Perché, dopo copiare l'oggetto, è necessario copiare separatamente `Reports`? Perché le slice in linguaggio Go conservano un riferimento al array di base. Se si copia direttamente la slice, le due slice potrebbero ancora utilizzare lo stesso array; modificando un elemento con una slice, l'altra potrebbe vedere i cambiamenti. `append([]string(nil), state.Reports...)` prepara uno stoccaggio indipendente per gli elementi esistenti, in modo che la generazione di una nuova stato non modifichi i report vecchi. [Go slice e array di base](https://go.dev/blog/slices-intro)

Questo metodo di copia corrisponde al tipo attuale: gli elementi della lista sono stringhe, e gli altri campi sono valori. In futuro, quando aggiungeremo map, puntatori o strutture annidate che contengono dati variabili nel State, dobbiamo anche verificare se quei dati sono condivisi; scrivere semplicemente `next := state` non darà una copia profonda di qualsiasi struttura.

Sia il nodo di test che la funzione di routing successiva utilizzano lo stato di questa missione. Quando il nodo di test riceve `State`, nel `Result` è ancora memorizzato l'errore precedente. Dopo il ritesting riuscito, il nodo restituisce `Update{Result: &passed}`. Il chiamante utilizza `applyUpdate` per scrivere questo risultato nello stato successivo e poi lo passa alla funzione di routing. In questo modo, `Result.Passed` letto dalla funzione di routing è `true`, permettendo l'ingresso nella fase di preview.

Se la verifica dei campi dell’ordine e la verifica dello stato della risposta vengono assegnate a due nodi, il chiamante riceverà due `Update`. Ogni nodo rilascerà un rapporto di verifica, e il chiamante potrà aggiungerli entrambi a `Reports`. Se entrambi i nodi richiedono la sostituzione di `Result` nello stesso turno, il chiamante potrà individuare i conflitti prima dell’aggiornamento. In futuro, quando si dovesse rintracciare da quale verifica proviene un rapporto specifico, basta registrare il nome del nodo e l’`Update` che ha ricevuto durante l’aggiornamento per trovarlo.

Nel nodo di test, solo inserendo `Result` in `Update`, l'utente che chiama sostituisce il risultato del test. Il numero di riparazioni `RepairCount` rimane 1, e i report di controllo già presenti in `Reports` vengono mantenuti. Inoltre, quando il test fallisce, bisogna decidere a quale nodo passare e aggiornare il numero di riparazioni prima di iniziare le riparazioni. [Prossimo articolo](06-edges-and-command.md) descriverà la selezione del successivo passo e il cambiamento di stato nell’ stesso ciclo di esecuzione, confrontando il ruolo di Edge e Command.

[README associato: Esperimenti State e Update](../code/graph-semantics/README.md#运行) elenca i comandi da eseguire e i metodi per verificare la conservazione dei dati di input e le aggiornamenti a valore zero.
