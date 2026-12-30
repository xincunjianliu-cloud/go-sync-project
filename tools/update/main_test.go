package main

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
)

// 何も付けなければシナリオは入らず、scenario を付ければシナリオだけが入る。
func TestScenarioIsImportedOnItsOwn(t *testing.T) {
	const stats, scenario = "./tools/genstats", "./tools/dialoguegen"
	for _, c := range []struct {
		args       []string
		runs, not  string
		understood bool
	}{
		{nil, stats, scenario, true},
		{[]string{scenarioArg}, scenario, stats, true},
		{[]string{"senario"}, "", "", false},
		{[]string{scenarioArg, "x"}, "", "", false},
	} {
		steps, ok := stepsFor(c.args)
		all := fmt.Sprint(steps)
		if ok != c.understood || ok && (!strings.Contains(all, c.runs) || strings.Contains(all, c.not)) {
			t.Errorf("%q: %v %v", c.args, all, ok)
		}
	}
}

// 作り直しに使うテストの名前が、本当にある。
func TestUpdateTestsExist(t *testing.T) {
	var src strings.Builder
	for _, f := range []string{"tiled_project_test.go", "start_map_test.go", "field_talk_test.go"} {
		data, err := os.ReadFile("../../" + f)
		if err != nil {
			t.Fatal(err)
		}
		src.Write(data)
	}
	steps, _ := stepsFor(nil)
	names := regexp.MustCompile(`Test\w+`).FindAllString(fmt.Sprint(steps), -1)
	if len(names) != 3 {
		t.Fatalf("テスト = %q", names)
	}
	for _, name := range names {
		if !strings.Contains(src.String(), "func "+name+"(") {
			t.Errorf("%s が無い", name)
		}
	}
}
