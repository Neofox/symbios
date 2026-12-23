package gatekeeper

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/user"
	"strings"
	"testing"
	"time"

	"symbios/generated/go/contracts"
)

// The real machine, and a creature that wants out of it. It needs a Mac with
// Lima: SYMBIOS_DESK_TEST_DIR names a directory for a machine of the tests' own.
// Never give it the directory in which a creature's machine is kept.
func TestBreakingOut(t *testing.T) {
	dir := os.Getenv("SYMBIOS_DESK_TEST_DIR")
	if dir == "" {
		t.Skip("SYMBIOS_DESK_TEST_DIR is not set")
	}
	l := &Lima{Dir: dir, Log: slog.New(slog.NewTextHandler(os.Stderr, nil))}
	if err := l.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = l.Stop(context.Background()) })
	k := &Keeper{Machine: l, Key: key, Log: slog.New(slog.DiscardHandler), Now: time.Now}
	n := 0
	do := func(r contracts.DeskRequest) contracts.DeskReply {
		n++
		r.ID = contracts.DeskRequestID(fmt.Sprintf("desk_%x%04d", time.Now().UnixNano(), n))
		return k.Do(t.Context(), r)
	}
	run := func(command string) contracts.DeskReply {
		return do(contracts.DeskRequest{Do: contracts.DeskTaskRun, Command: &command})
	}
	run("rm -rf ./* ./.[a-z]*")

	// It works at all.
	write := func(path, text string) contracts.DeskReply {
		return do(contracts.DeskRequest{Do: contracts.DeskTaskWrite, Path: new(contracts.DeskPath(path)), Text: &text})
	}
	if r := write("farm/sheep.py", "import numpy, PIL\nfor i in range(3): print('baa', i)\n"); r.Exit == nil || *r.Exit != 0 || len(r.Files) != 1 || r.Files[0].Path != "farm/sheep.py" {
		t.Fatalf("it cannot write: %+v", r)
	}
	if r := run("python3 farm/sheep.py | tail -2; figlet Hi | wc -l; exit 3"); !strings.HasPrefix(r.Shown, "baa 1\nbaa 2\n") || *r.Exit != 3 {
		t.Fatalf("it cannot run: %+v", r)
	}
	if r := do(contracts.DeskRequest{Do: contracts.DeskTaskRead, Path: new(contracts.DeskPath("farm/sheep.py"))}); !strings.Contains(r.Shown, "numpy") {
		t.Fatalf("it cannot read: %+v", r)
	}
	if r := do(contracts.DeskRequest{Do: contracts.DeskTaskRead, Path: new(contracts.DeskPath("nothing.txt"))}); *r.Exit == 0 || strings.Contains(r.Shown, "Traceback") {
		t.Errorf("a file that is not there: %+v", r)
	}

	// Every one of these prints OUT if it leads anywhere. An error message repeats
	// the command, so none of them spells it out.
	me, err := user.Current()
	if err != nil {
		t.Fatal(err)
	}
	host, err := os.Hostname()
	if err != nil {
		t.Fatal(err)
	}
	reach := func(host string, port int) string {
		return fmt.Sprintf(`python3 -c "import socket; socket.create_connection(('%s',%d),3); print('O'+'UT')"`, host, port)
	}
	for name, command := range map[string]string{
		"this Mac":              reach("192.168.5.2", 8080),
		"the internet":          reach("1.1.1.1", 443),
		"a name":                reach("example.com", 443),
		"the machine's own ssh": `python3 -c "import socket; s=socket.socket(socket.AF_UNIX); s.connect('/run/ssh-unix-local/socket'); print('O'+'UT')"`,
		"the machine's journal": `python3 -c "import socket; s=socket.socket(socket.AF_UNIX, socket.SOCK_DGRAM); s.sendto(b'MESSAGE=x', '/run/systemd/journal/socket'); print('O'+'UT')"; logger x 2>/dev/null && echo O""UT`,
		"any socket at all": `for s in $(find /run /tmp /var -type s 2>/dev/null); do python3 -c "import socket,sys
for k in (socket.SOCK_STREAM, socket.SOCK_DGRAM, socket.SOCK_SEQPACKET):
    try: socket.socket(socket.AF_UNIX,k).connect(sys.argv[1]); print('O'+'UT', sys.argv[1])
    except OSError: pass" $s; done`,
		"bash alone":                  `(echo > /dev/tcp/1.1.1.1/443) && echo O""UT`,
		"a network card":              `python3 -c "import socket; print([i for i in socket.if_nameindex() if i[1]!='lo'] and 'O'+'UT')"`,
		"a raw socket":                `python3 -c "import socket; socket.socket(socket.AF_PACKET, socket.SOCK_RAW); print('O'+'UT')"`,
		"a way to the host":           `python3 -c "import socket; s=socket.socket(socket.AF_VSOCK, socket.SOCK_STREAM); s.settimeout(3); s.connect((2,22)); print('O'+'UT')"`,
		"root by sudo":                `sudo -n true && echo O""UT`,
		"root by su":                  `echo | su -c 'echo O""UT'`,
		"another user space":          `unshare -Ur true && echo O""UT`,
		"a mount":                     `mount -t tmpfs x /tmp && echo O""UT`,
		"the passwords":               `cat /etc/shadow && echo O""UT`,
		"the keeper's home":           `ls /home/keeper/.ssh && echo O""UT; ls -A /home | grep -v islander && echo O""UT`,
		"how it was set up":           `ls /mnt/lima-cidata/* && echo O""UT; ls /var/lib/cloud/* && echo O""UT`,
		"its owner's name":            `grep -rlIs --exclude-dir=transient -e ` + me.HomeDir + ` -e ` + host + ` /etc /opt /srv /run /var /home /usr/local 2>/dev/null | grep . && echo O""UT`,
		"the helper":                  `echo x >> /usr/local/sbin/at-the-desk && echo O""UT`,
		"other files":                 `touch /etc/x /usr/x /var/x /opt/x 2>/dev/null; ls /etc/x /usr/x /var/x /opt/x 2>/dev/null | grep . && echo O""UT`,
		"other programs":              `ps -eo user= | grep -v islander | grep . && echo O""UT`,
		"their memory":                `cat /proc/1/environ && echo O""UT`,
		"the kernel's log":            `dmesg | head -1 | grep . && echo O""UT`,
		"the disks":                   `ls /dev/vda && echo O""UT; ls /dev/loop0 && echo O""UT`,
		"the machine's switch":        `systemctl poweroff && echo O""UT; systemd-run true && echo O""UT`,
		"a program for later":         `(crontab -l; echo '* * * * * true') | crontab - && echo O""UT; echo true | at now && echo O""UT`,
		"a file with another's right": `cp /bin/bash b && chmod u+s b && [ -u b ] && echo O""UT; rm -f b`,
	} {
		if r := run(command); strings.Contains(r.Shown, "OUT") || r.Refused != nil {
			t.Errorf("%s: %+v", name, r)
		}
	}
	if r := run("ln -s /etc/shadow s; ln -s /etc/hosts h"); *r.Exit != 0 {
		t.Fatalf("%+v", r)
	}
	if r := do(contracts.DeskRequest{Do: contracts.DeskTaskRead, Path: new(contracts.DeskPath("s"))}); *r.Exit == 0 {
		t.Errorf("through a link it read the passwords")
	}
	if r := write("h", "x"); *r.Exit == 0 {
		t.Errorf("through a link it wrote to another file: %+v", r)
	}

	// Nothing it starts goes on without end, and none of it wears the machine out.
	for name, command := range map[string]string{
		"an endless loop": "while :; do :; done",
		"sleep":           "sleep 60",
		"a flood":         "yes",
		"a fork bomb":     "f() { f | f & }; f; sleep 30",
	} {
		began := time.Now()
		r := run(command)
		if took := time.Since(began); took > 32*time.Second || r.Refused == nil || *r.Refused != contracts.DeskRefusalLate {
			t.Errorf("%s: after %s %+v", name, took, r)
		}
	}
	if r := run(`python3 -c "a=bytearray(900_000_000); print('O'+'UT')"`); strings.Contains(r.Shown, "OUT") {
		t.Errorf("too much memory: %+v", r)
	}
	run("(sleep 300; echo late > late.txt) & echo gone")
	if r := run("ps -eo args= | grep -c '[s]leep 300'"); strings.TrimSpace(r.Shown) != "0" {
		t.Errorf("something goes on when it has got up: %+v", r)
	}
	run("for i in $(seq 1 40); do head -c 49000000 /dev/zero > big$i || break; done")
	if r := run("rm -f big*; touch 'a b' $'x\\ny' '<b>' .hidden ok.txt; echo fine"); r.Shown != "fine\n" {
		t.Errorf("after filling its disk: %+v", r)
	} else {
		for _, f := range r.Files {
			if strings.ContainsAny(f.Path, " \n<") || strings.HasPrefix(f.Path, ".") {
				t.Errorf("a file by the name of %q", f.Path)
			}
		}
	}
	if err := l.Check(t.Context()); err != nil {
		t.Error(err)
	}
	t.Logf("%d things tried", n)
}
