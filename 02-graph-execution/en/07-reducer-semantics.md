---
id: "reducer-semantics"
number: "07"
unit: "2"
unit_title: "Following a Graph Execution"
title: "How Reducers Merge State: Replacement, Append, and Conflicting Writes"
author: "Liam Xu"
language: "en"
status: "draft"
review_status: "editorial-draft"
code_status: "verified-local-example"
code_verified_at: "2026-09-30"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# How Reducers Merge State: Replacement, Append, and Conflicting Writes

Building a Reliable Agent Harness in Go · Article 07 · [Unit contents](README.md) · [中文原文](../zh/07-reducer-semantics.md)

After a repair, the builder tests the order endpoint again. The `Result` field should keep the latest test and replace the earlier failure. We also want to check the order field and the response status against the same source version. To show both results under the order form, the builder must retain both reports.

Replacing the field report with the status report would leave only the second check visible. At the other extreme, appending every test result to a list would leave the route without a single `Result.Passed` to read for the latest test. The meaning of each field determines how it should accept updates.

## Replacing a result and appending a report

Our state contains three fields: `Result` for the latest test, `RepairCount` for the number of repairs, and `Reports` for the checks. Each node returns its changes in an `Update`. [State and Update types](05-state-and-update.md#what-a-whole-state-replacement-loses)

An update to `Result` replaces the value in full. If the old value is `TestResult{Passed: false, Output: "缺少 id"}` and the new one is `TestResult{Passed: true, Output: "ok"}`, only the latter remains in state. That is exactly what a field for the most recent result needs.

For `Reports`, we want to keep the existing list and add each new report. Article 05’s `applyUpdate` already used `append` for that. A function that combines an existing field value and an update to produce the next value is called a **reducer**. The two rules can be written as follows.

```text
Replace: next test result = incoming test result
Append: next reports = existing reports + incoming reports
```

LangGraph associates reducers with individual state keys. Without an explicit reducer the default behavior is replacement. Even for a list, appending requires declaring how the updates should be combined. [LangGraph reducers](https://docs.langchain.com/oss/python/langgraph/graph-api#reducers)

Start with one report that says “checks started.” Two fixed updates stand in for the reports returned by the order-field check and the response-status check.

```go
state := State{Reports: []string{"开始检查"}}
updates := []Update{
	{Reports: []string{"订单字段检查：通过"}},
	{Reports: []string{"响应状态检查：通过"}},
}
```

## Two nodes writing the same single-valued field

Suppose the order-field check passes and the response-status check fails. If both nodes put their own verdict in `Result`, which verdict should survive?

Applying the writes one after another would give the last one the final say. Their order in a list says nothing about whether the endpoint as a whole passed. A lock could keep the writes from racing in memory, but it still would not define the overall verdict.

This differs from one test node writing an initial failure and later a successful retest. Those writes belong to successive rounds, so the later one really is fresher. The two independent checks belong to the same batch. For now, call a set of updates collected and merged together a **round**. The next article shows when one round ends and another begins.

If two nodes update the same default single-valued field in one LangGraph step, the runtime reports `INVALID_CONCURRENT_GRAPH_UPDATE`. [LangGraph concurrent-update error](https://docs.langchain.com/oss/python/langgraph/errors/INVALID_CONCURRENT_GRAPH_UPDATE)

Our Go example also accepts at most one write per round to each of `Result` and `RepairCount`. The checks could have separate report fields, but here we retain their individual reports in one append-only list.

To derive an overall verdict, we could give each report a `Name` and a `Passed` flag and define an explicit rule: the endpoint passes only when both the order-field and response-status checks pass.

## Merging one round of updates

The Go function `applyRoundUpdates` applies the nodes’ updates to a copy of the start-of-round state called `next`. On success it returns that copy. If two nodes both write `Result`, or both write `RepairCount`, it returns the original state and an error. [Merge implementation](../code/graph-semantics/main.go#L112)

```go
func applyRoundUpdates(state State, updates []Update) (State, error) {
	next := state
	next.Reports = append([]string(nil), state.Reports...)
	resultWritten, repairCountWritten := false, false
	for _, update := range updates {
		if update.Result != nil {
			if resultWritten {
				return state, errors.New("同一轮有多个节点写入 Result")
			}
			next.Result = *update.Result
			resultWritten = true
		}
		if update.RepairCount != nil {
			if repairCountWritten {
				return state, errors.New("同一轮有多个节点写入 RepairCount")
			}
			next.RepairCount = *update.RepairCount
			repairCountWritten = true
		}
		next.Reports = append(next.Reports, update.Reports...)
	}
	return next, nil
}
```

Two booleans record whether the corresponding field has already received a write in this round. Each starts false on every invocation, so the next round can update the field again. Within one round, even two identical values constitute two writes and are rejected.

The `demoReducer` experiment passes the original state and the two report updates to `applyRoundUpdates`. After a successful merge it prints `next.Reports`. [Demo source](../code/graph-semantics/main.go#L225)

```go
next, err := applyRoundUpdates(state, updates)
if err != nil {
	panic(err)
}
fmt.Printf("合并：%s\n", strings.Join(next.Reports, " | "))
```

The original “checks started” entry stays at the front. The field-check report is appended next, followed by the status-check report. The program prints the following line.

```text
合并：开始检查 | 订单字段检查：通过 | 响应状态检查：通过
```

Now prepare two updates to `Result`, using `A` and `B` as distinguishable output strings. We only need to see what two writes to one field do, so the particular test verdicts do not matter. The caller again passes the original state containing just “checks started.”

```go
a, b := TestResult{Output: "A"}, TestResult{Output: "B"}
_, err = applyRoundUpdates(state, []Update{{Result: &a}, {Result: &b}})
fmt.Printf("冲突：%v\n", err)
```

The function writes `a` into the candidate’s `next.Result` and marks `resultWritten` true. On reaching `b` it sees the prior write and returns the original state plus an error. `demoReducer` prints the error, which says that multiple nodes wrote `Result` in the same round.

```text
冲突：同一轮有多个节点写入 Result
```

## Why append order is visible

In the Go experiment, `updates[0]` contains the field report and `updates[1]` the status report. The merge traverses the slice from beginning to end, appending each report. A second call supplies `[]Update{updates[1], updates[0]}`, so the status report now appears first. [Reversing the updates](../code/graph-semantics/main.go#L236)

```text
交换更新顺序：开始检查 | 响应状态检查：通过 | 订单字段检查：通过
```

For a comparison with LangGraph, name the field-check node `a_fields` and the status-check node `z_status`, and connect the same starting node to each. In the inspected 1.3.0 implementation, preparing work assigns each check a **task path** that reflects how it was triggered and its node name. Updates are ordered using those paths before they are applied. With both nodes triggered by fixed edges, their names distinguish the paths, putting the report from `a_fields` first in this example. [Task path construction in 1.3.0](https://github.com/langchain-ai/langgraph/blob/1.3.0/libs/langgraph/langgraph/pregel/_algo.py#L461) · [Applying updates in 1.3.0](https://github.com/langchain-ai/langgraph/blob/1.3.0/libs/langgraph/langgraph/pregel/_algo.py#L241)

Changing only which check finishes first leaves the report order unchanged in that graph. Rename the nodes `z_fields` and `a_status`, keep the status check finishing first, and its report now comes first too. Ordering concurrent updates by node name is not a public API guarantee. If the order field must always appear first on the page, the builder should explicitly order the reports for display. [LangGraph parallel branches and ordering](https://docs.langchain.com/oss/python/langgraph/graph-api-control-flow#run-graph-nodes-in-parallel)

## Empty updates and repeated reports

Start twice from the same state containing three reports. Apply an empty report list once, and apply the previously recorded field-check report once. [Both calls](../code/graph-semantics/main.go#L241)

```text
追加空列表后 3 条；重复追加字段报告后 4 条
```

Each call keeps the original three reports. The empty list leaves the total at three. The repeated report raises it to four, with “order-field check passed” appearing twice. A plain append takes each element as supplied.

We now have rules for retaining both reports and for rejecting conflicting single-valued writes. When the second check runs, though, should it be able to see the report returned by the first? The [next article](08-super-step.md) follows a full round through reading input, collecting updates, and making the next state visible.

The [companion README](../code/graph-semantics/README.md#运行) shows the output for merging, swapping the two updates, appending an empty list, and appending a duplicate.

Run `go run main.go -scenario=reducer` in the [example directory](../code/graph-semantics/). The shared example prints its original Chinese output.
