---
id: "state-and-update"
number: "05"
unit: "2"
unit_title: "读懂一次图执行"
title: "图节点读取 State，用 Update 返回本次改动"
author: "Liam Xu"
language: "zh-CN"
status: "draft"
review_status: "editorial-draft"
code_status: "verified-local-example"
code_verified_at: "2026-09-30"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# 图节点读取 State，用 Update 返回本次改动

系列：用 Go 语言构建可靠的 Agent Harness · 第 05 篇 · [本单元目录](README.md)

订单接口经过一次修复以后，构建器再次运行测试，取得了通过的结果。这时，状态里已经记着 `RepairCount=1`，最近的测试输出却还是修复前的失败信息。测试步骤需要把旧结果换成新结果，让后面的判断知道接口已经通过。

构建器的 [`runGraph`](../../01-agent-and-harness/code/control-flow/main.go#L128) 用 `state.Result = result` 保存这次通过的测试结果，修复次数 `state.RepairCount` 仍然是 1。现在把测试步骤提取成独立节点，节点应该返回什么，才能让调用方只更新 `Result`？

## 返回整份状态会丢掉什么

为了集中观察更新过程，先从原来的 State 中留下测试结果和修复次数，再加入一个存放检查报告的列表。模型输入与文件请求仍在前面的完整构建器中，本篇实验不需要它们：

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

假设一个测试节点返回 `State{Result: result}`，调用方又用这份返回值替换旧 State，那么 `RepairCount` 就会变成 Go 语言中 `int` 的零值 0，已有的 `Reports` 也会丢失。节点本来只想更新测试结果，却顺带覆盖了自己没有处理的数据。

让节点复制整个输入状态以后再修改，也能避免这个例子中的遗漏。不过，如果两个节点从同一份旧状态出发，各自返回一份完整副本，调用方仍然要判断哪些字段是新结果、哪些只是节点带回的旧值。把所有字段都返回，并没有表达清楚本次到底修改了什么。

因此，我们给节点的返回值单独定义一个类型，称为 Update，也就是更新：

```go
type Update struct {
	Result      *TestResult
	RepairCount *int
	Reports     []string
}
```

`State.Result` 保存当前的测试结果。`Update.Result` 是一个指向 `TestResult` 的指针。在 Go 语言中，指针的零值是 `nil`，表示它没有指向任何变量。节点返回的 `Update` 里如果省略了 `Result`，这个指针就是 `nil`，调用方会保留原来的测试结果。如果指针指向新的测试结果，调用方就用这个结果替换旧结果。

`Update.RepairCount` 使用 `*int`，是因为 0 本身也是一个有效的修复次数。假设当前已经修复了 1 次，节点返回 `Update{}` 时，`RepairCount` 为 `nil`，调用方保留原来的 1。如果节点要把计数清零，可以先写 `zero := 0`，再返回 `Update{RepairCount: &zero}`。这时指针指向变量 `zero`，调用方读出它的值 0，写入下一份状态。

`Reports` 暂时采用另一条规则：里面放的是本次新增的报告，调用方把它们接在原列表后面。因此空列表表示没有新报告，清空列表需要另行定义操作。后面的 Reducer 专篇会展开字段为什么需要不同规则。

## 测试结果怎样交回调用方

构建器调用 [`runTests`](../../01-agent-and-harness/code/control-flow/main.go#L47) 运行 `go test`，得到订单接口的测试结果。下面的实验直接给定一个通过的结果 `passed`，看看节点只返回 `Update{Result: &passed}` 时，状态会怎样变化。

[`demoUpdate`](../code/graph-semantics/main.go#L194) 把原状态和这次更新传给 `applyUpdate`，得到下一份状态 `after`。接着，实验从同一个 `after` 出发，比较省略 `RepairCount` 和把它设为 0 的结果。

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

运行后得到：

```text
更新：原结果="缺少 id"，新结果="ok"，修复次数=1
省略 RepairCount：1；显式写入 0：0
```

`before` 仍然保存旧的失败输出，`after` 中的测试结果已经通过。两份状态的 `RepairCount` 都是 1，因为这次 Update 没有更改它。第二行验证了前面选择 `*int` 的理由。省略 `RepairCount` 时，调用方保留原来的 1。传入 `&zero` 时，调用方读到节点明确给出的 0，把修复次数设为 0。

`Result` 也遵循这个约定。节点交回 `&TestResult{Passed: false}`，表示这次测试失败了。调用方会替换整个 `TestResult`，因此新结果中的 `Passed` 是 `false`，省略的 `Output` 取空字符串，原来的输出也随之被替换。

LangGraph 节点也通过返回局部更新交回结果，不要求每次返回整份状态。它的字典更新可以直接用“是否含有这个键”表达省略；我们的 Go 结构体则用可选字段表达同一类区别。[LangGraph 状态更新示例](https://docs.langchain.com/oss/python/langgraph/use-graph-api)

## 由调用方应用更新

下面展开 `applyUpdate`。它接收原状态和一份更新，返回更新后的状态：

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

`next := state` 先复制已有字段。随后两个判断只处理实际出现的更新：`Result` 有值就替换测试结果，`RepairCount` 有值就替换计数。最后把本次报告追加到 `next.Reports`，返回下一份状态。

为什么复制结构体以后，还要单独复制 `Reports`？因为 Go 语言的切片保存着对底层数组的引用。直接复制切片，两个切片仍可能使用同一个数组；通过其中一个切片修改元素，另一个也可能看见变化。`append([]string(nil), state.Reports...)` 为已有元素准备独立的存储，让生成新状态的过程不改动旧报告。[Go 切片与底层数组](https://go.dev/blog/slices-intro)

这个复制方法对应的是当前类型：列表元素是字符串，其余字段也是值。以后在 State 中加入 map、指针或包含可变数据的嵌套结构时，还要检查那些数据是否共享；仅仅写下 `next := state` 并不会得到任意结构的深拷贝。

测试节点和后面的路由函数都要用到这次任务的状态。测试节点收到 `State` 时，`Result` 里还记着上一次的失败。重新测试通过后，节点交回 `Update{Result: &passed}`。调用方用 `applyUpdate` 把这次结果写进下一份状态，再把它传给路由函数。这样，路由函数读到的 `Result.Passed` 就是 `true`，可以进入预览步骤。

如果把订单字段检查和响应状态检查分给两个节点，调用方就会收到两份 `Update`。两个节点各交回一条检查报告，调用方可以把两条都追加到 `Reports`。如果两个节点在同一轮里都要求替换 `Result`，调用方也可以在应用更新前发现冲突。以后需要追查某条报告来自哪项检查时，只要在收到更新时把节点名和它交回的 `Update` 一起记下来，就能查到来源。

测试节点只在 `Update` 里填入 `Result`，调用方就只替换测试结果。修复次数 `RepairCount` 仍是 1，`Reports` 里已有的检查报告也都保留。接下来，测试失败时还要决定进入哪个节点，并在开始修复前更新次数。[下一篇](06-edges-and-command.md)会把选择后继和改变状态放到同一次执行中，比较 Edge 与 Command 的作用。

[配套 README：State 与 Update 实验](../code/graph-semantics/README.md#运行)列出运行命令与输入保留、零值更新的检查方式。
