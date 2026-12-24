package gatekeeper

import (
	"archive/tar"
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"symbios/generated/go/contracts"
)

// The repository: what the creature puts into the folder public of its home
// goes into one repository of its own (ADR 0031, the first standing
// permission). The gatekeeper alone has the key, which opens that one only.

const (
	// PublishesPerDay is how often that can be in one day of ours.
	PublishesPerDay = 20

	mostFile    = 1 << 20
	mostFiles   = 500
	mostChanges = 50
	mostPack    = 24 << 20
)

// Repository is a copy of the creature's one, kept for the gatekeeper.
type Repository struct {
	Dir string // the gatekeeper's own, with nothing else in it
	URL string // git@github.com:owner/name.git
	Key string // a file with the key that opens that repository and no other
	// Name and Mail are whom a commit is by.
	Name, Mail string
}

// github are the keys that GitHub publishes for its own servers
// (https://api.github.com/meta, 24 December 2026).
const github = `github.com ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl
github.com ecdsa-sha2-nistp256 AAAAE2VjZHNhLXNoYTItbmlzdHAyNTYAAAAIbmlzdHAyNTYAAABBBEmKSENjQEezOmxkZMy7opKgwFB9nkt5YRrYMjNuG5N87uRgg6CLrbo5wAdT/y6v0mKV0U2w0WZ2YB/++Tpockg=
`

var remote = regexp.MustCompile(`^git@github\.com:[A-Za-z0-9-]{1,39}/[A-Za-z0-9_.-]{1,100}\.git$`)

// Ready checks the settings.
func (r *Repository) Ready() error {
	if !remote.MatchString(r.URL) {
		return errors.New("gatekeeper: the repository must be given as git@github.com:owner/name.git")
	}
	at, err := os.Stat(r.Key)
	if err != nil {
		return fmt.Errorf("gatekeeper: the repository's key: %w", err)
	}
	if !at.Mode().IsRegular() || at.Mode().Perm()&0o077 != 0 {
		return errors.New("gatekeeper: the repository's key must be a file that only its owner can read (chmod 600)")
	}
	return nil
}

// told is a reason that the creature hears, and no fault.
type told string

func (t told) Error() string { return string(t) }

// Publish puts the files of a tar archive into the repository. What it returns
// is for the creature to read.
func (r *Repository) Publish(ctx context.Context, archive []byte, note string) (string, error) {
	files, err := unpack(archive)
	if err != nil {
		return "", err
	}
	if err := r.open(ctx); err != nil {
		return "", err
	}
	mine, err := r.published()
	if err != nil {
		return "", err
	}
	root, err := os.OpenRoot(r.work())
	if err != nil {
		return "", err
	}
	defer root.Close()
	// What it once published and has no more goes. What somebody else put there
	// stays.
	for _, name := range mine {
		if _, still := files[name]; !still {
			if err := root.Remove(name); err != nil && !errors.Is(err, os.ErrNotExist) {
				return "", err
			}
		}
	}
	names := []string{}
	for name, data := range files {
		names = append(names, name)
		if err := root.MkdirAll(filepath.Dir(name), 0o700); err != nil {
			return "", err
		}
		if err := root.WriteFile(name, data, 0o600); err != nil {
			return "", err
		}
	}
	slices.Sort(names)
	if _, err := r.git(ctx, "add", "--all", "--force", "."); err != nil {
		return "", err
	}
	changed, err := r.git(ctx, "diff", "--cached", "--name-only", "-z")
	if err != nil {
		return "", err
	}
	n := strings.Count(changed, "\x00")
	switch {
	case n == 0:
		return "", told("There is nothing new in your folder public.")
	case n > mostChanges:
		return "", told(fmt.Sprintf("Those are %d changed files at once, and no more than %d go through.", n, mostChanges))
	}
	if _, err := r.git(ctx, "commit", "--quiet", "--no-gpg-sign", "--message", note); err != nil {
		return "", err
	}
	if _, err := r.git(ctx, "push", "--quiet", r.URL, "HEAD:refs/heads/main"); err != nil {
		return "", err
	}
	raw, err := json.Marshal(names)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(r.Dir, "published.json"), raw, 0o600); err != nil {
		return "", err
	}
	return fmt.Sprintf("It is in your repository now: %d changed files, %d in all.\n", n, len(files)), nil
}

func (r *Repository) work() string { return filepath.Join(r.Dir, "work") }

