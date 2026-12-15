---
id: "why-langgraph-and-go"
number: "01"
unit: "1"
unit_title: "Wie ein Agent Harness eine Aufgabe ausführt"
title: "Von LangGraph zu Go: Wie ein Agent Harness eine Aufgabe ausführt"
author: "Liam Xu"
language: "de"
status: "draft"
review_status: "translation-draft"
translated_from: "zh-CN"
code_status: "verified-local-example"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# Von LangGraph zu Go: Wie ein Agent Harness eine Aufgabe ausführt

Einen zuverlässigen Agent Harness in Go entwickeln · Artikel 01 · [Inhalt der Einheit](README.md) · [Chinesisches Original](../zh/01-why-langgraph-and-go.md)

Öffnen Sie die App auf dem Smartphone, legen Sie einen Americano in den Warenkorb und bezahlen Sie. Sobald Ihre Abholnummer aufleuchtet, holen Sie den Kaffee am Tresen ab und genießen den ersten Schluck. Aus Sicht des Gastes sind das nur wenige Schritte. Die Bestell-App zeigt zunächst die Speisekarte des Cafés und die verfügbaren Optionen an. Aus der Auswahl berechnet sie den Preis. Sobald die Zahlung bestätigt ist, stellt sie die Bestellung in die Warteschlange der Baristas. Ist der Kaffee fertig, aktualisiert sie den Abholstatus.

Ein Cafébesitzer möchte mithilfe von KI eine App entwickeln, über die Gäste Kaffee bestellen und die Beschäftigten diese Bestellungen bearbeiten können. Wie geht er vor? Zunächst kann er die Anforderungen aufschreiben.

> Gäste können die Karte ansehen, einen Kaffee auswählen und bestellen. Das Personal sieht die bezahlten Bestellungen, bereitet die Getränke zu und markiert fertige Bestellungen als abholbereit.

Aus diesen Anforderungen kann das KI-Modell Code für die Ansichten und die API erzeugen. Danach muss der Code in die Projektdateien geschrieben und die Anwendung kompiliert und gestartet werden. Erst dann lässt sich testen, ob ein Gast tatsächlich bestellen kann. Tritt ein Fehler auf, erhält das Modell die Fehlermeldung, um den Code zu überarbeiten.

Damit daraus eine Anwendung entsteht, braucht es ein Programm, das die Arbeitsschritte verbindet. Was hat das Modell erzeugt? Wurden die Dateien geschrieben? Welchen Fehler hat der Test gefunden? Anhand dieser Ergebnisse bestimmt das Programm den nächsten Schritt. Wir sehen uns an, wie Modellaufrufe, Dateiänderungen und Tests ineinandergreifen und wie ein Schritt sein Ergebnis an den nächsten übergibt.

In dieser Reihe schreiben wir in Go einen KI-gestützten Anwendungsbuilder. Aus den Anforderungen des Cafébesitzers soll er die Bestell-App erzeugen und später am selben Projekt weiterarbeiten, wenn eine Funktion hinzukommt oder ein Fehler auffällt. Dabei orientieren wir uns daran, wie LangGraph Arbeitsschritte anordnet und Ergebnisse weitergibt. Den jeweiligen Go-Code entwickeln wir, sobald das entsprechende Problem auftritt.

## Den vom Modell erzeugten Code in die Projektdateien schreiben

Man sollte zunächst den Anfangsbetrieb des Entwicklungsprozesses betrachten. Der Ladenbesitzer schreibt: „Die Kunden können einen Kaffee bestellen.“ Um diese Aussage in eine funktionale Funktion umzuwandeln, muss man die konkreten Handlungen der Kunden im Rahmen des Bestellprozesses berücksichtigen.

Nachdem der Kunde das Menü geöffnet hat, sieht er zunächst den Namen und den Preis des Kaffees. Nachdem er den Kaffee ausgewählt hat, geht er zur Seite mit den Produkten, um die spezifischen Anforderungen zu bestimmen. Beim Absenden des Bestellungsforms werden die ausgewählten Produkte und Anforderungen gespeichert. Sobald das Bezahlen erfolgt ist, kann der Mitarbeiter auf der Seite mit den Produkten sehen, was für diese Bestellung erforderlich ist, und den Kaffee entsprechend den Anforderungen der Bestellung herstellen.

