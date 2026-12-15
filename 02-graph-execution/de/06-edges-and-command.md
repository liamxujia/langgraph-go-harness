---
id: "edges-and-command"
number: "06"
unit: "2"
unit_title: "Einen Graphdurchlauf nachvollziehen"
title: "Knoten mit Edges verbinden und Änderungen samt Sprungziel mit Command zurückgeben"
author: "Liam Xu"
language: "de"
status: "draft"
review_status: "translation-draft"
translated_from: "zh-CN"
code_status: "verified-local-example"
code_verified_at: "2026-11-29"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# Knoten mit Edges verbinden und Änderungen samt Sprungziel mit Command zurückgeben

Einen zuverlässigen Agent Harness in Go entwickeln · Artikel 06 · [Inhalt der Einheit](README.md) · [Chinesisches Original](../zh/06-edges-and-command.md)

Der Builder schreibt die API-Daten der Bestellung in ein Datei und führt anschließend Tests durch. Der erste Test scheitert – das Ergebnis ist „缺少 id“ (Fehlender id). Dieses Mal kann eine Fehlerbehebung erfolgen. Danach sollte der Builder wieder zum Modellknoten zurückkehren, um die Fehlerbehebung anzufordern. Wie wird in diesem Prozess die Verbindung zwischen dem Schreibvorgang und den Tests dargestellt, sowie die Rückkehr vom Test zum Modell?

## Den nächsten Schritt mit festen und bedingten Kanten bestimmen

