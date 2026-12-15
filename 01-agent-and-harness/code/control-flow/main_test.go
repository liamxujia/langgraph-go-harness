package main

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestActualExecutionPaths(t *testing.T) {
	cases := []struct {
		mode        string
		limit       int
		path        []Step
		repairCount int
		passed      bool
		wantErr     bool
	}{
		{"correct", 3, []Step{StepModel, StepWrite, StepTest, StepDone}, 0, true, false},
		{"repair", 3, []Step{StepModel, StepWrite, StepTest, StepModel, StepWrite, StepTest, StepDone}, 1, true, false},
		{"broken", 1, []Step{StepModel, StepWrite, StepTest, StepModel, StepWrite, StepTest, StepFailed}, 1, false, true},
		{"repair", 0, []Step{StepModel, StepWrite, StepTest, StepFailed}, 0, false, true},
		{"outside", 3, []Step{StepModel, StepWrite}, 0, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.mode, func(t *testing.T) {
			state, trace, err := run(tc.mode, tc.limit)
			if !reflect.DeepEqual(trace, tc.path) || state.RepairCount != tc.repairCount || state.Result.Passed != tc.passed || (err != nil) != tc.wantErr {
				t.Fatalf("state=%+v trace=%v error=%v", state, trace, err)
			}
			if tc.mode == "repair" && tc.limit > 0 && !strings.Contains(state.Input.TestOutput, "缺少 id") {
				t.Fatal("actual failed test output did not reach the next model input")
			}
			if tc.mode == "outside" && (err == nil || !strings.Contains(err.Error(), "staff.html")) {
				t.Fatalf("outside request error=%v", err)
			}
		})
	}
}

type rejectingTools struct{ writes, tests int }

func (t *rejectingTools) Write(WriteRequest) error    { t.writes++; return errors.New("write denied") }
func (t *rejectingTools) Read(string) (string, error) { panic("unexpected read") }
func (t *rejectingTools) Test() (TestResult, error) {
	t.tests++
	return TestResult{}, nil
}

func TestWriteRejectionStopsTest(t *testing.T) {
	tools := &rejectingTools{}
	_, trace, err := runGraph(fakeModel, tools, 3)
	if err == nil || tools.writes != 1 || tools.tests != 0 || !reflect.DeepEqual(trace, []Step{StepModel, StepWrite}) {
		t.Fatalf("tools=%+v trace=%v error=%v", tools, trace, err)
	}
}

func TestInvalidConfigurationDoesNotRun(t *testing.T) {
	tools := &rejectingTools{}
	_, trace, err := runGraph(fakeModel, tools, -1)
	if err == nil || len(trace) != 0 || tools.writes != 0 {
		t.Fatalf("trace=%v error=%v", trace, err)
	}
	if _, err := selectModel("missing"); err == nil {
		t.Fatal("accepted unknown model")
	}
}

func TestLocalToolsReadUsesRequestedPathWithinProject(t *testing.T) {
	dir := t.TempDir()
	projectDir := filepath.Join(dir, "project")
	if err := os.Mkdir(projectDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "outside.go"), []byte("outside"), 0o644); err != nil {
		t.Fatal(err)
	}
	project, err := os.OpenRoot(projectDir)
	if err != nil {
		t.Fatal(err)
	}
	defer project.Close()
	tools := LocalTools{Project: project}
	for path, content := range map[string]string{"menu.html": "menu", "order.go": "order"} {
		if err := project.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		got, err := tools.Read(path)
		if err != nil || got != content {
			t.Fatalf("Read(%q) = %q, %v", path, got, err)
		}
	}
	if err := os.Symlink("../outside.go", filepath.Join(projectDir, "linked.go")); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"missing.go", "../outside.go", "linked.go"} {
		if got, err := tools.Read(path); err == nil || got != "" {
			t.Fatalf("Read(%q) exposed %q, error=%v", path, got, err)
		}
	}
}
