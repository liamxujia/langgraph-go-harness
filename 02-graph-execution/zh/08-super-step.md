---
id: "super-step"
number: "08"
unit: "2"
unit_title: "读懂一次图执行"
title: "Super-step：并行读取、统一更新与下一轮执行"
author: "Liam Xu"
language: "zh-CN"
status: "draft"
review_status: "editorial-draft"
code_status: "verified-local-example"
code_verified_at: "2026-12-09"
license: "Copyright © 2026 Liam Xu. All rights reserved."
---

# Super-step：并行读取、统一更新与下一轮执行

系列：用 Go 语言构建可靠的 Agent Harness · 第 08 篇 · [本单元目录](README.md)

构建器准备对同一版本的订单接口进行字段检查和响应状态检查。两项工作都不需要对方的结果，可以从同一份输入开始。测试通过后，我们希望在点单表单下方看到这两项检查的报告。要生成这份预览，构建器应该在什么时候把报告交给 `preview`？

上一篇已经确定报告怎样追加，现在还要确定追加发生在什么时候。如果第一项检查返回后马上改写 State，后调用的检查就可能读到新报告；如果收齐这批更新再合并，两项检查读到的就是这一轮开始时的状态。执行顺序的这个差别，会改变节点能使用哪些信息。

## 给图的执行划分轮次

先看前面定义的 `firstGraph`。沿 `model → write → test` 完成一次生成、写入和测试，要经过三轮。测试通过时，第四轮运行 `preview` 生成预览，然后到达 `END`。如果测试失败且还有修复机会，第四轮就回到 `model`。[图定义与测试路由](04-from-rungraph-to-langgraph.md)

本篇的 `demoRound` 从检查开始，只演示两项检查都通过的情形。第一轮运行订单字段检查和响应状态检查。两者读到的 `Reports` 都是空列表，各自在 `Update.Reports` 中交回一条报告。轮末用 `Reports` 的 Reducer 把两条报告追加到列表里。

第二轮沿用前面的 `preview` 节点。它从合并后的 `State.Reports` 读出检查报告，把每条报告列在点单表单下方。

