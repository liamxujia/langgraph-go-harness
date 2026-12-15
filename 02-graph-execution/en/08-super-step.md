---
id: "super-step"
number: "08"
unit: "2"
unit_title: "Following a Graph Execution"
title: "Super-steps: What Parallel Nodes Can See and When Updates Take Effect"
author: "Liam Xu"
language: "en"
status: "draft"
review_status: "editorial-draft"
code_status: "verified-local-example"
code_verified_at: "2026-12-09"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# Super-steps: What Parallel Nodes Can See and When Updates Take Effect

Building a Reliable Agent Harness in Go · Article 08 · [Unit contents](README.md) · [中文原文](../zh/08-super-step.md)

The builder is about to check the order field and response status against the same version of the endpoint. Neither check needs the other’s result, so both can start from the same input. After they pass, we want both reports to appear below the order form. When should the builder hand those reports to `preview`?

We’ve defined how to append a report. We still need to decide when the append becomes visible. If we update state as soon as one check returns, a later check may read the new report. If we collect the whole batch before merging, both checks see the state from the beginning of the round. That choice changes the information a node can use.

## Dividing graph execution into rounds

In our earlier `firstGraph`, the path `model → write → test` takes three rounds to generate, write, and test the code. A pass selects `preview` for the fourth round and then reaches `END`. A failure with a repair remaining selects `model` for the fourth round instead. [Graph definition and test route](04-from-rungraph-to-langgraph.md)

Here, `demoRound` starts at the checks and follows the case where both pass. The field check and the status check run in the first round. Each reads an empty `Reports` list and returns one report in `Update.Reports`. At the end of the round the reducer appends them both.

The second round uses the existing `preview` node. It reads the merged `State.Reports` and lists each report below the form.

