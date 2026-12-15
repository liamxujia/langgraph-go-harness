---
id: "state-and-update"
number: "05"
unit: "2"
unit_title: "Einen Graphdurchlauf nachvollziehen"
title: "Wie ein Knoten State liest und seine Änderungen mit Update zurückgibt"
author: "Liam Xu"
language: "de"
status: "draft"
review_status: "translation-draft"
translated_from: "zh-CN"
code_status: "verified-local-example"
code_verified_at: "2026-09-30"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# Wie ein Knoten State liest und seine Änderungen mit Update zurückgibt

Einen zuverlässigen Agent Harness in Go entwickeln · Artikel 05 · [Inhalt der Einheit](README.md) · [Chinesisches Original](../zh/05-state-and-update.md)

Nach einer Reparatur des Order-APIs wurde der Builder erneut getestet und die Prüfung erfolgreich abgeschlossen. In der Statusmeldung steht nun `RepairCount=1`, aber die letzten Testergebnisse zeigen immer noch die Fehlermeldungen vor der Reparatur. Die Testschritte müssen die alten Ergebnisse durch neue ersetzen, damit die folgenden Prüfungen wissen, dass die API erfolgreich ist.

Der Build-Manager [`runGraph`](../../01-agent-and-harness/code/control-flow/main.go#L128) speichert den erfolgreichen Testergebnis mit `state.Result = result`, die Reparaturzahl `state.RepairCount` bleibt jedoch bei 1. Nun soll die Testschritt als unabhängiges Knoten erfasst werden – welches Ergebnis sollte der Knoten zurückgeben, damit der Aufrufer nur den `Result` aktualisiert?

<a id="state-replacement"></a>

## Was bei der Rückgabe des gesamten Zustands verloren geht

Um den Update-Prozess besser beobachten zu können, werden zunächst die Testergebnisse und die Anzahl der Korrekturen aus dem ursprünglichen State gespeichert. Zudem wird eine Liste mit den Überprüfungsberichten erstellt. Die Eingaben des Modells sowie die Dateienanfragen bleiben jedoch im vollständigen Build-Tool – diese sind in diesen Experimenten nicht erforderlich.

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

Angenommen, ein Testnode gibt `State{Result: result}` zurück, und der Aufrufer ersetzt den alten State durch diesen Rückgabewert, dann wird `RepairCount` auf den Nullwert 0 von `int` in Go gesetzt, und die vorhandenen `Reports` gehen verloren. Der Node wollte ursprünglich nur den Testergebnis zu ändern, aber er übernimmt dabei Daten, die er nicht behandelt hat.

Es ist auch möglich, dass die Knoten den gesamten Eingangszustand erst kopieren und anschließend noch weitere Änderungen vornehmen – dadurch wird das Versäumen in diesem Beispiel vermieden. Wenn jedoch zwei Knoten von demselben alten Zustand ausgehen und jeweils eine vollständige Kopie zurückgeben, muss der Aufrufer selbst entscheiden, welche Felder neue Ergebnisse sind und welche nur die alten Werte sind, die die Knoten mitgebracht haben. Wenn alle Felder zurückgegeben werden, wird nicht klar dargestellt, was genau in diesem Fall geändert wurde.

Daher definieren wir für die zurückgegebenen Werte der Knoten einen eigenen Typ, der „Update“ genannt wird – also eine Aktualisierung.

```go
type Update struct {
	Result      *TestResult
	RepairCount *int
	Reports     []string
}
```

`State.Result` speichert den aktuellen Testergebnis. `Update.Result` ist ein Zeiger auf `TestResult`. In der Go-Programmiersprache ist das Nullwertzeichen für einen Zeiger `nil`, was bedeutet, dass er nicht auf eine Variable verweist. Wenn im `Update`-Ergebnis von einem Knoten `Result` weggelassen wird, ist der Zeiger `nil`, und der Aufrufer behält das ursprüngliche Testergebnis. Wenn der Zeiger auf ein neues Testergebnis verweist, ersetzt der Aufrufer das alte Ergebnis durch dieses neue.

`Update.RepairCount` verwendet `*int`, weil 0 selbst auch eine gültige Anzahl der Reparaturen ist. Angenommen, bereits eine Reparatur erfolgt, und das Node gibt `Update{}` zurück, dann ist `RepairCount` `nil`, sodass der Aufrufer die ursprüngliche Zahl von 1 behält. Wenn das Node die Zahl auf Null setzen möchte, kann es zunächst `zero := 0` schreiben und anschließend `Update{RepairCount: &zero}` zurückgeben. Dann zeigt der Zeiger auf die Variable `zero`, und der Aufrufer liest den Wert 0 aus und schreibt ihn in die nächste Statusmeldung.

`Reports` folgt vorübergehend einer anderen Regel: Es werden die neu hinzugefügten Berichte enthalten, und die Aufrufer fügen sie hinter der ursprünglichen Liste ein. Eine leere Liste bedeutet daher, dass es keine neuen Berichte gibt; die Lösung für die Leere der Liste muss separat definiert werden. Im folgenden Abschnitt über Reducer wird erläutert, warum die Felder verschiedene Regeln benötigen.

## Wie das Testergebnis an den Aufrufer zurückgelangt

Der Builder ruft [`runTests`](../../01-agent-and-harness/code/control-flow/main.go#L47) auf, um `go test` auszuführen und die Testergebnisse der Order-API zu erhalten. Das Experiment gibt direkt ein Ergebnis von `passed`, um zu sehen, wie der Zustand verändert wird, wenn der Node nur `Update{Result: &passed}` zurückgibt.

[`demoUpdate`](../code/graph-semantics/main.go#L194) übermittelt den ursprünglichen Zustand und diese Aktualisierung an `applyUpdate`, um den nächsten Zustand `after` zu erhalten. Anschließend startet das Experiment von derselben `after`-Stelle und vergleicht die Ergebnisse mit und ohne `RepairCount` sowie mit der Einstellung auf 0.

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

Nach dem Ausführen ergibt sich:

```text
更新：原结果="缺少 id"，新结果="ok"，修复次数=1
省略 RepairCount：1；显式写入 0：0
```

`before` speichert weiterhin den alten Fehlermeldungen, die `after`-Meldungen sind erfolgreich. Beide Zustände haben `RepairCount` auf 1, da die Update dies nicht ändert. Die zweite Zeile bestätigt den Grund für die Auswahl `*int` zuvor. Wenn `RepairCount` weggelassen wird, behält der Aufrufer den ursprünglichen Wert von 1. Wenn `&zero` übergeben wird, liest der Aufrufer das klare 0 des Knotens und setzt die Reparaturanzahl auf 0.

`Result` folgt ebenfalls dieser Konvention. Der Knoten wird zurückgegeben als `&TestResult{Passed: false}`, was bedeutet, dass der Test fehlschlug. Der Aufrufer ersetzt den gesamten `TestResult`, sodass in dem neuen Ergebnis `Passed` auf `false` steht und der weggelassene `Output` eine leere Zeichenkette darstellt; die ursprüngliche Ausgabe wird ebenfalls ersetzt.

Die Knoten von LangGraph geben auch Ergebnisse zurück, indem sie lokale Updates senden, ohne dass jedes Mal der gesamte Status zurückgegeben werden muss. Die Diktatwerte können direkt durch „Enthält dieses Schlüssel“ abgekürzt werden; unsere Go-Structuren zeigen diese Unterschiede durch optionale Felder. [Beispiel für den Status-Update von LangGraph](https://docs.langchain.com/oss/python/langgraph/use-graph-api)

## Der Aufrufer wendet die Änderungen an

Erweitern `applyUpdate`. Es erhält den ursprünglichen Zustand und eine Aktualisierung und gibt den aktualisierten Zustand zurück:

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

`next := state` Kopiert zuerst die vorhandenen Felder. Anschließend behandeln die beiden Prüfungen nur die tatsächlich auftretenden Änderungen: Wenn `Result` einen Wert hat, wird der Testergebnis ersetzt, und wenn `RepairCount` einen Wert hat, wird die Zahl ersetzt. Schließlich wird der Bericht an `next.Reports` hinzugefügt und das nächste Statusbild wird zurückgegeben.

Warum muss `Reports` separat kopiert werden, nachdem das Struktumentität kopiert wurde? Weil die Slices in der Go-Sprache einen Verweis auf den unteren Array verwenden. Wenn das Slice direkt kopiert wird, können die beiden Slices noch immer denselben Array verwenden; wenn Elemente durch einen Slice geändert werden, kann der andere Slice die Veränderungen sehen. `append([]string(nil), state.Reports...)` bereitet eine separate Speicherung für bestehende Elemente vor, sodass der Prozess der Erzeugung eines neuen Zustands die alten Berichte nicht beeinflusst. [Go-Slices und unterer Array](https://go.dev/blog/slices-intro)

Dieser Kopierungsmechanismus entspricht dem aktuellen Typ: Die Elemente der Liste sind Zeichenketten, und die übrigen Felder sind ebenfalls Werte. Wenn später in der State Map, Punkte oder versteckte Strukturen mit veränderlichen Daten hinzugefügt werden, muss man auch überprüfen, ob diese Daten gemeinsam sind; das einfache Schreiben von `next := state` liefert keine tiefe Kopie jeder Struktur.

Sowohl der Testnode als auch die Routing-Funktionen benötigen den Status dieser Aufgabe. Wenn der Testnode das Signal `State` erhält, speichert `Result` noch den letzten Fehlschlag. Nachdem der Test erfolgreich ist, wird der Status an `Update{Result: &passed}` zurückgegeben. Der Aufrufer verwendet `applyUpdate`, um den Ergebniswert in den nächsten Status zu schreiben und diesen anschließend an die Routing-Funktion weiterzugeben. Dadurch ist das `Result.Passed`, das von der Routing-Funktion gelesen wird, gleichzeitig `true` – und somit kann der Vorschau-Schritt beginnen.

Wenn die Überprüfung der Bestellfelder und die Überprüfung des Antwortstatus auf zwei Knoten verteilt werden, erhält der Aufrufer zwei `Update`-Message. Jeder Knoten gibt einen Überprüfungsbericht zurück, und der Aufrufer kann beide in `Reports` hinzufügen. Wenn beide Knoten in derselben Runde den `Result`-Eintrag ersetzen wollen, kann der Aufrufer Konflikte vor dem Anwendungsupdate erkennen. Später, wenn es notwendig ist, herauszufinden, aus welcher Überprüfung ein bestimmter Bericht stammt, kann man das Quellverhältnis finden, indem man den Knotennamen und die `Update`-Message, die der Knoten mitgeteilt hat, während des Updates aufschreibt.

Der Testnode fügt nur `Result` in `Update` ein, sodass der Aufrufer nur den Testergebnis ersetzt. Die Reparaturanzahl `RepairCount` bleibt weiterhin 1, und die bereits vorhandenen Überprüfungsberichte in `Reports` werden ebenfalls erhalten. Wenn der Test fehlschlägt, muss auch entschieden werden, in welchen Node man geht, und die Anzahl der Aktualisierungen wird vor dem Beginn der Reparatur aktualisiert. [Nächster Artikel](06-edges-and-command.md) führt die Auswahl des Nächsten Schrittes und den Zustandswechsel in derselben Ausführung durch und vergleicht die Funktionen von Edge und Command.

[Erhältliche README: State und Update-Experimente](../code/graph-semantics/README.md#运行) listen die Ausführungsbefehle sowie die Überprüfung von Erhaltung der Eingaben und Null-Wert-Updates.
