package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testProject(t *testing.T) *os.Root {
	t.Helper()
	project, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { project.Close() })
	if err := project.WriteFile("order_test.go", []byte(orderTest), 0o644); err != nil {
		t.Fatal(err)
	}
	return project
}

func TestBuildRepairsUsingActualTestOutput(t *testing.T) {
	project := testProject(t)
	var inputs []ModelInput
	model := func(input ModelInput) WriteRequest {
		inputs = append(inputs, input)
		return fakeModel(input)
	}
	var output bytes.Buffer
	if err := build(project, model, 3, &output); err != nil {
		t.Fatal(err)
	}
	if len(inputs) != 2 || inputs[1].Requirement != inputs[0].Requirement {
		t.Fatalf("unexpected model inputs: %+v", inputs)
	}
	if !strings.Contains(inputs[1].TestOutput, "实际 400") || !strings.Contains(inputs[1].TestOutput, "缺少 id") {
		t.Fatalf("missing actual HTTP failure: %s", inputs[1].TestOutput)
	}
	if !strings.Contains(inputs[1].Code, `const productField = "id"`) {
		t.Fatal("model did not receive the code that failed")
	}
	code, err := project.ReadFile("order.go")
	if err != nil || !strings.Contains(string(code), `const productField = "product_id"`) {
		t.Fatalf("repair was not saved: %s, %v", code, err)
	}
	if !strings.Contains(output.String(), "检查通过：可以准备预览") {
		t.Fatal(output.String())
	}
}

func TestBuildHonorsRepairLimit(t *testing.T) {
	for _, limit := range []int{0, 2} {
		project := testProject(t)
		calls := 0
		model := func(ModelInput) WriteRequest {
			calls++
			return WriteRequest{Path: "order.go", Content: initialOrder}
		}
		var output bytes.Buffer
		err := build(project, model, limit, &output)
		if err == nil || !strings.Contains(err.Error(), "任务未完成") || calls != limit+1 {
			t.Fatalf("limit=%d calls=%d err=%v", limit, calls, err)
		}
		if strings.Contains(output.String(), "可以准备预览") {
			t.Fatal("failed code was accepted")
		}
	}
}

func TestWriteFileProtectsProjectAndTest(t *testing.T) {
	project := testProject(t)
	for _, name := range []string{"../outside.go", "order_test.go", "/tmp/outside.go"} {
		if err := writeFile(project, WriteRequest{Path: name, Content: "overwrite"}); err == nil {
			t.Fatalf("accepted %s", name)
		}
	}
	test, err := project.ReadFile("order_test.go")
	if err != nil || string(test) != orderTest {
		t.Fatalf("test changed: %v", err)
	}
	outside := filepath.Join(t.TempDir(), "outside.go")
	if err := os.WriteFile(outside, []byte("keep"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(project.Name(), "order.go")); err != nil {
		t.Fatal(err)
	}
	if err := writeFile(project, WriteRequest{Path: "order.go", Content: "overwrite"}); err == nil {
		t.Fatal("write followed a symlink outside the project")
	}
	data, err := os.ReadFile(outside)
	if err != nil || string(data) != "keep" {
		t.Fatalf("outside file changed: %q, %v", data, err)
	}
}

func TestRunTestsSeparatesCompilationFailureFromLaunchFailure(t *testing.T) {
	project := testProject(t)
	if err := writeFile(project, WriteRequest{Path: "order.go", Content: "invalid Go code"}); err != nil {
		t.Fatal(err)
	}
	result, err := runTests(project.Name())
	if err != nil || result.Passed || !strings.Contains(result.Output, "FAIL") {
		t.Fatalf("expected compile failure, got %+v, %v", result, err)
	}
	t.Setenv("PATH", t.TempDir())
	if _, err := runTests(project.Name()); err == nil {
		t.Fatal("missing command treated as a test result")
	}
}
