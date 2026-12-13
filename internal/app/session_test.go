package app

import (
	"testing"

	"github.com/byitkc/psatui/internal/psa/model"
)

func TestOpenStatuses(t *testing.T) {
	all := []model.BoardStatus{{ID: 1, Name: "New"}, {ID: 2, Name: "Closed", ClosedStatus: true}, {ID: 3, Name: "Waiting"}}
	got := OpenStatuses(all)
	if len(got) != 2 || got[0].ID != 1 || got[1].ID != 3 {
		t.Errorf("OpenStatuses = %+v", got)
	}
}

func TestTicketURL(t *testing.T) {
	tests := []struct {
		company, want string
	}{
		{"tgs", "https://na.myconnectwise.net/v4_6_release/services/system_io/Service/fv_sr100_request.rails?service_recid=1234&companyName=tgs"},
		{"ex corp&x", "https://na.myconnectwise.net/v4_6_release/services/system_io/Service/fv_sr100_request.rails?service_recid=1234&companyName=ex+corp%26x"},
	}
	for _, tt := range tests {
		if got := TicketURL("na.myconnectwise.net", tt.company, 1234); got != tt.want {
			t.Errorf("TicketURL(%q):\n got  %s\n want %s", tt.company, got, tt.want)
		}
	}
}
