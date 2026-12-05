package artifact

import (
	"encoding/json"
	"testing"
)

func TestDetectTaskCycle(t *testing.T) {
	acyclic := []ImplTask{
		{ID: "t_01", Seq: 1, DependsOn: json.RawMessage(`[]`)},
		{ID: "t_02", Seq: 2, DependsOn: json.RawMessage(`["t_01"]`)},
		{ID: "t_03", Seq: 3, DependsOn: json.RawMessage(`["t_01","t_02"]`)},
	}
	if hasCycle, _ := DetectTaskCycle(acyclic); hasCycle {
		t.Fatalf("expected acyclic graph to pass")
	}

	cyclic := []ImplTask{
		{ID: "t_01", Seq: 1, DependsOn: json.RawMessage(`["t_03"]`)},
		{ID: "t_02", Seq: 2, DependsOn: json.RawMessage(`["t_01"]`)},
		{ID: "t_03", Seq: 3, DependsOn: json.RawMessage(`["t_02"]`)},
	}
	hasCycle, nodes := DetectTaskCycle(cyclic)
	if !hasCycle || len(nodes) != 3 {
		t.Fatalf("expected 3-node cycle, got hasCycle=%v nodes=%v", hasCycle, nodes)
	}
}
