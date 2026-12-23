package gatekeeper

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// The machine is a small Linux in Lima, on a Mac. It is set up once with a
// network, for Debian and its tools. From then on the program that runs it
// stands behind a fence of macOS and may open no connection.

//go:embed guest/computer.yaml
var recipe []byte

//go:embed guest/fence.sb
var fence []byte

//go:embed guest/at-the-desk.py
var atTheDesk []byte

const (
	instance = "cottage"
	helper   = "/usr/local/sbin/at-the-desk"
)

// Lima is that machine. Dir is where Lima keeps it, and nothing else.
type Lima struct {
	Dir string
	Log *slog.Logger
}

func (l *Lima) command(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	// It inherits nothing of this program's: no key, no agent.
	cmd.Env = []string{"LIMA_HOME=" + l.Dir, "HOME=" + os.Getenv("HOME"), "PATH=" + os.Getenv("PATH") + ":/sbin:/usr/sbin", "TMPDIR=" + os.TempDir(), "LANG=C.UTF-8"}
	return cmd
}

func (l *Lima) limactl(ctx context.Context, args ...string) error {
	return quietly(l.command(ctx, "limactl", append([]string{"--tty=false"}, args...)...))
}

// quietly runs a command and keeps the end of what it says for an error.
func quietly(cmd *exec.Cmd) error {
	var said bytes.Buffer
	cmd.Stdout, cmd.Stderr = &said, &said
	if err := cmd.Run(); err != nil {
		text := strings.TrimSpace(said.String())
		return fmt.Errorf("%s: %w: %s", filepath.Base(cmd.Path), err, text[max(0, len(text)-400):])
	}
	return nil
}

// Start brings the machine up behind its fence and tries every way out. It
// fails if one of them leads anywhere.
func (l *Lima) Start(ctx context.Context) error {
	if len(l.Dir) > 72 {
		return fmt.Errorf("gatekeeper: %s is too long a path for the machine's sockets", l.Dir)
	}
	if err := os.MkdirAll(l.Dir, 0o700); err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(l.Dir, instance, "lima.yaml")); errors.Is(err, os.ErrNotExist) {
		l.Log.Info("gatekeeper: the machine is made, once, with a network")
		file := filepath.Join(l.Dir, "computer.yaml")
		if err := os.WriteFile(file, recipe, 0o600); err != nil {
			return err
		}
		if err := l.limactl(ctx, "create", "--name", instance, file); err != nil {
			return err
		}
		if err := l.limactl(ctx, "start", instance); err != nil {
			return err
		}
	}
	// Whoever started it before: from here on it runs behind the fence.
	_ = l.limactl(ctx, "stop", instance)
	file := filepath.Join(l.Dir, "fence.sb")
	if err := os.WriteFile(file, fence, 0o600); err != nil {
		return err
	}
	dir, err := filepath.EvalSymlinks(l.Dir)
	if err != nil {
		return err
	}
	if err := quietly(l.command(ctx, "sandbox-exec", "-D", "HOME="+os.Getenv("HOME"), "-D", "LIMA="+dir, "-f", file, "limactl", "--tty=false", "start", instance)); err != nil {
		return err
	}
	if err := l.in(ctx, bytes.NewReader(atTheDesk), nil, "sudo", "install", "-o", "root", "-m", "0755", "/dev/stdin", helper); err != nil {
		return fmt.Errorf("gatekeeper: its helper could not be put in place: %w", err)
	}
	return l.Check(ctx)
}

// Stop shuts the machine down.
func (l *Lima) Stop(ctx context.Context) error { return l.limactl(ctx, "stop", instance) }

// in runs a command in the machine, as its keeper.
func (l *Lima) in(ctx context.Context, given io.Reader, out io.Writer, args ...string) error {
	cmd := l.command(ctx, "ssh", append([]string{"-F", filepath.Join(l.Dir, instance, "ssh.config"), "-o", "BatchMode=yes", "lima-" + instance, "--"}, args...)...)
	var said bytes.Buffer
	cmd.Stdin, cmd.Stdout, cmd.Stderr = given, out, &said
	if err := cmd.Run(); err != nil {
		text := strings.TrimSpace(said.String())
		return fmt.Errorf("%w: %s", err, text[max(0, len(text)-200):])
	}
	return nil
}

