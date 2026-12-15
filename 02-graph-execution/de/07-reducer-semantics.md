---
id: "reducer-semantics"
number: "07"
unit: "2"
unit_title: "Einen Graphdurchlauf nachvollziehen"
title: "Wie ein Reducer Zustandsänderungen zusammenführt: Überschreiben, Anhängen und Konflikte"
author: "Liam Xu"
language: "de"
status: "draft"
review_status: "translation-draft"
translated_from: "zh-CN"
code_status: "verified-local-example"
code_verified_at: "2026-09-30"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# Wie ein Reducer Zustandsänderungen zusammenführt: Überschreiben, Anhängen und Konflikte

Einen zuverlässigen Agent Harness in Go entwickeln · Artikel 07 · [Inhalt der Einheit](README.md) · [Chinesisches Original](../zh/07-reducer-semantics.md)

Der Builder testet erneut die korrigierte Order-API und erzielt neue Ergebnisse. In diesem Zustand sollte der `Result` in State das letzte Testergebnis speichern, sodass das alte fehlende Ergebnis überschrieben werden kann. Der gleiche API-Code muss außerdem die Feldüberprüfung und den Antwortzustandscheck akzeptieren. Um beide Ergebnisse im Vorbild der Bestellform zu sehen, muss der Builder beide Berichte aufbewahren.

Nachdem das Bericht über die Feldprüfung in eine Liste eingefügt wurde, kann es mit dem Bericht über den Antwortzustand überschrieben werden, sodass nur das letzte Element sichtbar ist. Umgekehrt werden alle Testergebnisse hinzugefügt, und die nachfolgenden Routen können nicht direkt mit `Result.Passed` bestimmt werden, ob der letzte Test erfolgreich war oder nicht. Die Informationen, die das Feld speichert, bestimmen, wie es Updates erhält.

## Vom Überschreiben eines Ergebnisses zum Anhängen von Berichten

