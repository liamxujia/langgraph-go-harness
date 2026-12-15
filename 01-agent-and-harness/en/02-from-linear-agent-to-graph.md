---
id: "from-linear-agent-to-graph"
number: "02"
unit: "1"
unit_title: "How an Agent Harness Runs a Task"
title: "Drawing an Agent’s Control Flow: Tool Calls, Branches, and Loops"
author: "Liam Xu"
language: "en"
status: "draft"
review_status: "editorial-draft"
code_status: "verified-local-example"
code_verified_at: "2026-09-25"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# Drawing an Agent’s Control Flow: Tool Calls, Branches, and Loops

Building a Reliable Agent Harness in Go · Article 02 · [Unit contents](README.md) · [中文原文](../zh/02-from-linear-agent-to-graph.md)

The builder can now repair the coffee app’s order endpoint using feedback from a test. We’ll keep the same program and give each operation a name. Calling the model, writing a file, and running a test become steps, and “what runs next?” becomes a rule we can inspect.

Most of the time one step follows another in sequence. A failed test can take execution back to an earlier step. Drawing the steps and transitions shows how the branches and the loop fit into a single graph.

## Following one run

In a successful repair, the builder generates the endpoint, writes the file, and runs the test. After the test finds a problem, it calls the model again, writes the revision, and retests.