Angenommen, das Modell hat bereits die Code für die Seite mit dem Menü erstellt. Um diese Seite in das Projekt zu integrieren, muss festgelegt werden, wo die Datei gespeichert wird, und anschließend wird der Code in diese Datei eingefügt. Das Programm, das für die Entwicklung zuständig ist, kann ein Tool zur Datei-Einfügung bereitstellen: Es erhält den Pfad und den Inhalt der Datei, führt die Einfügung aus und gibt anschließend eine Erfolgsmeldung zurück. Falls die Einfügung fehlschlägt, wird auch der Grund dafür angegeben.

Legen Sie die erforderlichen Informationen für eine Einzige-Einrichtung in die `WriteRequest`-Klasse ein. `Path` gibt den Pfad im Projektverzeichnis an, und `Content` speichert den zu schreibenden Code. Die `menuRequest` unten liefert eine vorbereitete Anfrage, was einer vorherigen Festlegung der Ausgabe des Modells gleichkommt:

```go
type WriteRequest struct {
	Path    string
	Content string
}

func menuRequest() WriteRequest {
	return WriteRequest{
		Path: "menu.html",
		Content: `<h1>咖啡菜单</h1>
<form action="/orders" method="post">
  <button name="product_id" value="americano">美式 18 元</button>
</form>`,
	}
}
```

Auf dieser Seite wird zunächst nur ein Amerikanischer Kaffee gezeigt. Wenn man auf die Schaltfläche klickt, wird das Formular `product_id=americano` an `/orders` gesendet. Der Seitencode und die Dateipfade sind bereits vorhanden, aber die Auslösung von `menuRequest` liefert nur eine Datenmenge und wird noch nicht in die Datei geschrieben.

