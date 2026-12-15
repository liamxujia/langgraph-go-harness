---
id: "state-and-update"
number: "05"
unit: "2"
unit_title: "Following a Graph Execution"
title: "Reading State and Returning Only What a Node Changed"
author: "Liam Xu"
language: "en"
status: "draft"
review_status: "editorial-draft"
code_status: "verified-local-example"
code_verified_at: "2026-09-30"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# Reading State and Returning Only What a Node Changed

Building a Reliable Agent Harness in Go · Article 05 · [Unit contents](README.md) · [中文原文](../zh/05-state-and-update.md)

The order endpoint has been repaired once. The builder runs the test again, and this time it passes. The state still says `RepairCount=1`, which is correct, but its test output describes the failure from before the repair. The test step needs to replace that result so the next decision sees the pass.

In the builder’s [`runGraph`](../../01-agent-and-harness/code/control-flow/main.go#L128), the assignment `state.Result = result` replaces the test result and leaves `state.RepairCount` at one. If we extract the test step into a separate node, what should it return so the caller updates only `Result`?

## What a whole-state replacement loses

To isolate the update, keep the test result and repair count and add a list of check reports. The full builder still has model input and file requests, but we can follow this change with a smaller state.

```go
type TestResult struct {
	Passed bool
	Output string
}

type State struct {
	Result      TestResult
	RepairCount int
	Reports     []string
}
```

Suppose the test node returns `State{Result: result}` and its caller replaces the old state with that value. The new `RepairCount` has the Go zero value for an integer, zero. The existing `Reports` disappear too. The node meant to change one result and has overwritten data it never processed.

Copying the input state before changing it would avoid that loss in this particular example. Now imagine two nodes both start from the same old state and return complete copies. The caller still has to decide which fields contain new results and which simply echo the old values. Returning every field leaves that question unanswered.

We’ll give the node a distinct return type called `Update`.

```go
type Update struct {
	Result      *TestResult
	RepairCount *int
	Reports     []string
}
```

`State.Result` holds the current test result. `Update.Result` is a pointer to a `TestResult`. The zero value of a pointer in Go is `nil`. If the node omits `Result` from its update, the caller sees a nil pointer and retains the old result. If the pointer refers to a new result, the caller replaces the old result with that value.

`Update.RepairCount` is a `*int` because zero is a meaningful count. Starting with a count of one, `Update{}` leaves the pointer nil and the count at one. To reset it, a node can set `zero := 0` and return `Update{RepairCount: &zero}`. The pointer is present, so the caller reads its value and writes zero into the next state.

`Reports` follows another rule. It contains the reports produced by this update, which the caller appends to the existing list. An empty list adds nothing. Clearing all reports would need a separately defined operation. We’ll look more closely at these field-specific rules in the article on reducers.

## Returning a test result to the caller

In the builder, [`runTests`](../../01-agent-and-harness/code/control-flow/main.go#L47) executes `go test` to obtain an endpoint result. In this experiment we supply a fixed passing result, `passed`, to see what happens when a node returns only `Update{Result: &passed}`.

[`demoUpdate`](../code/graph-semantics/main.go#L194) passes the old state and the update to `applyUpdate`, obtaining a new state called `after`. It then starts twice from that same `after` to compare omitting `RepairCount` with explicitly setting it to zero.

```go
func demoUpdate() {
	before := State{Result: TestResult{Passed: false, Output: "缺少 id"}, RepairCount: 1}
	passed := TestResult{Passed: true, Output: "ok"}
	after := applyUpdate(before, Update{Result: &passed})
	fmt.Printf("更新：原结果=%q，新结果=%q，修复次数=%d\n", before.Result.Output, after.Result.Output, after.RepairCount)
	unchanged := applyUpdate(after, Update{})
	zero := 0
	reset := applyUpdate(after, Update{RepairCount: &zero})
	fmt.Printf("省略 RepairCount：%d；显式写入 0：%d\n", unchanged.RepairCount, reset.RepairCount)
}
```

Running the example prints the old and new results, followed by the two counts.

```text
更新：原结果="缺少 id"，新结果="ok"，修复次数=1
省略 RepairCount：1；显式写入 0：0
```

The old state, `before`, still contains `缺少 id` (“missing id”). In `after`, the new result is `ok`. Both counts remain one because updating the test result left the count untouched. On the second line, omitting the count preserves one, whereas passing `&zero` gives the caller an explicit zero to apply.

`Result` follows the same presence rule. If a node returns `&TestResult{Passed: false}`, it has supplied a new failing result. The caller replaces the entire `TestResult`, so the omitted `Output` takes its zero value, the empty string. The previous output is gone.

LangGraph nodes can also return a partial state update. In a Python dictionary, the presence of a key already distinguishes an omitted field from a supplied one. Optional fields give our Go struct a way to express that distinction. [LangGraph state updates](https://docs.langchain.com/oss/python/langgraph/use-graph-api)

## Applying the update

Here is `applyUpdate`. It accepts the old state and an update and returns the next state.

```go
func applyUpdate(state State, update Update) State {
	next := state
	next.Reports = append([]string(nil), state.Reports...)
	if update.Result != nil {
		next.Result = *update.Result
	}
	if update.RepairCount != nil {
		next.RepairCount = *update.RepairCount
	}
	next.Reports = append(next.Reports, update.Reports...)
	return next
}
```

The assignment `next := state` starts by copying the existing fields. The two conditionals then replace only the single-valued fields present in the update. Finally, the function appends the new reports to `next.Reports` and returns the resulting state.

Why copy `Reports` separately after copying the struct? A Go slice refers to an underlying array. Copying its header can leave the two slices sharing storage, and a change through one slice can be visible through the other. `append([]string(nil), state.Reports...)` gives the existing elements separate storage before the new reports are appended. [Go slices and their underlying arrays](https://go.dev/blog/slices-intro)

That copy works for this particular state. The slice contains strings and the other fields here have value semantics for our purposes. If we later add a map, pointer, or nested mutable value, we must check which storage it shares. A struct assignment alone cannot deep-copy an arbitrary state.

Before the test node runs, it sees the previous failure in `State.Result`. After the retest passes, it returns `Update{Result: &passed}`. The caller applies that update and passes the resulting state to the route. The route now reads `Result.Passed == true` and can select the preview.

If we split the order-field check and response-status check into two nodes, the caller will receive two updates. It can append a report from each. If both nodes ask to replace `Result` in the same round, the caller can detect the conflict before applying either update. If we later need to trace a report to a particular check, we can record the node name alongside the update when it arrives.

For now, supplying only `Result` replaces the test result, preserves the repair count of one, and retains every existing report. A failed test raises a further question: how do we choose the next node and record the repair about to start? The [next article](06-edges-and-command.md) follows that decision using edges and a command.

The [companion README](../code/graph-semantics/README.md#运行) gives the run command and shows how to check preservation of the input and an explicit zero update.

Run `go run main.go -scenario=update` in the [example directory](../code/graph-semantics/). The shared example prints its original Chinese output.
