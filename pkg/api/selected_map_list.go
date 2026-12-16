package api

import (
	"bytes"
	"encoding/json"
	"sort"
	"strconv"
	"strings"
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
		"K3": {
			"selected": true (or 1),
			"value": "...",
		},
		"K4": {
			"selected": false (or 0),
			"value": "...",
		},
	}

	SelectedMapList allows the JSON library to unmarshal that map into a string containing only
	the key(s) that is/are selected (i.e. "K2,K3", in the example above).
*/

type SelectedMapList []string

func (s *SelectedMapList) UnmarshalJSON(data []byte) error {
	str, err := unmarshalJSON(data)
	if err != nil {
		return err
	}
	*s = str
	return nil
}

func (s *SelectedMapList) MarshalJSON() ([]byte, error) {
	// Sort a copy so Marshal stays read-only; the receiver may be
	// shared with concurrent readers.
	sorted := append([]string(nil), (*s)...)
	sort.Strings(sorted)
	return json.Marshal(strings.Join(sorted, ","))
}

func (s *SelectedMapList) String() string {
	return strings.Join(*s, ",")
}

/*
	SelectedMapListNL (NewLine) allows the JSON library to unmarshal that map into a string containing only
	the key(s) that is/are selected (i.e. "K2\nK3", in the example at the top of this file).
*/

type SelectedMapListNL []string

func (s *SelectedMapListNL) UnmarshalJSON(data []byte) error {
	str, err := unmarshalJSON(data)
	if err != nil {
		return err
	}
	*s = str
	return nil
}

func (s *SelectedMapListNL) MarshalJSON() ([]byte, error) {
	// Sort a copy so Marshal stays read-only; see SelectedMapList.MarshalJSON.
	sorted := append([]string(nil), (*s)...)
	sort.Strings(sorted)
	return json.Marshal(strings.Join(sorted, "\n"))
}

func (s *SelectedMapListNL) String() string {
	return strings.Join(*s, ",")
}

/*
	SelectedMapListOrdered keeps the selected keys in the order of the JSON object.

	OPNsense returns the selected options of a ModelRelationField with <Sorted>Y</Sorted>
	first and in their saved order (e.g. the rule list of a HAProxy frontend, where the
	order is the evaluation order). Marshal joins the keys in the given order.
*/

type SelectedMapListOrdered []string

func (s *SelectedMapListOrdered) UnmarshalJSON(data []byte) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	tok, err := dec.Token()
	if err != nil {
		return err
	}
	if tok != json.Delim('{') {
		// OPNsense sends [] when there are no options at all.
		var emptyList []string
		if err := json.Unmarshal(data, &emptyList); err != nil {
			return err
		}
		*s = SelectedMapListOrdered{}
		return nil
	}

	keys := SelectedMapListOrdered{}
	for dec.More() {
		keyTok, err := dec.Token()
		if err != nil {
			return err
		}
		var v struct {
			Selected any `json:"selected"`
		}
		if err := dec.Decode(&v); err != nil {
			return err
		}
		// Skip the blank placeholder OPNsense marks selected when nothing is ("": {selected: 1}).
		if b, ok := v.Selected.(bool); keyTok.(string) != "" && ((ok && b) || v.Selected == float64(1)) {
			keys = append(keys, keyTok.(string))
		}
	}
	*s = keys
	return nil
}

func (s *SelectedMapListOrdered) MarshalJSON() ([]byte, error) {
	return json.Marshal(strings.Join(*s, ","))
}

func (s *SelectedMapListOrdered) String() string {
	return strings.Join(*s, ",")
}

// Helpers

func unmarshalJSON(data []byte) ([]string, error) {
	var dataMap map[string]struct {
		Value    string `json:"value"`
		Selected any    `json:"selected"`
	}

	err := json.Unmarshal(data, &dataMap)
	if err != nil {
		// PHP encodes an option map whose keys are exactly 0..n-1 as a JSON
		// array, e.g. a group's "member" field when root (uid 0) is the only
		// user. The array index is then the option key.
		var list []struct {
			Value    string `json:"value"`
			Selected any    `json:"selected"`
		}
		if listErr := json.Unmarshal(data, &list); listErr != nil {
			return nil, err
		}
		dataMap = make(map[string]struct {
			Value    string `json:"value"`
			Selected any    `json:"selected"`
		}, len(list))
		for i, v := range list {
			dataMap[strconv.Itoa(i)] = v
		}
	}

	var s []string
	// Find selected element
	for k, v := range dataMap {
		// Some multi-selects (e.g. an IPsec pool's dns) offer a blank
		// placeholder option that is "selected" when nothing is; it is not a
		// value.
		if k == "" {
			continue
		}
		// If bool
		if selectedBool, ok := v.Selected.(bool); ok {
			if selectedBool {
				s = append(s, k)
			}
		}

		// If float64
		if selectedInt, ok := v.Selected.(float64); ok {
			if selectedInt == 1 {
				s = append(s, k)
			}
		}
	}
	sort.Strings(s)

	return s, nil
}
