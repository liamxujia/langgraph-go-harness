---
id: "edges-and-command"
number: "06"
unit: "2"
unit_title: "读懂一次图执行"
title: "用 Edges 连接节点，用 Command 交回更新和去向"
author: "Liam Xu"
language: "zh-CN"
status: "draft"
review_status: "editorial-draft"
code_status: "verified-local-example"
code_verified_at: "2026-11-29"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# 用 Edges 连接节点，用 Command 交回更新和去向

系列：用 Go 语言构建可靠的 Agent Harness · 第 06 篇 · [本单元目录](README.md)

构建器把订单接口写进文件，随即运行测试。第一次测试失败，输出是“缺少 id”。这次任务允许修复一次，构建器接下来应该回到模型节点，请求修复。在图里，怎样表示从写入到测试、再从测试回到模型的这两段路径？

## 用固定边和条件边决定下一步

从一个节点到下一个节点的连接称为边，文件写入成功以后总要运行测试，所以在构图时就可以把 `write` 连到 `test`。这是一条**固定边**。Go 示例的构图函数 `firstGraph` 在 `GraphDefinition.Edges` 里写下 `{From: "write", To: "test"}`，起点和终点就都确定了。[图中的固定边](../code/graph-semantics/main.go#L54)

离开 `test` 走哪条边，要等这次测试有了结果才能决定。测试通过就进入 `preview`。测试失败时，还有修复机会就回到 `model`，机会用完就到 `END`。这是**条件边**。Go 示例在 `Routes["test"]` 里保存路由函数。调用方把已经写入测试结果的 `State` 传给它，随后它会选出这一次的去向。[测试路由的登记](../code/graph-semantics/main.go#L60) · [测试后的判断](../code/graph-semantics/main.go#L79)

登记在 `Routes["test"]` 里的函数会调用 `routeAfterTest(state, maxRepairs)`。`state` 是传入的状态，`maxRepairs` 是构图时给定的修复次数上限。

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

用 LangGraph 的术语说，`write → test` 这样预先定好去向的连接是普通边，由路由函数读取状态、选出下一步的连接是条件边。[LangGraph 的边](https://docs.langchain.com/oss/python/langgraph/graph-api#edges)

## 哪些测试结果会交给路由

开头的“缺少 id”是订单接口的测试实际运行后给出的输出。如果构建器连 `go test` 都没能启动，也要让模型修复订单接口吗？在实际运行测试的 Go 示例里，`runGraph` 的测试分支按下面的顺序取得结果、选择下一步。[runGraph 的测试分支](../../01-agent-and-harness/code/control-flow/main.go#L146)

```go
result, err := tools.Test()
if err != nil {
	return state, trace, err
}
state.Result = result
next = afterTest(state, maxRepairs)
```

当订单接口的测试报告“缺少 id”时，`tools.Test()` 把输出放进 `result.Output`，把 `result.Passed` 设为 `false`。测试命令已经运行并给出了结果，所以这里的 `err` 是 `nil`。`runGraph` 把这份结果写入状态，再交给 `afterTest` 判断。换一种情况，如果构建器在运行环境里找不到 `go` 命令，`tools.Test()` 就会返回启动错误。`runGraph` 在 `if` 里直接返回，路径停在 `test`，一次修复机会也没有用掉。[测试工具怎样返回结果和错误](../../01-agent-and-harness/code/control-flow/main.go#L47)

图示例把“缺少 id”的测试结果预先放进 `State`，从路由判断这一步开始。已用的修复次数是 0，小于上限 1，`routeAfterTest(state, 1)` 返回 `"model"`。构建器还需要记下这次修复。在控制流示例里，这件事由调用方负责。`afterTest` 选中模型后，`runGraph` 读出要修复的文件，再执行 `state.RepairCount++`。[runGraph 怎样准备修复](../../01-agent-and-harness/code/control-flow/main.go#L153)

## 用一个 Command 交回修复次数和去向

也可以让作出修复决定的函数把去向和新计数一起交给调用方。Go 实验为此定义了 `Command`，其中 `Goto` 保存去向，`Update` 沿用测试节点交回局部更新的类型。实验程序 `demoRoute` 直接调用 `decideAfterTest`，传入已经保存了测试结果的 `State` 和修复次数上限，取回一个 `Command`。[Update 的字段](05-state-and-update.md#返回整份状态会丢掉什么) · [decideAfterTest 源码](../code/graph-semantics/main.go#L94)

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

第一次测试失败时，`next` 是 `model`，函数把新的计数 1 放进 `Update.RepairCount`。这时原状态里的计数还是 0。下面几行摘自 `demoRoute`，看调用方什么时候才把 1 写进状态。[demoRoute 源码](../code/graph-semantics/main.go#L205)

```go
state := State{Result: TestResult{Passed: false, Output: "缺少 id"}}
command := decideAfterTest(state, 1)
repairState := applyUpdate(state, command.Update)
fmt.Printf("开始修复：goto=%s，修复次数=%d\n", command.Goto, repairState.RepairCount)
```

```text
开始修复：goto=model，修复次数=1
```

输出里的 `model` 来自 `command.Goto`，1 则是 `applyUpdate` 写入 `repairState.RepairCount` 的值。这样，构建器在安排模型修复前就已经记下了这次尝试。实验程序打印这两个值，随后用预设的测试结果比较两种结局。[运行 route 实验](../code/graph-semantics/README.md#运行)

可以把这次调用和前面的条件边放在一起看。`decideAfterTest` 先调用 `routeAfterTest`，取得下一步的名称。如果返回的是 `model`，`decideAfterTest` 就把新的修复次数和去向一起放进 `Command`，返回给 `demoRoute`。LangGraph 的节点也可以通过 `Command` 把状态更新和下一步去向一起交给运行时。[LangGraph 的 Command](https://docs.langchain.com/oss/python/langgraph/graph-api#update-and-goto)

## 同一次修复，测试可能失败，也可能通过

现在回到 `repairState`。一次修复机会已经用掉，重新测试可能得到两种结果。先假设测试仍然报告“缺少 id”。实验把这次失败的结果交给 `applyUpdate`，再让 `decideAfterTest` 读取更新后的状态。

```go
failed := TestResult{Passed: false, Output: "仍缺少 id"}
failedState := applyUpdate(repairState, Update{Result: &failed})
exhausted := decideAfterTest(failedState, 1)
```

`failedState.RepairCount` 已经是 1，`exhausted.Goto` 因此是 `END`。再从同一个 `repairState` 出发，假设修复后的接口通过了测试。

```go
passed := TestResult{Passed: true, Output: "ok"}
passedState := applyUpdate(repairState, Update{Result: &passed})
completed := decideAfterTest(passedState, 1)
```

这次 `completed.Goto` 是 `preview`，之后可以沿固定边 `preview → END` 结束任务。把这两种结果和最初发起修复的决定放在一起，就能看到什么时候才会更新计数。

| 测试后的状态（最多修复一次） | `Command.Goto` | `Command.Update.RepairCount` | 应用后的修复次数 |
| ---------------------------- | -------------- | ------------------------ | ---------------- |
| 第一次失败，已修复 0 次      | `model`        | 指向新值 1               | 1                |
| 修复后仍然失败，已修复 1 次  | `END`          | `nil`                    | 1                |
| 修复后通过，已修复 1 次      | `preview`      | `nil`                    | 1                |

只有第一行要发起修复。后两行都省略了 `Update.RepairCount`，调用方保留原来的 1。即使修复次数已经用完，通过测试的接口仍然可以生成预览。

## 两条路径都走到 END，怎样知道测试是否通过

从测试通过的那一行接着往下看。测试路由选择 `preview`，预览节点生成点单表单，随后就可以结束。因此，`firstGraph` 把 `preview → END` 登记为固定边，而能否进入 `preview` 要留给测试路由决定。如果在 LangGraph 构图时额外登记一条固定边 `test → preview`，测试失败时，即使 `Command` 选择了 `model`，运行时也会同时安排修复和预览。[图中登记的固定边](../code/graph-semantics/main.go#L54) · [LangGraph 对固定边与 Command 的说明](https://docs.langchain.com/oss/python/langgraph/graph-api#update-and-goto)

测试通过时，路径是 `test → preview → END`。预览节点交回的 `Update` 只带有 `Reports`。把这份更新应用到 `passedState` 上，表单会追加到报告列表，`Result.Passed` 仍然是 `true`。[预览节点返回的更新](../code/graph-semantics/main.go#L156)

修复后仍然失败时，路径是 `test → END`。`failedState.Result.Passed` 是 `false`，`Result.Output` 里还留着“仍缺少 id”。两条路径都用 `END` 表示到此结束。调用方要告诉用户测试是否通过、失败时报告了什么，可以从最后保存的 `Result` 里读出这两项信息。

如果订单字段和响应状态分别由两个节点检查，每个节点都可能交回一条报告。调用方怎样才能把两条报告都写进 `Reports`？[下一篇](07-reducer-semantics.md)从这两项检查讲起。
