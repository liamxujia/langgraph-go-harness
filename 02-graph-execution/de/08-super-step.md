---
id: "super-step"
number: "08"
unit: "2"
unit_title: "Einen Graphdurchlauf nachvollziehen"
title: "Supersteps: parallel lesen, Änderungen zusammenführen und die nächste Runde starten"
author: "Liam Xu"
language: "de"
status: "draft"
review_status: "translation-draft"
translated_from: "zh-CN"
code_status: "verified-local-example"
code_verified_at: "2026-12-09"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# Supersteps: parallel lesen, Änderungen zusammenführen und die nächste Runde starten

Einen zuverlässigen Agent Harness in Go entwickeln · Artikel 08 · [Inhalt der Einheit](README.md) · [Chinesisches Original](../zh/08-super-step.md)

Der Builder ist bereit, die Felder und den Antwortstatus der gleichen Order-API zu überprüfen. Beide Aufgaben benötigen keine Ergebnisse des anderen, und sie können von derselben Eingabe aus beginnen. Nach dem Test erfolgt die Erwartung, dass wir Berichte über diese beiden Überprüfungen unter dem Bestellformular sehen. Wann sollte der Builder den Bericht an `preview` senden, um dieses Vorlage zu erzeugen?

In dem vorherigen Bericht wurde bereits festgelegt, wie die Ergänzungen erfolgen sollen. Nun muss noch festgestellt werden, wann diese Ergänzungen stattfinden. Wenn der erste Prüfungsschritt sofort dazu führt, dass der State geändert wird, können die nachfolgenden Prüfungsschritte den neuen Bericht erhalten. Wenn die gesamten Änderungen erst anschließend zusammengeführt werden, dann werden die beiden Prüfungsschritte den Zustand zum Beginn dieser Runde wieder ablesen. Diese Unterschiede in der Ausführungsreihenfolge beeinflussen, welche Informationen der Knoten verwenden kann.

## Die Ausführung des Graphen in Runden gliedern

Schauen wir uns zunächst die vordefinierte `firstGraph`. Es dauert drei Schritte: eine Generierung, ein Schreiben und ein Test entlang von `model → write → test`. Wenn der Test erfolgreich ist, führt die vierte Runde `preview` aus und dann erreicht man `END`. Falls der Test fehlt und noch Reparaturmöglichkeiten bestehen, kehrt die vierte Runde zurück zum `model`. [Graph-Definition und Test-Route](04-from-rungraph-to-langgraph.md)

In diesem Artikel beginnt die `demoRound` mit der Überprüfung und zeigt nur den Fall vor, in dem beide Prüfungen bestehen. In der ersten Runde werden die Felder für Bestellungen und der Zustand der Antwort überprüft. Beide lesen eine leere Liste von `Reports`, und jeder gibt einen Bericht zurück über `Update.Reports`. Am Ende der Runde werden die beiden Berichte mit dem Reducer von `Reports` zur List hinzugefügt.

In der zweiten Runde wird das vorherige `preview`-Node verwendet. Es liest die Überprüfungsberichte aus dem zusammengefassten `State.Reports` und listet jede Bericht unter dem Bestellformular auf.