![The initial generation, write, and test lead to a failure. The second model call receives the source and failure output, and the second write and test succeed.](../assets/02-execution-trace.svg#en)

_Figure 1. Read the first attempt down the left column and the repair down the right. Both model boxes are calls to the same function._

Generating the endpoint and revising it use the same model function. The first input mainly contains the requirement. The second also contains the current code and the failed test output. The file tool and test each run twice, against different versions of the source.

We’ll call the steps `model`, `write`, and `test`. The last step compiles the endpoint and runs its test. Following Figure 1 gives us a record of this execution: `model → write → test → model → write → test → done`.

Had the first generation been correct, the builder could have finished after the first test. If every revision failed, it would eventually have to report failure. The test result and the number of repairs still available determine which step comes next.

## Giving the next step a value

The type `Step` represents an execution position. Its first three values name operations. The last two name the successful and unsuccessful exits.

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

Each step also needs information produced earlier. A single `State` can hold the model input, pending write, most recent test result, and repair count.

```go
type State struct {
	Input       ModelInput
	Request     WriteRequest
	Result      TestResult
	RepairCount int
}
```

Three types come from the previous experiment. [ModelInput](../code/control-flow/main.go#L60) holds the requirement, current source, and previous test output. [WriteRequest](../code/control-flow/main.go#L20) holds a path and contents. [TestResult](../code/control-flow/main.go#L42) holds the pass flag and command output.

Suppose the model returns a request to write the endpoint to `order.go`. The program puts that request in `state.Request`. The write step reads its `Path` and `Content` and updates the named file. The request has to survive the transition between steps.

After a test, the program stores its result in `state.Result`. If the endpoint rejected the request because it lacked `id`, `Passed` is false and `Output` contains the failure. The next decision reads the flag and repair count. When another repair is allowed, the output goes into the next model input.

Only one step runs at a time here. The current step can update this local struct before its successor reads it. The next test overwrites `Result`, so a later step sees the most recent result. Reconstructing every earlier result would require a separate history.

We can extract the decision after the test into `afterTest`.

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

The function reads an existing result and returns an execution position. A pass finishes the task. A failure with no repairs left takes the failure exit. Any other failure returns to the model step.

The order of those checks matters on the final permitted repair. If that repair succeeds, the builder should accept the result even though the counter has reached its limit. The limit controls whether another repair may start.

## Driving the loop with an execution position

The function that runs the steps is [`runGraph`](../code/control-flow/main.go#L128). Its arguments include a [Model](../code/control-flow/main.go#L107), [Tools](../code/control-flow/main.go#L109), and a repair limit. It returns the final state, a record of the positions visited, and an error.

Start with generation and writing. This excerpt keeps the loop and `switch` from the full function. Comments stand in for branches we’ll examine in the next excerpt. The source link above contains the runnable function.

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
		// The test, done, failed, and unknown-step branches follow in the next excerpt.
		}
	}
}
```

Initially `next` is `StepModel`. Before executing a branch, the loop appends that position to `trace`. This in-memory slice tells the caller where execution went. A `write` entry means the builder entered the write step. The returned error tells us whether the write succeeded. The current model input, write request, and latest test result live in `state`, while `trace` records positions.

The model branch puts its result in `state.Request`. The write branch sets `next` to `StepTest` only after a successful write. If `tools.Write` returns an error, the function returns immediately. Running a test at that point could check an old file.

The rest of the same function handles testing, preparing a repair, and either exit. Here the comments stand in for the model and write branches we have just seen.

```go
func runGraph(model Model, tools Tools, maxRepairs int) (State, []Step, error) {
	// Initial state, argument checks, and next := StepModel appear above.
	for {
		// Record the execution position as shown above.
		switch next {
		// The model and write branches appear above.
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

In the test branch, [`tools.Test`](../code/control-flow/main.go#L124) calls [`runTests`](../code/control-flow/main.go#L47) to execute `go test`. A failing assertion returns a result with `Passed=false` and command output. Failure to start the command returns an `error` and ends the run. Otherwise, `afterTest` selects the next position. If it selects the model, the builder reads back `order.go`, adds the current source and failure output to `state.Input`, and increments the repair count. `StepDone` returns success, while `StepFailed` returns an error reporting that the task is unfinished.

[Figure 2 of the first article](../assets/01-builder-loop.svg#en) shows the whole repair loop. Here we can isolate `afterTest`. It reads the result and repair count from `State` and returns a `Step`.

![afterTest returns StepDone on a pass, StepModel when a repair remains, and StepFailed when the allowance is exhausted.](../assets/02-after-test-routing.svg#en)
_Figure 2. Routing after a test. Returning StepModel revisits the existing model step. Write errors and failures to start the command return directly before reaching this decision._

Each transition in the first two figures corresponds to a specific operation in the code.

| What the graph shows | What the program does |
|---|---|
| Run the model | The StepModel branch calls `model(state.Input)` and saves the write request. |
| Write after generation | The branch sets `next` to `StepWrite`. The next iteration performs the write. |
| Test after a successful write | Only a successful `tools.Write` sets `next` to `StepTest`. |
| Finish on a pass | `afterTest` returns `StepDone`. The next iteration returns the state, trace, and `nil`. |
| Repair after a failure | `afterTest` returns `StepModel`. The builder updates the input and increments the repair count. |
| Stop when the allowance is exhausted | `afterTest` returns `StepFailed`. The next iteration returns an unfinished-task error. |

## Folding repeated branches into a loop

With at most two repairs, the builder can test at most three times, including the first generation. Draw each attempt separately and the result is a tree. A pass ends the first attempt. A failure leads to a second attempt and, if that fails too, to a third.

![A tree with one initial attempt and up to two repairs. A passing test finishes the task. A failing test leads to the next available attempt.](../assets/02-unrolled-repairs.svg#en)
_Figure 3. The tree with two repairs allowed. All three attempts invoke the same test program, each time against the source just written._

Each additional repair adds another copy of the model, write, and test steps to the tree. We can use one `StepModel`, one `StepWrite`, and one `StepTest` instead. Let the test step point back to the model when the test fails and a repair remains. The tree in Figure 3 is acyclic. Adding that return edge gives us the directed cycle in Figure 4.

![A return edge leads from a failed test to the model when a repair is available. A pass finishes the task, and an exhausted repair allowance takes the failure exit.](../assets/02-cyclic-control-flow.svg#en)

_Figure 4. The return edge lets execution visit the same model node more than once. State carries the repair count._

Reusing a node still requires retaining the count and the context. One `model` node can yield several `model` entries in the trace. The first call may have just the requirement. The next has the source and failure output. `State` supplies that new input, and `trace` shows that execution returned from the test to the model and went through a second write and test. The same graph can therefore produce several distinguishable paths.

## Calling the coding and testing loop as a subgraph

Work on the menu, the order endpoint, and the staff page may all require generation, writing, testing, and repairs. We could package that process as a subgraph. The parent would supply the requirement for this invocation, which files may change, and which tests to run.

One invocation might repair `order.go` and run the endpoint test. If the owner later changes both the menu and the price calculation, the parent could invoke the process twice: once with the menu file and menu tests, then with the endpoint and price tests. The rules stay the same while the files and tests change. Here the subgraph describes a reusable development process. The menu and the order endpoint are features being developed.

![The parent calls the coding and testing subgraph. On return, the parent stops if the task is unfinished or continues if it is complete.](../assets/02-subgraph-return.svg#en)
_Figure 5. The subgraph contains generation, writing, testing, and repair. Its result determines what the parent does next._

The parent waits for the subgraph to return. On completion, it receives information about the changed files and the test result and can schedule the next development step. If the repair allowance runs out, the parent gets a failure and stops. The subgraph still needs its own inputs, test result, and repair count. They now belong to a specific invocation.

LangGraph supports composing a subgraph into a parent graph. If the two share state fields, a compiled subgraph can serve directly as a node. With different input and output schemas, a parent node can map the input, invoke the subgraph, and map its result back. We’ll implement that boundary in a later example. [LangGraph subgraphs](https://docs.langchain.com/oss/python/langgraph/use-subgraphs)

## From control flow to a graph runtime

We now have three parts working together.

| Concept | Its role in this example |
|---|---|
| State | Holds the model input, pending write, latest test result, and repair count for later steps. |
| Node | The model node produces a request, the write node updates a file, and the test node runs a command and collects its result. |
| Edge | Generation leads to writing. A successful write leads to testing. The test result leads to completion, repair, or failure. |

LangGraph’s Graph API describes these relationships using state, nodes, and edges. In a typical StateGraph, nodes read state and return updates. The runtime merges the updates according to the declared rules, and fixed or conditional edges identify successors. [LangGraph Graph API](https://docs.langchain.com/oss/python/langgraph/graph-api)

Our Go program uses a sequential `switch`. The function contains both the operations and their transition rules, and it updates local state directly. It can branch and loop. Node registration, merging updates, parallel scheduling, and persistence are still ahead. Once work on the order endpoint, menu, and staff page needs the same execution rules, we can extract them into a graph runtime.

The [next article](03-runtime-framework-and-harness.md) follows one file change across the model, tools, and runtime, then examines what happens when a write request is rejected.

The [companion README](../code/control-flow/README.md) lists the commands and the test results for each execution path.

Run `go run main.go -model=repair` in the [example directory](../code/control-flow/). The shared example prints its original Chinese output.
