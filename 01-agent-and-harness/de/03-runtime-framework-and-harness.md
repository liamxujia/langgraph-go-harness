---
id: "runtime-framework-and-harness"
number: "03"
unit: "1"
unit_title: "Wie ein Agent Harness eine Aufgabe ausführt"
title: "Wie sich Laufzeitumgebung, Framework und Agent Harness die Arbeit teilen"
author: "Liam Xu"
language: "de"
status: "draft"
review_status: "translation-draft"
translated_from: "zh-CN"
code_status: "verified-local-example"
code_verified_at: "2026-09-25"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# Wie sich Laufzeitumgebung, Framework und Agent Harness die Arbeit teilen

Einen zuverlässigen Agent Harness in Go entwickeln · Artikel 03 · [Inhalt der Einheit](README.md) · [Chinesisches Original](../zh/03-runtime-framework-and-harness.md)

In diesem Artikel wird das Modell, das die Fehler erst nach dem Sehen behandelt, durch ein Modell ersetzt, das von Anfang an den richtigen Code zurückgibt. Anschließend wird das Modell gebeten, `staff.html` zu schreiben, was in dieser Aufgabe nicht erlaubt ist, um zu sehen, ob die Planung weiterhin funktioniert und wo der Schreibvorgang abgelehnt wird.

Bei der Ersetzung des Modells muss `runGraph` wissen, wie die Anforderungen übergeben und die Schreibanfragen erhalten werden. Wenn die Modellanfragen in `staff.html` geschrieben werden, muss die tatsächliche Datei-Eingabe prüft werden, ob sie innerhalb des Rahmens dieser Aufgabe liegt. Die beiden Änderungen treten jeweils in den Modellaufrufkonventionen und dem Tool-Eingang auf; der scheduler wählt weiterhin basierend auf den Tools und Testergebnissen den nächsten Schritt aus. Entlang dieses Codes können wir die Aufgaben von Laufzeitumgebung, Entwicklungsframework und Harness unterscheiden.

## Die Modellschnittstelle legt Ein- und Ausgaben fest

Mit dem Funktionstyp `Model` wird das Modell bezeichnet:

```go
type Model func(ModelInput) WriteRequest
```

