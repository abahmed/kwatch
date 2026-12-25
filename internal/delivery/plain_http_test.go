package delivery

import "testing"

func TestACredentialSentInClearIsNoticed(t *testing.T) {
	for name, tt := range map[string]struct {
		settings map[string]interface{}
		want     bool
	}{
		"token over http": {map[string]interface{}{
			"url": "http://ntfy.example.test", "token": "x"}, true},
		"key in camel case": {map[string]interface{}{
			"url": "HTTP://alerta.example.test", "apiKey": "x"}, true},
		"token over https": {map[string]interface{}{
			"url": "https://ntfy.example.test", "token": "x"}, false},
		"nothing to steal": {map[string]interface{}{
			"url": "http://ntfy.example.test", "token": ""}, false},
	} {
		if got := sendsCredentialInClear(tt.settings); got != tt.want {
			t.Errorf("%s: %v, want %v", name, got, tt.want)
		}
	}
}