func (r *Repository) published() ([]string, error) {
	raw, err := os.ReadFile(filepath.Join(r.Dir, "published.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	var names []string
	return names, json.Unmarshal(raw, &names)
}

// open brings the copy to what the repository holds now.
func (r *Repository) open(ctx context.Context) error {
	if err := os.MkdirAll(r.work(), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(r.Dir, "known_hosts"), []byte(github), 0o600); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(r.Dir, "git")); errors.Is(err, os.ErrNotExist) {
		if _, err := r.git(ctx, "init", "--quiet", "--initial-branch=main"); err != nil {
			return err
		}
	}
	has, err := r.git(ctx, "ls-remote", r.URL, "refs/heads/main")
	if err != nil {
		return err
	}
	if strings.TrimSpace(has) == "" { // it is new and empty
		if _, err := r.git(ctx, "update-ref", "-d", "HEAD"); err != nil {
			return err
		}
		_, err := r.git(ctx, "read-tree", "--empty")
		return errors.Join(err, os.RemoveAll(r.work()), os.MkdirAll(r.work(), 0o700))
	}
	if _, err := r.git(ctx, "fetch", "--quiet", "--no-tags", r.URL, "refs/heads/main"); err != nil {
		return err
	}
	if _, err := r.git(ctx, "reset", "--quiet", "--hard", "FETCH_HEAD"); err != nil {
		return err
	}
	_, err = r.git(ctx, "clean", "--quiet", "-ffdx")
	return err
}

func (r *Repository) git(ctx context.Context, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-c", "core.hooksPath=/dev/null", "-c", "core.symlinks=false", "-c", "core.autocrlf=false", "-c", "core.fsmonitor=false", "-c", "protocol.allow=never", "-c", "protocol.ssh.allow=always", "-c", "protocol.file.allow=" + local, "-c", "credential.helper=", "-c", "user.useConfigOnly=true"}, args...)...)
	cmd.Dir = r.work()
	// It inherits nothing: no other key, no agent, no settings of its owner's.
	cmd.Env = []string{"PATH=" + os.Getenv("PATH"), "HOME=" + r.Dir, "LANG=C.UTF-8", "GIT_DIR=" + filepath.Join(r.Dir, "git"), "GIT_WORK_TREE=" + r.work(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_TERMINAL_PROMPT=0", "GIT_ATTR_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=" + r.Name, "GIT_AUTHOR_EMAIL=" + r.Mail, "GIT_COMMITTER_NAME=" + r.Name, "GIT_COMMITTER_EMAIL=" + r.Mail,
		"GIT_SSH_COMMAND=ssh -F /dev/null -i '" + strings.ReplaceAll(r.Key, "'", `'\''`) + "' -o IdentitiesOnly=yes -o IdentityAgent=none -o BatchMode=yes -o StrictHostKeyChecking=yes -o UserKnownHostsFile='" + strings.ReplaceAll(filepath.Join(r.Dir, "known_hosts"), "'", `'\''`) + "'"}
	var out, said bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &said
	if err := cmd.Run(); err != nil {
		text := strings.TrimSpace(said.String())
		return "", fmt.Errorf("git %s: %w: %s", args[0], err, text[max(0, len(text)-300):])
	}
	return out.String(), nil
}

// local is "never", and "always" in the tests alone, whose repository is a
// directory.
var local = "never"

// unpack reads the archive. It takes plain files with plain names, and nothing
// that looks like a key or somebody's address.
func unpack(archive []byte) (map[string][]byte, error) {
	files := map[string][]byte{}
	t := tar.NewReader(bytes.NewReader(archive))
	for {
		h, err := t.Next()
		if err == io.EOF {
			break
		} else if err != nil {
			return nil, err
		}
		switch {
		case h.Typeflag == tar.TypeDir:
			continue
		case h.Typeflag != tar.TypeReg || !plainPath(h.Name):
			return nil, told(fmt.Sprintf("The file %q has no plain name, such as poems/rain.txt.", plain(h.Name)))
		case h.Size > mostFile:
			return nil, told(fmt.Sprintf("The file %s is larger than one megabyte.", h.Name))
		case len(files) == mostFiles:
			return nil, told(fmt.Sprintf("Those are more than %d files.", mostFiles))
		}
		data, err := io.ReadAll(io.LimitReader(t, mostFile+1))
		if err != nil {
			return nil, err
		}
		if what := secret(data); what != "" {
			return nil, told(fmt.Sprintf("In the file %s stands something that looks like %s. That does not go out.", h.Name, what))
		}
		files[h.Name] = data
	}
	if len(files) == 0 {
		return nil, told("Your folder public is empty. What you put there can be published.")
	}
	return files, nil
}

func plainPath(p string) bool {
	return contracts.Validate("DeskRequest", []byte(`{"id":"desk_000000","do":"read","path":`+quote(p)+`}`)) == nil
}

var secrets = []struct {
	what string
	is   *regexp.Regexp
}{
	{"a key", regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY|\b(sk|pk|rk)-[A-Za-z0-9_-]{16,}|\bgh[pousr]_[A-Za-z0-9]{20,}|\bgithub_pat_[A-Za-z0-9_]{20,}|\bAKIA[A-Z0-9]{12,}|\bxox[abprs]-[A-Za-z0-9-]{10,}|\bAIza[A-Za-z0-9_-]{30,}|\beyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\.|(?i)\b(password|passwd|secret|api[_-]?key|token)\s*[:=]\s*['"]?[^\s'"]{8,}`)},
	{"an address of mail", regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,}\b`)},
	{"an address of the network at home", regexp.MustCompile(`\b(10|127)\.\d{1,3}\.\d{1,3}\.\d{1,3}\b|\b192\.168\.\d{1,3}\.\d{1,3}\b|\b172\.(1[6-9]|2\d|3[01])\.\d{1,3}\.\d{1,3}\b|\b100\.(6[4-9]|[7-9]\d|1[01]\d|12[0-7])\.\d{1,3}\.\d{1,3}\b|\.ts\.net\b|/Users/[a-z]`)},
}

// secret names what a text holds that must not go out, if anything.
func secret(data []byte) string {
	for _, s := range secrets {
		if s.is.Match(data) {
			return s.what
		}
	}
	return ""
}
