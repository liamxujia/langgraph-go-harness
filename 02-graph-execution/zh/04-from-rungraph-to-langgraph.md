---
id: "state-node-and-edge"
number: "04"
unit: "2"
unit_title: "读懂一次图执行"
title: "从固定流程到图定义：分离节点、状态与连接"
author: "Liam Xu"
language: "zh-CN"
status: "draft"
review_status: "editorial-draft"
code_status: "verified-local-example"
code_verified_at: "2026-11-29"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# 从固定流程到图定义：分离节点、状态与连接

系列：用 Go 语言构建可靠的 Agent Harness · 第 04 篇 · [本单元目录](README.md)

构建器修改订单接口时，先把需求交给模拟模型。模型返回一份写入请求，里面有目标文件的路径和要写入的代码。构建器把请求交给文件工具，写入成功后再运行测试。测试通过，任务就结束。如果测试失败，但修复次数还没有用完，构建器就读回刚写入的代码，把它和测试的失败输出一起交给模型。上一篇还用同一段调度程序试过两种情况。模型第一次就返回正确代码时，测试一次就通过了。模型请求修改 `staff.html` 时，文件工具拒绝写入，程序就停在这一步。

这些路径都由 `runGraph` 中的 `switch` 推进。如果想在测试通过以后生成预览，我们需要增加生成预览的操作，还要修改测试通过后的去向，让程序先进入预览步骤，再结束任务。现在，每一步要做的工作、步骤之间的连接和本次执行的数据，都写在同一个函数里。

本篇用 Go 语言的结构体 `GraphDefinition` 描述这套流程。模型调用、文件写入和测试各对应一个节点。图里保存节点的名称和函数，用两条固定的边把这三个节点依次连起来。测试之后走哪条路，由路由函数根据测试结果和修复次数决定。每次调用 `runGraph`，函数都会新建一份 `State`，记录这次任务的测试结果和修复次数。接下来，我们把预览也加进图里，测试通过后就能看到点单表单。

## 从模型调用到文件写入

