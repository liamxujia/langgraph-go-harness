package main

import (
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
)

func TestFirstGraphRegistersNodesEdgesAndRoute(t *testing.T) {
	model := func(State) Update { return Update{Reports: []string{"model"}} }
	write := func(State) Update { return Update{Reports: []string{"write"}} }
	test := func(State) Update { return Update{Reports: []string{"test"}} }
	preview := func(State) Update { return Update{Reports: []string{"preview"}} }
	graph := firstGraph(model, write, test, preview, 1)
	for _, name := range []string{"model", "write", "test", "preview"} {
		node, ok := graph.Nodes[name]
		if !ok || node == nil || !reflect.DeepEqual(node(State{}).Reports, []string{name}) {
			t.Fatalf("wrong node registration: %s", name)
		}
	}
	wantEdges := []EdgeSpec{{"START", "model"}, {"model", "write"}, {"write", "test"}, {"preview", "END"}}
	if !reflect.DeepEqual(graph.Edges, wantEdges) {
		t.Fatalf("edges = %v, want %v", graph.Edges, wantEdges)
	}
	for _, tc := range []struct {
		state State
		want  string
	}{
		{State{}, "model"},
		{State{RepairCount: 1}, "END"},
		{State{Result: TestResult{Passed: true}, RepairCount: 1}, "preview"},
	} {
		if got := graph.Routes["test"](tc.state); got != tc.want {
			t.Errorf("route(%+v) = %q, want %q", tc.state, got, tc.want)
		}
	}
}

func TestApplyUpdateKeepsInputAndUntouchedFields(t *testing.T) {
	before := State{Result: TestResult{Output: "old"}, RepairCount: 1, Reports: []string{"first"}}
	result := TestResult{Passed: true, Output: "ok"}
	after := applyUpdate(before, Update{Result: &result, Reports: []string{"second"}})
	if before.Result.Output != "old" || !reflect.DeepEqual(before.Reports, []string{"first"}) {
		t.Fatalf("input changed: %+v", before)
	}
	if after.Result != result || after.RepairCount != 1 || !reflect.DeepEqual(after.Reports, []string{"first", "second"}) {
		t.Fatalf("wrong merged state: %+v", after)
	}
}

func TestApplyUpdateDistinguishesOmissionFromZeroValues(t *testing.T) {
	before := State{Result: TestResult{Passed: true, Output: "ok"}, RepairCount: 1}
	if got := applyUpdate(before, Update{}); !reflect.DeepEqual(got, before) {
		t.Fatalf("empty update changed state: %+v", got)
	}
	zero, failed := 0, TestResult{}
	after := applyUpdate(before, Update{RepairCount: &zero, Result: &failed})
	if after.RepairCount != 0 || after.Result != failed || before.RepairCount != 1 || !before.Result.Passed {
		t.Fatalf("zero values were omitted or input changed: before=%+v after=%+v", before, after)
	}
}

func TestCommandUpdatesAndAddsDestination(t *testing.T) {
	state := State{Result: TestResult{Passed: false}}
	command := decideAfterTest(state, 1)
	if command.Goto != "model" || applyUpdate(state, command.Update).RepairCount != 1 {
		t.Fatalf("wrong command: %+v", command)
	}
	if got := successors([]string{"preview"}, command); !reflect.DeepEqual(got, []string{"preview", "model"}) {
		t.Fatalf("static edge disappeared: %v", got)
	}
	for _, tc := range []struct {
		name        string
		passed      bool
		repairCount int
		limit       int
		want        string
	}{
		{"first pass", true, 0, 1, "preview"},
		{"last repair passes", true, 1, 1, "preview"},
		{"last repair fails", false, 1, 1, "END"},
		{"no repairs allowed", false, 0, 0, "END"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := State{Result: TestResult{Passed: tc.passed}, RepairCount: tc.repairCount}
			command := decideAfterTest(state, tc.limit)
			if command.Goto != tc.want || !reflect.DeepEqual(applyUpdate(state, command.Update), state) {
				t.Fatalf("non-repair decision changed state or destination: %+v", command)
			}
		})
	}
}

func TestApplyRoundUpdatesAppendsAndRejectsConflictingSingletonWrites(t *testing.T) {
	state := State{Reports: []string{"start"}}
	next, err := applyRoundUpdates(state, []Update{{Reports: []string{"a"}}, {Reports: []string{"b"}}})
	if err != nil || !reflect.DeepEqual(next.Reports, []string{"start", "a", "b"}) {
		t.Fatalf("append: state=%+v err=%v", next, err)
	}
	a, b, one := TestResult{Output: "a"}, TestResult{Output: "b"}, 1
	for _, tc := range []struct {
		name    string
		updates []Update
		field   string
	}{
		{"different results", []Update{{Result: &a}, {Result: &b}}, "Result"},
		{"same result", []Update{{Result: &a}, {Result: &a}}, "Result"},
		{"repair counts", []Update{{RepairCount: &one}, {RepairCount: &one}}, "RepairCount"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			backing := []string{"start", "untouched"}
			input := State{Reports: backing[:1]}
			updates := append([]Update{{Reports: []string{"pending"}}}, tc.updates...)
			result, err := applyRoundUpdates(input, updates)
			if err == nil || !strings.Contains(err.Error(), tc.field) || !reflect.DeepEqual(result, input) {
				t.Fatalf("conflict: state=%+v err=%v", result, err)
			}
			if !reflect.DeepEqual(backing, []string{"start", "untouched"}) {
				t.Fatalf("failed merge changed input backing array: %v", backing)
			}
		})
	}
}

