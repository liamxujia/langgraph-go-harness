---
id: "state-node-and-edge"
number: "04"
unit: "2"
unit_title: "Einen Graphdurchlauf nachvollziehen"
title: "Vom festen Ablauf zur Graphdefinition: Knoten, Zustand und Verbindungen trennen"
author: "Liam Xu"
language: "de"
status: "draft"
review_status: "translation-draft"
translated_from: "zh-CN"
code_status: "verified-local-example"
code_verified_at: "2026-11-29"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# Vom festen Ablauf zur Graphdefinition: Knoten, Zustand und Verbindungen trennen

Einen zuverlässigen Agent Harness in Go entwickeln · Artikel 04 · [Inhalt der Einheit](README.md) · [Chinesisches Original](../zh/04-from-rungraph-to-langgraph.md)

Wenn der Builder die Order-API ändert, übermittelt er zunächst die Anforderungen an das Simulationsmodell. Das Modell gibt eine Schreibanfrage zurück, die den Pfad zum Zieldatei und den zu schreibenden Code enthält. Der Builder übermittelt die Anfrage an das Dateitool, und nach erfolgreicher Schreibung wird der Test ausgeführt. Wenn der Test erfolgreich ist, endet die Aufgabe. Falls der Test fehlschlägt, aber die Reparaturstellen noch nicht aufgebraucht sind, liest der Builder den gerade geschriebenen Code zurück und übermittelt ihn zusammen mit den Ausgaben des fehlgeschlagenen Tests an das Modell. Im vorherigen Abschnitt wurden zwei Situationen mit demselben Scheduler ausprobiert. Wenn das Modell beim ersten Versuch den richtigen Code gibt, durchläuft der Test erfolgreich. Wenn das Modell die Änderung von `staff.html` fordert und das Dateitool die Schreibung verweigert, stoppt das Programm an dieser Stelle.

Die Verzweigungen im `switch` von `runGraph` legen diese Pfade fest. Soll nach bestandenem Test eine Vorschau entstehen, müssen wir die Vorschau erzeugen und den Übergang ändern: Der nächste Schritt erstellt die Vorschau und erst danach endet die Aufgabe. Derzeit stehen die Arbeitsschritte, ihre Verbindungen und die Daten des laufenden Durchgangs in derselben Funktion.

In diesem Artikel beschreiben wir den Ablauf mit der Go-Struktur `GraphDefinition`. Modellaufruf, Dateizugriff zum Schreiben und Test werden zu drei Knoten. Der Graph speichert ihre Namen und Funktionen. Zwei feste Kanten verbinden sie der Reihe nach. Nach dem Test wählt eine Routingfunktion anhand des Testergebnisses und der Zahl der Reparaturen den weiteren Weg. Bei jedem Aufruf legt `runGraph` einen neuen `State` für das Testergebnis und den Reparaturzähler dieser Aufgabe an. Ergänzen wir nun die Vorschau, damit wir nach bestandenem Test das Bestellformular sehen.

## Vom Modellaufruf zum Schreiben der Datei

