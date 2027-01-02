// Package notify shows a desktop notification with what the system already
// has. Titles and texts come from strangers, so they are only ever passed as
// data (standard input, environment or arguments), never as part of a script.
package notify

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/SaiArnav/ZetaChat/internal/quiet"
)

const windowsScript = `$ErrorActionPreference='Stop'
[void][Windows.UI.Notifications.ToastNotificationManager,Windows.UI.Notifications,ContentType=WindowsRuntime]
$x=[Windows.UI.Notifications.ToastNotificationManager]::GetTemplateContent([Windows.UI.Notifications.ToastTemplateType]::ToastText02)
$t=$x.GetElementsByTagName('text')
[void]$t.Item(0).AppendChild($x.CreateTextNode($env:ZETA_TITLE))
[void]$t.Item(1).AppendChild($x.CreateTextNode($env:ZETA_BODY))
if($env:ZETA_SOUND -ne '1'){$a=$x.CreateElement('audio');$a.SetAttribute('silent','true');[void]$x.DocumentElement.AppendChild($a)}
[Windows.UI.Notifications.ToastNotificationManager]::CreateToastNotifier('{1AC14E77-02E7-4E5D-B744-2EB1AE5198B7}\WindowsPowerShell\v1.0\powershell.exe').Show([Windows.UI.Notifications.ToastNotification]::new($x))`

// The text comes by standard input, where no other program can see it.
const (
	macRead = `ObjC.import('Foundation');
var a=JSON.parse(ObjC.unwrap($.NSString.alloc.initWithDataEncoding($.NSFileHandle.fileHandleWithStandardInput.readDataToEndOfFile,$.NSUTF8StringEncoding)));
`
	macScript = macRead + `var app=Application.currentApplication();app.includeStandardAdditions=true;
var o={withTitle:a[0]};if(a[2]==='1'){o.soundName='Ping'}
app.displayNotification(a[1],o)`
)

func clean(s string, n int) string {
	s = strings.Join(strings.Fields(strings.ToValidUTF8(strings.ReplaceAll(s, "\x00", ""), "")), " ")
	if r := []rune(s); len(r) > n {
		s = string(r[:n-1]) + "…"
	}
	if strings.HasPrefix(s, "-") {
		s = " " + s // never an option
	}
	return s
}

func command(goos, title, body string, sound bool) *exec.Cmd {
	title, body = clean(title, 80), clean(body, 200)
	s := "0"
	if sound {
		s = "1"
	}
	switch goos {
	case "windows":
		c := quiet.Command("powershell", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", windowsScript)
		c.Env = append(os.Environ(), "ZETA_TITLE="+title, "ZETA_BODY="+body, "ZETA_SOUND="+s)
		return c
	case "darwin":
		c := exec.Command("osascript", "-l", "JavaScript", "-e", macScript)
		in, _ := json.Marshal([]string{title, body, s})
		c.Stdin = bytes.NewReader(in)
		return c
	}
	esc := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;") // the body may hold markup
	args := []string{"--app-name=ZetaChat"}
	if sound {
		args = append(args, "--hint=string:sound-name:message-new-instant")
	}
	// notify-send takes the text only as an argument, which other users of the
	// computer can read for a moment. SECURITY.md says so.
	return exec.Command("notify-send", append(args, "--", title, esc.Replace(body))...)
}

// Send returns once the system has taken the notification.
func Send(title, body string, sound bool) error {
	return command(runtime.GOOS, title, body, sound).Run()
}
