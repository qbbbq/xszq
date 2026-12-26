package match

import (
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

func TestMotionWire(t *testing.T) {
	zero, four := 0, 4
	want := Motion{
		Version: 1,
		Segments: []MotionSegment{
			{Actor: 8, Role: "press", Target: &zero, StartMS: 0, EndMS: 600, Points: [][3]int{{0, 560, 300}, {600, 538, 303}}},
			{Actor: 9, Role: "lane", Target: &four, StartMS: 100, EndMS: 1200, Points: [][3]int{{100, 620, 176}, {650, 605, 182}, {1200, 588, 195}}},
			{Actor: 10, Role: "cover", StartMS: 100, EndMS: 1300},
			{Actor: 8, Role: "recover_run", StartMS: 600, EndMS: 900},
		},
		Attempts: []MotionAttempt{
			{Actor: 8, Kind: "reach", MS: 600, EventIndex: &zero},
			{Actor: 9, Kind: "late", MS: 1200},
		},
	}
	encoded, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	t.Run("fixture", func(t *testing.T) {
		raw, err := os.ReadFile("../../../client/tests/fixtures/defense_motion_v1.json")
		if err != nil {
			t.Fatal(err)
		}
		var sample Motion
		if err := json.Unmarshal(raw, &sample); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(sample, want) {
			t.Fatalf("decoded fixture: %+v, want %+v", sample, want)
		}
		var fixture, got any
		if err := json.Unmarshal(raw, &fixture); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(encoded, &got); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, fixture) {
			t.Fatalf("encoded motion: %s, want %s", encoded, raw)
		}
	})

	for _, tc := range []struct {
		name    string
		players [14]Player
	}{
		{"legacy", lineup()},
		{"timed", detailedLineup()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := Simulate(clubs, tc.players, 12)
			baseline, err := json.Marshal(r)
			if err != nil {
				t.Fatal(err)
			}
			var fields map[string]json.RawMessage
			if err := json.Unmarshal(baseline, &fields); err != nil {
				t.Fatal(err)
			}
			if _, ok := fields["motion"]; ok {
				t.Fatal("unexpected motion in original report")
			}

			r.Motion = &want
			wire, err := json.Marshal(r)
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(wire, &fields); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(fields["motion"], encoded) {
				t.Fatalf("embedded motion: %s, want %s", fields["motion"], encoded)
			}
			var saved Report
			if err := json.Unmarshal(wire, &saved); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(saved.Motion, &want) {
				t.Fatalf("replayed motion: %+v, want %+v", saved.Motion, want)
			}
			saved.Motion = nil
			again, err := json.Marshal(saved)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(baseline, again) {
				t.Fatal("removing motion changed the original report")
			}
		})
	}

	t.Run("zero_ms", func(t *testing.T) {
		wire, err := json.Marshal(MotionAttempt{Actor: 8, Kind: "reach", MS: 0})
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(wire, &fields); err != nil {
			t.Fatal(err)
		}
		if string(fields["ms"]) != "0" {
			t.Fatalf("expected explicit ms:0, got %s", wire)
		}
	})
}
