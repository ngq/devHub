package iam

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestPerspectiveContract(t *testing.T) {
	raw, err := os.ReadFile("testdata/perspectives.json")
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	if err := json.Unmarshal(raw, &ids); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(ids, perspectiveIDs[:]) {
		t.Fatalf("perspective IDs differ: %v vs %v", ids, perspectiveIDs)
	}
	for _, id := range ids {
		body := fmt.Sprintf(`{"expected_revision":0,"selected_perspectives":%s,"primary_perspective":%q,"startup_mode":"fixed","default_perspectives":%s,"default_primary":%q}`, raw, id, raw, id)
		var p perspectivePatch
		if !decodePerspectivePatch(strings.NewReader(body), &p) || p.validate() != nil ||
			p.primary == nil || *p.primary != id || !slices.Equal(p.selected, ids) ||
			p.defaultPrimary == nil || *p.defaultPrimary != id || !slices.Equal(p.defaults, ids) {
			t.Errorf("rejected or changed shared perspective: %s", body)
		}
	}
}

func TestPerspectiveExplicitClears(t *testing.T) {
	for _, field := range []string{
		`"selected_perspectives":[],"primary_perspective":null`,
		`"startup_mode":"fixed","default_perspectives":[],"default_primary":null`,
		`"startup_mode":"last","default_perspectives":[],"default_primary":null`,
		`"onboarding_completed":false`,
	} {
		var p perspectivePatch
		if !decodePerspectivePatch(strings.NewReader(`{"expected_revision":0,`+field+`}`), &p) || p.validate() != nil {
			t.Errorf("rejected explicit zero value %s", field)
		}
	}
}