LangGraph calls an execution round like this a **super-step**. Nodes selected for the same super-step can work in parallel. Their updates become visible to subsequent steps. The underlying runtime plans the work for a step, executes it, and then updates state. [LangGraph runtime](https://docs.langchain.com/oss/python/langgraph/pregel)

![Both checks read an empty report list at the start of the round. After the merge, the preview in the next round lists both reports below the form.](../assets/08-super-step.svg#en)

_Figure 1. The checks read their input during round one. The runtime applies both updates at the boundary. The preview reads the merged state in round two._

The figure shows when state becomes visible. Even if the field check finishes first, its report does not become new input for the status check in the same round. If the status check needs that report, the graph should place it in a later step.

## Observing what each check actually read

We want the read counts to be directly observable, so the checks return fixed reports instead of starting real endpoint tests. We use [Article 05’s State and Update](05-state-and-update.md#what-a-whole-state-replacement-loses). `State.Reports` holds existing reports, while `Update.Reports` carries just the additions. A check is a function that takes a state and returns an update.

```go
type Check func(State) Update
```

In [`demoRound`](../code/graph-semantics/main.go), each check prints the number of reports it saw before returning a new one. The parameter `snapshot` is the input that particular invocation received.

```go
checkField := func(snapshot State) Update {
	fmt.Printf("字段检查：读到 %d 条报告\n", len(snapshot.Reports))
	return Update{Reports: []string{"订单字段检查：通过"}}
}
checkStatus := func(snapshot State) Update {
	fmt.Printf("响应状态检查：读到 %d 条报告\n", len(snapshot.Reports))
	return Update{Reports: []string{"响应状态检查：通过"}}
}
```

## Running the checks in goroutines

A direct call to `checkField(state)` has to return before its caller can execute the next line. A Go `go` statement starts a **goroutine**, allowing the called function to execute independently as the caller continues. After starting the field check, `runRound` can start the status check. [Go statements in the language specification](https://go.dev/ref/spec#Go_statements)

The call `runRound(state, checkField, checkStatus)` puts both checks into one round. The variadic parameter `checks ...Check` accepts zero or more functions. Inside `runRound`, `checks` is a slice of type `[]Check`. The loop starts a goroutine for each entry.

```go
func runRound(state State, checks ...Check) (State, []Update, error) {
	updates := make([]Update, len(checks))
	var wg sync.WaitGroup
	wg.Add(len(checks))
	for i, check := range checks {
		snapshot := state
		snapshot.Reports = append([]string(nil), state.Reports...)
		go func() {
			defer wg.Done()
			updates[i] = check(snapshot)
		}()
	}
	wg.Wait()
	next, err := applyRoundUpdates(state, updates)
	return next, updates, err
}
```

Each check gets a copy of the state and report list from the start of the round. The field check puts its returned update in `updates[0]`, and the status check writes `updates[1]`. Only after both goroutines finish and `wg.Wait()` returns does the caller pass the updates to `applyRoundUpdates`. [The merge function from Article 07](07-reducer-semantics.md#merging-one-round-of-updates)

Starting from `State{}`, `demoRound` passes both functions to `runRound`.

```go
state := State{}
next, updates, err := runRound(state, checkField, checkStatus)
if err != nil {
	panic(err)
}
fmt.Printf("轮末：收集 %d 个 Update，合并后有 %d 条报告\n", len(updates), len(next.Reports))
```

In the run shown here, the status check printed its count first. [Run the round scenario](../code/graph-semantics/README.md#运行)

```text
响应状态检查：读到 0 条报告
字段检查：读到 0 条报告
轮末：收集 2 个 Update，合并后有 2 条报告
```

The range loop starts the field check first, following slice index order. Once both goroutines are runnable, the status check can print first. Whichever prints first, each reports seeing zero entries. Only after both updates have been merged into `next.Reports` does the program print the end-of-round line: two updates collected and two reports in state.

## Passing the merged state to the next round

After the first round returns `next`, `demoRound` calls `runRound` again, this time with `next` and `previewOrderForm`, the function for `preview`. The node wraps each report in an HTML `<li>` and returns the form and list together as a single addition to `Update.Reports`. [Preview function](../code/graph-semantics/main.go#L156)

```go
final, _, err := runRound(next, previewOrderForm)
if err != nil {
	panic(err)
}
fmt.Println(final.Reports[len(final.Reports)-1])
```

At the end of round two, the first two entries of `final.Reports` are the original check reports. The last entry is the generated preview. Printing it shows an 18-yuan Americano button followed by the passing field and status checks.

```html
<form action="/orders" method="post"><button name="product_id" value="americano">美式 18 元</button></form>
<ul><li>订单字段检查：通过</li><li>响应状态检查：通过</li></ul>
```

In both calls, `demoRound` explicitly selects the nodes for the round. Here are the inputs and updates side by side.

| Round | Nodes | Reports visible to each node | Updates returned | Reports after merging | Next |
|---|---|---|---|---|---|
| 1 | Field and status checks | Empty for both | One report each | Two check reports | `preview` |
| 2 | `preview` | Both check reports | One HTML preview | Two reports and the preview | None |

## What changes if we apply each update immediately?

For comparison, start from the same empty state and use the very same check functions, but call them in sequence.

```go
state = applyUpdate(state, checkField(state))
state = applyUpdate(state, checkStatus(state))
```

After the first line, `state.Reports` already contains one report. The status check on the second line therefore reads a count of one. The two reports may both end up in the list, but the second node received a different input.

That ordering is useful when the second step really depends on the first. It does not reproduce two nodes reading one round’s input. The companion test records what the nodes actually saw: collecting both updates before merging gives `0, 0`, while applying each immediately gives `0, 1`. An assertion on just the final report count would miss the difference.

Even a lock around shared state would allow the later reader to see a report if the earlier writer applied it immediately. Here, both goroutines take their input from the start of the round, and the caller waits before applying either update. The snapshot covers `State`. If the checks also read files from disk, the builder must give them the same file version too.

## A failed merge stops the preview

One report from each check can be appended to `Reports`. Now suppose both updates also supply a `Result`. Even if both say “passed,” the merge rejects them: `Result` accepts just one write per round.

The checks have both finished, but on this error `runRound` returns the initial state as `next`. Neither new report has been applied. The error reaches `panic(err)` in `demoRound`, ending execution at the first round boundary. The second round never starts. An explicit edge leads to `END` in the earlier graph. A merge error does not take that edge.

In Python LangGraph, the corresponding conflict raises `InvalidUpdateError` from `graph.invoke(...)`. Catching the exception in the caller does not advance the invocation past the failed step. In the successful example here, each check returns only a report, so the merge can append both for the preview in the next round. [LangGraph concurrent writes](https://docs.langchain.com/oss/python/langgraph/errors/INVALID_CONCURRENT_GRAPH_UPDATE)

So far `demoRound` chooses the nodes in each round directly. To have a runtime follow graph edges and pick successors, we first need to check that each edge points to a registered node. The next article takes up that check during graph compilation.

## Companion code

- [Articles 04–08: graph definitions, updates, routing, merging, and execution rounds](../code/graph-semantics/README.md)
- [Articles 02–03: real file writes and endpoint test traces](../../01-agent-and-harness/code/control-flow/README.md)

Run `go run main.go -scenario=round` in the [example directory](../code/graph-semantics/). The shared example prints its original Chinese output.
