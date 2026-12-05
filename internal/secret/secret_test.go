package secret

import "testing"

func TestKnown(t *testing.T) {
	for name, want := range map[string]bool{
		"email-password": true, "notion-token": true, "xai-api-key": true, "my-box2-api-key": true,
		"-api-key": false, "api-key": false, "XAI-api-key": false, "x y-api-key": false, "password": false,
	} {
		if Known(name) != want {
			t.Errorf("Known(%q) = %v", name, !want)
		}
	}
}