LangGraph 把这样的执行轮次称为 Super-step。同一 Super-step 中的节点可以并行工作；这一轮产生的状态更新，供后续轮次使用。底层运行时把每一步分为选择要运行的工作、执行工作、更新状态三个阶段。[LangGraph 运行时](https://docs.langchain.com/oss/python/langgraph/pregel)

![轮初 Reports 为空，两项检查各交回一条报告。轮末合并后，下一轮的 preview 在表单下方列出两条报告。](../assets/08-super-step.svg#zh)

_图 1　两项检查在第一轮读取输入，运行时在轮末合并更新。第二轮的 `preview` 读取合并结果。_

这张图表达的是状态可见时机。即使字段检查先完成，它交回的报告也不会成为同轮响应状态检查的新输入。如果响应状态检查确实需要字段检查的结果，就应把两者连接成先后执行的步骤。

## 用两个函数观察它们各自读到了什么

为了把这个区别打印出来，我们继续使用固定报告，不启动订单接口的实际测试。State 与 Update 沿用[第 05 篇的定义](05-state-and-update.md#返回整份状态会丢掉什么)：前者的 `Reports` 保存已有报告，后者的 `Reports` 只带回本次新增报告。每个检查函数接收 State，返回 Update，可以用下面的函数类型表示：

```go
type Check func(State) Update
```

在配套的 [`demoRound`](../code/graph-semantics/main.go) 中，两项检查先打印自己读到的报告数量，再各交回一条新报告。`snapshot` 是该次调用收到的输入：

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

## 用 goroutine 并发运行两项检查

如果直接调用 `checkField(state)`，调用方要等它返回才能执行下一行。Go 可以用 `go` 语句启动一个 **goroutine**，让函数独立执行，调用方继续往下走。这样，`runRound` 启动字段检查以后，就可以接着启动响应状态检查。[Go 语言规范中的 go 语句](https://go.dev/ref/spec#Go_statements)

`runRound(state, checkField, checkStatus)` 把两个检查函数交给同一轮。`checks ...Check` 是 Go 的可变参数写法，允许传入零个或多个检查函数。在函数里，`checks` 是一个 `[]Check` 切片，循环为每一项检查启动一个 goroutine。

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

`runRound` 为每项检查复制轮初状态和其中的报告列表。字段检查把返回的 `Update` 写入 `updates[0]`，响应状态检查写入 `updates[1]`。等两项检查都结束，`wg.Wait()` 返回，`runRound` 才调用 `applyRoundUpdates` 合并这两份更新。[上一篇的合并函数](07-reducer-semantics.md#一轮更新怎样合并)

`demoRound` 从 `State{}` 开始，将两个检查函数传给 `runRound`：

```go
state := State{}
next, updates, err := runRound(state, checkField, checkStatus)
if err != nil {
	panic(err)
}
fmt.Printf("轮末：收集 %d 个 Update，合并后有 %d 条报告\n", len(updates), len(next.Reports))
```

这次运行配套实验，响应状态检查先打印了自己读到的报告数。[运行方法](../code/graph-semantics/README.md#运行)

```text
响应状态检查：读到 0 条报告
字段检查：读到 0 条报告
轮末：收集 2 个 Update，合并后有 2 条报告
```

`for range` 按切片下标先启动字段检查，再启动响应状态检查。两个 goroutine 各自执行，后启动的响应状态检查也可能先打印，就像上面的输出。无论谁先打印，两项检查看到的都是轮初的零条报告。等两份更新都合并到 `next.Reports`，程序才打印“轮末”这一行。

## 把新状态交给下一轮

第一轮返回 `next` 后，`demoRound` 再调用一次 `runRound`，把 `next` 交给 `preview` 对应的 Go 函数 `previewOrderForm`。这个函数把每条报告写成一个 `<li>`，在 `Update.Reports` 中交回一段包含表单和列表的 HTML。[预览函数源码](../code/graph-semantics/main.go#L156)

```go
final, _, err := runRound(next, previewOrderForm)
if err != nil {
	panic(err)
}
fmt.Println(final.Reports[len(final.Reports)-1])
```

第二轮结束时，`final.Reports` 的前两项仍是检查报告，最后一项是刚生成的预览。程序打印这最后一项：

```html
<form action="/orders" method="post"><button name="product_id" value="americano">美式 18 元</button></form>
<ul><li>订单字段检查：通过</li><li>响应状态检查：通过</li></ul>
```

两次调用 `runRound` 时，`demoRound` 都直接指定了本轮运行的节点。把两轮读到的状态和交回的更新放在一起看：

| 执行轮次 | 本轮节点               | 节点读到的 `Reports` | 本轮交回的 Update | 合并后的 `Reports` | 下一轮节点 |
| -------- | ---------------------- | -------------------- | ----------------- | ------------------ | ---------- |
| 第一轮   | 字段检查、响应状态检查 | 两者均为空列表       | 各新增一条报告    | 两条检查报告       | `preview`  |
| 第二轮   | `preview`              | 两条检查报告         | 一份预览 HTML     | 两条报告和一份预览 | 无         |

## 如果每个节点返回后立刻更新

对照来看，下面是一种不同的调用方式。`state` 是同样的空状态，两个检查函数仍使用前面的定义：

```go
state = applyUpdate(state, checkField(state))
state = applyUpdate(state, checkStatus(state))
```

第一行完成以后，`state.Reports` 已有一条报告。第二行再调用响应状态检查，它读到的数量就会是 1。两项结果最后仍可能都留在列表里，但第二项工作的输入已经变了。

这种写法适合第二步需要第一步结果的顺序流程。用它模拟“两个节点在同一轮读取输入”，则与约定不符。配套测试会分别记录两种调用下节点读到的数量：同轮收集后合并得到 `0、0`，逐次应用更新得到 `0、1`。只比较最终报告总数，无法发现这个差别。

即使给共享状态的读写加上锁，只要第一个节点一返回就改写状态，后读的节点仍可能看见新报告。这里让两个 goroutine 分别读取轮初状态，等它们都结束才应用更新，因此两项检查看到的输入一致。快照只包含 `State`。如果检查还要从磁盘读取代码，两项检查也得使用同一版本的文件。

## 合并失败时，预览不会生成

两项检查各交回一条报告，`applyRoundUpdates` 可以把两条都追加到 `Reports`。假设两份 `Update` 还各自写了 `Result`，即使都写“通过”，也会发生冲突，因为 `Result` 每轮只接受一次写入。

这时两项检查都已完成，但 `runRound` 返回的 `next` 仍是轮初状态，两条新报告都没有写入。`demoRound` 收到错误后执行 `panic(err)`，整次运行在第一轮末尾失败退出，第二轮的 `preview` 不会启动。`END` 是前面那张图用边指定的终点，合并错误不会触发一条通往 `END` 的边。

在 Python 版 LangGraph 中，同样的冲突会让 `graph.invoke(...)` 向调用方抛出 `InvalidUpdateError`。即使调用方捕获了异常，这次运行也已经停在轮末。本篇的两个检查函数各自只交回一条 `Reports`，轮末就能把两条报告都追加到状态里，供下一轮的 `preview` 读取。[LangGraph 同轮写入冲突](https://docs.langchain.com/oss/python/langgraph/errors/INVALID_CONCURRENT_GRAPH_UPDATE)

这两轮运行哪些节点，都由 `demoRound` 直接指定。要让运行时沿图中的边选择后续节点，首先得确认每条边指向的节点都已登记。下一篇把这项检查放到图的编译阶段。《定义并编译一张图》

## 配套代码

- [第 04–08 篇：图定义、局部更新、路由、合并与执行轮次](../code/graph-semantics/README.md)
- [第 02–03 篇：真实文件写入与接口测试轨迹](../../01-agent-and-harness/code/control-flow/README.md)
