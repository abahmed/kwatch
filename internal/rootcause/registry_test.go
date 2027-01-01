package rootcause

import "testing"

func TestRegistryHostDefaultsToDockerHub(t *testing.T) {
	cases := map[string]string{
		"nginx":             "docker.io",
		"library/nginx":     "docker.io",
		"ghcr.io/org/app:1": "ghcr.io",
		"localhost/app":     "localhost",
		"registry:5000/app": "registry:5000",
		"myorg/app":         "docker.io",
	}
	for image, want := range cases {
		if got := RegistryHost(image); got != want {
			t.Errorf("RegistryHost(%q) = %q want %q", image, got, want)
		}
	}
}

func TestMissingImageNeedsTheRegistrysNotFound(t *testing.T) {
	const ref = "registry.example.com/web:1.8.2"
	cases := map[string]string{
		"Back-off pulling image \"" + ref + "\": ErrImagePull: " +
			"rpc error: code = NotFound desc = failed to pull and " +
			"unpack image \"" + ref + "\": failed to resolve " +
			"reference \"" + ref + "\": " + ref + ": not found": ref,
		"failed to resolve reference \"" + ref + "\": " +
			"unexpected status: 401 Unauthorized": "",
		"dial tcp 10.0.0.9:443: i/o timeout": "",
		"":                                   "",
	}
	for said, want := range cases {
		if got := MissingImage(said); got != want {
			t.Errorf("MissingImage(%q) = %q want %q", said, got, want)
		}
	}
}