Die vorherigen Experimente haben drei Zustände definiert: `Result` speichert die letzten Testergebnisse, `RepairCount` speichert die Anzahl der Reparaturen und `Reports` speichert die Überprüfungsberichte. Die Knoten übermitteln die Ergebnisse durch `Update`, siehe [State und Update](05-state-and-update.md#state-replacement) für den Typ.

Für `Result` wird bei einer Aktualisierung eine vollständige Ersetzung durchgeführt. Beispielsweise ist der alte Wert `TestResult{Passed: false, Output: "缺少 id"}` und der neue Wert `TestResult{Passed: true, Output: "ok"}`. Nach der Aktualisierung bleibt nur der neue Wert erhalten. Dies entspricht genau der Funktion des „letzten Testergebnisses“.

Für `Reports` wollen wir die alten Listen beibehalten und dazu das neue Inhalt erweitern. Die `applyUpdate` in Artikel 05 hat diese Regel bereits mit `append` implementiert. Die alten Werte der Empfangsfelder sowie die Funktion, die den neuen Wert berechnet, werden Reducer genannt. Die Regeln können als Beziehungen geschrieben werden und sind jeweils wie folgt lesbar:

```text
覆盖：新测试结果 = 本次交回的测试结果
追加：新报告列表 = 已有报告列表 + 本次新增报告
```

LangGraph setzt den Reducer je nach Zustand; wenn nicht explizit angegeben, wird die Überlagerung verwendet. Daher wird ein Listenelement nicht automatisch hinzugefügt, nur weil das Typ ist eine Liste – die Art der Kombination muss klar definiert werden. [LangGraph Reducer Beschreibung](https://docs.langchain.com/oss/python/langgraph/graph-api#reducers)

In `Reports` gibt es bereits eine Aufzeichnung für „Beginn der Überprüfung“. Im Folgenden werden zwei vorgegebene `Update`-Aufrufe verwendet, um jeweils einen Bericht über die Prüfung der Bestellfelder und den Zustand der Antwort zu erstellen.

```go
state := State{Reports: []string{"开始检查"}}
updates := []Update{
	{Reports: []string{"订单字段检查：通过"}},
	{Reports: []string{"响应状态检查：通过"}},
}
```

## Was passiert, wenn zwei Knoten dasselbe Einzelwertfeld schreiben?

Angenommen, die Prüfung der Bestellfelder ist erfolgreich, aber die Prüfung des Antwortstatuses fehlt. Wenn beide Knoten ihre Ergebnisse in `Result` schreiben, welches sollte beibehalten werden?

Wenn die Elemente einfach nacheinander überlappend werden, dann entscheidet die nachfolgende Aktualisierung über den endgültigen Wert. Doch die Reihenfolge in der Liste drückt keine Regel aus, die besagt, ob der gesamte Interface-Prozess erfolgreich abgeschlossen ist. Auch wenn die Zuweisungsoperation gesperrt wird, um zu verhindern, dass zwei Schreibvorgänge gleichzeitig in den Speicher eindringen, wird dabei nicht erklärt, welche Schlussfolgerung anzunehmen ist.

Das ist anders als bei der Reparatur desselben Testpunkts – dort wird einmal pro Schritt gearbeitet. Die zweite Methode bedeutet, dass die Arbeit in zwei aufeinanderfolgenden Schritten erledigt wird; der letzte Schritt stellt tatsächlich eine aktualisierte Version des Tests dar. Die Ergebnisse des ersten Schritts gehören dazu, und es gibt keine Beziehung zwischen dem „letzten Schritt“ und dem „ersten Schritt“. Hier wird die gesamte Arbeit, die gleichzeitig erledigt wird, als ein einziger Schritt bezeichnet. In einem nächsten Artikel wird erklärt, wie diese Schritte während des Betriebs eingeteilt werden.

In LangGraph führt das Auslösen von `INVALID_CONCURRENT_GRAPH_UPDATE`, wenn zwei Knoten denselben Feld in derselben Runde aktualisieren, dazu, dass kein Reducer für den Feld festgelegt ist. [LangGraph Konflikt in derselben Runde](https://docs.langchain.com/oss/python/langgraph/errors/INVALID_CONCURRENT_GRAPH_UPDATE)

In dem Go-Beispiel erhält `Result` und `RepairCount` jeweils maximal ein Update pro Run. Die Berichte der beiden Prüfungen können als Felder gespeichert werden, und in diesem Beispiel werden sie einzeln in die gleiche `Reports`-Liste eingefügt.

Wenn es automatisch zusammengefasst werden soll, kann jeder Bericht den Prüfnamen mit `Name` und die Erfolgsbeschreibung mit `Passed` aufzeichnen. Die Prüfung der Bestellfelder und die Prüfung des Antwortstatus sind beide erfolgreich, damit alles als erfolgreich gilt.

<a id="merge-round-updates"></a>

## Wie die Änderungen eines Schritts zusammengeführt werden

Die Go-Beispiel implementiert `applyRoundUpdates`, die `Update`-Einträge, die von den Knoten in dieser Runde zurückgegeben werden, auf die Kopie `next` des `State` am Anfang der Runde anwenden. Wenn die Kombination erfolgreich ist, gibt die Funktion `next` zurück. Wenn jedoch beide Knoten `Result` oder `RepairCount` setzen, gibt sie den ursprünglichen Zustand und den Fehler zurück. [Quellcode der Kombinationstask](../code/graph-semantics/main.go#L112)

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

Zwei boolesche Variablen zeigen an, ob bereits eine Eingabe für das entsprechende Feld in dieser Runde erfolgt ist. Sie sind zu Beginn jeder Anfrage immer `false` und verhindern nicht, dass die nächste Runde denselben Feld wieder aktualisiert. Selbst wenn der Wert, den der zweite Knoten in dieser Runde zurückgibt, genau dem des ersten ist, wird die zweite Eingabe in diesem Fall abgelehnt: Die Regel prüft die Anzahl der Eingaben, nicht ob die Werte unterschiedlich sind.

Experimentelle Funktion `demoReducer` übermittelt das vorbereitete `state` und zwei Berichte an `applyRoundUpdates`. Nach erfolgreicher Konsolidierung gibt sie `next.Reports` aus. [Beispiel-Quellcode](../code/graph-semantics/main.go#L225)

```go
next, err := applyRoundUpdates(state, updates)
if err != nil {
	panic(err)
}
fmt.Printf("合并：%s\n", strings.Join(next.Reports, " | "))
```

Die ursprüngliche „Anfangsprüfung“ bleibt am ersten Platz der Liste, die beiden Updates werden nacheinander hinzugefügt, sodass das Ergebnis wie folgt ist:

```text
合并：开始检查 | 订单字段检查：通过 | 响应状态检查：通过
```

Erstellen Sie noch zwei `Result`-Updates. Die Experimentierausgaben werden mit `A` und `B` unterschieden; hier ist es nicht wichtig, welche Ergebnisse die beiden Tests geben, sondern nur zu sehen, was passiert, wenn ein Feld gleichzeitig geschrieben wird. Die folgende Anfrage überträgt weiterhin den ursprünglichen `state`, der nur „Beginn der Überprüfung“ enthält:

```go
a, b := TestResult{Output: "A"}, TestResult{Output: "B"}
_, err = applyRoundUpdates(state, []Update{{Result: &a}, {Result: &b}})
fmt.Printf("冲突：%v\n", err)
```

`applyRoundUpdates` schreibt `a` in `next.Result` und setzt `resultWritten` auf `true`. Bei der Verarbeitung von `b` stellt es fest, dass in dieser Runde bereits `Result` geschrieben wurde, und gibt den ursprünglichen Zustand sowie den Fehler zurück. `demoReducer` nimmt diesen Fehler mit `err` auf und druckt ihn aus.

```text
冲突：同一轮有多个节点写入 Result
```

## Wie die Reihenfolge beim Anhängen die Ergebnisliste beeinflusst

In dem Go-Experiment ist `updates[0]` das Berichtfeld über Aufträge und `updates[1]` das Berichtfeld über den Antwortstatus. `applyRoundUpdates` durchläuft die Slice von Anfang bis Ende und fügt jedes Berichtfeld am Ende der Liste hinzu. Die zweite Ausführung gibt `[]Update{updates[1], updates[0]}` ein, daher wird dieses Mal zuerst das Berichtfeld über den Antwortstatus hinzugefügt. [Code zur Austauschung der beiden Updates](../code/graph-semantics/main.go#L236)

```text
交换更新顺序：开始检查 | 响应状态检查：通过 | 订单字段检查：通过
```

Bei der Konstruktion nennen wir den Check-Node für die Bestellfelder `a_fields`, den Check-Node für den Antwortzustand `z_status` und verbinden sie von derselben Stelle ab. Während der Vorbereitung der Aufgabe in LangGraph wird jeweils eine **Aufgabentour** erstellt, basierend auf der Auslösung und dem Node-Name für jede Prüfung. Sobald beide Prüfungen abgeschlossen sind, werden die Updates nach diesen beiden Routen während des Laufzeitverfahrens ausgeführt. Da beide Nodes durch feste Kanten ausgelöst werden und nur der Node-Name in den Routen unterschiedlich ist, wird der Bericht mit `a_fields` zuerst im Dictionarieschlüssel hinzugefügt. [Stelle, an der die Aufgabentour während des Laufzeitverfahrens erstellt wird](https://github.com/langchain-ai/langgraph/blob/1.3.0/libs/langgraph/langgraph/pregel/_algo.py#L461) · [Stelle, an der die Anwendungsaktualisierung am Ende einer Runde stattfindet](https://github.com/langchain-ai/langgraph/blob/1.3.0/libs/langgraph/langgraph/pregel/_algo.py#L241)

Im gleichen Diagramm ändern wir nur die Reihenfolge der Abschlusszeiten zweier Knoten, die Reihenfolge der beiden Berichte bleibt unverändert. Ersetzen wir die Knotennamen in `z_fields` und `a_status`, lassen wir weiterhin die Überprüfung des Antwortstatus zuerst abgeschlossen werden, und diesmal kommt der Bericht über den Antwortstatus zuerst. Die öffentlichen Schnittstellen von LangGraph garantieren nicht, dass parallele Aktualisierungen nach Knotennamen sortiert werden. Wenn die Seite verlangt, dass der Bericht über die Bestellfelder immer vorne steht, sollte der Builder diese Reihenfolge bei der Anzeige explizit festlegen. [LangGraph Parallelstränge und Ergebnisreihenfolge](https://docs.langchain.com/oss/python/langgraph/graph-api-control-flow#run-graph-nodes-in-parallel)

## Was beim Anhängen einer leeren Liste oder eines doppelten Berichts passiert

Von derselben Status-Information wie die drei vorherigen Berichte aus werden die Experimente jeweils zweimal `applyUpdate` aufgerufen. Einmal mit einer leeren Liste und einmal mit dem bereits erfassten Report über die Bestellfeldprüfung. [Quellcode der beiden Aufrufe](../code/graph-semantics/main.go#L241)

```text
追加空列表后 3 条；重复追加字段报告后 4 条
```

Bei beiden Aufrufen wurden die ursprünglichen drei Berichte beibehalten. Nach dem zweiten Aufruf erschien „Bestellfeld-Überprüfung: Bestanden“ zweimal, da `append` jeweils einzeln hinzufügt, auch wenn der Berichtinhalt identisch ist.

Jetzt können die Berichte der beiden Prüfungen nach Vereinbarung zusammengeführt werden, und Konflikte in den Einzelwertfeldern führen auch explizit zu einem Fehler. Doch sollte man während der Ausführung der zweiten Prüfung bereits den zurückgegebenen Bericht der ersten Prüfung gesehen haben? [Nächster Artikel](08-super-step.md) beschreibt in einer vollständigen Runde die Abfolge, in der Knoten Eingaben lesen, Updates sammeln und den nächsten Zustand erzeugen.

[Erhältliche README: Experimente mit Überdecken, Hinzufügen und Konflikten](../code/graph-semantics/README.md#运行) listen die Ausgaben der Berichterstattung bei Konsolidierung, Reihenfolge-Änderung, Leerzeichen-Update und wiederholten Hinzufügungen.
