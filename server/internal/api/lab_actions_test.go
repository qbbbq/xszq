package api

import (
	"encoding/json"
	"testing"
)

func TestLabActionFields(t *testing.T) {
	for _, body := range []string{`{"kind":"card_max","card_id":2,"expected_level":29,"expected_cost":1000}`, `{"card_ids":[1,2,3,4,5],"kind":"fuse","card_states":[1,1,9,11,290009]}`} {
		if err := json.Unmarshal([]byte(body), new(actionRequest)); err != nil {
			t.Errorf("%s: %v", body, err)
		}
	}
	const fuse = `{"kind":"fuse","card_ids":[1,2,3,4,5]`
	const confirmed = fuse + `,"card_states":[1,1,1,1,1]`
	for _, states := range []string{`null`, `[1,2,3,4]`, `[1,2,3,4,5,6]`, `[1,2,3,4,null]`, `[0,1,1,1,1]`, `[-1,1,1,1,1]`, `[10,1,1,1,1]`, `[290011,1,1,1,1]`, `[1.5,1,1,1,1]`, `["1",1,1,1,1]`} {
		if json.Unmarshal([]byte(fuse+`,"card_states":`+states+`}`), new(actionRequest)) == nil {
			t.Errorf("accepted states %s", states)
		}
	}
	for _, body := range []string{
		`{"kind":"fuse","card_states":[1,1,1,1,1],"card_ids":[1,2,3,4,5,6]}`, `{"kind":"fuse","card_states":[1,1,1,1,1],"card_ids":[1,2,3,4]}`,
		`{"kind":"fuse","card_states":[1,1,1,1,1],"card_ids":[1,2,3,4,4]}`, `{"kind":"fuse","card_states":[1,1,1,1,1],"card_ids":[1,2,3,4,0]}`,
		`{"kind":"fuse","card_states":[1,1,1,1,1],"card_ids":[1,2,3,4,null]}`, confirmed + `,"card_ids":[1,2,3,4,5]}`,
		fuse + `}`, confirmed + `,"card_states":[1,1,1,1,1]}`, confirmed + `,"player_id":0}`, confirmed + `,"expected_cost":0}`,
		`{"kind":"use","card_id":1,"card_states":[1,1,1,1,1]}`,
		`{"kind":"card_max","card_id":1,"expected_level":1}`, `{"kind":"card_max","card_id":1,"expected_level":1,"expected_cost":1.2}`,
		`{"kind":"card_max","card_id":1,"expected_level":1,"expected_cost":1000,"film":false}`,
		`{"kind":"use","card_id":1,"expected_cost":0}`, `{"kind":"lock","card_id":1,"card_ids":[1,2,3,4,5]}`,
		`{"kind":"open_pack","item":1,"expected_cost":0}`, `{"kind":"dismantle","card_id":1,"expected_level":1,"card_ids":null}`,
	} {
		if json.Unmarshal([]byte(body), new(actionRequest)) == nil {
			t.Errorf("accepted %s", body)
		}
	}
}
