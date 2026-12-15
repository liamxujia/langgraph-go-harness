---
id: "edges-and-command"
number: "06"
unit: "2"
unit_title: "Following a Graph Execution"
title: "Connecting Nodes with Edges and Returning an Update with Command"
author: "Liam Xu"
language: "en"
status: "draft"
review_status: "editorial-draft"
code_status: "verified-local-example"
code_verified_at: "2026-11-29"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# Connecting Nodes with Edges and Returning an Update with Command

Building a Reliable Agent Harness in Go · Article 06 · [Unit contents](README.md) · [中文原文](../zh/06-edges-and-command.md)

The builder writes the order endpoint and immediately runs its test. The first run fails with `缺少 id` (“missing id”). This task permits one repair, so the builder should return to the model. How do we represent the path from writing to testing, and from a failed test back to the model?

## Choosing the next step with fixed and conditional edges

A connection from one node to another is an edge. A successful write always leads to a test in this workflow, so we can connect `write` to `test` when we build the graph. This is a **fixed edge**. In `firstGraph`, the entry `{From: "write", To: "test"}` in `GraphDefinition.Edges` establishes both ends of that connection. [Fixed edges in the definition](../code/graph-semantics/main.go#L54)

The successor of `test` depends on a result that only becomes available during execution. A pass leads to `preview`. A failure returns to `model` while a repair remains and goes to `END` when the allowance runs out. This is a **conditional edge**. The Go example registers a routing function in `Routes["test"]`. The caller passes it the state containing the latest result. [Registering the route](../code/graph-semantics/main.go#L60) · [Decision after a test](../code/graph-semantics/main.go#L79)

The registered function calls `routeAfterTest(state, maxRepairs)`. The caller supplies the current state. The repair limit was captured when the graph was defined.

```go
func routeAfterTest(state State, maxRepairs int) string {
	if state.Result.Passed {
		return "preview"
	}
	if state.RepairCount >= maxRepairs {
		return END
	}
	return "model"
}
```

LangGraph calls a connection with a predetermined destination a normal edge. A conditional edge uses a routing function to read state and select what should run next. [Edges in LangGraph](https://docs.langchain.com/oss/python/langgraph/graph-api#edges)

## Which failures reach the route?

The missing-field message comes from an endpoint test that actually ran. What if the builder cannot even start `go test`? To see why that does not warrant a model repair, look at the test branch in the Go example that runs the real command. [Test branch in runGraph](../../01-agent-and-harness/code/control-flow/main.go#L146)

```go
result, err := tools.Test()
if err != nil {
	return state, trace, err
}
state.Result = result
next = afterTest(state, maxRepairs)
```

When the test reports `缺少 id`, `tools.Test()` returns the message in `result.Output` and sets `result.Passed` to false. The command ran and produced a result, so `err` is nil. The executor stores the result and invokes `afterTest`. If the environment cannot find `go`, the tool returns a startup error. The executor returns at the error check, its trace ends at `test`, and no repair has been used. [How the tool returns results and errors](../../01-agent-and-harness/code/control-flow/main.go#L47)

The graph experiment starts at the routing decision with the missing-field result already in `State`. Zero repairs have been used out of one, so `routeAfterTest(state, 1)` returns `"model"`. Someone also has to count that repair. In the earlier control-flow example, after `afterTest` selects the model, `runGraph` reads the file to repair and increments `state.RepairCount`. [Preparing a repair](../../01-agent-and-harness/code/control-flow/main.go#L153)

## Returning the new count and destination together

The function making the decision could return both the destination and the change to the count. Our Go example defines a `Command` with a `Goto` and an `Update` of the same type the test node uses. In `demoRoute`, the caller passes the state and repair limit to `decideAfterTest` and gets back a command. [Fields of Update](05-state-and-update.md#what-a-whole-state-replacement-loses) · [Source for decideAfterTest](../code/graph-semantics/main.go#L94)

```go
type Command struct {
	Update Update
	Goto   string
}

func decideAfterTest(state State, maxRepairs int) Command {
	next := routeAfterTest(state, maxRepairs)
	if next != "model" {
		return Command{Goto: next}
	}
	repairCount := state.RepairCount + 1
	return Command{Update: Update{RepairCount: &repairCount}, Goto: next}
}
```

On the first failure, `next` is `model`, so the function puts a pointer to the new count, one, in `Update.RepairCount`. The count in the input state is still zero. This excerpt from `demoRoute` shows when the caller adopts the new value. [Source for demoRoute](../code/graph-semantics/main.go#L205)

```go
state := State{Result: TestResult{Passed: false, Output: "缺少 id"}}
command := decideAfterTest(state, 1)
repairState := applyUpdate(state, command.Update)
fmt.Printf("开始修复：goto=%s，修复次数=%d\n", command.Goto, repairState.RepairCount)
```

```text
开始修复：goto=model，修复次数=1
```

The output’s `model` comes from `command.Goto`. Its count of one comes from applying the update to `repairState`. The attempt is recorded before the repair is scheduled. After printing these values the experiment supplies two possible results for the retest. [Run the route scenario](../code/graph-semantics/README.md#运行)

Compare this call with the conditional edge. First, `decideAfterTest` asks `routeAfterTest` for the destination. If the answer is `model`, it includes both that destination and the incremented repair count in the command returned to `demoRoute`. A LangGraph node can likewise return a `Command` that carries both a state update and a destination to the runtime. [Command in LangGraph](https://docs.langchain.com/oss/python/langgraph/graph-api#update-and-goto)

## Two outcomes after the same repair

Return to `repairState`, where the single available repair has been used. For the first outcome, suppose the endpoint still reports “missing id.” The experiment applies the failing result to the state before asking `decideAfterTest` what comes next.

```go
failed := TestResult{Passed: false, Output: "仍缺少 id"}
failedState := applyUpdate(repairState, Update{Result: &failed})
exhausted := decideAfterTest(failedState, 1)
```

Because `failedState.RepairCount` is already one, `exhausted.Goto` is `END`. For the second outcome, start from the same `repairState` and supply a passing test.

```go
passed := TestResult{Passed: true, Output: "ok"}
passedState := applyUpdate(repairState, Update{Result: &passed})
completed := decideAfterTest(passedState, 1)
```

Now `completed.Goto` is `preview`. From there the fixed edge leads to `END`. Placing both outcomes beside the original decision shows exactly when the count changes.

| State after the test, with one repair allowed | `Command.Goto` | `Command.Update.RepairCount` | Count after applying |
|---|---|---|---|
| First failure, zero repairs used | `model` | Pointer to one | 1 |
| Retest fails, one repair used | `END` | `nil` | 1 |
| Retest passes, one repair used | `preview` | `nil` | 1 |

Only the first row starts a repair. Both later decisions omit the count update, so the caller keeps one. A successful test can produce a preview even when the allowance is exhausted.

## Reading the outcome when both paths reach END

On the passing path, the test route selects `preview`, the preview node generates the form, and the task can finish. That is why `firstGraph` gives `preview` a fixed edge to `END` but leaves entry to `preview` conditional. In a LangGraph definition, adding a fixed `test → preview` edge as well would schedule the preview even when the test failed and the command selected `model`. Both repair and preview would run. [Diagram of the extra edge](../assets/06-routing.svg#en) · [Fixed edges in the example](../code/graph-semantics/main.go#L54) · [How Command interacts with static edges](https://docs.langchain.com/oss/python/langgraph/graph-api#update-and-goto)

The passing path is `test → preview → END`. The preview node’s update contains only `Reports`. Applied to `passedState`, it appends the form to the reports while `Result.Passed` remains true. [Update returned by the preview node](../code/graph-semantics/main.go#L156)

The exhausted failure path is `test → END`. Here `failedState.Result.Passed` is false and `Result.Output` still contains `仍缺少 id` (“id is still missing”). The end marker says that execution has finished on either path. The saved result tells the caller whether the test passed and what it reported.

If separate nodes check the order field and the response status, both may return reports. How can the caller keep both in `Reports`? The [next article](07-reducer-semantics.md) follows those two checks through a merge.

Run `go run main.go -scenario=route` in the [example directory](../code/graph-semantics/). The shared example prints its original Chinese output.