Die Verbindung zwischen zwei Knoten heißt Kante. Nach erfolgreichem Schreiben der Datei folgt immer der Test. Deshalb können wir `write` und `test` bereits beim Aufbau des Graphen verbinden. Das ist eine **feste Kante**. Im Go-Beispiel trägt `firstGraph` die Definition `{From: "write", To: "test"}` in `GraphDefinition.Edges` ein. Damit stehen Ausgangs- und Zielknoten fest. [Die feste Kante im Graphen](../code/graph-semantics/main.go#L54)

Welche Kante aus `test` herausführt, entscheidet das Testergebnis. Besteht der Test, geht es zu `preview`. Schlägt er fehl und ist noch ein Reparaturversuch übrig, geht es zurück zu `model`. Sind die Versuche aufgebraucht, folgt `END`. Das ist eine **bedingte Kante**. Das Go-Beispiel hinterlegt die Routingfunktion in `Routes["test"]`. Der Aufrufer übergibt ihr den `State`, in dem das Testergebnis bereits steht. Daraufhin wählt sie das Ziel. [Registrierung der Routingfunktion](../code/graph-semantics/main.go#L60) · [Entscheidung nach dem Test](../code/graph-semantics/main.go#L79)

Die Funktion, die in `Routes["test"]` registriert ist, ruft `routeAfterTest(state, maxRepairs)` auf. `state` ist der übergebene Zustand und `maxRepairs` ist die maximale Anzahl an Reparaturen, die bei der Konstruktion festgelegt sind.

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

In den Termini von LangGraph sind Verbindungen wie `write → test`, die vorab festgelegte Richtung haben, normale Kanten, während Verbindungen, bei denen die Routing-Funktion den Zustand liest und die nächste Verbindung auswählt, Bedingungskanten sind. [LangGraph-Kanten](https://docs.langchain.com/oss/python/langgraph/graph-api#edges)

## Welche Testergebnisse die Routingfunktion erhält

Der Anfang „缺少 id“ ist die Ausgabe, die nach der tatsächlichen Ausführung des Order-API-Tests erhalten wird. Muss das Modell den Order-API noch reparieren, wenn der Builder nicht einmal `go test` starten kann? In dem Go-Beispiel für den Testausführung erhält die Test-Spur von `runGraph` die Ergebnisse in folgender Reihenfolge und wählt den nächsten Schritt. [runGraph Test-Spur](../../01-agent-and-harness/code/control-flow/main.go#L146)

```go
result, err := tools.Test()
if err != nil {
	return state, trace, err
}
state.Result = result
next = afterTest(state, maxRepairs)
```

Wenn das Testbericht über die Bestellungsanbindung „缺少 id“ enthält, überträgt `tools.Test()` die Ausgabe an `result.Output` und setzt `result.Passed` auf `false`. Die Testbefehle wurden bereits ausgeführt und die Ergebnisse wurden angezeigt – daher ist hier `err` gleich `nil`. `runGraph` schreibt diese Ergebnisse in den Status ein und überträgt sie anschließend an `afterTest`, damit dieser entscheiden kann. In einer anderen Situation: Wenn der Builder im Betriebsumfeld den Befehl `go` nicht findet, gibt `tools.Test()` einen Startfehler zurück. `runGraph` gibt direkt in `if` eine Antwort ab; der Pfad endet bei `test` – die einzige Möglichkeit zur Behebung des Problems wird nicht genutzt. [Wie liefern die Testtools Ergebnisse und Fehler aus?](../../01-agent-and-harness/code/control-flow/main.go#L47)

Im Graphbeispiel steht die Testmeldung „缺少 id“ (fehlende ID) bereits in `State`. Die Ausführung beginnt mit der Routingentscheidung. Von einem erlaubten Korrekturversuch wurden null verbraucht, daher gibt `routeAfterTest(state, 1)` den Wert `"model"` zurück. Der Builder muss diesen Versuch auch zählen. Im Kontrollflussbeispiel übernimmt das der Aufrufer: Nachdem `afterTest` das Modell gewählt hat, liest `runGraph` die zu korrigierende Datei und führt `state.RepairCount++` aus. [Wie runGraph die Korrektur vorbereitet](../../01-agent-and-harness/code/control-flow/main.go#L153)

## Reparaturzähler und Sprungziel gemeinsam mit Command zurückgeben

Die Funktion, die über einen Reparaturversuch entscheidet, kann dem Aufrufer das Ziel und den neuen Zählerstand gemeinsam zurückgeben. Dafür definiert das Go-Beispiel `Command`. `Goto` enthält das Ziel, `Update` verwendet denselben Typ für Teiländerungen wie der Testknoten. In `demoRoute` ruft das Programm `decideAfterTest` direkt auf. Es übergibt den `State` mit dem Testergebnis sowie die maximale Reparaturzahl und erhält einen `Command` zurück. [Felder von Update](05-state-and-update.md#state-replacement) · [Quellcode von decideAfterTest](../code/graph-semantics/main.go#L94)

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

Wenn der erste Test fehlt, ist `next` `model`, und die Funktion fügt den neuen Zähler 1 in `Update.RepairCount` ein. Der Zähler im ursprünglichen Zustand bleibt jedoch 0. Die folgenden Zeilen stammen aus `demoRoute`, um zu sehen, wann der Aufrufer den Zähler in den Zustand schreibt. [demoRoute Quellcode](../code/graph-semantics/main.go#L205)

```go
state := State{Result: TestResult{Passed: false, Output: "缺少 id"}}
command := decideAfterTest(state, 1)
repairState := applyUpdate(state, command.Update)
fmt.Printf("开始修复：goto=%s，修复次数=%d\n", command.Goto, repairState.RepairCount)
```

```text
开始修复：goto=model，修复次数=1
```

Der `model` kommt von `command.Goto`, und die 1 ist der Wert, den `applyUpdate` in `repairState.RepairCount` schreibt. So speichert der Builder diese Versuch bereits, bevor er das Modell reparieren plant. Das Experimentprogramm gibt diese beiden Werte aus und vergleicht anschließend die beiden Ergebnisse mit den vorgegebenen Testergebnissen. [Runnen des route-Experimentes](../code/graph-semantics/README.md#运行)

Man kann diese Aufruf und die vorherigen Bedingungen zusammen betrachten. `decideAfterTest` ruft zunächst `routeAfterTest` auf, um den nächsten Namen zu erhalten. Wenn das zurückgegebene Ergebnis `model` ist, fügt `decideAfterTest` die neuen Reparaturzahlen und den Weg zusammen in einen `Command` ein und gibt ihn an `demoRoute` weiter. Die Knoten von LangGraph können auch durch `Command` den Zustand und den nächsten Weg an den Laufzeitprozess übermitteln. [LangGraphs Command](https://docs.langchain.com/oss/python/langgraph/graph-api#update-and-goto)

## Nach einem Reparaturversuch kann der Test bestehen oder erneut fehlschlagen

Kehren wir jetzt zu `repairState` zurück. Eine Reparaturmöglichkeit ist bereits verbraucht, und eine erneute Testung kann zwei Ergebnisse liefern. Nehmen wir vorausgesetzt, dass der Test weiterhin „缺少 id“ anzeigt. Das Experiment überträgt das Ergebnis dieses Fehlers an `applyUpdate`, und anschließend liest `decideAfterTest` den aktualisierten Zustand.

```go
failed := TestResult{Passed: false, Output: "仍缺少 id"}
failedState := applyUpdate(repairState, Update{Result: &failed})
exhausted := decideAfterTest(failedState, 1)
```

`failedState.RepairCount` ist bereits 1, daher ist `exhausted.Goto` `END`. Von derselben `repairState` aus – unter der Annahme, dass die reparierte Schnittstelle getestet wurde –

```go
passed := TestResult{Passed: true, Output: "ok"}
passedState := applyUpdate(repairState, Update{Result: &passed})
completed := decideAfterTest(passedState, 1)
```

Diesmal ist `completed.Goto` `preview`, danach kann die Aufgabe entlang der festen Seite `preview → END` beendet werden. Wenn man diese beiden Ergebnisse mit der ursprünglichen Entscheidung zur Fehlerbehebung zusammenstellt, kann man sehen, wann die Anzahl aktualisiert wird.

| Zustand nach dem Test (maximal einmal repariert) | `Command.Goto` | `Command.Update.RepairCount` | Anzahl der Reparierungen nach der Anwendung |
| ---------------------------- | -------------- | ------------------------ | ---------------- |
| Erstes Versagen, bereits 0 Fehler behoben | `model` | Auf den neuen Wert 1 zeigen | 1 |
| Nach der Reparatur funktioniert es immer noch nicht. Es wurde bereits 1 Mal repariert. | `END` | `nil` | 1 |
| Nach der Reparatur ist es wieder funktionsfähig. 1 Reparatur durchgeführt. | `preview` | `nil` | 1 |

Nur die erste Zeile muss behandelt werden. Die letzten zwei Zeilen entfernen `Update.RepairCount`, der Aufrufer behält den ursprünglichen Wert von 1. Selbst wenn die Anzahl der Reparaturen aufgebraucht ist, kann ein Vorlichtung generiert werden, der den Test besteht.

## Beide Pfade führen zu END. Woran erkennt man, ob der Test bestanden wurde?

Schauen Sie von der Zeile weiter unten nach, in der die Test erfolgreich war. Die Test-Route wählt `preview`, das Preview-Node erstellt das Bestellformular und anschließend kann es beendet werden. Daher registriert `firstGraph` die Verbindung `preview → END` als feste Kante, während die Möglichkeit, in `preview` zu gelangen, von der Test-Route entschieden wird. Wenn bei der Konstruktion des LangGraph eine zusätzliche feste Kante `test → preview` registriert wird und der Test fehlt, wird auch wenn `Command` `model` ausgewählt hat, während des Betriebs gleichzeitig Reparatur und Preview durchgeführt. [Die registrierten festen Kanten im Diagramm](../code/graph-semantics/main.go#L54) · [Erläuterung von LangGraph zu festen Kanten und Command](https://docs.langchain.com/oss/python/langgraph/graph-api#update-and-goto)

Wenn der Test erfolgreich ist, ist der Pfad `test → preview → END`. Die `Update`, die vom Preview-Node zurückgegeben werden, enthalten nur `Reports`. Diese Aktualisierung wird auf `passedState` angewendet, das Formular wird zur Liste der Berichte hinzugefügt und `Result.Passed` bleibt weiterhin `true`. [Aktualisierung, die vom Preview-Node zurückgegeben wird](../code/graph-semantics/main.go#L156)

Wenn nach der Behebung immer noch ein Fehler auftritt, lautet der Pfad `test → END`. `failedState.Result.Passed` ist `false`, und in `Result.Output` bleibt noch „fehlende id“ übrig. Beide Pfade werden mit `END` bezeichnet, um diesen Punkt zu markieren. Der Aufrufer muss dem Benutzer mitteilen, ob der Test erfolgreich war oder was bei einem Fehler berichtet wurde, und kann diese Informationen aus dem letzten gespeicherten `Result` ablesen.

Wenn die Bestellfelder und der Antwortstatus jeweils von zwei Knoten überprüft werden, kann jedes Knoten einen Bericht zurückgeben. Wie kann der Aufrufer beide Berichte in `Reports` speichern? [Nächster Artikel](07-reducer-semantics.md) beginnt mit diesen beiden Überprüfungen.
