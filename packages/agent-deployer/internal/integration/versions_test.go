//go:build integration

package integration

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"

	core "github.com/la-fabrique/agent-deployer/packages/agent-deployer/internal/deployer"
	"github.com/la-fabrique/agent-deployer/packages/agent-deployer/internal/factory"
)

// version is one published version of an agent's workspace, as the factory names it to the deployer.
type version struct {
	reference string
	digest    string
}

func publishedVersion(t *testing.T, agent, definition string) version {
	t.Helper()
	return publishedFiles(t, agent, map[string]string{agent + ".yaml": definition, ".agents/skills/leave/SKILL.md": "Leave rules\n"})
}

func publishedFiles(t *testing.T, agent string, contents map[string]string) version {
	t.Helper()
	var files []core.File
	for path, content := range contents {
		files = append(files, core.File{Path: path, Content: []byte(content), Executable: strings.HasPrefix(content, "#!")})
	}
	digest := factory.Digest(files)
	writeVersion(t, agent, digest, files)
	return version{reference: agent, digest: "sha256:" + digest}
}

// writeVersion publishes the files as the factory, whatever the digest says of them.
func writeVersion(t *testing.T, agent, digest string, files []core.File) {
	t.Helper()
	ctx := context.Background()
	database, err := pgx.Connect(ctx, env(t, "FACTORY_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close(ctx)
	for _, file := range files {
		if _, err := database.Exec(ctx, "INSERT INTO agent_files_v1.published_version_files (agent, digest, path, content, executable) VALUES ($1, $2, $3, $4, $5)",
			agent, digest, file.Path, file.Content, file.Executable); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { unpublish(t, agent, digest) })
}

func unpublish(t *testing.T, agent, digest string) {
	t.Helper()
	asFactory(t, "DELETE FROM agent_files_v1.published_version_files WHERE agent = $1 AND digest = $2", agent, digest)
}

func asFactory(t *testing.T, statement string, arguments ...any) {
	t.Helper()
	ctx := context.Background()
	database, err := pgx.Connect(ctx, env(t, "FACTORY_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer database.Close(ctx)
	if _, err := database.Exec(ctx, statement, arguments...); err != nil {
		t.Fatal(err)
	}
}

// workspacesOf lists the folders the deployer keeps for the agent on its volume.
func workspacesOf(t *testing.T, agent string) []string {
	t.Helper()
	folders, err := filepath.Glob(filepath.Join(env(t, "AGENT_FILES_DIR"), agent, "*"))
	if err != nil {
		t.Fatal(err)
	}
	return folders
}

func TestTheAgentIsGivenEveryFileOfItsVersion(t *testing.T) {
	name := uniqueName(t)

	status := deploy(t, name, deployment(t, "1", publishedVersion(t, name, definition)))

	folders := workspacesOf(t, name)
	if status.State != "ready" || len(folders) != 1 {
		t.Fatalf("the agent is %s (%s), its folders: %v", status.State, status.Reason, folders)
	}
	if skill, err := os.ReadFile(filepath.Join(folders[0], ".agents/skills/leave/SKILL.md")); err != nil || string(skill) != "Leave rules\n" {
		t.Fatalf("skill %q, err %v", skill, err)
	}
}

func TestAnAgentIsStillGivenItsFilesByAFactoryThatDoesNotTellTheExecutableOnes(t *testing.T) {
	name := uniqueName(t)
	v := publishedFiles(t, name, map[string]string{name + ".yaml": definition, "scripts/prepare.sh": "#!/bin/sh\n"})
	asFactory(t, "ALTER TABLE agent_files_v1.published_version_files RENAME COLUMN executable TO not_served")
	t.Cleanup(func() {
		asFactory(t, "ALTER TABLE agent_files_v1.published_version_files RENAME COLUMN not_served TO executable")
	})

	status := deploy(t, name, deployment(t, "1", v))

	folders := workspacesOf(t, name)
	if status.State != "ready" || len(folders) != 1 {
		t.Fatalf("the agent is %s (%s), its folders: %v", status.State, status.Reason, folders)
	}
	if script, err := os.Stat(filepath.Join(folders[0], "scripts/prepare.sh")); err != nil || script.Mode().Perm() != 0o644 {
		t.Fatalf("script %v, err %v, want it without the right to run", script, err)
	}
}

func TestAVersionThatIsMissingOrDoesNotMatchLeavesTheRunningAgentAsItWas(t *testing.T) {
	name := uniqueName(t)
	running := deploy(t, name, deployment(t, "1", publishedVersion(t, name, definition)))
	token := agentToken(t, name)
	altered := strings.Repeat("a", 64)
	writeVersion(t, name, altered, []core.File{{Path: name + ".yaml", Content: []byte(definition)}})

	for digest, reason := range map[string]string{strings.Repeat("b", 64): "not published", altered: "do not match"} {
		status := deploy(t, name, deployment(t, "2", version{reference: name, digest: "sha256:" + digest}))

		if status.State != "failed" || !strings.Contains(status.Reason, reason) || status.ServedRevision != "1" {
			t.Fatalf("the agent is %s at revision %q, reason %q; want %q", status.State, status.ServedRevision, status.Reason, reason)
		}
		if _, code := callAgent(t, running, token); code != http.StatusOK || len(workspacesOf(t, name)) != 1 {
			t.Fatalf("the running agent changed: HTTP %d, folders %v", code, workspacesOf(t, name))
		}
	}
}