func TestReportAppendPreservesOrderEmptyUpdatesAndDuplicates(t *testing.T) {
	state := State{Reports: []string{"start"}}
	a, b := Update{Reports: []string{"a"}}, Update{Reports: []string{"b"}}
	for _, tc := range []struct {
		name    string
		updates []Update
		want    []string
	}{
		{"forward", []Update{a, b}, []string{"start", "a", "b"}},
		{"reverse", []Update{b, a}, []string{"start", "b", "a"}},
		{"empty", []Update{{Reports: []string{}}}, []string{"start"}},
		{"duplicate", []Update{a, a}, []string{"start", "a", "a"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			next, err := applyRoundUpdates(state, tc.updates)
			if err != nil || !reflect.DeepEqual(next.Reports, tc.want) {
				t.Fatalf("reports=%v err=%v", next.Reports, err)
			}
		})
	}
}

func TestReportsBecomeVisibleInTheNextRound(t *testing.T) {
	var seen []int
	var mu sync.Mutex
	check := func(report string) Check {
		return func(state State) Update {
			mu.Lock()
			seen = append(seen, len(state.Reports))
			mu.Unlock()
			return Update{Reports: []string{report}}
		}
	}
	field, status := check("字段 <id>"), check("响应状态")
	next, _, err := runRound(State{}, field, status)
	if err != nil || !reflect.DeepEqual(seen, []int{0, 0}) || !reflect.DeepEqual(next.Reports, []string{"字段 <id>", "响应状态"}) {
		t.Fatalf("same round: seen=%v state=%+v err=%v", seen, next, err)
	}
	final, _, err := runRound(next, previewOrderForm)
	if err != nil || len(final.Reports) != 3 || !reflect.DeepEqual(final.Reports[:2], next.Reports) {
		t.Fatalf("next round: reports=%v err=%v", final.Reports, err)
	}
	preview := final.Reports[2]
	if !strings.Contains(preview, `<form action="/orders"`) || !strings.Contains(preview, "<ul><li>字段 &lt;id&gt;</li><li>响应状态</li></ul>") {
		t.Fatalf("preview missing form or report list: %s", preview)
	}
	seen = nil
	sequential := State{}
	sequential = applyUpdate(sequential, field(sequential))
	sequential = applyUpdate(sequential, status(sequential))
	if !reflect.DeepEqual(seen, []int{0, 1}) || len(sequential.Reports) != 2 {
		t.Fatalf("sequential contrast: seen=%v state=%+v", seen, sequential)
	}
}

func TestRoundRunsBothChecksBeforeMerging(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		// Neither check can finish the handoff until the other has started.
		handoff := make(chan struct{})
		first := func(State) Update {
			<-handoff
			return Update{Reports: []string{"first"}}
		}
		second := func(State) Update {
			handoff <- struct{}{}
			return Update{Reports: []string{"second"}}
		}
		next, _, err := runRound(State{}, first, second)
		if err != nil || !reflect.DeepEqual(next.Reports, []string{"first", "second"}) {
			t.Fatalf("reports=%v err=%v", next.Reports, err)
		}
	})
}

func TestRoundReadsOneSnapshotThenMakesUpdatesVisible(t *testing.T) {
	state := State{RepairCount: 0}
	first := func(snapshot State) Update {
		one := 1
		return Update{RepairCount: &one, Reports: []string{fmt.Sprintf("first saw %d", snapshot.RepairCount)}}
	}
	second := func(snapshot State) Update {
		return Update{Reports: []string{fmt.Sprintf("second saw %d", snapshot.RepairCount)}}
	}
	next, updates, err := runRound(state, first, second)
	if err != nil || len(updates) != 2 || next.RepairCount != 1 || !reflect.DeepEqual(next.Reports, []string{"first saw 0", "second saw 0"}) {
		t.Fatalf("round: state=%+v updates=%+v err=%v", next, updates, err)
	}
}

func TestRoundDoesNotShareReportSliceBetweenChecks(t *testing.T) {
	state := State{Reports: []string{"original"}}
	first := func(snapshot State) Update {
		snapshot.Reports[0] = "changed"
		return Update{}
	}
	second := func(snapshot State) Update {
		return Update{Reports: []string{snapshot.Reports[0]}}
	}
	next, _, err := runRound(state, first, second)
	if err != nil || !reflect.DeepEqual(state.Reports, []string{"original"}) || !reflect.DeepEqual(next.Reports, []string{"original", "original"}) {
		t.Fatalf("checks shared report slice: input=%+v output=%+v err=%v", state, next, err)
	}
}
