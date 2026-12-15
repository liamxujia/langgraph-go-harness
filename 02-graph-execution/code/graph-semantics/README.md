# 第 04–08 篇：图执行语义实验

作者：Liam Xu

本目录用 Go 语言的结构体、函数和固定输入，观察图定义、局部更新、路由、状态合并和执行轮次。第 04 篇还复用[第 02–03 篇的 `runGraph` 示例](../../../01-agent-and-harness/code/control-flow/README.md)，将真实写入与测试的路径对应到 State、Node 和 Edge；本目录的 `graph` 场景登记模拟节点、固定边和路由函数，并在测试路由选择 `preview` 时调用节点，输出下单表单的 HTML 片段。

对应正文：

- [04：从固定流程到图定义](../../zh/04-from-rungraph-to-langgraph.md)
- [05：图节点读取 State，用 Update 返回本次改动](../../zh/05-state-and-update.md)
- [06：用 Edges 连接节点，用 Command 交回更新和去向](../../zh/06-edges-and-command.md)
- [07：Reducer 与合并冲突](../../zh/07-reducer-semantics.md)
- [08：Super-step 与状态可见时机](../../zh/08-super-step.md)

## 运行

需要 Go 1.25 或更新版本，无外部依赖、模型账号或 `go.mod`。在本目录执行：

```sh
GOWORK=off go run main.go
GOWORK=off go run main.go -scenario=graph
GOWORK=off go run main.go -scenario=update
GOWORK=off go run main.go -scenario=route
GOWORK=off go run main.go -scenario=reducer
GOWORK=off go run main.go -scenario=round
GOWORK=off go test -count=1 -v main.go main_test.go
GOWORK=off go test -race -count=20 main.go main_test.go
GOWORK=off go vet main.go main_test.go
```

不带参数时依次运行五个实验：

| 场景 | 观察的行为 | 主要函数 |
|---|---|---|
| `graph` | 打印固定边和三种测试去向，仅在测试通过时输出下单表单 | `firstGraph`、`routeAfterTest`、`previewOrderForm` |
| `update` | 更新测试结果时保留修复次数；区分省略计数与明确写入 0 | `applyUpdate` |
| `route` | 记录开始修复时的计数和去向，从同一份状态分别模拟测试仍然失败和测试通过，最后列出[误加固定边时的两条路径](../../assets/06-routing.svg#zh) | `routeAfterTest`、`decideAfterTest` |
| `reducer` | 追加报告、交换顺序、追加空列表与重复项，并拒绝同轮单值字段冲突 | `applyRoundUpdates` |
| `round` | 两项检查各读到零条报告，轮末合并更新，下一轮在点单表单下方列出两条报告 | `runRound`、`previewOrderForm` |

## 运行结果与验证

2026-12-09，在 Go 1.27.1（darwin/arm64）上运行 `GOWORK=off go run main.go`，观察到：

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
更新：原结果="缺少 id"，新结果="ok"，修复次数=1
省略 RepairCount：1；显式写入 0：0
开始修复：goto=model，修复次数=1
假设修复后仍失败：goto=END，修复次数=1
假设修复后通过：goto=preview，修复次数=1
误加静态边后的后继=preview,model
合并：开始检查 | 订单字段检查：通过 | 响应状态检查：通过
交换更新顺序：开始检查 | 响应状态检查：通过 | 订单字段检查：通过
追加空列表后 3 条；重复追加字段报告后 4 条
冲突：同一轮有多个节点写入 Result
响应状态检查：读到 0 条报告
字段检查：读到 0 条报告
轮末：收集 2 个 Update，合并后有 2 条报告
<form action="/orders" method="post"><button name="product_id" value="americano">美式 18 元</button></form>
<ul><li>订单字段检查：通过</li><li>响应状态检查：通过</li></ul>
```

两项检查的打印顺序可以互换。轮末的报告按传入 `runRound` 的检查顺序排列。

同日运行上面的 `go test`、竞态检测和 `go vet`，检查涵盖：

- 节点名称与函数、固定边，以及测试通过、失败后可修复和修复用尽时的路由结果。
- 更新不改变输入，省略字段与明确写入 `0`、`false` 的区别。
- Command 中的计数与去向，以及修复用尽、最后一次修复通过、零次修复许可。
- 报告追加的顺序、空列表与重复项；`Result`、`RepairCount` 同轮多写时返回原状态，原报告底层数组也不被改动。
- 同轮两项检查都读到零条报告，下一轮的预览按顺序列出两项结果。逐个调用并立即更新时，第二项检查能读到第一条报告。
- 同轮节点读取相同的轮初计数，一个节点误改输入报告时不影响另一个节点。
- 两项检查在返回前通过通道会合，验证它们可以同时执行。

## 实验边界

这些函数分别演示图执行所需的规则，没有把图定义连接成通用调度器。`demoGraph` 直接调用模拟模型和测试路由，并在通过分支调用预览节点。预览是表单的 HTML 片段，程序只打印它。实际接收表单请求需要运行订单服务；`successors` 只展示静态去向与 Command 去向并存，没有完整的任务调度或去重规则。后续将实现图编译与结构验证。

`runRound` 为每个检查启动一个 goroutine，并用 `sync.WaitGroup` 等待本轮全部检查完成。`applyRoundUpdates` 对单值字段的同轮多写入报错，对报告按传入顺序追加。这个顺序由 Go 示例的切片位置决定。内存状态的复制也不提供项目文件或外部资源的隔离。

检查报告来自固定输入，没有运行咖啡点单 APP 的业务测试。本目录未依赖或调用 LangGraph。

代码使用 [Apache License 2.0](../LICENSE)。
