package format

import "testing"

func TestClosestNameAllowsFewEdits(t *testing.T) {
	cases := []struct {
		missing string
		names   []string
		want    string
	}{
		{"servce-b", []string{"service-b", "orders"}, "service-b"},
		{"api-service-eg", []string{"api-service", "service-a"}, ""},
		{"api-service", []string{"api-services"}, "api-services"},
		{"api", []string{"apx"}, ""},
		{"service-b", []string{"service-bs", "servise-b"}, ""},
	}
	for _, c := range cases {
		if got := ClosestName(c.missing, c.names); got != c.want {
			t.Errorf("ClosestName(%q) = %q, want %q", c.missing, got,
				c.want)
		}
	}
}
