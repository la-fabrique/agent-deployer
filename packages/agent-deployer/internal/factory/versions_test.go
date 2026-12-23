package factory

import (
	"context"
	"strings"
	"testing"

	"github.com/la-fabrique/agent-deployer/packages/agent-deployer/internal/deployer"
)

// The test vector the factory and every reader of its database share.
const supportRhDigest = "7f600b245ae718e4965e4d1627a57f8354d4e27dc4b4169fc0edfd317389f7a5"

func supportRhFiles() []deployer.File {
	return []deployer.File{
		{Path: "support-rh.yaml", Content: []byte("agents: {}\n")},
		{Path: "AGENTS.md", Content: []byte("Réponds en français.\n")},
		{Path: ".agents/skills/leave/SKILL.md", Content: []byte("Leave rules\n")},
	}
}

func TestTheDigestIsTheFactorysWhateverTheOrderOfTheFiles(t *testing.T) {
	if digest := Digest(supportRhFiles()); digest != supportRhDigest {
		t.Errorf("digest = %s, want %s", digest, supportRhDigest)
	}
}

func TestOnlyACompleteVersionThatStaysInItsFolderIsAccepted(t *testing.T) {
	escaping := func(path string) []deployer.File { return []deployer.File{{Path: path}} }
	cases := []struct {
		name   string
		files  []deployer.File
		digest string
		reason string
	}{
		{"the published version", supportRhFiles(), supportRhDigest, ""},
		{"no file", nil, supportRhDigest, "not published"},
		{"a missing file", supportRhFiles()[1:], supportRhDigest, "do not match"},
		{"a parent folder", escaping("../conges-paie/a"), Digest(escaping("../conges-paie/a")), "leaves"},
		{"an absolute path", escaping("/etc/passwd"), Digest(escaping("/etc/passwd")), "leaves"},
		{"an empty segment", escaping("a//b"), Digest(escaping("a//b")), "leaves"},
		{"the folder itself", escaping("."), Digest(escaping(".")), "leaves"},
	}
	for _, c := range cases {
		err := check(c.files, c.digest)
		if (c.reason == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), c.reason)) {
			t.Errorf("%s: err = %v, want %q", c.name, err, c.reason)
		}
	}
}

func TestADatabaseThatDoesNotAnswerIsNotAMissingVersion(t *testing.T) {
	versions, err := NewVersions("postgres://agent_deployer:secret@127.0.0.1:1/factory")
	if err != nil {
		t.Fatal(err)
	}

	_, err = versions.Files(context.Background(), deployer.Package{Reference: "support-rh", Digest: "sha256:" + supportRhDigest})

	if err == nil || !strings.Contains(err.Error(), "does not answer") || strings.Contains(err.Error(), "secret") {
		t.Errorf("err = %v, want the database reported, without its password", err)
	}
}
