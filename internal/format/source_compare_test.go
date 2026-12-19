package format

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

const (
	newSHA = "952c55bb1b7db977d6de38b08974e83d07b27174"
	oldSHA = "d4e5f6a0000000000000000000000000000000aa"
)

func TestCompareURLKnownHosts(t *testing.T) {
	tests := []struct {
		name, base, oldRev, newRev, want string
	}{
		{"github", "https://github.com/example/shop", oldSHA, newSHA,
			"https://github.com/example/shop/compare/" + oldSHA + "..." +
				newSHA},
		{"github tags", "https://github.com/example/shop", "v1.1.0",
			"v1.2.0",
			"https://github.com/example/shop/compare/v1.1.0...v1.2.0"},
		{"gitlab", "https://gitlab.com/example/shop", oldSHA, newSHA,
			"https://gitlab.com/example/shop/-/compare/" + oldSHA + "..." +
				newSHA},
		{"gitea host", "https://codeberg.org/example/shop", oldSHA, newSHA,
			"https://codeberg.org/example/shop/compare/" + oldSHA + "..." +
				newSHA},
		{"bitbucket commits", "https://bitbucket.org/example/shop", oldSHA,
			newSHA, "https://bitbucket.org/example/shop/branches/compare/" +
				newSHA + "%0D" + oldSHA},
		{"bitbucket does not compare tags",
			"https://bitbucket.org/example/shop", "v1.1.0", "v1.2.0", ""},
		{"unknown host", "https://git.example.com/example/shop", oldSHA,
			newSHA, ""},
		{"repository without an owner", "https://github.com/shop", oldSHA,
			newSHA, ""},
		{"invalid revision", "https://github.com/example/shop", "a b",
			newSHA, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := CompareURL(tt.base, tt.oldRev, tt.newRev)
			assert.Equal(t, tt.want != "", ok)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestSourceLinksNamePreviousDeploy(t *testing.T) {
	tests := []struct {
		name string
		src  ChangeSource
		want []SourceLink
	}{
		{"linked on a known host", ChangeSource{
			Repo: "https://github.com/example/shop", Commit: newSHA,
			Previous: oldSHA}, []SourceLink{
			{Label: "commit 952c55b", URL: "https://github.com/example/" +
				"shop/commit/" + newSHA},
			{Label: "previous deploy: d4e5f6a", URL: "https://github.com/" +
				"example/shop/compare/" + oldSHA + "..." + newSHA}}},
		{"text on an unknown host", ChangeSource{
			Repo: "https://git.example.com/example/shop", Commit: newSHA,
			Previous: oldSHA}, []SourceLink{
			{Label: "commit 952c55b"},
			{Label: "repository", URL: "https://git.example.com/example/shop"},
			{Label: "previous deploy: d4e5f6a"}}},
		{"nothing without a commit", ChangeSource{
			Repo: "https://github.com/example/shop", Previous: oldSHA},
			[]SourceLink{{Label: "repository",
				URL: "https://github.com/example/shop"}}},
		{"nothing when it is the same revision", ChangeSource{
			Repo: "https://github.com/example/shop", Commit: newSHA,
			Previous: newSHA}, []SourceLink{
			{Label: "commit 952c55b", URL: "https://github.com/example/" +
				"shop/commit/" + newSHA}}},
		{"nothing when it is invalid", ChangeSource{
			Repo: "https://github.com/example/shop", Commit: newSHA,
			Previous: "a b"}, []SourceLink{
			{Label: "commit 952c55b", URL: "https://github.com/example/" +
				"shop/commit/" + newSHA}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, SourceLinks(tt.src, nil))
		})
	}
}
