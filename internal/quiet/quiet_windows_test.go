package quiet

import (
	"strings"
	"testing"
)

// On Windows a program shares the console of the one that starts it, unless
// it is started without a window.
func TestProgramsDoNotShareOurConsole(t *testing.T) {
	if f := Command("cmd").SysProcAttr; f == nil || f.CreationFlags&0x08000000 == 0 {
		t.Fatal("the program would share the console")
	}
	out, err := Command("cmd", "/c", "echo works").Output()
	if err != nil || !strings.Contains(string(out), "works") {
		t.Fatalf("%q %v", out, err)
	}
}
