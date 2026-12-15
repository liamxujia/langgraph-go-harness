---
id: "why-langgraph-and-go"
number: "01"
unit: "1"
unit_title: "Come un Agent Harness esegue un compito"
title: "Da LangGraph a Go: come un Agent Harness esegue un compito"
author: "Liam Xu"
language: "it"
status: "draft"
review_status: "translation-draft"
translated_from: "zh-CN"
code_status: "verified-local-example"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# Da LangGraph a Go: come un Agent Harness esegue un compito

Costruire un Agent Harness affidabile in Go · Articolo 01 · [Indice dell’unità](README.md) · [Originale in cinese](../zh/01-why-langgraph-and-go.md)

Apri l’app sul telefono, aggiungi un caffè americano al carrello e paga. Quando si illumina il tuo numero, vai al bancone, ritira il caffè e goditi il primo sorso. Per il cliente bastano pochi gesti. L’app deve prima mostrare il menu del locale e le opzioni disponibili, poi calcolare l’importo in base alle scelte del cliente. Quando riceve conferma del pagamento, inserisce l’ordine nella coda di preparazione del locale. Appena il barista ha finito, aggiorna lo stato per indicare che il caffè è pronto per il ritiro.

Immaginiamo che il titolare di un bar voglia usare l’IA per sviluppare un’app con cui i clienti possano ordinare il caffè e il personale possa gestire gli ordini. Da dove potrebbe cominciare? Per prima cosa può mettere per iscritto i requisiti.

> I clienti possono consultare il menu, scegliere un caffè e ordinarlo. Il personale vede gli ordini pagati, prepara i caffè richiesti e segnala quando sono pronti per il ritiro.

Ricevuti i requisiti, il modello di IA può generare il codice delle schermate e delle API. Occorre ancora scriverlo nei file del progetto, compilare e avviare l’applicazione, quindi verificare che un cliente riesca a completare un ordine. Se emerge un problema, bisogna passare il messaggio di errore al modello perché corregga il codice.

Per sviluppare l’applicazione con l’IA serve quindi un programma che colleghi queste operazioni. Deve sapere che cosa ha generato il modello, se i file sono stati scritti e quali problemi hanno rilevato i test. In base ai risultati decide come proseguire. Vedremo come si susseguono le chiamate al modello, le modifiche ai file e i test, e come il risultato di un passo arriva al successivo.

In questa serie scriveremo in Go un programma che sfrutta l’IA per creare l’app di ordinazione a partire dalle esigenze del titolare. Quando servirà aggiungere una funzione o correggere un difetto, il programma riprenderà il progetto esistente. Ci baseremo sul modo in cui LangGraph organizza i passi e ne trasmette i risultati e scriveremo il codice Go man mano che incontreremo i problemi.

## Scrivere nei file del progetto il codice generato dal modello

Prima di tutto, bisogna considerare il processo di sviluppo iniziale. Il proprietario del negozio scrive: “I clienti possono ordinare una tazza di caffè”. Per trasformare questa frase in una funzione utile, è necessario aggiungere dettagli riguardanti le azioni specifiche che i clienti svolgono durante l’ordine.

Dopo che il cliente apre il menù, vede prima il nome e il prezzo del caffè. Dopo aver scelto il caffè desiderato, si passa alla pagina relativa ai prodotti per scegliere le specifiche richieste. Quando si effettua l’ordine, il sistema di gestione ordini salva le scelte fatte e le specifiche del prodotto. Una volta completata la pagamento, il commesso può visualizzare l’ordine sulla pagina di produzione e preparare il caffè secondo le indicazioni dell’ordine.

Supponiamo che il modello abbia già generato il codice per la pagina del menù in base alle esigenze. Per inserire questa pagina nel progetto, è necessario determinare dove memorizzare i file e poi inserire il codice. Il programma incaricato dello sviluppo può fornire uno strumento per la scrittura dei file: riceve il percorso e il contenuto del file, esegue la scrittura, e poi restituisce il risultato di successo; se l’esecuzione fallisce, indica il motivo del fallimento.

Inserisci le informazioni necessarie per la scrittura unica nella struttura `WriteRequest`. `Path` indica il percorso del file all'interno del progetto, mentre `Content` contiene il codice che si vuole scrivere. Il `menuRequest` seguente restituisce una richiesta preparata in anticipo, che equivale a fissare prima l'output della modella:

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

