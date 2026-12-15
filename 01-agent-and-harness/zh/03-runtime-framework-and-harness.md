---
id: "runtime-framework-and-harness"
number: "03"
unit: "1"
unit_title: "先看到 Agent 与 Harness 的全貌"
title: "Agent 系统的职责划分：运行时、框架与 Harness"
author: "Liam Xu"
language: "zh-CN"
status: "draft"
review_status: "editorial-draft"
code_status: "verified-local-example"
code_verified_at: "2026-09-25"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# Agent 系统的职责划分：运行时、框架与 Harness

系列：用 Go 语言构建可靠的 Agent Harness · 第 03 篇 · [本单元目录](README.md)

上一篇把构建器的执行过程拆成了模型调用、文件写入和测试，并根据测试结果选择完成、修复或失败。本篇先把“看到错误以后才修复”的模拟模型换成“第一次就返回正确代码”的模型，再让模型请求写入本次任务不允许的 `staff.html`，观察调度是否仍能推进，以及写入请求在哪里被拒绝。

更换模型时，`runGraph` 需要知道怎样传入需求、怎样取得写入请求。模型请求写入 `staff.html` 时，实际写文件的入口要判断它是否在本次任务允许的范围内。两处变化分别落在模型调用约定和工具入口；调度程序仍根据工具和测试结果选择下一步。沿着这些代码，我们再区分运行时、开发框架和 Harness 的职责。

## 模型接口约定输入和输出

用 `Model` 这个函数类型表示模型：

```go
type Model func(ModelInput) WriteRequest
```

