package api

import (
	"encoding/json"
	"strconv"
)

/*
	OPNsense responses to some queries with json data that looks like:
	"some_key" : {
		"K1": {
			"selected": 0 (or false),
			"value": "...",
		},
		"K2": {
			"selected": 1 (or true),
			"value": "...",
		},
	}

	SelectedMap allows the JSON library to unmarshal that map into a string containing only
	the key that is selected (i.e. "K2", in the example above).
*/

type SelectedMap string

func (s *SelectedMap) UnmarshalJSON(data []byte) error {
	var dataMap map[string]struct {
		Value    string `json:"value"`
		Selected any    `json:"selected"`
	}

	err := json.Unmarshal(data, &dataMap)
	if err != nil {
		// some responses return a list of selected items instead of a map
		var listValues []struct {
			Value    string `json:"value"`
			Selected any    `json:"selected"`
		}
		listErr := json.Unmarshal(data, &listValues)
		// A field that is a plain TextField on older versions (os-frr 1.x OSPF network area) comes back as a string.
		var str string
		if json.Unmarshal(data, &str) == nil {
			*s = SelectedMap(str)
			return nil
		}
		if listErr == nil {
			for idx, v := range listValues {
				if isSelected(v.Selected) {
					*s = SelectedMap(strconv.Itoa(idx))
				}
			}
			return nil
		}
		return err
	}

	// Find selected element
	for k, v := range dataMap {
		if isSelected(v.Selected) {
			*s = SelectedMap(k)
		}
	}

	return nil
}

// isSelected reports whether an option's "selected" value is set. Model
// fields send true or 1; hand-written controllers (trust/crl) send "1".
func isSelected(v any) bool {
	return v == true || v == float64(1) || v == "1"
}

func (s *SelectedMap) String() string {
	return string(*s)
}
