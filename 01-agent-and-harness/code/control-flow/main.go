package main

import (
	_ "embed"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

//go:embed testdata/order.go.txt
var initialOrder string

//go:embed testdata/order_test.go.txt
var orderTest string

type WriteRequest struct {
	Path    string
	Content string
}

func menuRequest() WriteRequest {
	return WriteRequest{
		Path: "menu.html",
		Content: `<h1>咖啡菜单</h1>
<form action="/orders" method="post">
  <button name="product_id" value="americano">美式 18 元</button>
</form>`,
	}
}

func writeFile(project *os.Root, request WriteRequest) error {
	if request.Path != "menu.html" && request.Path != "order.go" {
		return fmt.Errorf("不允许修改文件：%s", request.Path)
	}
	return project.WriteFile(request.Path, []byte(request.Content), 0o644)
}

type TestResult struct {
	Passed bool
	Output string
}

func runTests(dir string) (TestResult, error) {
	cmd := exec.Command("go", "test", "-count=1", "order.go", "order_test.go")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOWORK=off")
	output, err := cmd.CombinedOutput()
	result := TestResult{Passed: err == nil, Output: string(output)}
	var exitError *exec.ExitError
	if err != nil && !errors.As(err, &exitError) {
		return result, fmt.Errorf("启动测试命令：%w", err)
	}
	return result, nil
}

type ModelInput struct {
	Requirement string
	Code        string
	TestOutput  string
}

// fakeModel applies one scripted repair when the real test reports the missing field.
func fakeModel(input ModelInput) WriteRequest {
	code := initialOrder
	if input.Code != "" {
		code = input.Code
	}
	if strings.Contains(input.TestOutput, "缺少 id") {
		code = strings.ReplaceAll(code,
			`const productField = "id"`,
			`const productField = "product_id"`)
	}
	return WriteRequest{Path: "order.go", Content: code}
}

type Step string

const (
	StepModel  Step = "model"
	StepWrite  Step = "write"
	StepTest   Step = "test"
	StepDone   Step = "done"
	StepFailed Step = "failed"
)

type State struct {
	Input       ModelInput
	Request     WriteRequest
	Result      TestResult
	RepairCount int
}

func afterTest(state State, maxRepairs int) Step {
	if state.Result.Passed {
		return StepDone
	}
	if state.RepairCount >= maxRepairs {
		return StepFailed
	}
	return StepModel
}

type Model func(ModelInput) WriteRequest

type Tools interface {
	Write(WriteRequest) error
	Read(path string) (string, error)
	Test() (TestResult, error)
}

type LocalTools struct{ Project *os.Root }

func (t LocalTools) Write(request WriteRequest) error {
	return writeFile(t.Project, request)
}
func (t LocalTools) Read(path string) (string, error) {
	code, err := t.Project.ReadFile(path)
	return string(code), err
}
func (t LocalTools) Test() (TestResult, error) {
	return runTests(t.Project.Name())
}

func runGraph(model Model, tools Tools, maxRepairs int) (State, []Step, error) {
	state := State{Input: ModelInput{Requirement: "订单接口应接收页面提交的 product_id"}}
	var trace []Step
	if maxRepairs < 0 {
		return state, trace, errors.New("修复次数不能为负数")
	}
	next := StepModel
	for {
		trace = append(trace, next)
		switch next {
		case StepModel:
			state.Request = model(state.Input)
			next = StepWrite
		case StepWrite:
			if err := tools.Write(state.Request); err != nil {
				return state, trace, err
			}
			next = StepTest
		case StepTest:
			result, err := tools.Test()
			if err != nil {
				return state, trace, err
			}
			state.Result = result
			next = afterTest(state, maxRepairs)
			if next == StepModel {
				code, err := tools.Read(state.Request.Path)
				if err != nil {
					return state, trace, err
				}
				state.RepairCount++
				state.Input.Code = code
				state.Input.TestOutput = result.Output
			}
		case StepDone:
			return state, trace, nil
		case StepFailed:
			return state, trace, errors.New("修复次数已用完；任务未完成")
		default:
			return state, trace, fmt.Errorf("未知步骤：%s", next)
		}
	}
}

func selectModel(mode string) (Model, error) {
	switch mode {
	case "repair":
		return fakeModel, nil
	case "correct":
		return func(ModelInput) WriteRequest {
			code := strings.ReplaceAll(initialOrder,
				`const productField = "id"`,
				`const productField = "product_id"`)
			return WriteRequest{Path: "order.go", Content: code}
		}, nil
	case "broken":
		return func(ModelInput) WriteRequest {
			return WriteRequest{Path: "order.go", Content: initialOrder}
		}, nil
	case "outside":
		return func(ModelInput) WriteRequest {
			return WriteRequest{Path: "staff.html", Content: initialOrder}
		}, nil
	default:
		return nil, fmt.Errorf("未知模拟模型：%s", mode)
	}
}

func run(mode string, maxRepairs int) (State, []Step, error) {
	model, err := selectModel(mode)
	if err != nil {
		return State{}, nil, err
	}
	dir, err := os.MkdirTemp("", "coffee-graph-")
	if err != nil {
		return State{}, nil, err
	}
	defer os.RemoveAll(dir)
	project, err := os.OpenRoot(dir)
	if err != nil {
		return State{}, nil, err
	}
	defer project.Close()
	if err := writeFile(project, menuRequest()); err != nil {
		return State{}, nil, err
	}
	if err := project.WriteFile("order_test.go", []byte(orderTest), 0o644); err != nil {
		return State{}, nil, err
	}
	return runGraph(model, LocalTools{Project: project}, maxRepairs)
}

func main() {
	mode := flag.String("model", "repair", "模拟模型：repair、correct、broken、outside")
	maxRepairs := flag.Int("max-repairs", 3, "首次生成后允许的修复次数")
	flag.Parse()
	state, trace, err := run(*mode, *maxRepairs)
	names := make([]string, len(trace))
	for i, step := range trace {
		names[i] = string(step)
	}
	fmt.Println("path=" + strings.Join(names, " -> "))
	fmt.Println("repairs=" + strconv.Itoa(state.RepairCount))
	fmt.Println("passed=" + strconv.FormatBool(state.Result.Passed))
	if err != nil {
		fmt.Fprintln(os.Stderr, "error: "+err.Error())
		os.Exit(1)
	}
}
