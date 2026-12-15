---
id: "why-langgraph-and-go"
number: "01"
unit: "1"
unit_title: "先看到 Agent 与 Harness 的全貌"
title: "从 LangGraph 到 Go 语言：理解 Agent Harness 的执行机制"
author: "Liam Xu"
language: "zh-CN"
status: "draft"
review_status: "editorial-draft"
code_status: "verified-local-example"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# 从 LangGraph 到 Go 语言：理解 Agent Harness 的执行机制

系列：用 Go 语言构建可靠的 Agent Harness · 第 01 篇 · [本单元目录](README.md)

在手机上点击打开 APP，把一杯美式加入购物车，然后付款。等到取餐号亮起的时候走去吧台取餐，最后享用一杯醒神的咖啡。对于顾客来说，一次咖啡的点单只需要简单的几个步骤。但是对于咖啡点单 APP 来说，完成一次点单，需要先向顾客展示门店的菜单和可选规格，再根据顾客的选择计算订单金额。收到付款成功的结果以后，APP 还要把订单加入门店的制作队列，并在店员完成制作后更新取餐状态。

假设现在有一家咖啡店，店主希望用 AI 开发一个给顾客下单、供店员处理订单的咖啡点单 APP。那他会怎么做呢？可以先把开发要求写下来：

> 顾客能够查看菜单，选择咖啡并下单。店员能够看到已经付款的订单，按照订单制作咖啡，再把做好的订单标记为可以取餐。

负责生成代码的 AI 模型收到需求后，可以生成页面和接口代码。但是，生成代码只是开发过程中的一个步骤，接下来还要把代码写入项目文件，编译并运行应用，再测试顾客是否能够完成下单。如果发现问题，还需要把错误信息交给模型，继续修改。

所以，要让 AI 完成一次应用开发，还需要一个程序把这些工作接起来。这个程序要知道模型生成了什么、文件是否写入成功、测试发现了什么问题，再根据执行结果安排下一步。模型调用、文件修改和测试怎样衔接，前一步的结果怎样交给后一步，就是我们接下来要讨论的执行机制。

本系列会用 Go 语言构建一个 AI 应用构建器，让它从店主的需求出发，生成咖啡点单 APP，并在店主增加功能或发现问题时继续维护已有项目。我们会借鉴 LangGraph 编排任务步骤、传递执行结果的设计思想，随着开发过程中遇到的问题，逐步写出相应的 Go 语言程序。

## 把模型生成的代码写进项目

先考虑下最初的开发过程。店主写下“顾客可以点一杯咖啡”。要把这句话变成能够使用的功能，还需要沿着顾客的点单过程，把具体行为补充出来。

顾客打开菜单后，先看到咖啡的名称和价格。选好咖啡，再进入商品页面选择规格。提交订单时，订单接口要把所选商品和规格保存下来；等到付款成功，店员就能在制作页面看到这笔订单，并按订单中的要求制作咖啡。

假设模型已经根据需求生成了菜单页面的代码。要把这个页面放进项目，还需要确定文件保存在哪里，再把代码写进去。负责开发任务的程序可以提供一个文件写入工具：接收文件路径和内容，执行写入，再返回成功结果，如果执行失败则返回失败原因。

先把一次写入所需的信息放进 `WriteRequest` 结构体。`Path` 表示项目内的文件路径，`Content` 保存准备写入的代码。下面的 `menuRequest` 返回一份预先准备好的请求，相当于先把模型的一次输出固定下来：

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

这个页面先只放一杯美式。点击按钮时，表单会向 `/orders` 提交 `product_id=americano`。页面代码和文件路径都已经有了，但是调用 `menuRequest` 只会取得一份数据，还没有写入文件。