Das Modell kann in der Ausgabe eine Datei-Schreibanfrage stellen, indem es den Zielpfad und den Inhalt der Datei beschreibt. Nachdem das Programm die Anfrage erhalten hat, überprüft es zunächst, ob der Pfad zum aktuellen Projekt gehört und Schreiben erlaubt ist, bevor es das Dateitool aufruft. Nach erfolgreicher Speicherung der Datei gibt das Programm die Ergebnisse an das Modell weiter, sodass das Modell basierend auf der bereits erledigten Arbeit weiterhin Bestellungsinterfaces generieren oder verlangen kann, die Dateien anderer Projekte anzusehen. [LangGraph Workflow und Agent Dokument](https://docs.langchain.com/oss/python/langgraph/workflows-agents)

Die für das Schreiben verantwortliche `writeFile` kann zunächst wie folgt aussehen. In diesem Beispiel ist vorerst nur die Aktualisierung der Menüseite `menu.html` und des Bestellungsinterfaces `order.go` erlaubt:

```go
func writeFile(project *os.Root, request WriteRequest) error {
	if request.Path != "menu.html" && request.Path != "order.go" {
		return fmt.Errorf("不允许修改文件：%s", request.Path)
	}
	return project.WriteFile(request.Path, []byte(request.Content), 0o644)
}
```

Hier ist der `project`-Ordner, der mit `os.OpenRoot` geöffnet wurde, und die Dateioperationen beginnen in diesem Ordner. Die Funktion überprüft zunächst den Namen des Dateisystems, der geschrieben werden darf, und gibt anschließend den Inhalt an `WriteFile` weiter. Die Rückgabe von `nil` bedeutet, dass die Schreiboperation erfolgreich war; wenn ein Fehler zurückgegeben wird, kann das Programm, das die Funktion aufruft, wissen, dass die Schreibung nicht abgeschlossen wurde. Die in diesem Beispiel verwendete `Root.WriteFile` ist seit Go 1.25 verfügbar, und die Ausführung des Begleitprogramms erfordert Go 1.25 oder eine neuere Version. [Go-Dateioperationen-Dokument](https://pkg.go.dev/os#Root.WriteFile)

Wenn das Modell die bestehenden Code-Dateien ansehen muss, kann das Programm auch Tools zur Dateiverarbeitung bereitstellen. Diese Tools liefern den Inhalt der Dateien basierend auf den Pfaden, damit das Modell weiterhin die tatsächlich vorhandenen Code-Elemente im Projekt verändern kann. Sowohl die Dateierfassung als auch die -schreibung haben klare Eingaben, Aktionen und Ergebnisse. Das Programm, das für die Entwicklungsaufgaben zuständig ist, verbindet die Anfragen des Modells mit den entsprechenden Tools.

Das Programm, das für die Erstellung und Wartung des Projektcodes zuständig ist, ist der „Builder“ für die AI-Anwendungen, die in dieser Serie entwickelt werden. Das Coffee-Ordering-APP verarbeitet die Bestellungen der Kunden, während der Builder dafür sorgt, dass das APP entwickelt wird. In Abbildung 1 wird eine Datei-Einbringung in drei Schichten dargestellt; in der Reihenfolge von oben nach unten wird angezeigt, was zwischen dem Builder, dem Modell und den Dateitools übertragen wird.

![Der Builder stellt die Anforderungen an das Modell, das anschließend Code für die Menüsteuerung und Schreibanfragen zurückgibt; der Builder überprüft dies und ruft dann die Dateiwerkzeuge auf, um das Ergebnis an das Modell weiterzugeben](../assets/01-write-sequence.svg#de)
_Bild 1: Das Modell stellt eine Anfrage zur Schreibung des Dokuments aus, der Builder überprüft und die Tools nutzt, anschließend gibt er das Ergebnis zurück an das Modell. Die dünnen Pfeile zeigen an, dass das Modell oder die Tools Ergebnisse zurückgeben._

Die Kreise am oberen Ende der drei Läufe kennzeichnen die Teilnehmer; die hellen Kreise in den Läufen des Builders zeigen eine bestimmte Aktion an – nämlich die Überprüfung der Zielpfade und die Schreibung von Parametern.

## Den Code anhand der Testergebnisse überarbeiten

Jetzt kann der Builder den von dem Modell erstellten Code in das Projekt schreiben. Doch nur weil die Datei erfolgreich geschrieben wurde, bedeutet das noch nicht, dass der Kunde einen Auftrag abschließen kann. Als Nächstes fügen wir dem Builder eine Schritt zur Ausführung von Tests hinzu, um zu überprüfen, ob die generierten Order-APIs die Anfragen, die auf der Produktseite eingehen, akzeptieren können.

Die vorherige Menüseite verwendet `product_id`, um die Kaffee-ID zu senden. Angenommen, die von dem Modell generierte Bestell-API erhält die ID über `id`, dann ist der Code in `submitOrder`, der den Request liest, wie folgt:

```go
const productField = "id"

func submitOrder(w http.ResponseWriter, r *http.Request) {
	productID := r.FormValue(productField)
	if productID == "" {
		http.Error(w, "缺少 "+productField, http.StatusBadRequest)
		return
	}
	fmt.Fprint(w, productID)
}
```

Diese Funktion macht zunächst nur einen kleinen Schritt im Order-API: Sie erhält die Kaffee-Nummer und gibt diese anschließend an den Aufrufer zurück. Da beim Formularabsenden `product_id` verwendet wird, ist das Ergebnis von `r.FormValue("id")` leer, wodurch die API eine HTTP 400-Antwort gibt und der Antworttext „缺少 id“ (Fehlender id) lautet.

Mit `httptest` senden Sie `product_id=americano` an `submitOrder`, und es ist möglich, die HTTP-Antwort der API zu überprüfen, ohne den Server starten oder den Browser öffnen zu müssen. Der erwartete Zustand ist 200 und der Inhalt lautet `americano`; doch der aktuelle Code gibt 400 zurück und „缺少 id“, weil er ein anderes Formularfeld gelesen hat. [Go HTTP Test Dokument](https://pkg.go.dev/net/http/httptest)

Danach startet der Builder selbst die Tests und sammelt die Ergebnisse. `TestResult` enthält zunächst zwei Felder für die Testergebnisse: `Passed` gibt an, ob das Test erfolgreich war, und `Output` speichert den Ausgabestand der Befehle. `runTests` führt den festgelegten `go test`-Befehl im Projektverzeichnis aus, kompiliert die API- und Testdateien und führt anschließend die Tests durch:

```go
type TestResult struct {
	Passed bool
	Output string
}

func runTests(dir string) (TestResult, error) {
	cmd := exec.Command("go", "test", "-count=1", "order.go", "order_test.go")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	output, err := cmd.CombinedOutput()
	result := TestResult{Passed: err == nil, Output: string(output)}
	var exitError *exec.ExitError
	if err != nil && !errors.As(err, &exitError) {
		return result, fmt.Errorf("启动测试命令：%w", err)
	}
	return result, nil
}
```

Es gibt zwei Arten von Fehlern, die getrennt behandelt werden müssen. Wenn die Komprimierung der Bestellung-Schnittstelle fehlschlägt oder bei Tests unterschiedliche Felder festgestellt werden, endet der Befehl mit einer nicht-nulllänge, und der Builder erhält `Passed: false` sowie eine konkrete Ausgabe. Auf dieser Grundlage kann man den Code weiterhin anpassen. Wenn sogar der `go`-Befehl nicht starten kann, gibt die Funktion `error` zurück, wodurch der Builder die Ausführung beendet und den Grund meldet. [Go-Befehlserfüllungs-Dokument](https://pkg.go.dev/os/exec#Command)

## Den Fehlerbericht beim nächsten Modellaufruf mitgeben

Nachdem die Testausgabe erhalten ist, muss sie noch an die nächste Model-Kallierung übergeben werden. Andernfalls weiß das Modell, selbst wenn es den Code erneut generiert, nicht, warum die vorherige Ausgabe fehlschlug. Hierbei wird die Anforderung, der aktuelle Code und die Testausgabe mit `ModelInput` gespeichert.

```go
type ModelInput struct {
	Requirement string
	Code        string
	TestOutput  string
}
```

Um zu sehen, wie das Ergebnis übermittelt wird, führen wir diese Experimente mit `fakeModel` durch. Zum ersten Mal gibt es den vorbereiteten Bestellcode zurück; nachdem die Testausgabe mit „缺少 id“ erhalten wurde, werden die gelesenen Felder auf `product_id` umgestellt. [`initialOrder`](../code/first-builder/testdata/order.go.txt) speichert genau denselben Bestellcode wie zuvor – mit einer vollständigen Paketbeschreibung und Importen.

```go
func fakeModel(input ModelInput) WriteRequest {
	code := initialOrder
	if input.Code != "" {
		code = input.Code
	}
	if strings.Contains(input.TestOutput, "缺少 id") {
		code = strings.ReplaceAll(code,
			`const productField = "id"`,
			`const productField = "product_id"`)
	}
	return WriteRequest{Path: "order.go", Content: code}
}
```

Diese Funktion gibt den Code gemäß vorab festgelegter Regeln zurück – ohne die tatsächliche Modellnutzung. Die Datei-Überwachungs- und Testbefehle werden jedoch tatsächlich ausgeführt. Somit kann man sie wiederholt ausführen, um zu überprüfen, ob die Ausgaben des letzten Tests auch beim nächsten Mal angezeigt werden.

Verbinden Sie jetzt die Code-Generierung, das Schreiben in Dateien und die Testausführung. `build` erhält die Modell-Eingabe, den Projektordner, die maximale Anzahl von Reparaturen und gibt den Ausgabestand aus. Hier wird `fakeModel` sowohl die erste Code-Generierung zurückgeben als auch die Reparaturfelder basierend auf Testfehlern korrigieren, daher wird der gleiche Modelfunktionennamen verwendet; `maxRepairs` gibt an, wie viele Reparaturen nach der ersten Generierung erlaubt sind.

Die vollständige Funktion unterscheidet zwei Arten von Fehlern: Wenn die Datei-Erstellung oder die Test-Befehle nicht ausgeführt werden können, wird `error` zurückgegeben; wenn die Test-Befehle funktionieren, aber die Aussagen nicht bestätigt werden, wird das Ausgabeergebnis an die nächste Model-Kallierung übergeben.

```go
func build(project *os.Root, model func(ModelInput) WriteRequest, maxRepairs int, out io.Writer) error {
	if maxRepairs < 0 {
		return errors.New("修复次数不能为负数")
	}
	input := ModelInput{Requirement: "订单接口应接收页面提交的 product_id"}
	for attempt := 0; attempt <= maxRepairs; attempt++ {
		request := model(input)
		if err := writeFile(project, request); err != nil {
			return err
		}
		fmt.Fprintf(out, "第 %d 次生成：写入 %s\n", attempt+1, request.Path)
		result, err := runTests(project.Name())
		if err != nil {
			return err
		}
		if result.Passed {
			fmt.Fprintln(out, "检查通过：可以准备预览")
			return nil
		}
		fmt.Fprintln(out, "检查未通过：")
		fmt.Fprint(out, result.Output)
		if attempt == maxRepairs {
			return fmt.Errorf("修复次数已用完：%d；任务未完成", maxRepairs)
		}
		code, err := project.ReadFile("order.go")
		if err != nil {
			return err
		}
		input.Code = string(code)
		input.TestOutput = result.Output
	}
	return errors.New("任务未完成")
}
```

Im Loop gibt `model(input)` zunächst die Datei-Schreibanfrage zurück, `writeFile` führt die Anfrage aus und `runTests` überprüft anschließend den geschriebenen Code. Erst wenn die Testergebnisse vorliegen, entscheidet die Funktion basierend auf `Passed`, ob sie abgeschlossen oder korrigiert wird.

Wenn der Test erfolgreich ist, kehrt man zurück; wenn der Test fehlschlägt und es noch Reparaturversuche gibt, liest man den aktuellen File und fügt Code sowie Fehlermeldungen in `input` ein. Beim nächsten Aufruf des gleichen `model(input)`, erhält das Modell die Informationen, die aus der vorherigen Ausführung stammen.

Die Zählung beginnt mit `0`, was die erste Generierung darstellt. Daher wird das Modell maximal vier Mal aufgerufen, wenn `maxRepairs` auf `3` ist: einmal bei der ersten Generierung und bis zu drei Mal nachfolgend. Abbildung 2 zeigt den Ablauf, die Prüfungen und die Rückgabewege in diesem Loop.

![Der Builder berichtet von den Testergebnissen nach links über unvollendete Arbeiten und zurück nach rechts über Model-Reparaturen, und bereitet den Vorverkauf vor, wenn der Test erfolgreich ist](../assets/01-builder-loop.svg#de)
_Bild 2: Beide Tests – Kompilierung und Bestellung – sind erfolgreich; anschließend wird eine Voransicht bereitgestellt. Falls der Test fehlschlägt, entscheidet man nach der Anzahl der noch verbleibenden Fehlerkorrekturen, ob weitere Änderungen durchgeführt werden oder der Prozess beendet wird. Auf dem Bild ist der Vorgang während einer erfolgreichen Dateioperation dargestellt._

Der erste Test meldet „缺少 id“. Über `input.TestOutput` gelangt diese Fehlermeldung zurück zum Modell. Erst im zweiten Durchlauf wird der korrigierte Code geschrieben und der Test bestanden. Ist die Zahl der erlaubten Korrekturen null, endet das Programm nach dem ersten Fehlschlag. Einen zweiten Durchlauf gibt es dann nicht.

Das aktuelle Programm endet, sobald es in „Vorverkündungszustand“ ist, und die temporären Projekte werden gelöscht. Noch hat das APP nicht gestartet oder ein Vorverkündung erstellt worden. Bis hierhin können wir bereits sehen, wie die Datei-Einbringung, die Interface-Tests, die Fehlermeldungen sowie die nächste Bearbeitung miteinander verbunden werden.

In diesem Prozess erstellt das Modell die angepassten Inhalte basierend auf den Anforderungen, dem Code und den Fehlermeldungen. Die Tools sind für das Lesen und Schreiben von Dateien sowie die Ausführung von Befehlen verantwortlich. Der Builder überprüft die Anfragen, ruft die Tools herbei, speichert die Ergebnisse und entscheidet darüber, ob mit der weiteren Arbeit weitergegangen wird. Den Teil des Systems, der die Tools sowie den Ablauf der Ausführung um das Modell herum organisiert und die Aufgaben verwaltet, nennen wir **Agent Harness**.

## Welche Rolle LangGraph und Go dabei spielen

Der vorherige Prozess kann mit normalen Funktionen, Bedingungsanweisungen und Schleifen beschrieben werden. Mit zunehmender Entwicklungsarbeit müssen die Builder auch mehrere Tests durchführen, auf die Zustimmung des Kunden warten und nach dem Abbruch der Aufgabe weiterarbeiten. Wir müssen weiterhin überprüfen: Welche Informationen bleiben nach jedem Schritt übrig? Wie werden die nächsten Schritte aus den vorherigen Informationen abgeleitet? Und unter welchen Bedingungen wählt das Programm den nächsten Schritt aus?

LangGraph bietet eine Referenz für das Verständnis dieser Probleme. Es ist ein Framework und ein Laufzeitumfeld zur Organisation langsam laufender, state-orientierter Agenten. „State-orientiert“ bedeutet, dass das Programm aufzeichnet, wo die Aufgaben stehen und welche Ergebnisse er erzielt hat, damit die folgenden Schritte davon profitieren können. Zum Beispiel muss der Builder sich an die aktuelle Code-Version, die Probleme, die beim letzten Test festgestellt wurden, sowie die Anzahl der bereits genutzten Reparaturmöglichkeiten erinnern. [LangGraph Offizielle Übersicht](https://docs.langchain.com/oss/python/langgraph/overview)

In Abbildung 2 zeigen die Kreise die zu ausführenden Aufgaben an, die Pfeile die Übergänge zwischen Schritten an. Die Entscheidungsbedingungen bestimmen, welcher Weg als Nächstes verfolgt wird. LangGraph kann mit Diagrammen die Schritte des Kallingsmodells und die Schritte des normalen Programms organisieren und bietet Funktionen wie das Speichern von Ausführungsinformationen sowie das Warten auf menschliche Eingaben. In dieser Serie werden diese Designs genutzt, um die für die Implementierung erforderlichen Ausführungsmechanismen in Go-Programmierung zu realisieren. [LangGraph Offizielle Übersicht](https://docs.langchain.com/oss/python/langgraph/overview)

Die Go-Programmiersprache, auch bekannt als Golang, ist eine allgemeine statische Typsprache, die Garbage Collection und Konkurrenzprogrammierung unterstützt. Strukturen können Informationen über Aufgaben speichern, Interfaces beschreiben die Modellierung und Tools, während Funktionen für die Verarbeitung von Eingaben und die Rückgabe von Ergebnissen verantwortlich sind. Wenn eine Operation fehlschlägt, gibt eine Funktion in der Regel einen `error`-Wert zurück, der vom Code, der sie aufruft, behandelt wird. [Go-Spezifikationen](https://go.dev/ref/spec),[Go-Fehlermanagement-Kurs](https://go.dev/doc/tutorial/handle-errors)

Im vorherigen Beispiel wurden diese Sprachfähigkeiten verwendet: `TestResult` speichert die Testergebnisse, `writeFile` und `runTests` führen die konkreten Operationen durch, der `for`-Loop und die Bedingungsprüfung entscheiden darüber, ob die Behebung fortgesetzt oder beendet wird. Entlang des Ausführungsprotokolls kann man den Ort des Fehlers im Order-API finden, und durch `input.TestOutput` kann man sehen, wie der Fehler in die nächste Modell-Eingabe gelangt.

In dieser Serie dient LangGraph als Referenzrahmen für die Implementierung des Ausführungsmechanismus. Die Beispielprogramme des Builders werden in der Programmiersprache Go geschrieben. Nun sind die Datei-Erwählungen und Testanrufe miteinander verbunden. Wenn alle Entwicklungsschritte dieselben Regeln für Abhängigkeiten, Schleifen und Ergebnisübermittlung benötigen, werden diese Regeln zu einem Graph zusammengefasst. Der Graph Harness, der die Aufgaben mit dem Graph-Runtime orchestriert, wird in dieser Serie als **Graph Harness** bezeichnet.

## Wie der Cafébesitzer die Anwendung abnimmt

Mit der Erweiterung des Menüs, der Bestellungen und der Seiten für die Mitarbeiter wird auch eine Funktion hinzugefügt, mit der man einen Vorbild des Produkts sehen kann. Nachdem die vorgeschriebenen Tests erfolgreich sind, kann der Besitzer in diesem Vorbild ein American-Barbecue bestellen und anschließend überprüfen, ob auf der Seite der Mitarbeiter die Anforderungen für die Herstellung klar angezeigt werden. In der Entwicklungsphase werden zunächst simulierte Zahlungsergebnisse verwendet, damit der Besitzer den Bestell- und Herstellungsprozess durchführen kann.

Die automatischen Tests prüfen die vorab vereinbarten Handlungen. Der Ladenbesitzer muss außerdem überprüfen, ob die Anwendung den Anforderungen entspricht. Zum Beispiel: Die Bestelldaten sind zwar korrekt gespeichert, aber die Beschreibungen auf der Produktseite sind zu klein – dadurch kann der Mitarbeiter die Informationen leicht übersehen. Nachdem der Ladenbesitzer Vorschläge macht, muss der Builder diese Vorschläge an die Kodierungsschritte weitergeben, damit ein neuer Vorschau erstellt werden kann.

In Agent Harness wird die menschliche Entscheidungsfindung in den Prozess der Aufgabenausführung eingebunden, was üblicherweise als **Human-in-the-loop** bezeichnet wird – also die Beteiligung von Menschen an den Entscheidungen während der Ausführung. Harness überträgt die Ergebnisse, für deren Entscheidung eine Entscheidung erforderlich ist, an Menschen, die Eingaben wie Zustimmung, Änderungsvorschläge oder Abbruch erhalten und anschließend die nächsten Schritte entsprechend planen. Im Fall eines Kaffeebestellungsprozesses bestätigt der Besitzer den aktuellen Vorschlag, bevor der Builder den weiteren Veröffentlichungsprozess startet; wenn der Besitzer Änderungsvorschläge macht, fügt der Builder diese Vorschläge dem nächsten Modellinput hinzu, ändert den Code und generiert neuen Vorschlag. [LangGraph menschliche Beteiligung beschreibend](https://docs.langchain.com/oss/python/langgraph/overview#core-benefits)

Der Ladenbesitzer ist vielleicht auch damit beschäftigt, Aufträge entgegenzunehmen – erst in einigen Minuten kann er die Voransicht ansehen. In solchen Fällen darf der Builder nicht nur den Wert „Wartung bis zur Überprüfung“ in einer Variablen speichern; nach dem Beenden des Prozesses wird diese Variable wieder gelöscht. Es ist notwendig, dass die Identifikationsnummer des Auftrags, der Standort der Wartung sowie die Version des Projekts oder der Code-Snapshot der Voransicht dauerhaft gespeichert werden. Wenn der Ladenbesitzer seine Entscheidung abgibt, sucht der Builder nach der entsprechenden Aufzeichnung anhand der Identifikationsnummer und überprüft, ob die Entscheidung immer noch auf dieselbe Voransicht bezogen ist. Anschließend wird der Prozess weiterhin ausgeführt. Die genauen Formatien, die Zeitpunkte für das Speichern sowie die Handhabung bei wiederholten Abgaben werden im Rahmen der Dauerhaftigkeit und Wiederherstellung festgelegt.

## Mit einer einfachen Version beginnen

In diesem Abschnitt wurde zunächst ein kleines Experiment durchgeführt: Der vorbereitete Code wurde in ein temporäres Projekt eingefügt, die API-Interaktionen kompiliert und Tests ausgeführt. Die Fehlermeldungen wurden anschließend an das Simulationsmodell weitergegeben, damit dieses sie noch weiter bearbeiten konnte. Die Felder, die im Menü eingegeben werden, stimmen nicht mit denen überein, die von der API gelesen werden – wir mussten daher einen Reparaturzyklus durchführen.

Anschließend werden wir diesen Prozess in klare Ausführungsschritte zerlegen. Danach werden die notwendigen Funktionen für das Bestellen von Kaffee implementiert: Die Menüseite soll die Bestellfunktion nutzen und die Bestellungen speichern; der Mitarbeiter soll die bereits abgewickelten Bestellungen bearbeiten. In dieser Phase wird weiterhin ein Simulationsmodell verwendet, das Codes nach festgelegten Regeln zurückgibt. Doch die Datei-Überwachung sowie die Tests im APP funktionieren tatsächlich. Der Leser kann hier eine Americano-Tasse bestellen, die Bestellung abgeschlossen werden, und anschließend auf der Seite des Mitarbeiters verifizieren, ob sich der Status der Bestellung ändert.

Nachdem die Grundversion der APP vorab auf lokaler Ebene getestet wurde, kann das echte Modell eingebunden werden. Das Modell erstellt dann die notwendigen Änderungen basierend auf den Anforderungen, dem vorhandenen Code und den Testergebnissen. Die Ergebnisse des echten Modells können nicht immer den Erwartungen entsprechen. Der Build-Compiler muss weiterhin die Toolanfragen überprüfen und die Ausführungsergebnisse feststellen. Wenn die Tests erfolgreich sind, endet die aktuelle Änderung. Falls die Tests fehlschlagen und noch Möglichkeiten zur Korrektur bestehen, wird die Prozess fortgesetzt. Wenn die Anzahl der Versuche aufgebraucht ist oder das Tool die Anfrage ablehnt, wird ein Fehlerbericht erstellt. Anschließend muss der Build-Compiler eine Voransicht erstellen, um zu sehen, ob der Besitzer die Ergebnisse akzeptiert. Danach kann entschieden werden, ob weitere Änderungen vorgenommen oder das Produkt veröffentlicht wird.

Nach Abschluss der Grundversion könnten der Ladenbesitzer weitere Anforderungen haben. Zum Beispiel: Wenn der Kunde einen Americano bestellt, kann er eine extra Portion Kaffee hinzufügen – für jede Portion beträgt die Zusatzkosten 3 Yuan. Der Builder muss den bereits vorhandenen Code lesen, die Logik bezüglich der Produktauswahl und der Rechnungsberechnung ändern und anschließend Tests durchführen, um den angepasten Code zu überprüfen. Ein Americano, dessen ursprüngliche Preis 18 Yuan beträgt, sollte nach dem Hinzufügen einer Portion Kaffee 21 Yuan kosten. Auch auf der Seite des Ladenbesitzers muss die Zusatzbestellung angezeigt werden. Der Builder fügt Funktionen zu dem bereits vorhandenen Kaffee-App hinzu – anstatt jedes Mal von Grund auf eine neue App zu erstellen.

Während das Programm schrittweise funktioniert, kümmern wir uns um die anderen Probleme, die während der Entwicklung auftreten: Wie können mehrere Tests gleichzeitig ausgeführt werden? Wie kann die aktuelle Ausführung sowie die Voransicht gespeichert werden, während man auf die Genehmigung wartet? Wenn der Besitzer den Vorgang beendet, muss die aktive Ausführung sofort gestoppt werden. Jede Erweiterung bezieht sich auf ein bestimmtes Problem und wird durch funktionierende Testprogramme überprüft.

Für den Ladenbesitzer möchte er zunächst eine nutzbare Kaffeebestell-App haben. Anschließend kann er die Funktionen und Probleme entsprechend den Anforderungen des Ladens erweitern und korrigieren. Für uns geht es darum, den Code, der durch das Modell erstellt wurde, in das Projekt einzufügen. Danach können wir weitere Tools, Tests und Rückmeldungen der Menschen nutzen. Der Builder soll zunächst die Grundversion fertigstellen, bevor die neuen Anforderungen des Ladenbesitzers berücksichtigt werden.

Der nächste [„Diagrammierter Kontrollfluss von Agenten: Toolaufrufe, Bedingungszweige und Schleifen“](02-from-linear-agent-to-graph.md) erweitert die Beziehung zwischen Modellanfragen, Toolergebnissen und dem nächsten Aufruf und zeigt, wie diese Ausführungsbeziehungen in Diagrammen dargestellt werden.

[Erhältliche README: Datei-Einbringen, Testen und Fehlerbehebung](../code/first-builder/README.md#运行) listet die Ausführungsbefehle und Beispielergebnisse auf.
