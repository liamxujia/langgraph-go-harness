---
id: "from-linear-agent-to-graph"
number: "02"
unit: "1"
unit_title: "Wie ein Agent Harness eine Aufgabe ausführt"
title: "Der Kontrollfluss eines Agenten als Graph: Werkzeugaufrufe, Verzweigungen und Schleifen"
author: "Liam Xu"
language: "de"
status: "draft"
review_status: "translation-draft"
translated_from: "zh-CN"
code_status: "verified-local-example"
code_verified_at: "2026-09-25"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# Der Kontrollfluss eines Agenten als Graph: Werkzeugaufrufe, Verzweigungen und Schleifen

Einen zuverlässigen Agent Harness in Go entwickeln · Artikel 02 · [Inhalt der Einheit](README.md) · [Chinesisches Original](../zh/02-from-linear-agent-to-graph.md)

In dem vorherigen Artikel konnte der Builder bereits die Order-APIs des Kaffeebestellungs-Apps nach den Testergebnissen reparieren. In diesem Artikel wird weiterhin dieser Programmcode verwendet; die Modelleinsatzvorgänge, das Schreiben von Dateien und die Tests werden als einzelne Schritte dargestellt. Zudem wird festgelegt, welcher Schritt als Nächstes ausgeführt wird.

Auf diese Weise kann dieselbe Programmsequenz entweder in der richtigen Reihenfolge ausgeführt werden, oder nach einem Fehlschlag des Tests werden die korrekten Schritte wiederholt. Wenn man die Schritte und die Beziehungen zwischen ihnen darstellt, kann man erkennen, wie die Unterschieden und Kreise im Code zusammen einen Ausführungsplan bilden.

## Welche Schritte ein einzelner Durchlauf umfasst

Bei einer erfolgreichen Durchführung des Reparierprozesses wird der Code für die Schnittstelle erstellt, in ein Datei gespeichert und anschließend getestet. Wenn während des Tests Fehler auftreten, ruft das Programm erneut das Modell auf, speichert den angepaschten Code und führt eine weitere Testung durch.

