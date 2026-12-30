package docker

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"

	"github.com/la-fabrique/agent-deployer/packages/agent-deployer/internal/deployer"
)

// workspaces keeps the files of each agent in <agent>/<one folder per start>/ of the deployer's volume. A start never
// writes in the folder of another one: the agent that runs mounts its own until it is replaced.
type workspaces struct{ dir string }

// A volume mounted for writing can still belong to another user than the deployer's.
func (w workspaces) checkWritable() error {
	probe, err := os.CreateTemp(w.dir, ".write-check-")
	if err != nil {
		return fmt.Errorf("the deployer cannot write in %s: %w", w.dir, err)
	}
	return errors.Join(probe.Close(), os.Remove(probe.Name()))
}

// create returns the new folder, relative to the volume. The agent's user is not the deployer's: it must be able to
// read everything, and to run the executable files.
func (w workspaces) create(agent string, files []deployer.File) (string, error) {
	parent := filepath.Join(w.dir, agent)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return "", fmt.Errorf("create the agent's files: %w", err)
	}
	folder, err := os.MkdirTemp(parent, "start-")
	if err != nil {
		return "", fmt.Errorf("create the agent's files: %w", err)
	}
	if err := errors.Join(os.Chmod(folder, 0o755), writeAll(folder, files)); err != nil {
		return "", errors.Join(fmt.Errorf("create the agent's files: %w", err), os.RemoveAll(folder))
	}
	return path.Join(agent, filepath.Base(folder)), nil
}

func (w workspaces) discard(workspace string) error {
	return os.RemoveAll(filepath.Join(w.dir, workspace))
}

func (w workspaces) removeAll(agent string) error {
	return os.RemoveAll(filepath.Join(w.dir, agent))
}

func (w workspaces) removeAllExcept(agent, workspace string) error {
	folders, err := os.ReadDir(filepath.Join(w.dir, agent))
	if err != nil {
		return err
	}
	var failures error
	for _, folder := range folders {
		if other := path.Join(agent, folder.Name()); other != workspace {
			failures = errors.Join(failures, w.discard(other))
		}
	}
	return failures
}

// The root keeps every path inside the folder.
func writeAll(folder string, files []deployer.File) error {
	root, err := os.OpenRoot(folder)
	if err != nil {
		return err
	}
	defer root.Close()
	for _, file := range files {
		if err := root.MkdirAll(path.Dir(file.Path), 0o755); err != nil {
			return err
		}
		if err := write(root, file); err != nil {
			return err
		}
	}
	return nil
}

// Synced to the disk: after a crash of the host, Docker starts the agent again from these files, without the deployer.
func write(root *os.Root, file deployer.File) error {
	mode := os.FileMode(0o644)
	if file.Executable {
		mode = 0o755
	}
	created, err := root.OpenFile(file.Path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	_, err = created.Write(file.Content)
	return errors.Join(err, created.Sync(), created.Close())
}