[`ModelInput`](../code/control-flow/main.go#L60) 包含需求、当前代码和测试输出，[`WriteRequest`](../code/control-flow/main.go#L20) 包含目标文件路径与内容。一个函数只要采用这个输入输出形式，就能作为 `Model` 传给执行程序。这就是当前程序与模型之间的调用约定，也可以称为模型契约。

上一篇使用的 `repair` 模型会根据测试输出修复接口。为了观察替换模型的效果，本篇改用第一次就返回正确代码的 `correct` 模型。[`selectModel`](../code/control-flow/main.go#L172) 把模式名称映射到对应的模拟模型。下面保留函数和 `switch` 的结构，集中展示本篇参与比较的 `correct` 与 `outside`，其余模式见完整源码：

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

`selectModel` 返回一个函数。`correct` 分支从初始代码中替换字段名称，再返回写入 `order.go` 的请求。`outside` 分支则故意请求写入 `staff.html`，用来检查工具是否拒绝越界路径。

上篇的 `repair` 模型收到“缺少 id”后才修改代码；上面的 `correct` 模型第一次就返回修正后的 `order.go`，`outside` 模型则故意返回写入 `staff.html` 的请求。启动函数 `run` 先根据名称选出模型，再把返回的函数传给 `runGraph`。`runGraph` 接收的是这个函数，执行模型步骤时统一调用 `model(state.Input)`，不需要为 `repair`、`correct` 或 `outside` 增加不同的执行分支。测试结束后，路由函数 `afterTest` 只看 `state.Result.Passed` 和修复次数，选择完成、再次调用模型或报告未完成。

当前的模型契约只支持一次返回一个文件写入请求。以后通过模型 API 调用真实模型时，还需要处理 API 调用失败、流式输出，以及一次返回多个工具请求的情况。模型 API 返回的消息也需要转换成程序认识的数据，这项转换会由后面介绍的模型适配器承担。

## 工具接口约定怎样接触项目

模型返回请求以后，文件操作和测试命令由工具完成。当前程序需要写入文件、按路径读取文件，以及运行测试三项能力，可以用 `Tools` 接口表示：

```go
type Tools interface {
	Write(WriteRequest) error
	Read(path string) (string, error)
	Test() (TestResult, error)
}
```

`Read` 接收路径，调用方因此可以明确选择读取 `order.go` 或 `menu.html`。执行程序使用这三个方法，不需要在每个调用位置重新拼接项目目录。`Tools` 是接口，规定调用方需要的三个方法；`LocalTools` 是保存已打开项目目录的具体类型。它实现了签名相同的 `Write`、`Read` 和 `Test`，因此可以作为 `Tools` 传给 `runGraph`：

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

调用 `LocalTools.Write` 时，请求交给 `writeFile`；调用 `LocalTools.Read("order.go")` 时，方法读取当前项目中的订单接口；调用 `LocalTools.Test` 时，方法在项目目录启动测试命令。这些是 Go 语言中定义在 `LocalTools` 上的方法：模型只提出修改内容，具体读写和测试由方法中的代码执行。

![runGraph 通过 Tools 接口调用写入、读取或测试方法，LocalTools 把调用交给项目文件操作和测试命令](../assets/03-tool-dispatch.svg#zh)

*图 1：工具方法与实际操作的对应关系。三列表示不同调用，不表示同时执行；本例在需要修复时读取当前代码。*

`Tools` 接口规定了有哪些方法及其参数，却没有规定哪些文件可以修改。实际写入请求进入 `LocalTools.Write` 后，还要由它调用的 `writeFile` 检查路径，再决定是否写入文件。

## 运行时负责把步骤向前推进

上一节解决了“怎样调用模型和工具”，接下来还需要安排调用顺序。`runGraph` 把执行位置保存在 `next` 中，执行相应的 `switch` 分支，再根据返回结果选择后续步骤。

测试后的 `afterTest` 已在上一篇展开：它读取 `state.Result.Passed` 和修复次数，返回完成、失败或再次调用模型的执行位置。函数不用读取订单请求，也不用判断咖啡编号是否正确。当前的 `TestSubmitOrder` 会提交 `product_id=americano`，检查响应是否为 HTTP 200、正文是否为 `americano`；`afterTest` 只接收这些断言汇总后的通过或失败结果。

这里可以分清两个调用位置。[`order_test.go`](../code/control-flow/testdata/order_test.go.txt) 提交订单并检查 HTTP 响应，决定接口行为是否符合要求；[`runTests`](../code/control-flow/main.go#L47) 启动 `go test`，把命令输出和退出结果整理成 `TestResult`，再交给调度程序。`Tools.Test` 是调用测试命令的入口，具体业务断言写在被执行的测试文件里。

![runGraph 调用测试工具，go test 执行业务断言，runTests 收集结果后由 afterTest 选择完成、修复或失败；命令无法启动时直接返回错误](../assets/03-test-result-routing.svg#zh)

*图 2：业务测试决定接口是否符合要求，`runTests` 收集退出结果与输出，`afterTest` 据此选择下一步。命令无法启动时直接返回错误。*

以后增加“未付款订单不能进入制作队列”的测试，测试文件会包含新的订单操作和断言。`afterTest` 仍然可以使用通过或失败的结果，选择完成、修复或停止。当前的 `runGraph` 保存 `State`，调用模型和工具，再根据 `afterTest` 的结果推进到下一步，展示了运行时负责的**执行与调度**。把执行步骤、选择后继节点和传递状态等规则集中起来的程序，就是这里所说的运行时，也就是 Runtime。

## 开发框架提供调用约定和适配组件

`Model` 让 `repair`、`correct` 和 `outside` 采用相同的输入输出形式，`Tools` 则规定了 `runGraph` 所需的方法。启动时可以换用 `correct`，让第一次测试就通过；也可以换用 `outside`，观察它请求写入 `staff.html` 时，`LocalTools.Write` 怎样经由 `writeFile` 拒绝请求。`runGraph` 不因这两种模型而改变调用顺序，这些类型约定避免把每个模型写成一套独立的调度代码。

接入真实模型时，可以增加模型适配器。构建器可以先从店主需求、当前项目代码和测试输出来准备模型输入，并声明一个文件写入工具，名称说明操作，参数结构规定 `path` 和 `content` 两个字段。适配器负责把这些信息转换成目标模型 API 可以接收的请求，再把响应转换为构建器认识的 `WriteRequest`。

以 OpenAI Responses API 的函数调用为例，响应的 `output` 中可能有 `type` 为 `function_call` 的项目，带有函数名、JSON 格式的参数和调用标识。适配器需要核对函数名，解析参数，把 `path`、`content` 分别填入 `WriteRequest.Path` 和 `WriteRequest.Content`。[OpenAI 函数调用文档](https://developers.openai.com/api/docs/guides/function-calling)

如果函数名不受支持、参数无法解析或缺少路径，适配器应返回错误，而不是交给文件工具继续执行。一次响应也可能包含多个函数调用，采用流式响应时，同一个调用的 JSON 参数还可能分段到达。适配器需要按调用收集这些片段，等参数接收完毕，再解析和检查完整的写入请求，不能把中途收到的片段直接交给文件工具。真实模型的调用约定因此还要表示 API 错误、多个工具请求，以及流式输出中正在组装和已经完成的请求。[OpenAI 流式函数调用说明](https://developers.openai.com/api/docs/guides/function-calling#streaming)

消息类型、工具声明、模型适配器，以及将模型和工具装配成可运行流程的函数，都可以成为可复用的开发组件。例如，创建流程的函数可以接收 `Model`、`Tools` 和修复上限，再组装并返回可调用的执行程序。[`run`](../code/control-flow/main.go#L196) 是一次任务的启动函数，它选出模型、准备项目和测试文件，再把 `LocalTools` 与修复上限交给 `runGraph` 执行。它准备的是本例固定的菜单和测试文件，并不是供不同任务复用的框架入口。

![main 传入模型模式和修复上限，run 选择模型、创建项目、准备菜单与测试文件，最后将模型和 LocalTools 交给 runGraph](../assets/03-run-assembly.svg#zh)

*图 3：`run` 怎样准备一次任务并调用 `runGraph`。图中只展开主要的准备顺序；各步骤的错误返回见完整源码。*

它把模型的输入输出、工具的调用方式，以及模型和工具怎样接入执行流程，整理成可供不同任务沿用的约定和组件。开发者可以按这些约定接入具体模型与工具，而不必为每种组合重新编排调用顺序。围绕这些调用约定和复用组件形成的开发工具，就是这里讨论的 Framework。

## Harness 把任务限制放进执行路径

模型和工具约定共同的调用方式以后，还需要规定一次任务能做什么。本例允许更新项目中的 `menu.html` 和 `order.go`，因此写入函数在调用 `project.WriteFile` 以前，将请求路径与这两个允许值比较：

```go
func writeFile(project *os.Root, request WriteRequest) error {
	if request.Path != "menu.html" && request.Path != "order.go" {
		return fmt.Errorf("不允许修改文件：%s", request.Path)
	}
	return project.WriteFile(request.Path, []byte(request.Content), 0o644)
}
```

这里比较的是完整的相对路径。模拟模型请求写入 `staff.html`，而本次任务只允许改 `menu.html` 和 `order.go`，所以 `writeFile` 在写入前返回“不允许修改文件”。即使一个文件位于项目目录内，也不能因此绕过本次任务的允许范围。

对于已经允许的路径，`os.Root` 还会防止文件操作越过项目目录，调用 `Root` 的方法时由 Go 标准库执行，`writeFile` 中的路径比较则是构建器为本次任务增加的规则。前者限制能访问哪个目录，后者限制这次能修改目录中的哪些文件。本例的 `LocalTools.Read` 可以读取调用方指定的项目内文件，`LocalTools.Write` 则只接受上述两个写入路径。构建器可以在模型输入中说明“本次只修改 `order.go`”，但仍须让每个实际写入请求经过 `LocalTools.Write`，由它调用 `writeFile` 检查路径。[Go 目录范围文件操作](https://pkg.go.dev/os#Root)

修复次数是另一项任务限制。启动程序从 `-max-repairs` 取得上限并传给 `runGraph`；每次测试失败后，`afterTest` 比较已经用掉的次数与上限，决定能否再次调用模型。路径范围在写入入口执行，修复上限在选择下一步时执行。

启动时，`run` 根据 `-model` 选择模拟模型，创建临时项目并写入测试文件，然后把 `LocalTools` 和修复上限传给 `runGraph`。`runGraph` 返回状态、执行轨迹和错误，`main` 把这些结果打印出来。连接模型、工具、任务状态与运行环境，让这些组件按照本次任务的要求共同执行的系统，本系列称为 Agent Harness。[LangChain Agent Harness 说明](https://docs.langchain.com/oss/python/langchain/overview)

在这份程序中，`Model` 和 `Tools` 规定怎样调用组件；`runGraph` 安排执行顺序；`writeFile` 拒绝不允许的路径；`afterTest` 阻止超过上限的修复。构建器把这些部分组织起来，形成一个很小的 Harness。后面加入店主验收时，还需要保存待验收的版本、接收店主的决定；只有决定接受该版本，才进入后续发布流程。

## LangGraph 和 LangChain 的关系

Runtime、Framework 和 Harness 是观察一套程序时使用的职责名称，不能仅凭名称判断两个软件包谁依赖谁。以官方实现为例，LangGraph 提供图的执行能力；LangChain 的 Agent 建立在 LangGraph 之上，使用它的持久化执行和人工介入能力。读者可以直接使用 LangGraph，也可以通过 LangChain 的 Agent 使用这些能力。[LangGraph 概览](https://docs.langchain.com/oss/python/langgraph/overview)

这些名称也不构成互斥分类。例如，LangChain 提供框架层的组件和调用方式，其 `create_agent` 同时被官方称为可配置的最小 Harness，因为它已经把模型、工具、提示词和中间件组成了可执行的 Agent。讨论 Go 语言程序时，我们也会指出具体由哪段代码推进步骤、适配模型或执行任务限制，让职责与实际行为对应起来。[LangChain 概览](https://docs.langchain.com/oss/python/langchain/overview)

## 沿一次调用找到三类职责

现在可以把一次文件修改对应到具体代码：

| 执行位置 | 当前代码 | 负责的事情 |
|---|---|---|
| 准备任务 | `run` | 选择模型、打开项目、传入修复上限 |
| 约定组件调用方式 | `Model`、`Tools` | 定义模型输入输出，以及调用文件读写和测试命令的方法；业务断言在 `order_test.go` 中 |
| 推进步骤 | `runGraph`、`afterTest` | 调用当前步骤，依据结果决定下一步 |
| 控制实际写入 | `writeFile` | 检查允许范围，再更新项目文件 |
| 取得测试结果 | [`runTests`](../code/control-flow/main.go#L47) | 编译接口、运行测试、收集输出 |

这份分工告诉我们修改会落在哪里：把 `repair` 换成 `correct`，`runGraph` 不用修改。接入真实模型时，现有 `Model` 只返回 `WriteRequest`，无法报告模型 API 的调用错误，因此需要扩展调用约定；适配器负责把 API 的请求和响应转换为该约定使用的数据。修改允许写入的文件，需要改 `writeFile` 的路径规则。修复次数由启动参数传入，是否还能继续修复仍由 `afterTest` 判断。模型选择、运行顺序和工具权限因此可以分别调整。

沿这次订单接口修改，可以看见模型怎样提出写入请求，工具怎样修改文件并运行测试，`runGraph` 又怎样根据结果推进。接下来，我们将从 State、Node 与 Edge 入手，把目前依靠局部变量推进的流程整理成可推演的图执行规则。

## 配套代码

- [第 01 篇：文件写入、测试与修复](../code/first-builder/README.md)
- [第 02–03 篇：控制流与执行职责](../code/control-flow/README.md)
