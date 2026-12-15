package main

import (
	"errors"
	"flag"
	"fmt"
	"html"
	"os"
	"strings"
	"sync"
)

type TestResult struct {
	Passed bool
	Output string
}

type State struct {
	Result      TestResult
	RepairCount int
	Reports     []string
}

type Update struct {
	Result      *TestResult
	RepairCount *int
	Reports     []string
}

const (
	START = "START"
	END   = "END"
)

type EdgeSpec struct {
	From string
	To   string
}

type Node func(State) Update
type Route func(State) string

type GraphDefinition struct {
	Nodes  map[string]Node
	Edges  []EdgeSpec
	Routes map[string]Route
}

func firstGraph(model, write, test, preview Node, maxRepairs int) GraphDefinition {
	return GraphDefinition{
		Nodes: map[string]Node{
			"model": model, "write": write, "test": test, "preview": preview,
		},
		Edges: []EdgeSpec{
			{From: START, To: "model"},
			{From: "model", To: "write"},
			{From: "write", To: "test"},
			{From: "preview", To: END},
		},
		Routes: map[string]Route{
			"test": func(state State) string { return routeAfterTest(state, maxRepairs) },
		},
	}
}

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

func routeAfterTest(state State, maxRepairs int) string {
	if state.Result.Passed {
		return "preview"
	}
	if state.RepairCount >= maxRepairs {
		return END
	}
	return "model"
}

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

func successors(static []string, command Command) []string {
	next := append([]string(nil), static...)
	if command.Goto != "" {
		next = append(next, command.Goto)
	}
	return next
}

// applyRoundUpdates applies updates produced from one state snapshot.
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

type Check func(State) Update

// Each check reads its own snapshot and writes to its assigned position.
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

func previewOrderForm(state State) Update {
	form := `<form action="/orders" method="post"><button name="product_id" value="americano">美式 18 元</button></form>`
	if len(state.Reports) > 0 {
		items := make([]string, len(state.Reports))
		for i, report := range state.Reports {
			items[i] = "<li>" + html.EscapeString(report) + "</li>"
		}
		form += "\n<ul>" + strings.Join(items, "") + "</ul>"
	}
	return Update{Reports: []string{form}}
}

func demoGraph() {
	model := func(State) Update { return Update{Reports: []string{"模拟模型调用"}} }
	write := func(State) Update { return Update{Reports: []string{"模拟文件写入"}} }
	test := func(State) Update { return Update{Reports: []string{"模拟测试"}} }
	graph := firstGraph(model, write, test, previewOrderForm, 1)
	fmt.Printf("节点 model：%s\n", graph.Nodes["model"](State{}).Reports[0])
	for _, edge := range graph.Edges {
		fmt.Printf("%s -> %s\n", edge.From, edge.To)
	}
	for _, example := range []struct {
		label string
		state State
	}{
		{"test 失败，修复 0 次", State{}},
		{"test 失败，修复 1 次", State{RepairCount: 1}},
		{"test 通过", State{Result: TestResult{Passed: true}}},
	} {
		next := graph.Routes["test"](example.state)
		fmt.Printf("%s -> %s\n", example.label, next)
		if next == "preview" {
			update := graph.Nodes[next](example.state)
			fmt.Println(update.Reports[0])
		}
	}
}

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

func demoRoute() {
	state := State{Result: TestResult{Passed: false, Output: "缺少 id"}}
	command := decideAfterTest(state, 1)
	repairState := applyUpdate(state, command.Update)
	fmt.Printf("开始修复：goto=%s，修复次数=%d\n", command.Goto, repairState.RepairCount)

	failed := TestResult{Passed: false, Output: "仍缺少 id"}
	failedState := applyUpdate(repairState, Update{Result: &failed})
	exhausted := decideAfterTest(failedState, 1)
	fmt.Printf("假设修复后仍失败：goto=%s，修复次数=%d\n", exhausted.Goto, applyUpdate(failedState, exhausted.Update).RepairCount)

	passed := TestResult{Passed: true, Output: "ok"}
	passedState := applyUpdate(repairState, Update{Result: &passed})
	completed := decideAfterTest(passedState, 1)
	fmt.Printf("假设修复后通过：goto=%s，修复次数=%d\n", completed.Goto, applyUpdate(passedState, completed.Update).RepairCount)

	next := successors([]string{"preview"}, command)
	fmt.Printf("误加静态边后的后继=%s\n", strings.Join(next, ","))
}

func demoReducer() {
	state := State{Reports: []string{"开始检查"}}
	updates := []Update{
		{Reports: []string{"订单字段检查：通过"}},
		{Reports: []string{"响应状态检查：通过"}},
	}
	next, err := applyRoundUpdates(state, updates)
	if err != nil {
		panic(err)
	}
	fmt.Printf("合并：%s\n", strings.Join(next.Reports, " | "))
	reversed, err := applyRoundUpdates(state, []Update{updates[1], updates[0]})
	if err != nil {
		panic(err)
	}
	fmt.Printf("交换更新顺序：%s\n", strings.Join(reversed.Reports, " | "))
	empty := applyUpdate(next, Update{Reports: []string{}})
	duplicate := applyUpdate(next, updates[0])
	fmt.Printf("追加空列表后 %d 条；重复追加字段报告后 %d 条\n", len(empty.Reports), len(duplicate.Reports))
	a, b := TestResult{Output: "A"}, TestResult{Output: "B"}
	_, err = applyRoundUpdates(state, []Update{{Result: &a}, {Result: &b}})
	fmt.Printf("冲突：%v\n", err)
}

func demoRound() {
	state := State{}
	checkField := func(snapshot State) Update {
		fmt.Printf("字段检查：读到 %d 条报告\n", len(snapshot.Reports))
		return Update{Reports: []string{"订单字段检查：通过"}}
	}
	checkStatus := func(snapshot State) Update {
		fmt.Printf("响应状态检查：读到 %d 条报告\n", len(snapshot.Reports))
		return Update{Reports: []string{"响应状态检查：通过"}}
	}
	next, updates, err := runRound(state, checkField, checkStatus)
	if err != nil {
		panic(err)
	}
	fmt.Printf("轮末：收集 %d 个 Update，合并后有 %d 条报告\n", len(updates), len(next.Reports))
	final, _, err := runRound(next, previewOrderForm)
	if err != nil {
		panic(err)
	}
	fmt.Println(final.Reports[len(final.Reports)-1])
}

func main() {
	scenario := flag.String("scenario", "all", "graph, update, route, reducer, round, or all")
	flag.Parse()
	switch *scenario {
	case "graph":
		demoGraph()
	case "update":
		demoUpdate()
	case "route":
		demoRoute()
	case "reducer":
		demoReducer()
	case "round":
		demoRound()
	case "all":
		demoGraph()
		demoUpdate()
		demoRoute()
		demoReducer()
		demoRound()
	default:
		fmt.Fprintln(os.Stderr, "未知实验：", *scenario)
		os.Exit(2)
	}
}
