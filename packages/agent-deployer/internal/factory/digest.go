package factory

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"slices"

	"github.com/la-fabrique/agent-deployer/packages/agent-deployer/internal/deployer"
)

// Digest is the fingerprint the factory names a published version with: 64 hexadecimal characters, no prefix. The
// files are sorted here because the database's collation gives another order than the bytes of the paths.
func Digest(files []deployer.File) string {
	sorted := slices.SortedFunc(slices.Values(files), func(a, b deployer.File) int { return cmp.Compare(a.Path, b.Path) })
	hash := sha256.New()
	for _, file := range sorted {
		fmt.Fprintf(hash, "%s\x00%d\x00", file.Path, len(file.Content))
		hash.Write(file.Content)
	}
	return hex.EncodeToString(hash.Sum(nil))
}