[`ModelInput`](../code/control-flow/main.go#L60) enthält Anforderungen, aktuelles Code und Testausgaben, [`WriteRequest`](../code/control-flow/main.go#L20) enthält die Pfad- und Inhalt der Zieldatei. Eine Funktion, die diese Eingabepfade verwendet, kann als `Model` an den Ausführungsprozess übergeben werden. Dies ist die Abrufkonvention zwischen dem Programm und dem Modell, auch als Modellvertrag bezeichnet.

Der verwendete `repair`-Modell in dem vorherigen Artikel führt eine Reparaturanwendung basierend auf den Tests aus. Um die Wirkung des Ersetzungsmodells zu beobachten, verwendet dieses Artikel stattdessen das `correct`-Modell, das beim ersten Aufruf den korrekten Code liefert. [`selectModel`](../code/control-flow/main.go#L172) wendet den Modellnamen auf das entsprechende Simulationsmodell um. Die Struktur der Funktionen und `switch`-Anwendungen bleibt erhalten, um das in diesem Artikel vergleichende `correct` und `outside` deutlich zu zeigen; alle anderen Modelle finden sich im vollständigen Quellcode.

```go
func selectModel(mode string) (Model, error) {
	switch mode {
	// repair 和 broken 模式见完整源码。
	case "correct":
		return func(ModelInput) WriteRequest {
			code := strings.ReplaceAll(initialOrder,
				`const productField = "id"`,
				`const productField = "product_id"`)
			return WriteRequest{Path: "order.go", Content: code}
		}, nil
	case "outside":
		return func(ModelInput) WriteRequest {
			return WriteRequest{Path: "staff.html", Content: initialOrder}
		}, nil
	default:
		return nil, fmt.Errorf("未知模拟模型：%s", mode)
	}
}
```

`selectModel` gibt eine Funktion zurück. Die `correct` Abzweigung ersetzt die Feldnamen aus dem ursprünglichen Code und gibt anschließend den Aufruf an, der in `order.go` geschrieben wird. Die `outside` Abzweigung fordert absichtlich den Aufruf in `staff.html`, um zu überprüfen, ob das Tool einen überlaufenden Pfad verweigert.

Im vorherigen Artikel ändert das `repair`-Modell den Code erst, nachdem es „缺少 id“ (keinen id) erhalten hat; das `correct`-Modell gibt beim ersten Aufruf `order.go` zurück, während das `outside`-Modell absichtlich die Anfrage, die in `staff.html` geschrieben wurde, zurückgibt. Die Startfunktion `run` wählt zunächst das Modell nach dem Namen aus und überträgt anschließend die zurückgegebene Funktion an `runGraph`. `runGraph` erhält diese Funktion und ruft bei der Ausführung der Modellschritte einheitlich `model(state.Input)` auf, ohne dass für `repair`, `correct` oder `outside` unterschiedliche Ausführungszweige erforderlich sind. Nach dem Testende prüft die Routingfunktion `afterTest` nur `state.Result.Passed` und die Anzahl der Reparierungen, um zu entscheiden, ob das Test abgeschlossen ist, das Modell erneut aufgerufen wird oder dass es unvollständig ist.

Das aktuelle Modellvertrag unterstützt nur den Einzelfalls-Write-Request pro Datei. Bei späteren Anfragen an die echte ModellAPI muss außerdem gerechnet werden mit Fehlern bei der API-Anfrage, Streaming-Ausgabe sowie Situationen, in denen mehrere Tool-Anfragen gleichzeitig zurückgegeben werden. Die von der ModellAPI zurückgegebenen Nachrichten müssen ebenfalls in Daten umgewandelt werden, die das Programm verstehen kann. Diese Umwandlung wird durch den später beschriebenen Modelladapter erledigt.

## Die Werkzeugschnittstellen legen den Zugriff auf das Projekt fest

Nachdem das Modell den Request zurückgibt, werden die Dateioperationen und Testbefehle von den Tools ausgeführt. Die aktuelle Anwendung benötigt drei Fähigkeiten: Dateien schreiben, Dateien nach Pfaden lesen und Tests ausführen, was über die `Tools`-API dargestellt werden kann:

```go
type Tools interface {
	Write(WriteRequest) error
	Read(path string) (string, error)
	Test() (TestResult, error)
}
```

`Read` empfängt den Pfad, sodass der Aufrufer entscheiden kann, ob er `order.go` oder `menu.html` lesen will. Das Ausführungsprogramm verwendet diese drei Methoden und muss nicht bei jedem Aufruf den Projektordner neu kombiniert. `Tools` ist eine Schnittstelle, die die drei benötigten Methoden vorgibt; `LocalTools` ist der spezifische Typ für den gespeicherten geöffneten Projektordner. Es implementiert `Write`, `Read` und `Test` mit derselben Signatur, sodass es als `Tools` an `runGraph` übergeben werden kann:

```go
type LocalTools struct{ Project *os.Root }

func (t LocalTools) Write(request WriteRequest) error {
	return writeFile(t.Project, request)
}
func (t LocalTools) Read(path string) (string, error) {
	code, err := t.Project.ReadFile(path)
	return string(code), err
}
func (t LocalTools) Test() (TestResult, error) {
	return runTests(t.Project.Name())
}
```

Bei der Aufrufung von `LocalTools.Write` wird die Anfrage an `writeFile` übergeben; bei der Aufrufung von `LocalTools.Read("order.go")` liest die Methode die Bestellungs-Schnittstelle im aktuellen Projekt; bei der Aufrufung von `LocalTools.Test` startet die Methode die Test-Befehle im Projektverzeichnis. Das sind die Methoden, die in `LocalTools` im Go-Programm definiert sind: Die Modelle geben nur den Änderungsinhalt an, die spezifische Lesen und Schreiben sowie die Tests werden durch den Code in den Methoden ausgeführt.

![runGraph durch die Tools-Schnittstelle für Schreiben, Lesen oder Testmethoden – LocalTools überträgt die Aufrufe auf Projekt-Dateioperationen und Testbefehle](../assets/03-tool-dispatch.svg#de)

*Abbildung 1: Die Beziehung zwischen den Tools und den tatsächlichen Operationen. Die drei Spalten zeigen unterschiedliche Aufrufe – sie zeigen nicht, dass alles gleichzeitig stattfindet. In diesem Beispiel wird der aktuelle Code abgerufen, wenn eine Reparatur erforderlich ist.*

Die `Tools`-API beschreibt, welche Methoden und ihre Parameter sind, aber nicht, welche Dateien geändert werden dürfen. Nachdem die Anfrage tatsächlich gespeichert wird, überprüft `writeFile`, das von `LocalTools.Write` aufgerufen wird, den Pfad und entscheidet anschließend, ob die Datei gespeichert wird.

## Die Laufzeit steuert den Übergang zum nächsten Schritt

In der vorherigen Abschnitt hat es darüber geklärt, „wie man Modelle und Tools aufruft“, aber nun muss noch die Aufrufreihenfolge festgelegt werden. `runGraph` speichert den Ausführungsort in `next`, führt den entsprechenden `switch`-Abfall aus und wählt anschließend die nächsten Schritte basierend auf den zurückgegebenen Ergebnissen.

Nach dem Test ist der `afterTest` in dem vorherigen Artikel erklärt worden: Er liest `state.Result.Passed` und die Anzahl der Fehler, um den Status als erfolgreich, fehlgeschlagen oder den Ausführungspunkt der Modelle wiederholt anzuzeigen. Die Funktion muss weder die Bestellanfragen lesen noch prüfen, ob die Kaffee-Nummer korrekt ist. Der aktuelle `TestSubmitOrder` sendet `product_id=americano` und überprüft, ob die Antwort HTTP 200 ist und der Inhalt `americano` ist; der `afterTest` erhält nur die zusammengefassten Ergebnisse für diese Aussagen – erfolgreich oder fehlgeschlagen.

Hier können zwei Aufrufpositionen unterschieden werden. [`order_test.go`](../code/control-flow/testdata/order_test.go.txt) sendet Aufträge und prüft die HTTP-Antwort, um zu überprüfen, ob das Interface-Verhalten den Anforderungen entspricht; [`runTests`](../code/control-flow/main.go#L47) startet `go test`, ordnet den Ausgaben des Befehls und den Ausgabeergebnissen in `TestResult` zusammen und übermittelt sie an den Scheduler. `Tools.Test` ist die Eingangspunkt für den Aufruf des Test-Befehls, und die konkreten Geschäftsbehauptungen stehen in den ausgeführten Testdateien.

![runGraph ruft das Testtool auf, go test führt die Business-Aussagen durch, runTests sammelt die Ergebnisse und wird anschließend von afterTest entschieden, ob erfolgreich, korrigiert oder fehlgeschlagen; der Befehl gibt direkt einen Fehler aus, wenn er nicht starten kann](../assets/03-test-result-routing.svg#de)

*Abbildung 2: Die Business-Test entscheidet, ob die Schnittstelle den Anforderungen entspricht. `runTests` sammelt die Ausgaben und Ergebnisse, und `afterTest` wählt anschließend den nächsten Schritt aus. Der Befehl gibt direkt Fehler aus, wenn er nicht gestartet werden kann.*

In Zukunft wird der Test „Unbezahlte Bestellungen dürfen nicht in die Produktionseinheit gelangen“ hinzugefügt. Das Testfile enthält neue Bestellverfahren und Assertions. `afterTest` kann weiterhin Ergebnisse für Erfolg oder Fehlgeschlagenheit verwenden, um „Abschluss“, „Reparatur“ oder „Stopp“ auszuwählen. Der aktuelle `runGraph` speichert den `State`, ruft Modelle und Tools auf und führt anschließend basierend auf den Ergebnissen von `afterTest` zum nächsten Schritt weiter – was die **Ausführung und Planung** während des Laufzeitverfahrens zeigt. Ein Programm, das die Ausführungsschritte, die Auswahl der nächsten Knoten und die Zustandsübertragung zusammenfasst, ist das hier als Laufzeitverfahren bezeichnete Runtime.

## Das Framework stellt Aufrufkonventionen und Adapter bereit

`Model` erlaubt es `repair`, `correct` und `outside`, dass sie dieselbe Eingabe- und Ausgabeform haben, während `Tools` die benötigten Methoden für `runGraph` festlegt. Beim Start kann `correct` verwendet werden, um den ersten Test zu erfolgreich zu machen; oder `outside` kann verwendet werden, um zu sehen, wie `LocalTools.Write` über `writeFile` die Anfrage zur Schreibung in `staff.html` ablehnt. `runGraph` ändert den Aufrufverlauf nicht je nach Modell – diese Typvorgaben verhindern, dass jeder Modelltyp ein eigenständiges Planungscode erfordert.

Wenn ein echtes Modell eingebunden wird, kann ein Adapter hinzugefügt werden. Der Builder kann die Modell-Eingaben zunächst aus den Anforderungen des Besitzers, dem Code des aktuellen Projekts und den Testausgaben vorbereiten und eine Datei-Schreibtool-Instanz anlegen, wobei der Name die Operation beschreibt und die Parameterstruktur die beiden Felder `path` und `content` definiert. Der Adapter ist dafür verantwortlich, diese Informationen in Anfragen umzuwandeln, die von der API des Zielmodells empfangen werden können, und die Antwort in eine `WriteRequest`, die vom Builder verstanden wird, umzusetzen.

Als Beispiel für eine Funktionenanfrage mit der OpenAI Responses API könnte in der Antwort `output` Elemente mit `type` = `function_call` enthalten, die einen Funktionnamen, Parameter im JSON-Format und eine Anfrage-ID enthalten. Der Adapter muss den Funktionnamen überprüfen, die Parameter analysieren und `path` sowie `content` entsprechend in `WriteRequest.Path` und `WriteRequest.Content` eintragen. [OpenAI-Funktionenanfrage-Dokument](https://developers.openai.com/api/docs/guides/function-calling)

Wenn der Funktionenname nicht unterstützt ist, die Parameter nicht verarbeitet werden können oder der Pfad fehlt, sollte der Adapter einen Fehler zurückgeben und nicht das Datei-Tool weiterhin ausführen lassen. Eine Antwort kann auch mehrere Funktionenaufrufe enthalten; bei flussorientierten Antworten können die JSON-Parameter eines gleichen Aufrufs auch in Abschnitten eintreffen. Der Adapter muss diese Abschnitte nach dem Aufruf sammeln und erst nachdem alle Parameter erfasst wurden, die vollständige Schreibanfrage verarbeiten und überprüfen. Die von Mittelweg erhaltenen Abschnitte dürfen nicht direkt an das Datei-Tool übergeben werden. Die Aufrufkonventionen für echte Modelle erfordern daher auch die Darstellung von API-Fehlern, mehreren Tool-Aufrufen sowie die Zusammenstellung und Vollendung von Anfragen im flussorientierten Ausgang. [OpenAI Flussfunktionenaufrufebeschreibung](https://developers.openai.com/api/docs/guides/function-calling#streaming)

Die Art der Nachrichten, die Tools, die Modelle und die Funktionen, mit denen die Modelle und Tools in funktionsfähige Prozesse integriert werden können, können alle zu wieder verwendbaren Entwicklungskomponenten werden. Beispielsweise kann die Funktion, die den Prozess erstellen, `Model`, `Tools` und die maximale Reparaturgrenze entgegennehmen, und anschließend einen einsatzfähigen Prozess bereitstellen. [`run`](../code/control-flow/main.go#L196) ist die Startfunktion für eine Aufgabe: Sie wählt das Modell aus, bereitet die Projekte und Testdateien vor und überträgt `LocalTools` sowie die maximale Reparaturgrenze an `runGraph` weiter. Dabei werden feste Menüs und Testdateien vorbereitet – nicht jedoch ein Framework, das für verschiedene Aufgaben wieder verwendbar ist.

![Main: Eingabe der Modellmodelle und der Reparaturgrenzen, run: Auswahl des Modells, Erstellung von Projekten, Vorbereitung der Menüs und Testdateien, schließlich Übergabe der Modelle und LocalTools an runGraph](../assets/03-run-assembly.svg#de)

*Abbildung 3: Wie `run` eine Aufgabe vorbereitet und `runGraph` aufruft. In der Abbildung wird nur die wichtigste Vorbereitungsreihe dargestellt; Fehlermeldungen für die einzelnen Schritte finden Sie im vollständigen Quellcode.*

Es ordnet die Eingaben und Ausgaben des Modells, die Art der Verwendung der Tools sowie die Weise, wie das Modell und die Tools in den Ausführungsprozess eingebunden werden, in vereinbarte Regeln und Komponenten zusammen. Entwickler können die jeweiligen Modelle und Tools entsprechend diesen Regeln verwenden – ohne dass sie für jede Kombination die Anordnung der Aufrufe neu planen müssen. Die Entwicklungswerkzeuge, die aus diesen Regeln und wieder verwendbaren Komponenten entstehen, sind das Framework, über das hier gesprochen wird.

## Wie der Harness Aufgabengrenzen während der Ausführung durchsetzt

Nachdem die gemeinsamen Aufrufweisen für Modelle und Tools festgelegt wurden, muss noch festgelegt werden, was eine Aufgabe tun kann. In diesem Beispiel ist es erlaubt, `menu.html` und `order.go` im Projekt zu aktualisieren. Daher vergleicht die Schreibfunktion den Anfragenpfad mit diesen beiden zulässigen Werten, bevor sie `project.WriteFile` aufruft:

```go
func writeFile(project *os.Root, request WriteRequest) error {
	if request.Path != "menu.html" && request.Path != "order.go" {
		return fmt.Errorf("不允许修改文件：%s", request.Path)
	}
	return project.WriteFile(request.Path, []byte(request.Content), 0o644)
}
```

Hier wird der vollständige relative Pfad verglichen. Das Simulationsmodell fordert die Schreibung in `staff.html`, während diese Aufgabe nur die Änderungen in `menu.html` und `order.go` erlaubt. Daher gibt `writeFile` vor der Schreiboperation zurück: „Keine Änderungen an dem Datei möglich“. Auch wenn eine Datei im Projektverzeichnis liegt, kann dies den zulässigen Bereich dieser Aufgabe nicht umgehen.

Für bereits erlaubte Pfade verhindert `os.Root` außerdem, dass Dateioperationen den Projektordner überschreiten. Die in `Root`-Methoden aufgerufenen Operationen werden von der Go-Steuerleistung ausgeführt, und der Pfadvergleich in `writeFile` ist eine Regel, die der Builder für diese Aufgabe hinzufügt. Der erste Aspekt beschränkt, welche Ordner zugänglich sind, während der zweite Aspekt bestimmt, welche Dateien in diesem Ordner geändert werden können. In diesem Beispiel kann `LocalTools.Read` die Dateien im Projekt lesen, die vom Aufrufer angegeben werden, und `LocalTools.Write` akzeptiert nur die beiden Schreibpfade oben genannt. Der Builder kann in den Modelleingaben angeben: „Es werden nur `order.go` geändert“, aber jede tatsächliche Schreibanfrage muss durch `LocalTools.Write` gehen, das dann `writeFile` aufruft, um den Pfad zu überprüfen. [Go-Direktorengrenzen für Dateioperationen](https://pkg.go.dev/os#Root)

Die Anzahl der Reparaturen ist eine weitere Aufgabenbeschränkung. Das Startprogramm erhält die Obergrenze über `-max-repairs` und gibt sie an `runGraph` weiter; nach jedem Testfehler vergleicht `afterTest` die bereits verbrauchten Anzahl mit der Obergrenze, um zu entscheiden, ob das Modell erneut aufgerufen werden kann. Der Pfadbereich wird beim Schreiben des Eingangs ausgeführt, die Reparaturgrenze wird bei der Auswahl des nächsten Schrittes verwendet.

Beim Start wählt `run` den Simulationsmodell basierend auf `-model`, erstellt ein temporäres Projekt und schreibt Testdateien, anschließend übermittelt es `LocalTools` und die maximale Behebung an `runGraph`. `runGraph` gibt Status, Ausführungsverlauf und Fehler zurück, und `main` druckt diese Ergebnisse aus. Ein System, das Modelle, Tools, Taskstatus und den Betriebssystem umfasst und alle Komponenten entsprechend den Anforderungen der Aufgabe gemeinsam ausführen lässt, wird in dieser Serie als Agent Harness bezeichnet. [LangChain Agent Harness Beschreibung](https://docs.langchain.com/oss/python/langchain/overview)

In diesem Programm legen `Model` und `Tools` fest, wie die Komponenten aufgerufen werden; `runGraph` bestimmt die Ausführungsreihenfolge; `writeFile` lehnt nicht zulässige Pfade ab; `afterTest` verhindert Reparaturen, die die Obergrenze überschreiten. Der Builder organisiert diese Teile zu einem kleinen Harness. Nachdem der Besitzer die Qualifikation prüft, muss noch die Version für die Prüfung gespeichert werden und die Entscheidung des Besitzers erhalten werden; erst wenn die Entscheidung zur Annahme dieser Version getroffen wird, geht es mit dem weiteren Veröffentlichungsprozess weiter.

## Wie LangGraph und LangChain zusammenhängen

Runtime, Framework und Harness sind Bezeichnungen für Aufgaben bei der Beobachtung von Programmen – man kann nicht allein anhand dieser Bezeichnungen erkennen, welche Pakete von welchen abhängen. Im Falle der offiziellen Implementierung bietet LangGraph die Fähigkeit zur Ausführung von Graphen; das Agent von LangChain basiert auf LangGraph und nutzt dessen persistierende Ausführung sowie menschliche Einmischung. Leser können direkt LangGraph verwenden oder diese Fähigkeiten über das Agent von LangChain nutzen. [LangGraph Überblick](https://docs.langchain.com/oss/python/langgraph/overview)

Diese Namen bilden auch keine exklusive Kategorisierung. Zum Beispiel bietet LangChain Komponenten und Aufrufweisen auf der Framework-Ebene, und seine `create_agent` wird offiziell als konfigurierbare minimale Harness bezeichnet, da sie Modelle, Tools, Prompt-Texts und Middleware zusammenfasst, um einen ausführbaren Agent zu bilden. Wenn wir über Programme in der Go-Sprache sprechen, weisen wir auch darauf hin, welcher Codeabschnitt die Schritte vorantreibt, das Modell anpasst oder Aufgaben beschränkt, sodass die Verantwortlichkeiten mit dem tatsächlichen Verhalten übereinstimmen. [LangChain Überblick](https://docs.langchain.com/oss/python/langchain/overview)

## Drei Zuständigkeiten an einem Aufruf nachvollziehen

Jetzt kann eine Änderung in einem Datei einzeln mit dem jeweiligen Code verknüpft werden:

| Ausführungsort | Aktueller Code | Die Verantwortung für die Aufgaben |
|---|---|---|
| Vorbereitung der Aufgabe | `run` | Model auswählen, Projekt öffnen, Limit für die Reparatur einstellen |
| Art der Aufrufweise von Komponenten | `Model`、`Tools` | Definition der Modell-Eingaben und Ausgaben sowie der Methoden für die Datei-Read- und Write-Aufrufe und Test-Befehle; Geschäfts-Assertionen in `order_test.go` |
| Vorwärtsschritte | `runGraph`、`afterTest` | Aufruf des aktuellen Schritts, Entscheidung für den nächsten Schritt basierend auf den Ergebnissen |
| Kontrolle der tatsächlichen Schreiboperationen | `writeFile` | Überprüfen Sie den zulässigen Bereich und aktualisieren Sie anschließend das Projektfile. |
| Erreichen der Testergebnisse | [`runTests`](../code/control-flow/main.go#L47) | Kompatibilitätsprüfung, Testen, Ergebnis sammeln |

Diese Aufgabeneinteilung zeigt uns, wo die Änderungen anfallen: `repair` muss durch `correct` ersetzt werden, `runGraph` muss nicht geändert werden. Wenn das echte Modell eingebunden wird, gibt der bestehende `Model` nur `WriteRequest` zurück und kann keine Fehler bei der API-Aufrufe aus der Modell-API berichten. Daher muss die Aufrufkonvention erweitert werden; der Adapter ist dafür verantwortlich, dass die API-Anfragen und -Antworten in die für diese Konvention benötigten Daten umgewandelt werden. Für die erlaubten schreibenden Dateien muss das Pfadverhalten von `writeFile` geändert werden. Die Anzahl der Reparierungen wird über die Startparametre eingeführt, ob weitere Reparaturen möglich sind, entscheidet `afterTest`. Die Modellwahl, die Ausführungsreihenfolge und die Tool-Rechte können somit jeweils angepasst werden.

Durch die Änderungen am Order-API können wir sehen, wie das Modell eine Schreibanfrage stellt, wie die Tooldateien geändert und Tests ausgeführt werden, und wie `runGraph` aufgrund der Ergebnisse weiterentwickelt wird. Danach werden wir mit State, Node und Edge beginnen und den aktuellen Prozess, der auf lokalen Variablen basiert, in verfahrensfähige Graph-Implementierungsregeln umwandeln.

## Begleitender Beispielcode

- [Artikel 01: Datei-Schreiben, Tests und Reparaturen](../code/first-builder/README.md)
- [Artikel 02–03: Flusskontrolle und Ausführungsaufgaben](../code/control-flow/README.md)
