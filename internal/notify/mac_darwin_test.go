package notify

import (
	"encoding/json"
	"os/exec"
	"strings"
	"testing"
)

// The real interpreter reads what we give it; nothing is shown.
func TestMacReadsTheText(t *testing.T) {
	in := `["Ada \"x\" ` + "`id`" + ` 👋","line $(id)","1"]`
	c := exec.Command("osascript", "-l", "JavaScript", "-e", macRead+"JSON.stringify(a)")
	c.Stdin = strings.NewReader(in)
	out, err := c.CombinedOutput()
	var got, want []string
	if err != nil || json.Unmarshal(out, &got) != nil {
		t.Fatalf("%v %s", err, out)
	}
	_ = json.Unmarshal([]byte(in), &want)
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("%q", got)
	}
}
