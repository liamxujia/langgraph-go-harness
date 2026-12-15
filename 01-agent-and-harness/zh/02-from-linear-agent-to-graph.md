---
id: "from-linear-agent-to-graph"
number: "02"
unit: "1"
unit_title: "先看到 Agent 与 Harness 的全貌"
title: "Agent 控制流的图表示：工具调用、条件分支与循环"
author: "Liam Xu"
language: "zh-CN"
status: "draft"
review_status: "editorial-draft"
code_status: "verified-local-example"
code_verified_at: "2026-09-25"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# Agent 控制流的图表示：工具调用、条件分支与循环

系列：用 Go 语言构建可靠的 Agent Harness · 第 02 篇 · [本单元目录](README.md)

在上一篇中，构建器已经能够根据测试结果修复咖啡点单 APP 的订单接口。本篇继续使用这段程序，把模型调用、文件写入和测试分别表示为执行步骤，再把“接下来运行哪一步”写成明确的规则。

这样，同一段程序既可以按顺序运行，也可以在测试失败后返回修改步骤。把步骤和转移关系画出来，就能看到代码中的分支和循环怎样组成一张执行图。

## 一次运行经过了哪些步骤

一次成功修复流程的运行，会生成接口代码，写入文件，再运行测试。测试发现问题以后，程序再次调用模型，写入修改后的代码，并重新测试：

