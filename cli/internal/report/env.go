package report

import (
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime/debug"
	"sort"
	"strings"
	"sync"

	"assayer/internal/gas"
	"assayer/internal/rules"
	"assayer/internal/score"
)

// Env pins what produced a report, so anyone can re-run it with the same
// inputs and compare: the Assayer version, a hash of the rule, scoring and
// measurement code (the engine), the gno toolchain that ran the filetests
// and the git commit Assayer was built from.
type Env struct {
	Assayer string `json:"assayer"`
	Engine  string `json:"engine"`           // first 12 hex of sha256 over the engine sources
	Gno     string `json:"gno,omitempty"`    // gno version used for gas; empty when gas was not measured
	Commit  string `json:"commit,omitempty"` // vcs revision of this binary, "-dirty" if modified
}

// Tool is the tool string stored on chain, e.g.
// "assayer/0.3.0 engine:1a2b3c4d5e6f gno:1.8.0".
func (e Env) Tool() string {
	s := "assayer/" + e.Assayer + " engine:" + e.Engine
	if e.Gno != "" {
		s += " gno:" + e.Gno
	}
	return s
}

var engineOnce struct {
	sync.Once
	hash string
}

// EngineHash fingerprints the code that decides findings, scores and gas.
func EngineHash() string {
	engineOnce.Do(func() {
		h := sha256.New()
		for _, efs := range []struct {
			name string
			fs   embed.FS
		}{{"rules", rules.SourceFS()}, {"score", score.SourceFS()}, {"gas", gas.SourceFS()}} {
			var names []string
			_ = fs.WalkDir(efs.fs, ".", func(p string, d fs.DirEntry, err error) error {
				if err == nil && !d.IsDir() {
					names = append(names, p)
				}
				return nil
			})
			sort.Strings(names)
			for _, n := range names {
				b, _ := efs.fs.ReadFile(n)
				h.Write([]byte(efs.name + "/" + n + "\n"))
				h.Write(b)
			}
		}
		engineOnce.hash = hex.EncodeToString(h.Sum(nil))[:12]
	})
	return engineOnce.hash
}

// Commit returns the git revision this binary was built from, if Go
// recorded it.
func Commit() string {
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	rev, dirty := "", false
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.modified":
			dirty = s.Value == "true"
		}
	}
	if len(rev) > 12 {
		rev = rev[:12]
	}
	if rev != "" && dirty {
		rev += "-dirty"
	}
	return rev
}

var gnoVer = regexp.MustCompile(`v?(\d+\.\d+\.\d+)`)

// GnoVersion names the gno toolchain: `gno version`, or the version in the
// GNOROOT directory name when gno was built from a source tree ("develop").
func GnoVersion() string {
	out, err := exec.Command("gno", "version").Output()
	if err == nil {
		if m := gnoVer.FindStringSubmatch(string(out)); m != nil {
			return m[1]
		}
	}
	if root := os.Getenv("GNOROOT"); root != "" {
		if m := gnoVer.FindStringSubmatch(filepath.Base(root)); m != nil {
			return m[1]
		}
	}
	if err == nil {
		return strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(string(out)), "gno version:"))
	}
	return ""
}

// CurrentEnv describes this binary; withGno adds the gno version.
func CurrentEnv(withGno bool) Env {
	e := Env{Assayer: Version, Engine: EngineHash(), Commit: Commit()}
	if withGno {
		e.Gno = GnoVersion()
	}
	return e
}
