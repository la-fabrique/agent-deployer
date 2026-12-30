// Package factory reads the published versions of the agents in the factory's database, through the view the factory
// opens to the deployer.
package factory

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/la-fabrique/agent-deployer/packages/agent-deployer/internal/deployer"
)

// A database that does not answer fails the deployment well before its own deadline.
const readTimeout = 30 * time.Second

// One statement sees one state of the database: the files of a version are never read half removed.
// An earlier factory serves no executable column: the name then resolves to the one of not_served, false.
const versionFiles = `SELECT version.path, version.content, version.executable
FROM (SELECT false AS executable) AS not_served, LATERAL (
    SELECT path, content, executable FROM agent_files_v1.published_version_files WHERE agent = $1 AND digest = $2
) AS version`

type Versions struct{ config *pgx.ConnConfig }

// NewVersions does not connect: the deployer lists, keeps and removes the agents without the database.
func NewVersions(databaseURL string) (*Versions, error) {
	config, err := pgx.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("factory's database address: %w", err)
	}
	return &Versions{config: config}, nil
}

// Files are all the files of the version, checked against its digest.
func (v *Versions) Files(ctx context.Context, version deployer.Package) ([]deployer.File, error) {
	ctx, cancel := context.WithTimeout(ctx, readTimeout)
	defer cancel()
	digest := strings.TrimPrefix(version.Digest, "sha256:")
	files, err := v.read(ctx, version.Reference, digest)
	if err != nil {
		return nil, err
	}
	if err := check(files, digest); err != nil {
		return nil, fmt.Errorf("version %s of %s: %w", digest, version.Reference, err)
	}
	return files, nil
}

// Each read opens its own connection: deployments are rare, and none is left to break when the database restarts.
func (v *Versions) read(ctx context.Context, agent, digest string) ([]deployer.File, error) {
	connection, err := pgx.ConnectConfig(ctx, v.config.Copy())
	if err != nil {
		return nil, fmt.Errorf("the factory's database does not answer: %w", err)
	}
	defer connection.Close(context.WithoutCancel(ctx))
	rows, err := connection.Query(ctx, versionFiles, agent, digest)
	if err != nil {
		return nil, fmt.Errorf("read the version in the factory's database: %w", err)
	}
	files, err := pgx.CollectRows(rows, pgx.RowToStructByPos[deployer.File])
	if err != nil {
		return nil, fmt.Errorf("read the version in the factory's database: %w", err)
	}
	return files, nil
}

func check(files []deployer.File, digest string) error {
	if len(files) == 0 {
		return errors.New("not published in the factory's database")
	}
	for _, file := range files {
		if !fs.ValidPath(file.Path) || file.Path == "." {
			return fmt.Errorf("the path %q leaves the agent's folder", file.Path)
		}
	}
	if actual := Digest(files); actual != digest {
		return fmt.Errorf("its files do not match its digest, they give %s", actual)
	}
	return nil
}
