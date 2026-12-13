package browser

import (
	"slices"
	"testing"
)

func TestCommand(t *testing.T) {
	const url = "https://na.myconnectwise.net/x?a=1&b=2"
	tests := []struct {
		goos, name string
		args       []string
	}{
		{"linux", "xdg-open", []string{url}},
		{"freebsd", "xdg-open", []string{url}},
		{"darwin", "open", []string{url}},
		{"windows", "rundll32", []string{"url.dll,FileProtocolHandler", url}},
	}
	for _, tt := range tests {
		name, args := command(tt.goos, url)
		if name != tt.name || !slices.Equal(args, tt.args) {
			t.Errorf("%s: %s %v, want %s %v", tt.goos, name, args, tt.name, tt.args)
		}
	}
}