模型可以在输出中提出文件写入请求，说明目标路径和文件内容。程序收到请求以后，先检查路径是否属于当前项目、是否允许写入，再调用文件工具。文件保存成功后，程序把结果交给模型，模型就可以根据已经完成的工作，继续生成订单接口，或者请求查看其他项目文件。[LangGraph 工作流与 Agent 文档](https://docs.langchain.com/oss/python/langgraph/workflows-agents)

负责写入的 `writeFile` 可以先写成下面这样。本例暂时只允许更新菜单页面 `menu.html` 和订单接口 `order.go`：

```go
func writeFile(project *os.Root, request WriteRequest) error {
	if request.Path != "menu.html" && request.Path != "order.go" {
		return fmt.Errorf("不允许修改文件：%s", request.Path)
	}
	return project.WriteFile(request.Path, []byte(request.Content), 0o644)
}
```

这里的 `project` 是通过 `os.OpenRoot` 打开的项目目录，文件操作以这个目录为边界。函数先检查允许写入的文件名，再把内容交给 `WriteFile`。返回 `nil` 表示写入成功；返回错误时，调用它的程序就能知道这次写入没有完成。本例使用的 `Root.WriteFile` 从 Go 1.25 起提供，运行配套程序需要 Go 1.25 或更新版本。[Go 文件操作文档](https://pkg.go.dev/os#Root.WriteFile)

如果模型需要查看已有代码，程序还可以提供文件读取工具。读取工具根据路径返回文件内容，模型才能根据项目里实际存在的代码继续修改。文件读取和写入都有明确的输入、操作和结果，负责开发任务的程序把模型请求与对应的工具调用衔接起来。

这个负责生成和维护项目代码的程序，就是本系列要构建的 AI 应用构建器，后面简称“构建器”。咖啡点单 APP 处理顾客的订单，构建器则负责开发这个 APP。图 1 用三条泳道展开一次文件写入，按从上到下的顺序看构建器、模型和文件工具之间传递了什么。

![构建器向模型提供需求，模型返回菜单代码和写入请求；构建器检查后调用文件工具，再把写入结果交给模型](../assets/01-write-sequence.svg#zh)
_图 1：模型提出文件写入请求，构建器检查并调用工具，再把结果交回模型。虚线箭头表示模型或工具返回结果。_

三条泳道顶端的方框标出参与者；构建器泳道中的浅色方框表示一次具体操作，即检查目标路径和写入参数。

## 用测试结果继续修改代码

现在，构建器已经能够把模型生成的代码写入项目。不过，文件写入成功，还不能说明顾客能够完成下单。接下来，我们给构建器增加一个运行测试的步骤，看看生成的订单接口是否能够接收商品页面提交的请求。

前面的菜单页面使用 `product_id` 提交咖啡编号。假设模型生成的订单接口却通过 `id` 接收编号，`submitOrder` 中负责读取请求的代码如下：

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

这个函数先只完成订单接口中的一小步：取得咖啡编号，再把编号返回给调用方。由于表单提交的是 `product_id`，`r.FormValue("id")` 取得的内容为空，接口就会返回 HTTP 400，响应正文是“缺少 id”。

用 `httptest` 向 `submitOrder` 提交 `product_id=americano`，无需启动服务器或打开浏览器，就能检查接口的 HTTP 响应。期望的状态是 200、正文是 `americano`；当前代码却返回 400 和“缺少 id”，因为它读取了另一个表单字段。[Go HTTP 测试文档](https://pkg.go.dev/net/http/httptest)

接下来，让构建器自己启动测试并收集结果。`TestResult` 先用两个字段表示测试结果：`Passed` 记录是否通过，`Output` 保存命令输出。`runTests` 在项目目录里运行固定的 `go test` 命令，编译订单接口和测试文件，然后执行测试：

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

这里有两种需要分别处理的失败。订单接口编译失败，或者测试发现字段不一致时，命令会以非零状态退出，构建器得到 `Passed: false` 和具体输出，可以据此继续修改代码。如果连 `go` 命令都无法启动，函数则返回 `error`，让构建器结束本次执行并报告原因。[Go 命令执行文档](https://pkg.go.dev/os/exec#Command)

## 让失败结果进入下一轮模型调用

取得测试输出以后，还需要把输出交给下一次模型调用。否则，模型即使再生成一次代码，也不知道前一次为什么失败。下面用 `ModelInput` 保存需求、当前代码和测试输出：

```go
type ModelInput struct {
	Requirement string
	Code        string
	TestOutput  string
}
```

为了先看清结果怎样传递，我们用 `fakeModel` 完成这次实验。它第一次返回预先准备好的订单代码；收到包含“缺少 id”的测试输出后，就把读取字段改成 `product_id`。[`initialOrder`](../code/first-builder/testdata/order.go.txt) 保存的正是前面那份订单代码，包含完整的包声明和导入：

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

这段函数按预先写好的规则返回代码，没有调用真实模型。文件写入和测试命令则会实际执行，所以我们可以反复运行，检查上一次测试的失败输出有没有进入下一次输入。

现在，把生成代码、写入文件和运行测试连接起来。`build` 接收模型输入、项目目录、修复次数上限和记录输出。这里的 `fakeModel` 既返回首次代码，也根据测试错误修复字段，因此使用了同一个模型函数名；`maxRepairs` 表示首次生成后最多允许修复几次。

完整的函数把两类失败分开处理：文件写入或测试命令无法执行时返回 `error`；测试命令能够运行但断言未通过时，把输出交给下一轮模型调用。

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

循环中，`model(input)` 先返回文件写入请求，`writeFile` 执行请求，`runTests` 再检查写入后的代码。只有拿到测试结果，函数才根据 `Passed` 决定完成还是修复。

测试通过就返回；测试失败且还有修复次数，就读取当前文件，把代码和失败输出放进 `input`。下一轮调用同一个 `model(input)` 时，模型收到的信息已经包含前一次执行的结果。

计数从 `0` 开始，表示首次生成。因此，`maxRepairs` 为 `3` 时，最多调用模型四次：首次生成一次，随后最多修复三次。图 2 把这段循环里的顺序、判断和返回路径画了出来。

![构建器从测试结果向左报告未完成、向右返回模型修复，测试通过时向下准备预览](../assets/01-builder-loop.svg#zh)
_图 2：编译和下单测试均通过后准备预览，失败时根据剩余修复次数决定继续修改或结束。图中先展开文件操作成功时的执行过程。_

第一轮测试报告“缺少 id”；`input.TestOutput` 把这条错误带回模型，第二轮写入和测试才通过。如果修复次数设为零，程序在首次失败后停止，不会进入第二轮。

当前程序运行到“可以准备预览”就结束，并清理临时项目，还没有启动 APP 或生成预览。到这里，我们已经能实际看到文件写入、接口测试、失败信息回传和下一轮修改怎样接起来。

在这个过程中，模型根据需求、代码和错误信息生成修改内容，工具负责读写文件、执行命令，构建器负责检查请求、调用工具、保存结果和决定是否继续。我们把围绕模型组织工具与执行过程、管理任务推进的这部分系统称为 **Agent Harness**。

## LangGraph 和 Go 语言在这里做什么

前面的过程可以用普通函数、条件语句和循环写出来。随着开发任务增加，构建器还会需要安排多项测试、等待店主验收，以及在任务中断以后继续工作。我们需要进一步考虑：每一步完成后留下什么信息，后面的步骤怎样取得信息，以及程序根据什么条件选择下一步。

LangGraph 为理解这些问题提供了一个参考。它是一个用于编排长时间运行、有状态 Agent 的框架与运行时。“有状态”意味着程序会记录任务进行到哪里、已经取得什么结果，供后面的步骤使用。例如，构建器需要记住当前的代码版本、上一次测试发现的问题，以及已经用掉多少次修复机会。[LangGraph 官方概览](https://docs.langchain.com/oss/python/langgraph/overview)

在图 2 中，方框表示要执行的工作，箭头表示步骤之间的转移，判断条件决定接下来沿着哪一条路径继续。LangGraph 可以用图来编排调用模型的步骤和普通程序执行的步骤，并提供保存执行信息、等待人工输入等能力。本系列会借鉴这些设计，用 Go 语言实现案例需要的执行机制。[LangGraph 官方概览](https://docs.langchain.com/oss/python/langgraph/overview)

Go 语言，也常被称为 Golang，是一门通用的静态类型编程语言，支持垃圾回收和并发编程。结构体可以保存任务信息，接口可以描述调用模型和工具的方式，函数则负责处理输入并返回结果。操作失败时，函数通常返回一个 `error` 值，由调用它的代码处理。[Go 语言规范](https://go.dev/ref/spec)、[Go 错误处理教程](https://go.dev/doc/tutorial/handle-errors)

前面的示例已经用到了这些语言能力：`TestResult` 保存测试结果，`writeFile` 和 `runTests` 完成具体操作，`for` 循环和条件判断决定继续修复还是结束。沿着执行记录，可以找到订单接口报错的位置，再顺着 `input.TestOutput` 看到错误怎样进入下一轮模型输入。

LangGraph 在本系列中作为实现执行机制的参考框架，构建器的示例程序使用 Go 语言编写。现在，文件写入和测试调用已经接了起来；等到几个开发步骤都需要同样的分支、循环和结果传递规则时，再把这些规则整理成图运行时，由它统一推进步骤。使用图运行时编排任务的 Harness，在本系列中称为 **Graph Harness**。

## 把应用交给店主验收

随着菜单、订单保存和店员页面逐步补齐，我们还会给构建器增加生成预览的步骤。规定的测试通过以后，店主就能在预览中选一杯美式，提交订单，再查看店员页面是否能清楚地显示制作要求。开发阶段先使用模拟付款结果，让店主能够走完点单和制作流程。

自动测试检查的是预先约定的行为，店主还需要判断应用是否符合自己的使用要求。例如，订单数据已经保存正确，但制作页面上的规格说明太小，店员忙起来容易漏看。店主提出修改意见以后，构建器就需要把意见交回编码步骤，再生成新的预览。

在 Agent Harness 中，把人的判断接入任务执行过程，通常称为 **Human-in-the-loop**，也就是让人参与执行中的决定。Harness 把需要判断的结果交给人，接收同意、修改意见或取消等输入，再据此安排后面的步骤。在咖啡点单案例里，店主认可当前预览，构建器才安排后续发布；店主提出修改意见，构建器就把意见加入下一轮模型输入，修改代码并重新生成预览。[LangGraph 人工参与说明](https://docs.langchain.com/oss/python/langgraph/overview#core-benefits)

店主也可能正在忙着接单，过一会儿才能打开预览。这时，构建器不能只把“等待验收”记在进程内的一个变量里：进程退出后，这个变量就丢了。它至少需要持久保存任务标识、等待验收的执行位置，以及这次预览对应的项目版本或代码快照。店主提交决定时，构建器根据任务标识找到记录，核对决定针对的仍是同一版预览，再从等待位置继续执行。具体保存格式、写入时机和重复提交的处理，会在实现持久化与恢复时展开。

## 从基础版本开始逐步实现

本篇先完成了一个可以运行的小实验：把预先准备好的代码写进临时项目，编译订单接口，运行测试，再把失败结果交给模拟模型继续修改。菜单提交的字段与接口读取的字段不一致，让我们实际走过了一次修复循环。

接下来，我们会先把这段过程整理成明确的执行步骤，再补齐可以启动的咖啡点单项目：让菜单页面调用订单接口并保存订单，让店员处理已经模拟付款的订单。这个阶段仍使用按固定规则返回代码的模拟模型，但文件写入、测试和 APP 都会实际运行。读者可以在本地下单一杯美式，模拟付款，再到店员页面标记制作完成，检查同一笔订单的状态是否随之变化。

基础版 APP 能够本地试用以后，再接入真实模型，让模型根据需求、已有代码和测试输出生成修改内容。真实模型的输出可能不符合预期，构建器仍然需要检查工具请求、取得执行结果；测试通过就结束本轮修改，测试失败且还有修复机会就继续，次数用完或工具拒绝请求就报告失败。后续还要让构建器生成预览、等待店主验收，再根据决定继续修改或发布。

基础版本完成以后，店主可能还会提出新的要求。例如，顾客点美式时，可以额外加一份浓缩，每杯加价 3 元。构建器就需要读取已有项目代码，修改商品选项和订单金额计算的逻辑，再运行测试检查修改后的代码。原价 18 元的美式，加一份浓缩后应当按 21 元结算，店员的制作页面也要显示加购的要求。构建器是在已有咖啡点单 APP 上增加功能，而不是每次从空目录重新生成一份。

随着程序逐步完成，我们再处理开发中遇到的其他情况：几项测试怎样同时运行，等待验收时怎样保存执行位置和预览版本，店主取消以后怎样停止正在进行的操作。每项扩展都围绕一个具体问题，并用可运行的程序检查结果。

对于店主来说，他希望先得到一个可以使用的咖啡点单 APP，再随着门店的需要增加选项、修复问题。对于我们来说，就从把模型生成的一份代码写入项目开始，逐步接上工具、测试和人的反馈，让构建器先完成基础版，再处理店主后来提出的新需求。

接下来的[《Agent 控制流的图表示：工具调用、条件分支与循环》](02-from-linear-agent-to-graph.md)会进一步展开模型请求、工具结果和下一次调用之间的关系，并说明这些执行关系怎样用图表示。

[配套 README：文件写入、测试与修复](../code/first-builder/README.md#运行)列出运行命令和示例结果。
