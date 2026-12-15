---
id: "reducer-semantics"
number: "07"
unit: "2"
unit_title: "读懂一次图执行"
title: "Reducer 决定状态如何合并：覆盖、追加与冲突"
author: "Liam Xu"
language: "zh-CN"
status: "draft"
review_status: "editorial-draft"
code_status: "verified-local-example"
code_verified_at: "2026-09-30"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# Reducer 决定状态如何合并：覆盖、追加与冲突

系列：用 Go 语言构建可靠的 Agent Harness · 第 07 篇 · [本单元目录](README.md)

构建器再次测试修复后的订单接口，取得了新的结果。此时，State 中的 `Result` 应当保存最近一次测试，旧的失败结果可以被覆盖。同一份接口代码还要接受字段检查和响应状态检查。要在点单表单预览里看到两项结果，构建器就得把两条报告都保留下来。

把字段检查的报告写进列表以后，再用响应状态检查的报告覆盖它，就只能看见最后一项。反过来，把每次测试结果都追加起来，后面的路由又不能直接用一个 `Result.Passed` 判断最近测试是否通过。字段保存什么信息，决定了它怎样接收更新。

## 从覆盖结果到追加报告

前面的实验已经定义了三项状态：`Result` 保存最近测试结果，`RepairCount` 保存修复次数，`Reports` 保存检查报告。节点通过 `Update` 交回本次的结果，类型见[State 与 Update](05-state-and-update.md#返回整份状态会丢掉什么)。

对于 `Result`，一次更新采用完整替换。例如，旧值是 `TestResult{Passed: false, Output: "缺少 id"}`，新值是 `TestResult{Passed: true, Output: "ok"}`，应用更新以后，状态只保留后者。这正符合“最近测试结果”的用途。

对于 `Reports`，我们希望保留旧列表，再加上本次新增内容。第 05 篇的 `applyUpdate` 已经用 `append` 实现了这条规则。接收字段的旧值和本次更新、计算新值的函数，称为 Reducer。把规则写成关系式，可以分别读成：

```text
覆盖：新测试结果 = 本次交回的测试结果
追加：新报告列表 = 已有报告列表 + 本次新增报告
```

LangGraph 按状态中的键分别设置 Reducer；没有显式指定时采用覆盖。因而一个列表字段也不会仅仅因为类型是列表就自动追加，需要明确声明合并方式。[LangGraph Reducer 说明](https://docs.langchain.com/oss/python/langgraph/graph-api#reducers)

`Reports` 里已经有一条“开始检查”的记录。下面用两份预设的 `Update` 模拟订单字段检查和响应状态检查各交回一条报告。

```go
state := State{Reports: []string{"开始检查"}}
updates := []Update{
	{Reports: []string{"订单字段检查：通过"}},
	{Reports: []string{"响应状态检查：通过"}},
}
```

## 两个节点都写单值字段时怎么办

假设订单字段检查通过，响应状态检查失败。如果两个节点都把各自的结论写入 `Result`，应该保留哪一个？

如果简单地依次覆盖，排在后面的更新就决定最终值。但是，列表中的先后没有表达“整个接口是否通过”的规则。即使给赋值操作加锁，避免两个写入同时改内存，也仍然没有说明应该采用哪项结论。

这与同一个测试节点修复前后各写一次不同。后者发生在两个先后执行的轮次，后一次确实代表更新的测试；前者的两个结果属于同一批工作，没有“后一轮比前一轮新”的关系。这里先把一起收集、一起合并的工作称为一轮，下一篇会说明运行时怎样划分它。

在 LangGraph 中，如果没有为字段指定 Reducer，两个节点在同一轮更新这个字段，就会触发 `INVALID_CONCURRENT_GRAPH_UPDATE`。[LangGraph 同轮更新冲突](https://docs.langchain.com/oss/python/langgraph/errors/INVALID_CONCURRENT_GRAPH_UPDATE)

Go 示例也让 `Result` 和 `RepairCount` 各自每轮最多接收一份更新。两项检查的报告可以分字段保存，本例选择把它们逐份追加到同一个 `Reports` 列表里。

如果要自动汇总，每份报告可以用 `Name` 记录检查名称，用 `Passed` 记录是否通过。订单字段检查和响应状态检查都通过，整体才算通过。

## 一轮更新怎样合并

Go 示例定义了 `applyRoundUpdates`，把本轮各节点交回的 `Update` 应用到轮初 `State` 的副本 `next` 中。合并成功时，函数返回 `next`。如果发现两个节点都写了 `Result` 或都写了 `RepairCount`，它就返回原状态和错误。[合并函数源码](../code/graph-semantics/main.go#L112)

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

两个布尔变量记录当前这轮是否已经收到对应字段的写入。它们在每次调用开始时都为 `false`，不会阻止下一轮再次更新同一字段。即使本轮第二个节点交回的值与第一个完全一样，本例仍然拒绝第二次写入：规则检查的是写入数量，不是值是否不同。

实验函数 `demoReducer` 把前面准备的 `state` 和两份报告更新交给 `applyRoundUpdates`。合并成功后，它打印 `next.Reports`。[示例源码](../code/graph-semantics/main.go#L225)

```go
next, err := applyRoundUpdates(state, updates)
if err != nil {
	panic(err)
}
fmt.Printf("合并：%s\n", strings.Join(next.Reports, " | "))
```

初始的“开始检查”保留在列表第一项，两份更新依次追加在后面，因此输出为：

```text
合并：开始检查 | 订单字段检查：通过 | 响应状态检查：通过
```

再准备两份 `Result` 更新。实验用输出文字 `A`、`B` 区分它们；这里不关心两项测试的具体结论，只观察同时写入一个字段会发生什么。下面的调用仍传入最初只有“开始检查”的 `state`：

```go
a, b := TestResult{Output: "A"}, TestResult{Output: "B"}
_, err = applyRoundUpdates(state, []Update{{Result: &a}, {Result: &b}})
fmt.Printf("冲突：%v\n", err)
```

`applyRoundUpdates` 把 `a` 写入 `next.Result`，并将 `resultWritten` 设为 `true`。处理 `b` 时，它发现本轮已经写过 `Result`，于是返回原状态和错误。`demoReducer` 用 `err` 接收这个错误并打印出来。

```text
冲突：同一轮有多个节点写入 Result
```

## 追加顺序会影响观察到的列表

在 Go 实验里，`updates[0]` 是订单字段报告，`updates[1]` 是响应状态报告。`applyRoundUpdates` 从头到尾遍历切片，每读到一份报告就追加到列表末尾。第二次调用传入 `[]Update{updates[1], updates[0]}`，所以这次先追加响应状态报告。[交换两份更新的代码](../code/graph-semantics/main.go#L236)

```text
交换更新顺序：开始检查 | 响应状态检查：通过 | 订单字段检查：通过
```

构图时，我们给订单字段检查节点取名 `a_fields`，给响应状态检查节点取名 `z_status`，再从同一个起点分别连到它们。LangGraph 在准备本轮任务时，根据触发方式和节点名为每项检查生成**任务路径**。等两项检查都完成，运行时按这两条路径排列更新。两个节点都由固定边触发，路径中只有节点名不同，因此按字典序先追加 `a_fields` 的报告。[运行时生成任务路径的位置](https://github.com/langchain-ai/langgraph/blob/1.3.0/libs/langgraph/langgraph/pregel/_algo.py#L461) · [轮末应用更新的位置](https://github.com/langchain-ai/langgraph/blob/1.3.0/libs/langgraph/langgraph/pregel/_algo.py#L241)

在同一张图上只改变两个节点的完成先后，两份报告的顺序不变。把节点名改成 `z_fields` 和 `a_status`，仍让响应状态检查先完成，这次才是响应状态报告排在前面。LangGraph 的公开接口并不保证并行更新按节点名排列。如果页面要求订单字段报告始终在前，构建器应在展示时明确指定这个顺序。[LangGraph 并行分支与结果顺序](https://docs.langchain.com/oss/python/langgraph/graph-api-control-flow#run-graph-nodes-in-parallel)

## 追加空列表或重复报告时会怎样

从已有三条报告的同一份状态出发，实验分别调用两次 `applyUpdate`。一次传入空列表，另一次传入已经收录的订单字段检查报告。[两次调用的源码](../code/graph-semantics/main.go#L241)

```text
追加空列表后 3 条；重复追加字段报告后 4 条
```

两次调用都保留了原来的三条报告。第二次调用后，“订单字段检查：通过”出现了两次，因为 `append` 会逐条追加，即使报告内容完全相同。

现在，两项检查的报告可以按约定合并，单值字段的冲突也会显式失败。不过，第二项检查运行时，应不应该已经看见第一项交回的报告？[下一篇](08-super-step.md)会沿一次完整轮次，说明节点读取输入、收集更新和产生下一份状态的先后关系。

[配套 README：覆盖、追加与冲突实验](../code/graph-semantics/README.md#运行)列出报告合并、顺序交换、空更新和重复追加的运行输出。