Wie gelangt der von dem Modell zurückgegebene Code in die Datei-Tool? Schauen wir uns zunächst `runGraph` im vorherigen Abschnitt an. Der Aufrufer gibt die Modelfunktion, die Datei und das Testtool sowie die maximale Anzahl der Reparierungen ein. Am Ende der Funktion wird der Status dieser Aufgabe und der verfolgte Pfad an den Aufrufer zurückgegeben. Falls ein Fehler auftritt, erhält der Aufrufer auch den Grund für den Fehler. [Vollständige Funktion](../../01-agent-and-harness/code/control-flow/main.go#L128) · [Beispiel für die Ausführung der Artikel 02–03](../../01-agent-and-harness/code/control-flow/README.md#运行与结果)

`runGraph` speichert die Daten, die für den nächsten Schritt benötigt werden, in `state`, und bestimmt mit `next`, in welcher Branch der nächtere Zyklus startet. Zu Beginn jedes Zyklus fügt das Programm zuerst `next` in die Pfad-Datei `trace` hinzu, bevor es in `switch` übergeht. Bei dem ersten Zyklus ist der Wert von `next` `StepModel`. Im Folgenden werden die beiden Branchs – Modellaufruf und Datei-Schreiben – extrahiert.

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

Die erste Zeile speichert die Schreibanfrage, die vom Modell zurückgegeben wird, in `state.Request`. Die nächste Zeile ändert `next` in `StepWrite`. Wenn der nächste Zyklus beginnt, geht das Programm in den Schreibschritt über, und das Dateitool kann den Pfad und den Code aus der vorherigen Anfrage lesen. Wenn das Tool die Schreibung ablehnt, kehrt `runGraph` direkt aus dem Schritt zurück. Nur wenn die Schreibung erfolgreich ist, führt das Programm `next = StepTest` aus.

Die beiden Branchs zeichnen wir als Diagramm, die Modell-aufruf und Datei-Erstellung sind zwei Knoten, `next = StepWrite` entspricht einer Kante von `model` zu `write`. Die erste Code-Generierung benötigt diese Kante, ebenso die spätere Code-Reparatur, daher muss sie im Diagramm nur einmal definiert werden. Welche Version des Codes in `order.go` eingefügt wird, kann aus dem aktuellen `state.Request` abgerufen werden. [Builders State](../../01-agent-and-harness/code/control-flow/main.go#L90)

Im Testknotenpunkt muss man nun die Ergebnisse der Tests sehen. `runGraph` speichert die Ergebnisse zunächst in `state.Result` und ruft anschließend `afterTest` auf. Wenn der Test erfolgreich ist, endet die Aufgabe. Wenn der Test fehlschlägt, prüft die Funktion auch, ob die Anzahl der Korrekturen bereits aufgebraucht ist, bevor sie entscheidet, ob sie zum Modell zurückkehren und weitere Korrekturen durchführen oder mit einem Fehler enden. [Quellcode des Testknotenpunkts](../../01-agent-and-harness/code/control-flow/main.go#L146)

## Knoten und Verbindungen in Go registrieren

Beschreiben Sie den Prozess, den Sie in `runGraph` gesehen haben, mit der Struktur `GraphDefinition` in Go. In dem Diagramm wird die Name des Knotens und die entsprechende Funktion in einer Tabelle gespeichert. Die Funktionen in der Tabelle haben denselben Signaturen und erhalten den aktuellen Zustand `State`, wobei sie mit `Update` die durch diese Aktion verursachten Änderungen zurückgeben. Hier wird ein vereinfachter `State` verwendet, der Testergebnisse, die Anzahl der Korrekturen und Knotenberichte enthält. [Definition von State und Update](../code/graph-semantics/main.go#L18)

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

`Nodes`  ermöglicht es uns, die Funktionen für die geschriebenen Knoten mit dem Namen `"write"` zu finden. In `Edges` benötigt ein festes Edge nur zwei Namen: `From` ist der Ausgangspunkt und `To` ist das Zielpunkt. Um zu testen, wie das nächste Node je nach Ergebnis ausgewählt wird, fügen wir seine Namen zusammen mit der Routing-Funktion in `Routes` ein. Die Routing-Funktion erhält den aktuellen Zustand und gibt den Namen des nächsten Schritts zurück.

Beim Beispiel `model → write` werden die Eigenschaften in den `Edges` eingetragen. Die `model` und `write` an beiden Enden müssen jeweils eine entsprechende Funktion in den `Nodes` finden. `START` und `END` sind Ausnahmen: Der erste dient nur als Startpunkt, der zweite nur als Endpunkt, und für beide ist keine Funktion zu registrieren. Auch die Namen, die durch Tests für Routen zurückgegeben werden, folgen dieser Regel und können auf bereits registrierte Arbeitsknoten oder `END` verweisen.

Mit diesen drei Feldern kann der Prozess des Modifikierens von Bestellungen durch den Builder geschrieben werden. Diesmal wird noch ein Knoten hinzugefügt, der das Formular für die Bestellauswahl vorhersagt. Der untere `firstGraph` nimmt die vier Knotenfunktionen und die maximale Anzahl der Reparierungen entgegen und gibt die Definition dieses Diagramms zurück. [firstGraph Quellcode](../code/graph-semantics/main.go#L49)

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

Entlang der drei festen Ebenen geht man von `START` zu `model`, `write` und `test`. Bei `test` prüft die Routing-Funktion zunächst `state.Result.Passed`. Wenn das Testen erfolgreich ist, wird `preview` zurückgegeben. Nach der Erstellung des Previews zeigt die vierte feste Ebene von `preview` auf `END`. Falls das Testen fehlschlägt und die Reparaturmöglichkeiten ausgehen, wird direkt `END` zurückgegeben; wenn noch Möglichkeit bleibt, wird `model` zurückgegeben. Somit kann auch die letzte Reparatur einen Preview erzeugen, sofern sie das Testen besteht. [Quellcode der Routing-Funktion](../code/graph-semantics/main.go#L79)

Die Funktion `Nodes["preview"]` gibt das HTML eines Bestellformulars zurück. Im Formular gibt es einen Button mit „Americano 18 Yuan“, der die Order-API und -Felder des vorherigen Moduls verwendet. Wenn man auf den Button klickt, sendet der Browser eine Anfrage an `/orders` mit `product_id=americano`. [Quellcode des Preview-Nodes](../code/graph-semantics/main.go#L156)

Der Beispielprogramm ruft zunächst den Simulationsmodell-Knoten auf, gibt den Knotenbericht und die festen Kanten im Diagramm aus und übermittelt drei Statuswerte an den Test-Router. Erst wenn der Router `preview` ausgewählt ist, holt das Programm die Knotenfunktion nach diesem Namen ab, ruft sie auf und druckt das zurückgegebene Formular aus. Für das Modell, das Schreiben und die Tests werden weiterhin Simulationsknoten verwendet, hier werden die Ergebnisse des Tests beobachtet. [Beispiel-Code](../code/graph-semantics/main.go#L168) · [Die `graph`-Beispiele zum Ausführen dieses Artikels](../code/graph-semantics/README.md#运行)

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

Nach der getesteten Zeile folgt das Formular. Die beiden Pfade auf dem Diagramm erreichen schließlich beide `END`, ob sie erfolgreich sind, wird weiterhin in `state.Result.Passed` aufgezeichnet. [LangGraph Eingang und Endpunkt](https://docs.langchain.com/oss/python/langgraph/graph-api#end-node)

![Gehen Sie von START aus nacheinander zu model, write und test. Wenn der Test erfolgreich ist, gehen Sie zunächst zu preview und dann zu END. Wenn es fehlschlägt und die Reparaturanzahl aufgebraucht ist, gehen Sie direkt zu END. Wenn noch Reparaturen möglich sind, kehren Sie über die rechte Seite zurück zum model](../assets/04-first-graph.svg#de)

_Bild 1: Die Modelleinsatz, die Datei-Erstellung und die Tests sind jeweils in einem Kasten dargestellt. Die Routenfunktionen im Rechteck wählen basierend auf den Testergebnissen und der Anzahl der Korrekturen entweder eine Vorhersage, eine Korrektur oder ein Ende._

Die Routenfunktion muss `preview` ausgewählt sein, erst dann kann man das Ergebnis dieser Testaktivität lesen. Angenommen, die Order-Schnittstelle wurde gerade repariert – der Testnode muss den `Result`-Wert im Status von „Fehler“ auf „Erfolg“ ändern, und `RepairCount` sollte weiterhin 1 sein. Wie kann der Testnode nur das neue Testergebnis zurückgeben? Im nächsten Artikel wird die Funktion von `Update` durch diese Aktualisierung erklärt. [Artikel 05](05-state-and-update.md)
