package app

import "testing"

func TestTicketURL(t *testing.T) {
	tests := []struct {
		codebase, company, want string
	}{
		{"v2026_1/", "examplecorp", "https://na.myconnectwise.net/v2026_1/services/system_io/Service/fv_sr100_request.rpt?companyName=examplecorp&service_recid=1234"},
		{"", "examplecorp", "https://na.myconnectwise.net/v4_6_release/services/system_io/Service/fv_sr100_request.rpt?companyName=examplecorp&service_recid=1234"},
		{"v2026_1/", "ex corp&x", "https://na.myconnectwise.net/v2026_1/services/system_io/Service/fv_sr100_request.rpt?companyName=ex+corp%26x&service_recid=1234"},
	}
	for _, tt := range tests {
		if got := TicketURL("na.myconnectwise.net", tt.codebase, tt.company, 1234); got != tt.want {
			t.Errorf("TicketURL(%q, %q):\n got  %s\n want %s", tt.codebase, tt.company, got, tt.want)
		}
	}
}
