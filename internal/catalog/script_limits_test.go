package catalog_test

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/eternasuno/moon-feed/internal/catalog"
)

func TestScriptLimitRanges(t *testing.T) {
	for _, field := range []struct {
		name     string
		min, max int
	}{
		{"interval_min", 15, 525600},
		{"timeout_sec", 30, 3600},
		{"memory_mib", 16, 1024},
		{"cache_mib", 1, 1024},
	} {
		t.Run(field.name, func(t *testing.T) {
			svc, _ := newService(t)
			get := require[catalog.ScriptDetail](t)
			script := get(svc.CreateScript(t.Context(), catalog.ScriptInput{Name: "Script"}))
			for _, value := range []int{field.min - 1, field.min, field.max, field.max + 1} {
				payload := fmt.Sprintf(`{"name":"Limit test",%q:%d}`, field.name, value)
				assertScriptLimit(t, svc, script.ID, field.name, payload, value, value >= field.min && value <= field.max)
			}
		})
	}
}

func assertScriptLimit(t *testing.T, svc *catalog.Service, id, field, payload string, value int, valid bool) {
	t.Helper()
	var input catalog.ScriptInput
	var patch catalog.ScriptPatch
	if err := json.Unmarshal([]byte(payload), &input); err != nil {
		t.Fatal(err)
	}

	if err := json.Unmarshal([]byte(payload), &patch); err != nil {
		t.Fatal(err)
	}

	created, createErr := svc.CreateScript(t.Context(), input)
	updated, updateErr := svc.UpdateScript(t.Context(), id, patch)
	if !valid {
		assertValidation(t, createErr, field, "")
		assertValidation(t, updateErr, field, "")

		return
	}

	get := require[catalog.ScriptDetail](t)
	for _, result := range []catalog.ScriptDetail{get(created, createErr), get(updated, updateErr)} {
		persisted := get(svc.GetScript(t.Context(), result.ID))
		data, err := json.Marshal(persisted)
		if err != nil {
			t.Fatal(err)
		}

		var fields map[string]json.RawMessage
		if err := json.Unmarshal(data, &fields); err != nil || string(fields[field]) != fmt.Sprint(value) {
			t.Fatalf("persisted %s = %s, want %d, err = %v", field, fields[field], value, err)
		}
	}
}

func TestScriptLimitPatchDistinguishesOmissionAndNull(t *testing.T) {
	svc, _ := newService(t)
	ctx := t.Context()
	get := require[catalog.ScriptDetail](t)
	script := get(svc.CreateScript(ctx, catalog.ScriptInput{
		Name: "Limits", IntervalMin: new(30), TimeoutSec: new(60), MemoryMiB: new(128), CacheMiB: new(100),
	}))
	var patch catalog.ScriptPatch
	if err := json.Unmarshal([]byte(`{"timeout_sec":null,"memory_mib":null,"cache_mib":null}`), &patch); err != nil {
		t.Fatal(err)
	}

	updated := get(svc.UpdateScript(ctx, script.ID, patch))
	if updated.IntervalMin == nil || *updated.IntervalMin != 30 || updated.TimeoutSec != nil || updated.MemoryMiB != nil || updated.CacheMiB != nil {
		t.Errorf("script after patch = %+v", updated)
	}
}

func TestRejectsInvalidScriptStatus(t *testing.T) {
	svc, _ := newService(t)
	ctx := t.Context()
	script := require[catalog.ScriptDetail](t)(svc.CreateScript(ctx, catalog.ScriptInput{Name: "Script"}))
	for _, status := range []string{"", "running", "ACTIVE"} {
		_, err := svc.CreateScript(ctx, catalog.ScriptInput{Name: "Script", Status: &status})
		assertValidation(t, err, "status", "")
		_, err = svc.UpdateScript(ctx, script.ID, catalog.ScriptPatch{Status: &status})
		assertValidation(t, err, "status", "")
	}
}