![Nach dem Scheitern der ersten Erzeugung, Schreiben und Testierung übermittelt das Programm den aktuellen Code sowie die Testausgabe an die zweite Model-Kall invocation, und nach erneutem Schreiben und Testen ist es abgeschlossen](../assets/02-execution-trace.svg#de)

*Abbildung 1: Die Abfolge einer tatsächlichen Ausführung. Die linke Spalte zeigt die erste Generierung, die rechte Spalte zeigt eine Korrektur nach dem Fehlersystem; die zwei `model`-Kasten stehen für zwei Aufrufe der gleichen Model-Funktion.*

Die Aufrufe „Generierungsinterface“ und „Änderungsinterface“ verwenden dieselbe Modulfunktion. Beim ersten Eingabe werden hauptsächlich Anforderungen übermittelt; beim zweiten Eingabe werden außerdem der aktuelle Code sowie die Fehlermeldungen angegeben. Die Datei-Überwachung und die Tests wurden ebenfalls zweimal durchgeführt. Der Inhalt der bearbeiteten Dateien änderte sich dabei im Laufe der Bearbeitung.

Wir geben den drei Aufgaben feste Namen: `model` steht für das Aufrufen des Modells, `write` für das Schreiben in die Datei und `test` für die Kompilierung und Ausführung der API-Tests. Entlang der Pfeile im Diagramm kann man den Aufzeichnungsverlauf dieser Ausführung lesen: `model → write → test → model → write → test → done`.

Wenn das Modell beim ersten Versuch den richtigen Code zurückgibt, kann das Programm nach dem Test erfolgreich abgeschlossen werden. Falls es nicht funktioniert, muss eine Fehlermeldung gegeben werden, sobald die Anzahl der Reparaturversuche aufgebraucht ist. Das Programm entscheidet somit basierend auf den Testergebnissen und der verbleibenden Anzahl der Reparaturen über die nächsten Schritte.

## Den nächsten Schritt als Wert im Programm darstellen

Verwenden Sie `Step` für die Ausführungsposition. Die ersten drei Werte entsprechen der tatsächlichen Operation, die letzten zwei Werte zeigen die Erfolg- und Fehlschaltungen an:

```go
type Step string

const (
	StepModel  Step = "model"
	StepWrite  Step = "write"
	StepTest   Step = "test"
	StepDone   Step = "done"
	StepFailed Step = "failed"
)
```

Das Programm muss außerdem die Informationen speichern, die in den nächsten Schritten verwendet werden. Die Modelleingaben, der zu schreibende Inhalt, die Testergebnisse und die Anzahl der Reparaturen können in einer gemeinsamen `State`-Klasse strukturiert werden:

```go
type State struct {
	Input       ModelInput
	Request     WriteRequest
	Result      TestResult
	RepairCount int
}
```

Hier werden die drei Typen aus dem vorherigen Artikel verwendet: [ModelInput](../code/control-flow/main.go#L60) speichert Anforderungen, aktuelles Code und Ausgaben der letzten Test, [WriteRequest](../code/control-flow/main.go#L20) speichert Dateipfade und Inhalte, [TestResult](../code/control-flow/main.go#L42) speichert, ob der Test erfolgreich war sowie die Ausgabe der Befehle.

`State` sammelt die bereits erreichten Daten während des aktuellen Schritts dieser Aufgabe zusammen. Zum Beispiel gibt der zurückgegebene `WriteRequest` des Modells an, dass der API-Code in `order.go` geschrieben wird. Das Programm speichert diesen Request in `state.Request`, und beim Schreibschritt liest es den `Path` und `Content` aus, um das entsprechende Datei zu aktualisieren.

Nach Abschluss des Tests speichert das Programm die Ergebnisse in `state.Result`. Wenn die Bestell-API aufgrund eines fehlenden `id` den Request ablehnt, ist `Passed` in den Ergebnissen `false`, und `Output` enthält Informationen über den Fehler. Die folgende Prüfung liest `Passed` und die Anzahl der Korrekturen ab, um zu entscheiden, ob die Aufgabe beendet wird oder das Modell erneut aufgerufen wird. Wenn Korrekturen notwendig sind, geht `Output` in die nächste Runde als Eingabe für das Modell über.

Der aktuelle Programmablauf führt nur einen Schritt durch. Nachdem der vorherige Schritt eine Struktur erstellt hat, wird erst der nächste Schritt gelesen, sodass dieser lokale Zustand direkt aktualisiert werden kann. Beim nächsten Test wird die `Result` des vorherigen Schritts überschrieben, und dieser Zustand speichert nicht alle historischen Ergebnisse. Für den sequentiellen Ablauf in diesem Artikel liest der nächste Schritt immer den neuesten Wert des vorherigen Schritts ab.

Danach wird die Nachweisung nach dem Test als `afterTest` erfasst:

```go
func afterTest(state State, maxRepairs int) Step {
	if state.Result.Passed {
		return StepDone
	}
	if state.RepairCount >= maxRepairs {
		return StepFailed
	}
	return StepModel
}
```

Diese Funktion liest die bereits erreichten Ergebnisse und gibt den nächsten Ausführungspunkt an. Wenn das Testen erfolgreich ist, endet alles. Falls das Testen nicht erfolgreich ist und die Anzahl der Korrekturen aufgebraucht ist, endet die Anwendung mit einem Fehler. In allen anderen Fällen geht man zurück zum Schritt des Modells.

Die Entscheidung darüber, ob der Test erfolgreich ist, wird zuerst getroffen – es gibt dafür einen konkreten Grund. Angenommen, die letzte erlaubte Reparatur gelingt tatsächlich, dann sollte das Programm auch dann diese Ergebnis akzeptieren, wenn die Anzahl der reparierenden Versuche bereits erreicht ist. Die Obergrenze der Anzahl der Reparaturen schränkt die Möglichkeit ein, weitere Reparaturen durchzuführen; die bereits erfolgreich abgeschlossenen Tests können jedoch weiterhin dazu beitragen, dass die Aufgabe abgeschlossen wird.

## Schritte anhand der aktuellen Ausführungsposition steuern

Für die Ausführung dieser Schritte ist [`runGraph`](../code/control-flow/main.go#L128) zuständig. Es erhält [Model](../code/control-flow/main.go#L107), [Tools](../code/control-flow/main.go#L109) und die maximale Anzahl der Reparierungen – die drei Rückgabewerte sind der Endzustand, die Aufzeichnung der Ausführungsposition und Fehler.

Schauen wir uns zuerst die zwei Schritte des Generierens und Schreibens an. Die Kreislauf- und `switch`- Struktur der Funktion bleiben erhalten, während die später diskutierten Zweige in den Kommentaren weggelassen werden. Die beiden Codeabschnitte sind Auszüge aus derselben Funktion; die vollständige funktionsfähige Version findet sich im Quellcode-Link oben:

```go
func runGraph(model Model, tools Tools, maxRepairs int) (State, []Step, error) {
	state := State{Input: ModelInput{Requirement: "订单接口应接收页面提交的 product_id"}}
	var trace []Step
	if maxRepairs < 0 {
		return state, trace, errors.New("修复次数不能为负数")
	}
	next := StepModel
	for {
		trace = append(trace, next)
		switch next {
		case StepModel:
			state.Request = model(state.Input)
			next = StepWrite
		case StepWrite:
			if err := tools.Write(state.Request); err != nil {
				return state, trace, err
			}
			next = StepTest
		// StepTest、StepDone、StepFailed 和未知步骤分支见下段。
		}
	}
}
```

`next` war ursprünglich `StepModel`. In jeder Runde wird zuerst der zu ausführende Ort in `trace` hinzugefügt, anschließend geht es in die entsprechende Branch. `trace` ist eine Liste der Schritte, die während dieser Aufruf im Speicher gespeichert werden. Nach dem Rückgabe der Funktion kann der Aufrufer sie verwenden, um zu sehen, an welchen Positionen das Programm tatsächlich war. Das Erscheinen von `write` in den Aufzeichnungen bedeutet nur, dass das Programm in einen Schritt der Schreiboperation eingetreten ist; ob die Schreibung erfolgreich war, muss man anhand der zurückgegebenen Fehler erkennen. Die aktuelle Modelleingabe, die zu schreibenden Anfragen und die letzten Testergebnisse befinden sich in `state`; `trace` speichert diese Daten nicht, und `state` speichert auch nicht die vollständige Historie jeder Runde.

Die Modellschritt fügt die zurückgegebene Anfrage in `state.Request` ein und setzt `next` auf `StepTest`, erst wenn das Schreiben erfolgreich ist. Wenn `tools.Write` einen Fehler zurückgibt, gibt die Funktion sofort zurück und führt keine weiteren Tests an Code durch, der nicht erfolgreich aktualisiert wurde.

Danach werden die Tests, Reparaturen und die beiden Ausgänge implementiert. Die Funktion behält weiterhin die gleiche äußere Struktur bei. Die bereits erklärten Modelle und die Schreibschritte werden durch Anmerkungen dargestellt:

```go
func runGraph(model Model, tools Tools, maxRepairs int) (State, []Step, error) {
	// 初始状态、参数检查和 next := StepModel 见上段。
	for {
		// trace 记录见上段。
		switch next {
		// StepModel 与 StepWrite 见上段。
		case StepTest:
			result, err := tools.Test()
			if err != nil {
				return state, trace, err
			}
			state.Result = result
			next = afterTest(state, maxRepairs)
			if next == StepModel {
				code, err := tools.Read(state.Request.Path)
				if err != nil {
					return state, trace, err
				}
				state.RepairCount++
				state.Input.Code = code
				state.Input.TestOutput = result.Output
			}
		case StepDone:
			return state, trace, nil
		case StepFailed:
			return state, trace, errors.New("修复次数已用完；任务未完成")
		default:
			return state, trace, fmt.Errorf("未知步骤：%s", next)
		}
	}
}
```

Die [`tools.Test`](../code/control-flow/main.go#L124)-Anfrage von [`runTests`](../code/control-flow/main.go#L47) führt `go test`. Wenn die Test-Aussagen fehlschlagen, gibt es Ergebnisse mit `Passed=false` und `Output`; wenn der Befehl nicht starten kann, gibt es `error` und die Ausführung endet sofort. `afterTest` wählt den nächsten Schritt basierend auf `Passed` und der Anzahl der noch zu behebenden Fehler. Um zur Modell-Schritte-Phase zurückzukehren, liest das Programm den gerade geschriebenen `order.go`, setzt den aktuellen Code und die fehlende Ausgabe in `state.Input` und erhöht die Reparaturanzahl um eins. Am Ende der Branch gibt `StepDone` Erfolg zurück, `StepFailed` gibt einen Fehler für unvollendete Aufgaben zurück.

Der vollständige Kreislauf von Erstellung, Schreiben, Testen und Reparieren ist in [Erstes Diagramm 2](../assets/01-builder-loop.svg#de) dargestellt. Hier wird die Bewertung `afterTest` separat dargestellt: Sie liest die Testergebnisse und die Anzahl der Reparierungen aus `State` und gibt einen `Step` zurück, der den nächsten Schritt angibt.

![Nach dem Test wird, je nachdem ob der Test erfolgreich war oder nicht sowie in Anzahl der Reparierungen, auf der linken Seite „StepFailed“ und auf der rechten Seite „StepModel“ angezeigt. Wenn der Test erfolgreich ist, wird „StepDone“ angezeigt.](../assets/02-after-test-routing.svg#de)

*Abbildung 2: Die nach dem Test erforderliche Routing-Logik. `StepModel` bedeutet, dass man zu den bestehenden Model-Schritten zurückkehrt, und keine neue Model-Knoten erstellt; Fehlschlag bei der Schreibung oder das Unvermögen, den Befehl auszuführen, führt direkt zu einem Fehler, ohne dass die drei normalen Ausgänge hier angeboten werden.*

Die Ausführungsreihenfolge in Abbildung 1 und die Bedingungsrouten in Abbildung 2 können jeweils auf den vorherigen Code übertragen werden:

| Die Beziehungen in der Abbildung | Wie wird das Programm ausgeführt? |
|---|---|
| Laufmodellknoten | `case StepModel` ruft `model(state.Input)` auf, um die zurückgegebene Schreibanfrage zu speichern |
| Das Modell wird anschließend in ein Datei gespeichert. | Setze `next` auf `StepWrite`, dann geht die nächste Runde in den Schreibschritt über |
| Führen einer Testrunde nach erfolgreicher Schreibung | `tools.Write` gibt keinen Fehler zurück, daher wird `next` auf `StepTest` gesetzt |
| Nach Durchführung des Tests abgeschlossen | `afterTest` gibt `StepDone` zurück, die nächste Runde gibt Status, Aufzeichnung und `nil` aus |
| Reparatur nach Scheitern des Tests | `afterTest` gibt `StepModel` zurück, das Programm ergänzt die Modelleingaben und erhöht die Reparierungen |
| Die Anzahl der Reparaturen endet, wenn sie aufgebraucht ist | `afterTest` gibt `StepFailed` zurück, die nächste Runde gibt einen unvollendeten Fehler an. |

## Von ausgeschriebenen Verzweigungen zu einem Graphen mit Schleife

Angenommen, es ist maximal zwei Reparierungen erlaubt – zusammen mit der ersten Generierung – dann kann insgesamt drei Tests durchgeführt werden. Wenn jede Anstrengung separat betrachtet wird, entsteht eine „Baumstruktur“: Der erste Test ist erfolgreich, dann endet alles; falls nicht, geht es zur zweiten Anstrengung. Wenn auch die zweite Anstrengung fehlschlägt, dann geht es zur dritten Anstrengung.

![Die Baumausbreitung wird maximal zweimal repariert, jede Testung wird von der linken Seite abgeschlossen, ein Fehler führt zur nächsten Reparatur von der rechten Seite](../assets/02-unrolled-repairs.svg#de)
*Abbildung 3: Die Baumstruktur nach zwei Reparierungen. Bei drei Tests wird dasselbe Testprogramm verwendet, doch die Codezeilen, die gespeichert werden, werden untersucht.*

Jedes erlaubte Fixing führt zu einer weiteren Gruppe von Modellaufrufen, Schreiben und Tests im Baum. Wenn die wiederkehrenden Schritte in einen einzigen `StepModel`, `StepWrite` und `StepTest` fusioniert werden und `StepTest` auf den `StepModel` zurückgesetzt wird, wenn das Testen fehlschlägt und noch reparabel ist, entsteht ein cyclischer abgehendes Diagramm. Der Baum in Abbildung 3 hat keine Kreise, während die Rückkreise in Abbildung 4 denselben Ausführungsort wiederholen:

![Modell, Schreiben, Test nutzen denselben Knotengruppe, wenn der Test fehlt aber noch reparierbar ist, das Modell wird von rechts zurückgegeben, wenn erfolgreich, endet unten, wenn die Anzahl ausgegangen ist, Fehler werden von links gemeldet](../assets/02-cyclic-control-flow.svg#de)

*Abbildung 4: Der Kontrollfluss nach der Zusammenführung der duplizierten Schritte. Die Rückbeziehungen ermöglichen es, dass ein und dasselbe Modellknoten mehrfach ausgeführt werden kann; die Anzahl der Korrekturen wird im `State` gespeichert.*

Nach der Wiederverwendung des Knotens müssen die Anzahl und der Kontext weiterhin gespeichert werden. Auf dem Diagramm gibt es nur einen `model`-Knoten, aber in den Ausführungsprotokollen können mehrere `model`-Einträge auftreten, wobei jeder Eintrag einer tatsächlichen Aufruf entspricht. Beim ersten Mal könnte es nur eine Anforderung geben, beim zweiten Mal sind bereits der aktuelle Code und die Fehlermeldungen enthalten. `State` ermöglicht es dem zweiten Model-Aufruf, diese neue Eingabe zu erhalten; `trace` lässt uns sehen, dass das Programm tatsächlich das Modell aus dem Test zurückgibt und erst nach dem Schreiben und Testen endet. Das gleiche Diagramm kann unterschiedliche Ausführungsergebnisse verarbeiten, und wir können mit den Ausführungsprotokollen die jeweiligen Pfade unterscheiden.

## Die Schleife aus Codegenerierung und Tests in einen Teilgraphen verschieben

Bei der weiteren Entwicklung von Menüs, Bestellverarbeitungsfunktionen und Seiten für Mitarbeiter muss oft eine Reihe von Schritten durchgeführt werden: „Code generieren oder modifizieren, Dateien erstellen, Tests ausführen und auf Fehlermeldungen reagieren“. Diesen wiederholbaren Prozess kann man in einen Subprozess umwandeln. Der Hauptprozess gibt anschließend die gewünschten Anforderungen, die zu ändernden Dateien sowie die zu ausführenden Tests an diesen Subprozess weiter.

Diese Anfrage verlangt die Behebung der Bestell-API, erlaubt das Schreiben in `order.go` und die Durchführung von API-Tests. In Zukunft kann der Laden, wenn er sowohl die Menüauswahl als auch die Bestellpreise anpassen möchte, zwei separate Kodierung- und Testsitzungen starten: einmal für das Menüdatei- und Menütest sowie einmal für die Bestell-API-Datei und das Preistest. Die beiden Anfragen verwenden die gleichen Generierungs-, Schreib-, Test- und Behebungsregeln, aber die verarbeiteten Dateien und Tests sind unterschiedlich. Das Unterdiagramm zeigt einen wiederholbaren Ausführungsprozess, aber es repräsentiert keine bestimmte Funktion im Coffee-APP.

![Elternprozess ruft das Kompilieren und Testen-Skript auf, das Skript wird von links vom Entscheidungspunkt abgebrochen, nach Abschluss von rechts fortgesetzt](../assets/02-subgraph-return.svg#de)
*Abbildung 5: Die erzeugten, geschriebenen, getesteten und reparierten Regeln werden in einen Subgraph-Node eingebettet. Der Parent-Prozess fortsetzt oder stoppt entsprechend den zurückgegebenen Ergebnissen des Subgraphs.*

Nachdem der Parent-Prozess eine Anfrage ausgelöst hat, wartet er auf die Rückmeldung des Child-Prozesses. Wenn der Child-Prozess die Kodierung und Tests abgeschlossen hat, erhält der Parent-Prozess die angepasten Dateiinformationen sowie die Testergebnisse. Anschließend werden die nächsten Entwicklungsschritte durchgeführt. Wenn die Anzahl der Korrekturen aufgebraucht ist, gibt der Child-Prozess eine Fehlermeldung zurück, und der Parent-Prozess beendet daraufhin die Aufgabe. Im Inneren des Child-Prozesses müssen weiterhin die Eingaben, die Testergebnisse und die Anzahl der Korrekturen gespeichert werden. Der Kreislauf wird lediglich innerhalb klarer Grenzen der Anfrage abgewickelt.

LangGraph unterstützt das Zusammenfassen von Untergrafiken in die Elterngrafik. Wenn Eltern- und Untergrafiken gemeinsame Statusfelder teilen, kann die kompilierte Untergrafik direkt als Knoten verwendet werden; wenn die Eingangs-/Ausgangsstruktur unterschiedlich ist, kann der Eingang in den Knoten der Elterngrafik umgewandelt und die Untergrafik aufgerufen werden, um das zurückgegebene Ergebnis erneut umzuwandeln. Die genauen Statusgrenzen werden im weiteren Implementationsprozess erläutert. [LangGraph Untergrafik-Dokument](https://docs.langchain.com/oss/python/langgraph/use-subgraphs)

## Vom Kontrollfluss zur Graphlaufzeit

Bis hierhin gibt es in dem Prozess drei miteinander verbundene Komponenten:

| Konzept | Was wird in diesem Beispiel gespeichert oder ausgeführt? |
|---|---|
| State, Zustand | Speichern Sie die Modeli-Inputs, die zu schreibenden Anfragen, die letzten Testergebnisse und die Anzahl der Korrekturen, damit die folgenden Schritte die Informationen aus den vorherigen Schritten nutzen können. |
| Node, Knoten | Das Modellknoten generiert Schreibanfragen, das Schreibknoten aktualisieren die Datei, das Testknoten führen die Befehle aus und sammeln die Ergebnisse. |
| Edge, Seite | Nach der Anfrage zur Generierung des Modells geht es zum Schreibvorgang; nach erfolgreichem Schreiben des Dateis wird getestet. Die Testergebnisse bestimmen, ob das Modell korrigiert wird oder ein Fehlerbericht erstellt wird. |

Der Graph API von LangGraph beschreibt diese drei Beziehungen durch State, Node und Edge. In der üblichen Verwendung eines StateGraph lesen die Knoten den Status und geben ihn zurück, um ihn zu aktualisieren. Während des Betriebs werden die Aktualisierungen nach Vereinbarung zusammengeführt, und anschließend werden die nächsten Knoten durch feste oder bedingte Edge verbunden. [LangGraph Graph API](https://docs.langchain.com/oss/python/langgraph/graph-api)

In diesem Go-Programm verwendet man einen sequentiellen `switch`, in dem die Knotenoperationen und Übergangsregeln in Funktionen eingebettet sind, um den lokalen Zustand direkt zu aktualisieren. Obwohl es bereits Verzweigungen und Schleifen zeigen kann, sind noch keine Knotenregistrierung, Zustandsaktualisierung, Konsolidierung oder Parallelausführung implementiert. In Zukunft müssen der Builder sowohl die Bestellungsinterfaces als auch die Menüs und Angestelltenseiten ändern; wenn diese Aufgaben dieselben Schritte verwenden, extrahieren wir die Regeln schrittweise in den Graph-Executor.

Der nächste Artikel [„Verantwortlichkeiten des Agent-Systems: Laufzeit, Framework und Harness“](03-runtime-framework-and-harness.md) wird denselben Dateiänderungen folgen, um zu sehen, was das Modell zurückgibt, was die Tools ausführen und wie im Laufzeitmodus die nächste Schritt gewählt wird, sowie eine weitere Untersuchung der abgelehnten Dateianfragen durchzuführen.

[Erhältliche README: Flow Control und Ausführungspfade](../code/control-flow/README.md) listet die Betriebsmöglichkeiten und die Testergebnisse für jeden Pfad auf.