LangGraph nennt solche Ausführungsschritte Super-step. Die Knoten in einem gleichen Super-step können parallel arbeiten; die Zustandsänderungen dieses Schritts werden für folgende Schritte verwendet. Das unterste Betriebssystem teilt jeden Schritt in drei Phasen auf: Auswahl der zu ausführenden Arbeit, Ausführung der Arbeit und Aktualisierung des Zustands. [LangGraph-Betriebssystem](https://docs.langchain.com/oss/python/langgraph/pregel)

![Die Reports für das erste Runden sind leer; für beide Prüfungen wurden jeweils ein Report zurückgegeben. Nach der Kombination der Runden werden zwei Berichte unter dem Formular für die nächste Vorauswahl angezeigt.](../assets/08-super-step.svg#de)

_Abbildung 1: Zwei Prüfungen werden in der ersten Lesung eingegeben und am Ende des Rades zusammenführt und aktualisiert. Die `preview`-Lesung der zweiten Runde zeigt die zusammengeführte Ergebnisse._

Dieses Diagramm zeigt die Zeitpunkte, zu denen der Zustand sichtbar ist. Auch wenn die Prüfung der Felder zunächst abgeschlossen wird, wird der zurückgegebene Bericht nicht als neue Eingabe für die Prüfung des Zustands in dieser Runde dienen. Wenn die Prüfung des Zustands tatsächlich die Ergebnisse der Feldprüfung erfordert, sollten beide Schritte als einziger Ablauf synchronisiert werden.

## Mit zwei Funktionen beobachten, welche Werte jede von ihnen liest

Um diesen Unterschied auszudrücken, verwenden wir weiterhin feste Berichte und starten keine tatsächlichen Tests für die Bestell-API. State und Update folgen den Definitionen von [Artikel 05](05-state-and-update.md#state-replacement): Das `Reports`- Feld des ersten speichert bestehende Berichte, das `Reports`- Feld des letzten bringt nur den neu hinzugefügten Bericht zurück. Jede Prüfungsfunktion erhält State als Eingabe und gibt Update als Ausgabe zurück, was mit dem folgenden Funktentyp ausgedrückt werden kann:

```go
type Check func(State) Update
```

In der passenden [`demoRound`](../code/graph-semantics/main.go) erstellen die beiden Prüfungen zunächst die Anzahl der gelesenen Berichte, dann übergeben sie jeweils einen neuen Bericht zurück. `snapshot` ist die Eingabe, die bei dieser Aufruf erhalten wird:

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

## Zwei Prüfungen nebenläufig mit Goroutinen ausführen

Wenn man direkt `checkField(state)` aufruft, muss der Aufrufer warten, bis es zurückgegeben hat, bevor er die nächste Zeile ausführt. Go kann mit der `go`-Anweisung eine **goroutine** starten, sodass die Funktion unabhängig ausgeführt wird und der Aufrufer weitergehen kann. So kann `runRound` nach dem Starten der Feldprüfung anschließend den Statusprüfungsprozess starten. [go-Anweisung in den Go-Spezifikationen](https://go.dev/ref/spec#Go_statements)

`runRound(state, checkField, checkStatus)` überträgt zwei Prüfungsfunktionen in dieselbe Runde. `checks ...Check` ist eine variabler Parameter-Aufschlüsselung in Go, die zero oder mehr Prüfungsfunktionen zulässt. In der Funktion ist `checks` ein `[]Check`-Slice, und der Loop startet eine Goroutine für jedes Element des Checks.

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

`runRound` kopiert den Anfangszustand und die Liste der Berichte für jede Prüfung. Die Feldprüfung schreibt den zurückgegebenen `Update` in `updates[0]`, die Antwortzustandsprüfung schreibt ihn in `updates[1]`. Erst wenn beide Prüfungen abgeschlossen sind, gibt `wg.Wait()` eine Antwort aus, und `runRound` ruft anschließend `applyRoundUpdates` auf, um diese beiden Updates zu kombinieren. [Vorherige Kombi-Funktion](07-reducer-semantics.md#merge-round-updates)

`demoRound` beginnt mit `State{}` und übermittelt zwei Überprüfungsfunktionen an `runRound`:

```go
state := State{}
next, updates, err := runRound(state, checkField, checkStatus)
if err != nil {
	panic(err)
}
fmt.Printf("轮末：收集 %d 个 Update，合并后有 %d 条报告\n", len(updates), len(next.Reports))
```

Diesmal führt das Begleitexperiment durch, wobei der Antwortstatus-Check zuerst die Anzahl der gelesenen Berichte anzeigt. [Funktionsweise](../code/graph-semantics/README.md#运行)

```text
响应状态检查：读到 0 条报告
字段检查：读到 0 条报告
轮末：收集 2 个 Update，合并后有 2 条报告
```

`for range` startet zunächst die Feldprüfung nach den Indizes der Slicing, dann die Prüfung des Antwortstatuses. Die beiden Goroutineen werden jeweils ausgeführt, und die später ausgeführte Prüfung des Antwortstatuses kann auch zuerst ausgegeben werden, wie im obigen Ausgabebericht. Unabhängig davon, wer zuerst ausgeht, sieht beide Prüfungen einen Nullbericht am Anfang. Erst wenn beide Updates in `next.Reports` eingebunden sind, wird die Zeile „Ende der Runde“ ausgegeben.

## Den neuen Zustand an die nächste Runde übergeben

Nach der ersten Runde zurück zum `next` wird `demoRound` erneut `runRound` aufrufen und `next` an die Go-Funktion `previewOrderForm` von `preview` übergeben. Diese Funktion formt jeden Bericht zu einem `<li>` und gibt im `Update.Reports` ein HTML mit Formular und Liste zurück. [Quellcode der Vorhersage-Funktion](../code/graph-semantics/main.go#L156)

```go
final, _, err := runRound(next, previewOrderForm)
if err != nil {
	panic(err)
}
fmt.Println(final.Reports[len(final.Reports)-1])
```

Am Ende der zweiten Runde sind die ersten beiden Elemente von `final.Reports` noch Überprüfungsberichte, und das letzte ist der gerade erstellte Vorverlag. Das Programm gibt dieses letzte Element aus:

```html
<form action="/orders" method="post"><button name="product_id" value="americano">美式 18 元</button></form>
<ul><li>订单字段检查：通过</li><li>响应状态检查：通过</li></ul>
```

Bei zwei Aufrufen von `runRound` wird `demoRound` direkt die Knoten für die jeweilige Runde angegeben. Betrachten Sie die Ergebnisse der beiden Runden zusammen mit den zurückgegebenen Aktualisierungen:

| Ausführungsrunde | This Round Node | Der Knoten liest `Reports` | Die zurückgegebene Update dieser Runde | Zusammengefasstes `Reports` | Nächste Knotenpunkte |
| -------- | ---------------------- | -------------------- | ----------------- | ------------------ | ---------- |
| Erste Runde | Feldüberprüfung, Antwortstatusprüfung | Beide sind leere Listen. | Eine neue Zeile für jeden Bericht. | Zwei Untersuchungsberichte | `preview` |
| Zweite Runde | `preview` | Zwei Untersuchungsberichte | Ein Vorläufer-HTML | Zwei Berichte und ein Vorabbericht | Kein |

## Was passiert, wenn der Zustand sofort nach jeder Knotenrückgabe aktualisiert wird?

Im Vergleich zeigt sich eine andere Aufrufweise. `state` ist weiterhin ein leerer Zustand, und die beiden Überprüfungsfunktionen verwenden weiterhin die vorherige Definition:

```go
state = applyUpdate(state, checkField(state))
state = applyUpdate(state, checkStatus(state))
```

Nach der ersten Zeile gibt es bereits einen Bericht in `state.Reports`. Die zweite Zeile ruft erneut den Statusüberprüfungsantwort auf, und die Anzahl, die er liest, wird 1 sein. Beide Ergebnisse können letztendlich noch in der Liste bleiben, aber die Eingaben für die zweite Aufgabe haben sich geändert.

Diese Schreibweise ist geeignet für Prozesse, bei denen das Ergebnis des ersten Schrittes im zweiten Schritt verwendet wird. Wenn damit simuliert wird, dass „zwei Knoten gleichzeitig die Eingaben lesen“, dann entspricht das nicht den vereinbarten Regeln. Die Tests zeigen jeweils die Anzahl der Lesungen durch die Knoten bei beiden Aufrufen: Nach der Sammlung in derselben Runde ergibt sich `0、0`; durch wiederholte Anwendung der Updates entsteht `0、1`. Nur der Gesamtwert des Endberichts kann verglichen werden – dabei kann dieser Unterschied nicht erkannt werden.

Selbst wenn eine Sperre auf den Lesen- und Schreiben-Vorgängen im gemeinsamen Zustand angewendet wird, kann das nach dem Rückgabe des ersten Knotens der Zustand geändert werden, sodass die nachfolgenden Knoten noch immer die neue Reporte sehen. Hier lassen sich zwei Goroutine jeweils den Anfangszustand lesen, und die Aktualisierung wird erst dann angewendet, wenn beide abgeschlossen sind; daher sind die Eingaben der beiden Prüfungen identisch. Die Snapshot enthält nur `State`. Wenn die Prüfung auch Code vom Diskett entnehmen muss, müssen auch beide Prüfungen die gleiche Version des Dateisystems verwenden.

## Bei einem Konflikt wird keine Vorschau erzeugt

Beide Prüfungen liefern jeweils einen Bericht, und `applyRoundUpdates` kann beide in `Reports` hinzufügen. Angenommen, die beiden `Update`-Objekte enthalten auch jeweils einen `Result`, dann kommt es zu einem Konflikt, wenn beides „Bestanden“ angegeben wird, da `Result` pro Run nur einmal geschrieben werden kann.

Bei dieser Zeit sind beide Überprüfungen abgeschlossen, aber `next`, das von `runRound` zurückgegeben wird, ist noch im Anfangszustand, und keine der beiden neuen Berichte werden gespeichert. `demoRound` führt nach dem Fehler `panic(err)` aus, die gesamte Ausführung endet nach der ersten Runde fehlgeschlagen, und die `preview` der zweiten Runde wird nicht gestartet. `END` ist das Endpunkt, das in dem vorherigen Diagramm mit den Kanten angegeben ist; die Kombination von Fehlern triggert keine Kante, die zum `END` führt.

In der Python-Version von LangGraph führt derselbe Konflikt dazu, dass `graph.invoke(...)` dem Aufrufer einen `InvalidUpdateError` auslöst. Selbst wenn der Aufrufer die Ausnahme abfängt, ist diese Ausführung bereits am Ende der Run endgültig. Die beiden Überprüfungsfunktionen in diesem Artikel geben jeweils nur eine `Reports` zurück; am Ende der Run können beide Berichte in den Status eingefügt werden, damit sie für die `preview` des nächsten Runs gelesen werden können. [LangGraph - Konflikt bei Schreiben in derselben Run](https://docs.langchain.com/oss/python/langgraph/errors/INVALID_CONCURRENT_GRAPH_UPDATE)

Die Knoten, die in diesen beiden Runden verwendet werden, werden direkt durch `demoRound` festgelegt. Um dass die Laufzeit den nächsten Knoten entlang der Kanten im Diagramm wählt, muss zunächst sichergestellt sein, dass alle Knoten, die von den Kanten ausgehen, registriert sind. Im nächsten Artikel wird diese Überprüfung in der Kompilierungsphase des Diagramms durchgeführt. 《Definition und Kompilierung eines Diagramms》

## Begleitender Beispielcode

- [Artikel 04–08: Bild Definition, lokale Aktualisierung, Routing, Fusion und Ausführungszyklen](../code/graph-semantics/README.md)
- [Artikel 02–03: Echtzeit-Datei-Schreiben und API-Testverlauf](../../01-agent-and-harness/code/control-flow/README.md)
