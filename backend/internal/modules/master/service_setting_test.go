package master

import (
	"encoding/json"
	"testing"
)

func TestNodeAttributesServiceSetting(t *testing.T) {
	for _, c := range []struct {
		kind, body string
		ok         bool
	}{
		{"unit", `{}`, true},
		{"unit", `{"timezone":"Asia/Jakarta"}`, true},
		{"unit", `{"service_setting":"outpatient"}`, true},
		{"unit", `{"service_setting":"emergency"}`, true},
		{"unit", `{"service_setting":"inpatient","floor":"2"}`, true},
		{"unit", `{"service_setting":"other"}`, true},
		{"unit", `{"service_setting":"icu"}`, false},
		{"unit", `{"service_setting":""}`, false},
		{"unit", `{"service_setting":1}`, false},
		{"unit", `{"service_setting":null}`, false},
		{"room", `{"service_setting":"inpatient"}`, false},
		{"unit", `[]`, false},
	} {
		if got := nodeAttributesOK(c.kind, json.RawMessage(c.body)); got != c.ok {
			t.Errorf("%s %s: got %v want %v", c.kind, c.body, got, c.ok)
		}
	}
}
