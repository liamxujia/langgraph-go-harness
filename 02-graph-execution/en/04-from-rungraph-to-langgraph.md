---
id: "state-node-and-edge"
number: "04"
unit: "2"
unit_title: "Following a Graph Execution"
title: "Turning a Fixed Workflow into a Graph of Nodes, State, and Edges"
author: "Liam Xu"
language: "en"
status: "draft"
review_status: "editorial-draft"
code_status: "verified-local-example"
code_verified_at: "2026-11-29"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# Turning a Fixed Workflow into a Graph of Nodes, State, and Edges

Building a Reliable Agent Harness in Go · Article 04 · [Unit contents](README.md) · [中文原文](../zh/04-from-rungraph-to-langgraph.md)

When the builder changes the order endpoint, it first gives the requirement to a scripted model. The model returns the target path and the code to write. The builder asks the file tool to write it, then runs the test. A pass finishes the task. After a failure, if a repair is available, the builder reads back the file and gives the model both the code and the test output. We’ve already seen two other runs through the same scheduler. Correct code on the first call takes just one test. A request to change `staff.html` stops at the write step.

All these paths are driven by the `switch` in `runGraph`. Suppose we want to show a preview after the test passes. We need to add the preview operation and change the successful test branch so execution reaches it before finishing. The work at each step, the connections between steps, and the data for one run currently meet in a single function.

We’ll describe the workflow with a Go struct called `GraphDefinition`. The model, write, and test operations each become a named node with a function. Two fixed edges connect the three in order. A routing function uses the test result and repair count to choose what follows the test. The definition can be reused, while each call to our earlier `runGraph` starts with fresh state for that task. Adding a preview node to the definition will let us display the order form on the passing path.

## Following a model response to the file tool

How does the code returned by the model reach the file tool? In the previous unit’s `runGraph`, the caller supplies the model function, the file and test tools, and the maximum number of repairs. The function returns the final state, the path taken, and any error that stopped execution. [Full function](../../01-agent-and-harness/code/control-flow/main.go#L128) · [Run the example from Articles 02–03](../../01-agent-and-harness/code/control-flow/README.md#运行与结果)

`state` holds data that one step leaves for another. `next` selects the branch to enter on the next loop iteration. At the start of each iteration the program appends `next` to `trace` before entering the switch. Its initial value is `StepModel`. Here are the branches for calling the model and writing the file.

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

The first assignment saves the model’s write request in `state.Request`. The next assignment selects `StepWrite`. On the following iteration the write branch reads the path and contents from that request. If the tool refuses the write, `runGraph` returns from inside the branch. Only a successful write reaches `next = StepTest`.

Draw those two branches as nodes and the assignment `next = StepWrite` becomes an edge from `model` to `write`. Both the first generation and a later repair follow that same edge, so we only need to define it once. The version of the code that actually goes into `order.go` comes from the current `state.Request`. [Builder state](../../01-agent-and-harness/code/control-flow/main.go#L90)

At the test branch the successor depends on the result. `runGraph` stores it in `state.Result` before calling `afterTest`. A pass ends the original task. After a failure, the route also depends on whether a repair remains. [Test branch](../../01-agent-and-harness/code/control-flow/main.go#L146)

## Registering nodes and connections in Go

Our `GraphDefinition` captures the relationships that were embedded in `runGraph`. A table associates node names with functions of the same signature. Each function reads a `State` and returns the changes it produced as an `Update`. For this experiment we only need a test result, a repair count, and a list of node reports. [State and Update definitions](../code/graph-semantics/main.go#L18)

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

`Nodes` lets us look up the write function by the name `"write"`. A fixed edge in `Edges` needs just two names: the source `From` and the destination `To`. For a node such as `test`, whose successor depends on a result, `Routes` associates its name with a function that reads the current state and returns the name to visit next.

For the edge `model → write`, both endpoints must name functions registered in `Nodes`. There are two special names: `START` can be used as the initial source and `END` as the final destination. Neither needs a function. A test route can likewise name a registered work node or return `END`.

Those three fields are enough to describe the workflow and add a preview of the order form. The `firstGraph` function takes four node functions and the repair limit and returns the graph definition. [Source for firstGraph](../code/graph-semantics/main.go#L49)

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

The first three fixed edges lead from `START` to `model`, `write`, and `test`. At `test`, the route checks `state.Result.Passed` first. A pass selects `preview`, whose fixed edge leads to `END`. A failure returns `END` if the allowance is exhausted, or `model` if a repair remains. A pass on the final permitted repair therefore still produces a preview. [Routing function](../code/graph-semantics/main.go#L79)

The function registered as `Nodes["preview"]` returns HTML for an order form with an “Americano, 18 yuan” button. It uses the same endpoint and field as the previous unit. A browser submitting that form would send `product_id=americano` to `/orders`. [Preview node](../code/graph-semantics/main.go#L156)

The example calls the scripted model node and prints its report and the fixed edges. It then gives the test route three prepared states. Only when the route selects `preview` does the program look up that function, call it, and print the form. The model, write, and test nodes are simulated here so we can isolate the three routing outcomes. [Demo source](../code/graph-semantics/main.go#L168) · [Run the graph scenario](../code/graph-semantics/README.md#运行)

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

In the output, a failure with zero repairs used returns to `model`. A failure after one repair goes to `END`. Only the passing test selects `preview` and prints the form. Success and exhausted repairs both eventually reach `END`. The value of `state.Result.Passed` still distinguishes them. [LangGraph entry and end nodes](https://docs.langchain.com/oss/python/langgraph/graph-api#end-node)

![START leads through model, write, and test. A pass visits preview before END. A failure returns to model if a repair remains, or reaches END if the limit is exhausted.](../assets/04-first-graph.svg#en)

_Figure 1. Model, write, and test each have a node. The decision reads the test result and repair count to select a preview, another repair, or the end._

For the route to select `preview`, it must see the latest passing result. Suppose the endpoint has already been repaired once. The test node should change `Result` from fail to pass and leave `RepairCount` at one. How can the node return exactly that change? [Article 05](05-state-and-update.md) follows an update from the test node to the caller.

Run `go run main.go -scenario=graph` in the [example directory](../code/graph-semantics/). The shared example prints its original Chinese output.