模型返回的代码是怎样交到文件工具手里的？先看上一单元的 `runGraph`。调用方传入模型函数、文件和测试工具，以及最多允许修复的次数。函数结束时，会把这次任务的状态和走过的路径交回调用方。如果中途出错，调用方还能收到出错的原因。[完整函数](../../01-agent-and-harness/code/control-flow/main.go#L128) · [运行第 02–03 篇的示例](../../01-agent-and-harness/code/control-flow/README.md#运行与结果)

`runGraph` 用 `state` 保存各步骤要交给下一步的数据，用 `next` 决定下一轮循环进入哪个分支。每轮循环开始时，程序先把 `next` 追加到路径记录 `trace`，再进入 `switch`。第一次循环时，`next` 的值是 `StepModel`。下面摘出模型调用和文件写入这两个分支。

```go
case StepModel:
	state.Request = model(state.Input)
	next = StepWrite
case StepWrite:
	if err := tools.Write(state.Request); err != nil {
		return state, trace, err
	}
	next = StepTest
```

第一行赋值把模型返回的写入请求保存在 `state.Request` 里。下一行把 `next` 改成 `StepWrite`。等到下一轮循环，程序进入写入分支，文件工具就能从刚才那份请求中读到文件路径和代码。如果工具拒绝写入，`runGraph` 会从分支里直接返回。只有写入成功，程序才会执行 `next = StepTest`。

把这两个分支画成图，调用模型和写文件是两个节点，`next = StepWrite` 对应从 `model` 指向 `write` 的一条边。第一次生成代码要走这条边，后来修复代码也要走这条边，所以图里只需要把它定义一次。至于这次要写进 `order.go` 的是哪一版代码，写入节点可以从当前的 `state.Request` 里读到。[构建器的 State](../../01-agent-and-harness/code/control-flow/main.go#L90)

到了测试分支，下一步要看这次测试的结果。`runGraph` 先把结果记入 `state.Result`，再调用 `afterTest`。如果测试通过，任务就结束。如果测试失败，函数还要看修复次数是否已经用完，才能决定是回到模型继续修复，还是以失败结束。[测试分支源码](../../01-agent-and-harness/code/control-flow/main.go#L146)

## 用 Go 语言登记节点和连接

接下来用 Go 语言的结构体 `GraphDefinition` 描述刚才在 `runGraph` 里看到的流程。图里用一张表保存节点名称和对应的函数。表里的函数采用相同的签名，都接收当前状态 `State`，用 `Update` 返回这一步产生的变化。这里用的是简化的 `State`，里面有测试结果、修复次数和节点报告。[State 和 Update 的定义](../code/graph-semantics/main.go#L18)

```go
const (
	START = "START"
	END   = "END"
)

type EdgeSpec struct {
	From string
	To   string
}

type Node func(State) Update
type Route func(State) string

type GraphDefinition struct {
	Nodes  map[string]Node
	Edges  []EdgeSpec
	Routes map[string]Route
}
```

`Nodes` 让我们能用 `"write"` 这个名字找到写入节点的函数。`Edges` 里的一条固定边只需要两个名字，`From` 是起点，`To` 是终点。对于测试这样要根据结果选择下一步的节点，我们把它的名字和路由函数一起放进 `Routes`。路由函数接收当前状态，返回下一步的名称。

以 `model → write` 为例，边写在 `Edges` 里，边两端的 `model` 和 `write` 都要能在 `Nodes` 里找到对应的函数。`START` 和 `END` 是例外。前者只用作起点，后者只用作终点，两者都不用登记函数。测试路由返回的名字也遵循这个规则，可以指向已登记的工作节点或 `END`。

有了这三个字段，就可以把构建器修改订单接口的流程写出来。这次再加入一个生成点单表单预览的节点。下面的 `firstGraph` 接收四个节点函数和修复次数上限，返回这张图的定义。[firstGraph 源码](../code/graph-semantics/main.go#L49)

```go
func firstGraph(model, write, test, preview Node, maxRepairs int) GraphDefinition {
	return GraphDefinition{
		Nodes: map[string]Node{
			"model": model, "write": write, "test": test, "preview": preview,
		},
		Edges: []EdgeSpec{
			{From: START, To: "model"},
			{From: "model", To: "write"},
			{From: "write", To: "test"},
			{From: "preview", To: END},
		},
		Routes: map[string]Route{
			"test": func(state State) string { return routeAfterTest(state, maxRepairs) },
		},
	}
}
```

顺着前三条固定边，从 `START` 依次走到 `model`、`write` 和 `test`。到了 `test`，路由函数先看 `state.Result.Passed`。测试通过就返回 `preview`，预览生成以后，第四条固定边从 `preview` 指向 `END`。如果测试失败，修复机会用完就直接返回 `END`，还有机会就返回 `model`。因此，最后一次修复只要通过了测试，也能生成预览。[路由函数源码](../code/graph-semantics/main.go#L79)

`Nodes["preview"]` 对应的函数返回一段点单表单的 HTML。表单里有一个“美式 18 元”按钮，沿用了前一单元的订单接口和字段名。点击按钮时，浏览器会向 `/orders` 提交 `product_id=americano`。[预览节点源码](../code/graph-semantics/main.go#L156)

示例程序先调用模拟模型节点，打印节点报告和图中的固定边，再把三份状态交给测试路由。只有路由选中 `preview`，程序才按这个名字取出节点函数，调用它并打印返回的表单。模型、写入和测试仍用模拟节点，这里用固定的测试结果观察三种去向。[示例源码](../code/graph-semantics/main.go#L168) · [运行本篇的 `graph` 示例](../code/graph-semantics/README.md#运行)

```text
节点 model：模拟模型调用
START -> model
model -> write
write -> test
preview -> END
test 失败，修复 0 次 -> model
test 失败，修复 1 次 -> END
test 通过 -> preview
<form action="/orders" method="post"><button name="product_id" value="americano">美式 18 元</button></form>
```

输出中只有通过测试的那一行后面跟着表单。图上的两条路径最后都到达 `END`，是否通过测试仍记录在 `state.Result.Passed` 里。[LangGraph 的入口和终点](https://docs.langchain.com/oss/python/langgraph/graph-api#end-node)

![从 START 依次进入 model、write 和 test。测试通过时先走 preview 再到 END，失败且修复次数用完时直接到 END，还能修复时沿右侧回边返回 model](../assets/04-first-graph.svg#zh)

_图 1　模型调用、文件写入和测试各占一个方框。菱形里的路由函数根据测试结果和修复次数选择预览、修复或结束。_

路由函数要选中 `preview`，得先读到这一次测试通过的结果。假设订单接口刚修复过一次，测试节点需要把状态里的 `Result` 从失败更新为通过，`RepairCount` 仍然应该是 1。测试节点怎样只交回新的测试结果？下一篇用这次更新来说明 `Update` 的作用。[第 05 篇](05-state-and-update.md)