Questa pagina mostra solo un caffè americano. Quando si clicca sul pulsante, il form invia `product_id=americano` a `/orders`. I codici di pagina e i percorsi dei file sono già pronti, ma chiamando `menuRequest` si ottiene solo un dato, che non viene salvato nel file.

Il modello può presentare una richiesta di scrittura di file nell'output, indicando la destinazione e il contenuto del file. Dopo aver ricevuta la richiesta, il programma verifica prima se la destinazione appartiene al progetto corrente e se è permesso scrivere, quindi chiama lo strumento per i file. Una volta completata la salvataggio del file, il programma trasmette il risultato al modello, che può poi, in base al lavoro completato, continuare a generare interfacce di ordine o richiedere di visualizzare i file di altri progetti. [LangGraph Workflow e Documenti dell'Agente](https://docs.langchain.com/oss/python/langgraph/workflows-agents)

Il metodo `writeFile` responsabile della scrittura può essere implementato come segue. In questo esempio è permesso solo aggiornare la pagina del menu `menu.html` e l’interfaccia degli ordini `order.go`:

```go
func writeFile(project *os.Root, request WriteRequest) error {
	if request.Path != "menu.html" && request.Path != "order.go" {
		return fmt.Errorf("不允许修改文件：%s", request.Path)
	}
	return project.WriteFile(request.Path, []byte(request.Content), 0o644)
}
```

Qui, `project` è il percorso del progetto aperto con `os.OpenRoot`, e le operazioni file si svolgono entro questo percorso. La funzione prima verifica il nome del file che può essere scritto, poi passa il contenuto a `WriteFile`. Il ritorno di `nil` indica che la scrittura è avvenuta con successo; quando si restituisce un errore, il programma che chiama la funzione può sapere che questa scrittura non è completata. `Root.WriteFile` utilizzato in questo esempio è disponibile a partire da Go 1.25, e per eseguire il programma di supporto è necessario Go 1.25 o una versione più recente. [Documentazione sulle operazioni file di Go](https://pkg.go.dev/os#Root.WriteFile)

Se il modello ha bisogno di visualizzare il codice esistente, il programma può fornire strumenti per la lettura dei file. Questi strumenti permettono di leggere il contenuto dei file in base ai percorsi corretti, in modo che il modello possa continuare a modificare il codice presente nel progetto. La lettura e la scrittura dei file hanno input, operazioni e risultati definiti; il programma incaricato dello sviluppo collega le richieste del modello con i relativi strumenti utilizzati.

Questo programma incaricato di generare e mantenere il codice dei progetti è il “builder” dell’applicazione AI che verrà creata in questa serie; in seguito, sarà chiamato semplicemente “builder”. L’APP per la ordinazione caffè gestisce gli ordini dei clienti, mentre il builder si occupa dello sviluppo di tale APP. Nella Figura 1, tre canali vengono utilizzati per scrivere i dati; in ordine verticale, si può vedere cosa viene trasmesso tra il builder, il modello e gli strumenti per la gestione dei file.

![Il costruttore fornisce le richieste al modello, il modello restituisce il codice menu e invia la richiesta; il costruttore, dopo aver verificato, chiama lo strumento di file e poi passa i risultati scritti al modello](../assets/01-write-sequence.svg#it)
_Figura 1: Il modello invia una richiesta di scrittura dei file, il costruttore verifica e utilizza gli strumenti necessari, per poi restituire i risultati al modello. Le freccie tratteggiate indicano che il modello o gli strumenti restituiscono i risultati._

I quadrati all’estremità dei tre canali indicano i partecipanti; i quadrati di colore chiaro nei canali del costruttore rappresentano un singolo operazione specifica, ovvero l’ispezione del percorso target e la scrittura dei parametri.

## Correggere il codice in base ai risultati dei test

Ora, il builder è in grado di scrivere il codice generato dal modello nel progetto. Tuttavia, il successo della scrittura dei file non significa che il cliente possa effettuare l’ordine. Successivamente, aggiungeremo una fase di test per il builder, per verificare se le interfacce di ordine generati siano in grado di accettare le richieste inviate dalle pagine di visualizzazione dei prodotti.

Nella pagina del menu anteriore, il numero del caffè viene inviato con `product_id`. Supponendo che l’interfaccia di ordine generata dal modello riceva il numero tramite `id`, il codice nel `submitOrder` che si occupa di leggere la richiesta è il seguente:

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

Questa funzione fa prima un piccolo passo nell'interfaccia di ordine: ottiene il numero del caffè e poi lo restituisce all'utente che la chiede. Poiché nel form è inviato `product_id`, `r.FormValue("id")` restituisce nulla, e l'interfaccia restituisce HTTP 400 con il testo "缺少 id" (mancanza id).

Usando `httptest` per inviare a `submitOrder` `product_id=americano`, è possibile verificare la risposta HTTP dell'interfaccia senza avviare il server o aprire il browser. Lo stato desiderato è 200 e il corpo è `americano`; tuttavia il codice attuale restituisce 400 e "缺少 id" perché legge un altro campo del form. [Documento di test HTTP di Go](https://pkg.go.dev/net/http/httptest)

Successivamente, il builder si attiva da solo per eseguire i test e raccoglie i risultati. `TestResult` contiene due campi per indicare il risultato del test: `Passed` indica se è stato superato, mentre `Output` memorizza l'output della comando. `runTests` esegue il comando fissa `go test` nel directory del progetto, compila le interfacce e i file di test, e poi avvia i test:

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

Ci sono due tipi di errori che devono essere gestiti separatamente. Quando l'compilazione dell'interfaccia ordine fallisce o i test rilevano incongruenze nei campi, il comando termina con un valore non nullo e il costruttore riceve `Passed: false` insieme alla output specifica, che può essere utilizzata per modificare ulteriormente il codice. Se nemmeno il comando `go` riesce a partire, la funzione restituisce `error`, facendo sì che il costruttore termini l'esecuzione e riporti il motivo. [Documentazione sull'esecuzione dei comandi Go](https://pkg.go.dev/os/exec#Command)

## Passare il risultato del test fallito alla chiamata successiva al modello

Dopo ottenere l’output di test, è necessario inviarlo alla prossima chiamata del modello. Altrimenti, anche se il modello genera nuovamente il codice, non saprà perché l'ultima volta ha fallito. Di seguito, con `ModelInput` vengono salvate le richieste, il codice attuale e l'output di test:

```go
type ModelInput struct {
	Requirement string
	Code        string
	TestOutput  string
}
```

Per capire prima come vengono trasmessi i risultati, abbiamo eseguito questo esperimento utilizzando `fakeModel`. Per la prima volta, è tornato il codice dell’ordine preparato in anticipo; dopo aver ricevuto l’output di test che conteneva “缺少 id”, i campi letti sono stati modificati in `product_id`. [`initialOrder`](../code/first-builder/testdata/order.go.txt) conserva proprio quel codice dell’ordine, con la descrizione completa del pacchetto e l’importazione:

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

Questa funzione restituisce il codice secondo regole predefinite, senza utilizzare modelli reali. Le operazioni di scrittura dei file e i comandi di test vengono effettivamente eseguiti; quindi possiamo eseguirla più volte, per verificare se i messaggi di errore emersi nell’ultimo test vengano presi in considerazione nel prossimo test.

Ora collegiamo la generazione del codice, la scrittura nei file e l'esecuzione dei test. `build` riceve l'input del modello, il percorso del progetto, il numero massimo di riparazioni e produce l'output. Qui, `fakeModel` restituisce il codice iniziale e ripara i campi errori secondo i test, quindi si utilizza lo stesso nome della funzione del modello; `maxRepairs` indica il numero massimo di riparazioni consentite dopo la prima generazione.

La funzione completa separa i due tipi di fallimento: quando si scrive il file o la comando di test non può essere eseguita, viene restituito `error`; quando la comando di test può essere eseguita ma l'asserto non viene verificato, l’output viene passato alla chiamata successiva del modello.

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

Nel ciclo, `model(input)` restituisce prima la richiesta di scrittura del file, `writeFile` esegue la richiesta e `runTests` verifica il codice scritto. Solo dopo ottenere i risultati dei test, la funzione decide se completare o correggere in base a `Passed`.

Se il test è riuscito, torna; se fallisce e ci sono ancora riparamenti, legge il file corrente e mette il codice e l’output di fallimento in `input`. Quando viene chiamato `model(input)` per la prossima iterazione, le informazioni ricevute dal modello includono il risultato dell'esecuzione precedente.

Il conto inizia da `0`, che indica la prima generazione. Pertanto, quando `maxRepairs` è `3`, il modello viene chiamato al massimo quattro volte: una volta per la prima generazione e poi al massimo tre volte per le riparazioni. La Figura 2 mostra l'ordine, i controlli e i percorsi di ritorno all'interno di questo ciclo.

![Il costruttore segnala a sinistra i risultati di test non completati e a destra il riparaggio del modello; quando il test è riuscito, si prepara per il preview verso il basso](../assets/01-builder-loop.svg#it)
_Figura 2: Dopo che sia superato il test di compilazione e di ordinazione, si procede con la visualizzazione preliminare. In caso di fallimento, si decide se continuare le modifiche o interrompere l’operazione, in base al numero di correzioni rimaste da effettuare. Nella figura è mostrato il processo di esecuzione quando le operazioni sui file vanno a buon fine._

Il primo test segnala «缺少 id». Il campo `input.TestOutput` riporta l’errore al modello. Solo al secondo giro viene scritto il codice corretto e il test passa. Se il limite di correzioni è zero, il programma si ferma al primo errore senza avviare un secondo giro.

Il programma attuale termina quando si arriva a “prima visione disponibile”, e i file temporanei vengono eliminati; non è ancora stato avviato l’APP né generata una visualizzazione. A questo punto, possiamo vedere concretamente come avvengono la scrittura dei file, i test delle interfacce, i messaggi di errore e le modifiche successive.

In questo processo, il modello genera i cambiamenti necessari in base alle esigenze, al codice e ai errori di comunicazione. Gli strumenti si occupano della lettura e scrittura dei file, dell’esecuzione dei comandi; il costruttore, invece, verifica le richieste, chiama gli strumenti, salva i risultati e decide se proseguire o meno. Questa parte del sistema che comprende gli strumenti e i processi di esecuzione organizzati attorno al modello viene definita **Agent Harness**.

## Il ruolo di LangGraph e Go

Il processo precedente può essere descritto utilizzando funzioni normali, istruzioni condizionali e cicli. Con l’aumento delle richieste di sviluppo, il costruttore deve anche organizzare diversi test, aspettare che il proprietario approvi il prodotto, e continuare a lavorare anche dopo interruzioni nel processo di sviluppo. Dobbiamo considerare ulteriormente: quali informazioni vengono lasciate dopo ogni passo, come si ottengono le informazioni per i passi successivi, e su quali condizioni il programma sceglie il prossimo passo.

LangGraph fornisce una rassegna per comprendere questi problemi. È un framework e un runtime per l'organizzazione di agenti a stato attivo che operano per lunghi periodi. "A stato attivo" significa che il programma registra dove si sono spostati i compiti e quali risultati sono stati ottenuti, per essere utilizzati nelle fasi successive. Ad esempio, il costruttore deve memorizzare la versione corrente del codice, i problemi riscontrati nell'ultimo test e il numero di volte in cui sono state usate le opzioni di correzione. [Panoramica ufficiale di LangGraph](https://docs.langchain.com/oss/python/langgraph/overview)

Nella Figura 2, i quadratini indicano il lavoro da eseguire, le freccie indicano il passaggio tra fasi, e le condizioni di decisione determinano quale percorso seguire. LangGraph può organizzare graficamente le fasi dell'invio del modello e le fasi dell'esecuzione del programma standard, e offre funzionalità come la salvataggio delle informazioni di esecuzione e l'attesa di input umano. In questa serie utilizzeremo questi design per implementare il meccanismo di esecuzione necessario in linguaggio Go. [Panoramica ufficiale di LangGraph](https://docs.langchain.com/oss/python/langgraph/overview)

Il linguaggio Go, spesso chiamato Golang, è un linguaggio di programmazione di tipo statico generico che supporta il riciclo dei rifiuti e il programma concorrente. Le strutture possono memorizzare informazioni sulle task, le interfacce descrivono modelli di chiamata e strumenti, mentre le funzioni si occupano di elaborare input e restituire risultati. Quando l'operazione fallisce, la funzione di solito restituisce un valore `error`, che viene gestito dal codice che la chiama. [Go Language Specification](https://go.dev/ref/spec),[Corso di gestione degli errori in Go](https://go.dev/doc/tutorial/handle-errors)

Nell'esempio precedente sono state utilizzate queste abilità linguistiche: `TestResult` conserva i risultati dei test, `writeFile` e `runTests` svolgono le operazioni concrete, il ciclo `for` e i controlli condizionali decidono se continuare le correzioni o terminare. Seguendo il registro di esecuzione, si può trovare la posizione in cui si verifica un errore nell’interfaccia ordine, e seguendo `input.TestOutput` si può vedere come l’errore entra nell’input successivo del modello.

In questa serie, LangGraph funge da framework di riferimento per l’implementazione dei meccanismi di esecuzione. I programmi di esempio utilizzati dal costruttore sono scritti in linguaggio Go. Ora, la scrittura dei file e le chiamate di test sono collegate tra loro; quando alcuni passaggi di sviluppo richiedono gli stessi regolamenti di branch, cicli e trasmissione dei risultati, questi regolamenti vengono organizzati in modo grafico. Il tool Harness, che permette l’organizzazione delle task tramite diagrammi, viene chiamato **Graph Harness** in questa serie.

## Consegnare l’applicazione al titolare del bar per la verifica finale

Man mano che il menù, gli ordini e la pagina relativa ai commessi vengono completati, aggiungeremo anche una funzione per visualizzare una anteprima del prodotto da creare. Dopo che i test richiesti saranno completati, il proprietario del negozio potrà scegliere un prodotto americano nella anteprima, inviare l’ordine e verificare se la pagina relativa ai commessi mostra chiaramente le istruzioni per la preparazione del prodotto. Durante la fase di sviluppo, utilizzeremo risultati di pagamenti simulati, in modo che il proprietario del negozio possa completare il processo di ordinazione e preparazione del prodotto.

I test automatici verificano comportamenti predefiniti; il proprietario del negozio deve poi decidere se l’applicazione soddisfa i propri requisiti di utilizzo. Ad esempio, i dati degli ordini sono correttamente salvati, ma le informazioni relative alle specifiche presenti sulla pagina di visualizzazione sono troppo piccole, così il commesso può trascurare di leggerle quando è impegnato. Quando il proprietario del negozio fornisce delle modifiche, il programma di sviluppo deve restituire queste modifiche alle fasi di codifica, per poi generare una nuova versione della pagina.

In Agent Harness, l'inclusione della valutazione umana nel processo di esecuzione del lavoro è solitamente chiamata **Human-in-the-loop**, ovvero la partecipazione dell'essere umano alle decisioni in corso. Harness affida i risultati che richiedono valutazione all'uomo, ricevendo input come approvazioni, suggerimenti di modifica o annullamenti, e poi organizza le fasi successive in base a essi. Nel caso di un ordine di caffè, il proprietario del negozio approva la preview attuale prima che il costruttore proceda con la pubblicazione successiva; se il proprietario fornisce un suggerimento di modifica, il costruttore aggiunge tale suggerimento all'input del modello successivo, modifica il codice e genera nuovamente la preview. [LangGraph Descrizione dell'intervento umano](https://docs.langchain.com/oss/python/langgraph/overview#core-benefits)

Il proprietario del negozio potrebbe anche essere impegnato a ricevere ordini; il visualizzatore non potrà mostrare i dati finché non verrà completata l’operazione. In questo caso, il costruttore non può semplicemente memorizzare “in attesa di approvazione” in una variabile del processo: dopo la chiusura del processo, quella variabile viene persa. È necessario memorizzare almeno l’identificatore del task, la posizione in cui avviene l’attesa di approvazione, e anche la versione del progetto o il screenshot del codice relativo a quel visualizzatore. Quando il proprietario del negozio effettua la decisione, il costruttore trova il record corrispondente in base all’identificatore del task, verifica che la decisione riguardi ancora quella stessa versione di visualizzazione, e poi continua l’operazione dall’attuale posizione di attesa. I dettagli relativi al formato di memorizzazione, al momento di scrittura e al ripetuto invio delle informazioni saranno definiti durante la implementazione della funzionalità di persistenza e recupero.

## Partire da una versione di base

In questa sezione è stato effettuato un piccolo esperimento: il codice preparato in anticipo è stato inserito nel progetto temporaneo, l’interfaccia di ordinazione è stata compilata e i test sono stati eseguiti. I risultati negativi vengono poi trasmessi al modello di simulazione per ulteriori modifiche. I campi inseriti nel menu non corrispondono ai campi letti dall’interfaccia, quindi abbiamo dovuto effettuare un ciclo di correzioni.

Successivamente, organizzeremo i passaggi del processo in modo chiaro e definito, per poi completare i processi di ordinazione del caffè. Il pagina menù invierà gli ordini tramite l’interfaccia di ordinazione e salverà tali ordini; il personale del negozio gestirà invece gli ordini già pagati. In questa fase, si continuerà a utilizzare il modello simulato che restituisce codici secondo regole fisse, ma la scrittura dei file, i test e l’APP funzioneranno effettivamente. Il lettore potrà ordinare un caffè americano sullo smartphone, effettuare il pagamento simulato, poi segnare che l’ordinazione è stata completata sulla pagina del personale del negozio, e verificare se lo stato dell’ordine cambia.

Dopo che l’APP di base viene utilizzata localmente, si può passare a utilizzare modelli reali. I modelli reali permettono di generare modifiche in base alle esigenze, al codice esistente e ai risultati dei test. I risultati dei modelli reali potrebbero non corrispondere alle aspettative; il costruttore deve quindi verificare nuovamente le richieste dei tool e ottenere i risultati dell’esecuzione. Se i test sono riusciti, la fase di modifica termina; se invece falliscono e c’è ancora la possibilità di correggere gli errori, si continua con la procedura. Quando si esauriscono le possibilità di modifica o il tool rifiuta la richiesta, si segnala il fallimento. Successivamente, il costruttore genera una preview per l’approvazione del proprietario, e in base a quella decisione si continua con le modifiche o si pubblica l’APP.

Dopo la completazione della versione base, il proprietario del negozio potrebbe presentare nuove richieste. Ad esempio, quando un cliente ordina un caffè americano, può chiedere di aggiungere una tazza di bevanda concentrata; il costo per ogni tazza è di 3 yuan. Il “builder” deve quindi leggere il codice dei prodotti esistenti, modificare la logica di calcolo dei prezzi e eseguire dei test per verificare che il codice modificato funzioni correttamente. Un caffè americano che costa inizialmente 18 yuan, con l’aggiunta di una tazza di bevanda concentrata, dovrebbe essere pagato a 21 yuan. La pagina di ordinazione del negozio deve inoltre mostrare questa richiesta di aggiunta. Il “builder” aggiunge funzionalità al già esistente app per ordinare caffè, senza dover creare tutto da zero ogni volta.

Man mano che il programma viene completato, possiamo affrontare le altre situazioni che si presentano durante lo sviluppo: come eseguire più test contemporaneamente, come salvare la posizione di esecuzione e la versione di preview in attesa di approvazione, e come interrompere le operazioni in corso dopo che il proprietario del negozio ha annullato l’operazione. Ogni estensione riguarda una specifica problematica, e i risultati vengono verificati tramite il programma stesso.

Per il proprietario del negozio, lui desidera prima ottenere un’app per ordinare caffè, in modo che possa aggiungere opzioni e risolvere problemi in base alle esigenze del negozio. Per noi, invece, partiamo dall’inserire il codice generato dal modello nel progetto; successivamente, utilizzando gli strumenti e i feedback forniti da persone e utenti, possiamo far completare il “builder” la versione base, per poi gestire le nuove esigenze richieste dal proprietario del negozio.

La prossima [《Representazione grafica del flusso di controllo dell'agente: chiamate ai tool, branch condizionali e cicli》](02-from-linear-agent-to-graph.md) approfondirà ulteriormente la relazione tra richieste di modello, risultati dei tool e la prossima chiamata, e spiegherà come queste relazioni di esecuzione vengono rappresentate graficamente.

[README associato: Scrittura dei file, test e riparazioni](../code/first-builder/README.md#运行) elenca i comandi di esecuzione e i risultati degli esempi.