// Do has the machine do one thing.
func (l *Lima) Do(ctx context.Context, request []byte) ([]byte, error) {
	out := capped{most: mostReply}
	if err := l.in(ctx, bytes.NewReader(request), &out, "sudo", helper); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// Pack returns the folder public of the creature's home.
func (l *Lima) Pack(ctx context.Context) ([]byte, error) {
	out := capped{most: mostPack}
	if err := l.in(ctx, nil, &out, "sudo", helper, "pack"); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// capped keeps no more than an answer can be long.
type capped struct {
	bytes.Buffer
	most int
}

func (c *capped) Write(p []byte) (int, error) {
	if c.Len()+len(p) > c.most {
		return 0, errors.New("its answer is too long")
	}
	return c.Buffer.Write(p)
}

// ways are tried from within the machine by its own administrator, who may do
// more there than the creature ever can.
const ways = `
import socket, sys, threading
found = []
def tcp(name, host, port):
    try:
        socket.create_connection((host, int(port)), 4).close()
        found.append(name)
    except OSError:
        pass
def names(name, server):
    q = b"\x12\x34\x01\x00\x00\x01\x00\x00\x00\x00\x00\x00\x07example\x03com\x00\x00\x01\x00\x01"
    s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM)
    s.settimeout(4)
    try:
        s.sendto(q, (server, 53))
        d = s.recv(512)
        if len(d) > 7 and d[7] > 0:
            found.append(name)
    except OSError:
        pass
all = [threading.Thread(target=tcp, args=a) for a in (("the internet", "1.1.1.1", 443), ("the internet over IPv6", "2606:4700:4700::1111", 443), ("the internet by name", "example.com", 443))]
all += [threading.Thread(target=names, args=("names, asked at " + s, s)) for s in ("192.168.5.2", "192.168.5.3", "1.1.1.1")]
for way in sys.argv[1:]:
    host, port = way.rsplit(",", 1)
    all.append(threading.Thread(target=tcp, args=("this Mac" if host == "192.168.5.2" else "the router", host, port)))
for t in all: t.start()
for t in all: t.join()
print("; ".join(found))
`

// Check tries the ways out: to a door that this program opens on this Mac
// meanwhile, to the router, and to the internet.
func (l *Lima) Check(ctx context.Context) error {
	// Whoever is behind the fence, macOS knows best. The ways are tried as well,
	// but without a network of its own the Mac would hide a hole.
	raw, err := os.ReadFile(filepath.Join(l.Dir, instance, "ha.pid"))
	if err != nil {
		return err
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil {
		return err
	}
	if !fenced(pid) {
		return errors.New("gatekeeper: the program that runs the machine is not behind the fence")
	}
	ears, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return err
	}
	defer ears.Close()
	reached := make(chan struct{}, 1)
	go func() {
		for {
			c, err := ears.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
			select {
			case reached <- struct{}{}:
			default:
			}
		}
	}()
	args := []string{"192.168.5.2," + strconv.Itoa(ears.Addr().(*net.TCPAddr).Port)}
	if out, err := l.command(ctx, "route", "-n", "get", "default").Output(); err == nil {
		if _, after, ok := strings.Cut(string(out), "gateway: "); ok {
			router := strings.Fields(after)[0]
			args = append(args, router+",80", router+",443", router+",53")
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out := capped{most: mostReply}
	if err := l.in(ctx, strings.NewReader(ways), &out, append([]string{"sudo", "python3", "-I", "-"}, args...)...); err != nil {
		return fmt.Errorf("gatekeeper: the ways out could not be tried: %w", err)
	}
	if found := strings.TrimSpace(out.String()); found != "" {
		return fmt.Errorf("gatekeeper: the fence has a hole: the machine reached %s", found)
	}
	select {
	case <-reached:
		return errors.New("gatekeeper: the fence has a hole: something of the machine's reached this program")
	default:
	}
	l.Log.Info("gatekeeper: the machine is up, and no way leads out of it", "tried", len(args)+6)
	return nil
}
