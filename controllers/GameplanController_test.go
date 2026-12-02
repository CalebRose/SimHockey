package controllers

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLineupRejectsInvalidGoaliePreference(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		handler    http.HandlerFunc
	}{
		{"college range", `{"CHLLineups":[{"LineType":3,"GoalieCounterPreference":101}]}`, SaveCHLLineups},
		{"pro range", `{"PHLLineups":[{"LineType":3,"GoalieCounterPreference":101}]}`, SavePHLLineups},
		{"college non-goalie", `{"CHLLineups":[{"LineType":1,"GoalieCounterPreference":1}]}`, SaveCHLLineups},
		{"pro non-goalie", `{"PHLLineups":[{"LineType":2,"GoalieCounterPreference":50}]}`, SavePHLLineups},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(tc.body))
			response := httptest.NewRecorder()
			tc.handler(response, request)
			if response.Code != http.StatusBadRequest {
				t.Fatalf("got status %d, want %d", response.Code, http.StatusBadRequest)
			}
		})
	}
}
