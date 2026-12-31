package runtime

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/sys/unix"
)

// Runs itself in a new session, as only a session leader can be given a controlling terminal.
func TestTerminalWidthWithPipedStdio(t *testing.T) {
	const childKey = "OMP_TEST_TERMINAL_WIDTH"

	if os.Getenv(childKey) != "" {
		width, _ := (&Terminal{CmdFlags: &Flags{}}).TerminalWidth()
		fmt.Print(width)
		os.Exit(0)
	}

	cases := []struct {
		Name       string
		Columns    string
		Expected   string
		Controlled bool
	}{
		{Name: "controlling terminal", Controlled: true, Expected: "132"},
		{Name: "COLUMNS wins over the controlling terminal", Columns: "90", Controlled: true, Expected: "90"},
		{Name: "invalid COLUMNS", Columns: "invalid", Controlled: true, Expected: "132"},
		{Name: "no controlling terminal", Expected: "0"},
	}

	for _, tc := range cases {
		t.Run(tc.Name, func(t *testing.T) {
			cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestTerminalWidthWithPipedStdio$")
			cmd.Env = append(os.Environ(), childKey+"=1", "COLUMNS="+tc.Columns)
			cmd.Stdin = strings.NewReader("{}")
			cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}

			if tc.Controlled {
				cmd.ExtraFiles = []*os.File{openPty(t, 132)}
				cmd.SysProcAttr.Setctty = true
				cmd.SysProcAttr.Ctty = 3
			}

			width, err := cmd.Output()
			require.NoError(t, err)

			assert.Equal(t, tc.Expected, string(width))
		})
	}
}

func openPty(t *testing.T, columns uint16) *os.File {
	t.Helper()

	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Skipf("no pseudo terminal available: %v", err)
	}
	t.Cleanup(func() { _ = master.Close() })

	fd := int(master.Fd())
	require.NoError(t, unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0))
	require.NoError(t, unix.IoctlSetWinsize(fd, unix.TIOCSWINSZ, &unix.Winsize{Row: 40, Col: columns}))

	number, err := unix.IoctlGetInt(fd, unix.TIOCGPTN)
	require.NoError(t, err)

	slave, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", number), os.O_RDWR|unix.O_NOCTTY, 0)
	require.NoError(t, err)
	t.Cleanup(func() { _ = slave.Close() })

	return slave
}