![第一次生成、写入和测试失败后，程序把当前代码及测试输出交给第二次模型调用，再次写入和测试后完成](../assets/02-execution-trace.svg#zh)

*图 1：一次实际运行的先后顺序。左列是首次生成，右列是根据失败结果进行的一次修复；两个 `model` 方框代表同一模型函数的两次调用。*

“生成接口”和“修改接口”调用的是同一个模型函数。第一次输入主要是需求，第二次还包含当前代码和失败输出。文件写入和测试也各运行了两次，操作的文件内容随修复发生了变化。

我们给三项工作取固定的名字：`model` 表示调用模型，`write` 表示写入文件，`test` 表示编译并运行接口测试。沿着图中的箭头，就能读出这次运行的记录：`model → write → test → model → write → test → done`。

如果模型第一次就返回正确代码，程序可以在测试通过后结束；如果一直没有修好，就需要在修复次数用完后报告失败。程序因此要根据测试结果和剩余修复次数，选出下一步。

## 把下一步变成程序中的一个值

先用 `Step` 表示执行位置。前三个值对应实际操作，后两个值表示成功和失败出口：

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

程序还要保存每个步骤接下来会用到的信息。模型输入、待写入的内容、测试结果和修复次数，可以放进同一个 `State` 结构体：

```go
type State struct {
	Input       ModelInput
	Request     WriteRequest
	Result      TestResult
	RepairCount int
}
```

这里沿用了前一篇的三个类型：[ModelInput](../code/control-flow/main.go#L60) 保存需求、当前代码和上次测试输出，[WriteRequest](../code/control-flow/main.go#L20) 保存文件路径和内容，[TestResult](../code/control-flow/main.go#L42) 保存测试是否通过及命令输出。

`State` 把本次任务进行到当前步骤时已经取得的数据放在一起。例如，模型返回的 `WriteRequest` 指定将接口代码写入 `order.go`。程序把这个请求保存到 `state.Request`，写入步骤再读取其中的 `Path` 和 `Content`，更新指定文件。

测试结束以后，程序把结果保存到 `state.Result`。如果订单接口因为缺少 `id` 拒绝请求，结果中的 `Passed` 就是 `false`，`Output` 则包含失败信息。接下来的判断读取 `Passed` 和修复次数，决定结束任务还是再调用一次模型。需要修复时，`Output` 会进入下一轮模型输入。

当前程序每次只运行一个步骤，前一步写入结构体以后，后一步才读取，因此可以直接更新这一份局部状态。下一次测试会覆盖上一次的 `Result`，这份状态并没有保存所有历史结果。对本篇的顺序执行来说，后一步始终读取前一步留下的最新值。

接下来，把测试后的判断提取为 `afterTest`：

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

这个函数读取已经取得的结果，返回下一步的执行位置。测试通过就结束。没有通过且修复次数已经用完，就从失败出口结束。其余情况回到模型步骤。

判断测试是否通过放在前面，有一个具体原因。假设最后一次允许的修复恰好成功，即使修复次数已经达到上限，程序也应当接受这个结果。次数上限限制的是再发起一次修复，已经通过的测试仍然可以让本轮任务结束。

## 用执行位置驱动步骤

负责运行这些步骤的是 [`runGraph`](../code/control-flow/main.go#L128)。它接收 [Model](../code/control-flow/main.go#L107)、[Tools](../code/control-flow/main.go#L109) 和修复次数上限，三个返回值分别是结束时的状态、执行位置记录以及错误。

先看生成和写入的两步。下面保留函数的循环和 `switch` 结构，用注释略去稍后讨论的分支。两段代码是同一个函数的讲解片段，完整可运行版本见上面的源码链接：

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

`next` 最初是 `StepModel`。每轮先把将要执行的位置加入 `trace`，再进入对应的分支。`trace` 是本次调用期间保存在内存中的步骤列表，函数返回后，调用方可以用它查看程序实际经过了哪些位置。记录里出现 `write` 只说明程序进入了写入步骤，是否写入成功仍要看返回的错误。当前模型输入、待写入请求和最近一次测试结果放在 `state` 中；`trace` 不保存这些数据，`state` 也不保存每一轮的完整历史。

模型步骤把返回的请求放进 `state.Request`，写入成功才把 `next` 设成 `StepTest`。如果 `tools.Write` 返回错误，函数当场返回，不会继续测试一份没有成功更新的代码。

接下来展开测试、修复和两个出口。函数仍保留相同的外层结构，已经解释过的模型和写入分支改用注释表示：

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

测试步骤的 [`tools.Test`](../code/control-flow/main.go#L124) 调用 [`runTests`](../code/control-flow/main.go#L47) 执行 `go test`。测试断言失败时，它通过 `Passed=false` 和 `Output` 返回结果；命令无法启动时，则返回 `error`，执行立即结束。`afterTest` 根据 `Passed` 和剩余修复次数选下一步。若要回到模型步骤执行修复，程序则读取刚写入的 `order.go`，把当前代码和失败输出放进 `state.Input`，并把修复计数加一。在分支的最后，`StepDone` 返回成功，`StepFailed` 返回任务未完成的错误。

完整的生成、写入、测试和修复循环已经在[第一篇图 2](../assets/01-builder-loop.svg#zh)画出。这里把 `afterTest` 的判断单独画出来：它读取 `State` 中的测试结果与修复次数，返回一个表示下一步的 `Step`。

![afterTest 根据测试是否通过与修复次数，从判断节点左侧返回 StepFailed、右侧返回 StepModel，测试通过时向下返回 StepDone](../assets/02-after-test-routing.svg#zh)

*图 2：测试后的条件路由。`StepModel` 表示回到已有的模型步骤，不是新建一次模型节点；写入失败和命令无法启动会直接返回错误，不经过这里的三个正常出口。*

图 1 中的执行顺序和图 2 中的条件路由，可以逐项对应到刚才的代码：

| 图中的关系 | 程序怎样执行 |
|---|---|
| 运行模型节点 | `case StepModel` 调用 `model(state.Input)`，保存返回的写入请求 |
| 模型之后写入文件 | 将 `next` 设为 `StepWrite`，下一轮进入写入分支 |
| 写入成功后运行测试 | `tools.Write` 没有返回错误，才将 `next` 设为 `StepTest` |
| 测试通过后完成 | `afterTest` 返回 `StepDone`，下一轮返回状态、记录和 `nil` |
| 测试失败后修复 | `afterTest` 返回 `StepModel`，程序补充模型输入并增加修复次数 |
| 修复次数用完后停止 | `afterTest` 返回 `StepFailed`，下一轮返回未完成的错误 |

## 从展开的分支到带循环的图

假设最多允许修复两次，连同初次生成，一共可以运行三次测试。如果把每次尝试分别展开，就能画出一棵树：第一次测试通过就结束，失败就进入第二次尝试；第二次仍然失败，再进入第三次。

![最多修复两次的树形展开，每次测试通过从左侧完成，失败从右侧进入下一次修复](../assets/02-unrolled-repairs.svg#zh)
*图 3：最多修复两次时的树形展开。三次测试使用相同的测试程序，但检查的是各次写入的代码。*

每增加一次允许的修复，树里就要再画一组模型调用、写入和测试。如果把重复的步骤合并为同一个 `StepModel`、`StepWrite`、`StepTest`，并在测试失败且还能修复时让 `StepTest` 指回 `StepModel`，就得到一张带循环的有向图。图 3 的树没有环，图 4 中的回边则复用同一组执行位置：

![模型、写入、测试复用同一组节点，测试失败且还能修复时从右侧返回模型，成功时向下结束，次数用完时从左侧报告失败](../assets/02-cyclic-control-flow.svg#zh)

*图 4：合并重复步骤后的控制流。回边让同一个模型节点可以被多次执行；修复次数保存在 `State` 中。*

复用节点以后，次数和上下文仍然需要保存。图上只有一个 `model` 节点，执行记录中却可以出现多个 `model` 条目，每个条目对应一次实际调用。第一次可能只有需求，第二次已经包含当前代码和失败输出。`State` 让第二次模型调用取得这份新输入；`trace` 则让我们看到程序确实从测试返回模型，又经过写入和测试才结束。同一张图能处理不同的运行结果，我们也能用执行记录区分各次实际走过的路径。

## 把编码与测试循环放进子图

后续开发菜单、订单接口和店员页面时，都可能需要“生成或修改代码、写入文件、运行测试、根据失败结果修复”这组步骤。可以把这段可重复调用的过程封装为一个子图，再由父流程传入本次要实现的需求、允许修改的文件和需要运行的测试。

例如，这次调用要求修复订单接口，允许写入 `order.go`，并运行接口测试。以后店主要求同时调整菜单和订单金额时，父流程可以分别发起两次编码与测试：一次传入菜单文件和菜单测试，一次传入订单接口文件和金额测试。两次调用使用相同的生成、写入、测试和修复规则，处理的文件与测试却不同。这里的子图表示一段可重复调用的执行过程，不代表咖啡 APP 中的某一个业务功能。

![父流程调用编码与测试子图，子图未完成从判断节点左侧停止，完成后从右侧继续](../assets/02-subgraph-return.svg#zh)
*图 5：把生成、写入、测试和修复规则收进一个子图节点。父流程根据子图返回的结果继续或停止。*

父流程发起调用后，等待子图返回结果。子图完成编码与测试时，父流程取得修改后的文件信息和测试结果，再安排后续开发步骤；修复次数用完时，子图返回失败信息，父流程据此停止任务。子图内部仍然需要保存自己的输入、测试结果和修复次数，循环只是被放进了明确的调用边界。

LangGraph 支持把子图组合进父图。父子图共享状态字段时，可以把编译后的子图直接作为节点；输入输出结构不同时，也可以在父图节点中转换输入、调用子图，再转换返回结果。具体的状态边界会在后面的实现中展开。[LangGraph 子图文档](https://docs.langchain.com/oss/python/langgraph/use-subgraphs)

## 从控制流走向图运行时

至此，程序中出现了三种相互配合的部分：

| 概念 | 在当前例子中保存或执行什么 |
|---|---|
| State，状态 | 保存模型输入、待写入请求、最近一次测试结果和修复次数，让后面的步骤取得前面留下的信息 |
| Node，节点 | 模型节点生成写入请求，写入节点更新文件，测试节点执行命令并收集结果 |
| Edge，边 | 模型生成请求后进入写入；文件写入成功后进入测试；测试结果决定完成、返回模型修复或报告失败 |

LangGraph 的 Graph API 用 State、Node 和 Edge 描述这三种关系。在常见的 StateGraph 用法中，节点读取状态并返回更新，运行时按约定合并更新，再通过固定边或条件边选出后续节点。[LangGraph Graph API](https://docs.langchain.com/oss/python/langgraph/graph-api)

本篇的 Go 语言程序用一个顺序执行的 `switch`，把节点操作和转移规则写在函数中，直接更新局部状态。它虽然已经能展示分支和循环，但尚未实现节点注册、状态更新合并、并行调度或持久化。以后构建器既要修改订单接口，也要修改菜单和店员页面；这些任务都需要相同的步骤推进规则时，我们再把规则逐步提取到图运行时中。

下一篇[《Agent 系统的职责划分：运行时、框架与 Harness》](03-runtime-framework-and-harness.md)会沿着同一次文件修改，分别看模型返回什么、工具执行什么、运行时怎样选择下一步，再观察一次被拒绝的文件请求。

[配套 README：控制流与执行路径](../code/control-flow/README.md)列出运行方式和各条路径的测试结果。
