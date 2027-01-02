package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/term"
	"github.com/muesli/termenv"

	"github.com/SaiArnav/ZetaChat/adapters/demo"
	"github.com/SaiArnav/ZetaChat/adapters/discord"
	"github.com/SaiArnav/ZetaChat/adapters/local"
	"github.com/SaiArnav/ZetaChat/adapters/telegram"
	"github.com/SaiArnav/ZetaChat/adapters/whatsapp"
	"github.com/SaiArnav/ZetaChat/config"
	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/internal/applog"
	"github.com/SaiArnav/ZetaChat/internal/graphics"
	"github.com/SaiArnav/ZetaChat/internal/notify"
	"github.com/SaiArnav/ZetaChat/internal/safe"
	"github.com/SaiArnav/ZetaChat/internal/update"
	"github.com/SaiArnav/ZetaChat/internal/vault"
	"github.com/SaiArnav/ZetaChat/settings"
	"github.com/SaiArnav/ZetaChat/storage"
	"github.com/SaiArnav/ZetaChat/tui"
)

// version is set when a release is built: -ldflags "-X main.version=1.2.3".
var version = "dev"

func main() {
	args := os.Args[1:]
	demoMode := len(args) == 1 && args[0] == "--demo"
	var err error
	if len(args) > 0 && !demoMode {
		err = runCLI(args)
	} else {
		err = runUI(demoMode)
	}
	var again restart
	if errors.As(err, &again) { // everything is closed by now
		err = fmt.Errorf("the new version is in place, but it did not start. Start ZetaChat again: %w", again.Restart())
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "zetachat:", safe.Line(err.Error()))
		os.Exit(1)
	}
}

// restart ends the interface to start the program that is in place now.
type restart struct{ update.Store }

func (restart) Error() string { return "restart" }

// goBack asks, in plain text, when the version from the last update ended
// too early: its interface may be what does not work.
func goBack(st update.Store, back string, in io.Reader, out io.Writer) (bool, error) {
	fmt.Fprintf(out, "ZetaChat %s ended soon after its start. Go back to %s? [y/N] ", version, back)
	answer, _ := bufio.NewReader(in).ReadString('\n')
	if a := strings.ToLower(strings.TrimSpace(answer)); a != "y" && a != "yes" {
		return false, nil
	}
	return true, st.Back()
}

// load reads the settings file and the keys, which the system may have to open.
func load() (*config.Config, error) {
	slow := time.AfterFunc(2*time.Second, func() {
		fmt.Fprintln(os.Stderr, "Waiting for the keyring of this computer. It may be asking for its password.")
	})
	vault.Start()
	slow.Stop()
	return config.Load()
}

// runUI opens the interface. The demo uses made-up chats and a folder that is
// deleted afterwards; it never touches real data.
func runUI(demoMode bool) error {
	cfg := &config.Config{}
	if demoMode {
		dir, err := os.MkdirTemp("", "zetachat-demo-")
		if err != nil {
			return err
		}
		defer os.RemoveAll(dir)
		cfg.DataDir = dir
	} else {
		var err error
		if cfg, err = load(); err != nil {
			return err
		}
	}
	st := update.Store{Path: filepath.Join(cfg.DataDir, "update.json")}
	_, released := update.Parse(version)
	released = released && !demoMode
	updated := false
	if released {
		var back string
		if updated, back = st.Begin(version); back != "" {
			if yes, err := goBack(st, back, os.Stdin, os.Stdout); err != nil {
				return err
			} else if yes {
				return restart{st}
			}
		}
	}
	store, err := storage.Open(filepath.Join(cfg.DataDir, "cache.db"))
	if err != nil {
		return err
	}
	defer store.Close()
	// Every log line goes to a file: the screen belongs to the interface.
	logOut := applog.Setup(cfg.DataDir)
	if !demoMode {
		if err := vault.Folder(cfg.DataDir); err != nil {
			log.Printf("the rights of the folder could not be set: %v", err)
		}
		if err := vault.Problem(); err != nil {
			log.Printf("sign-ins are not encrypted: %v", err)
		}
	}
	set, setErr := settings.Load(filepath.Join(cfg.DataDir, "settings.json"))

	var adapters map[core.Platform]core.LiveMessenger
	if demoMode {
		adapters = map[core.Platform]core.LiveMessenger{}
		for _, p := range []core.Platform{core.PlatformTelegram, core.PlatformWhatsApp, core.PlatformLocal, core.PlatformDiscord} {
			adapters[p] = demo.WithFaces{Adapter: demo.New(p, nil)}
		}
	} else {
		if set.LocalName != "" {
			cfg.LocalName = set.LocalName
		}
		if set.Local == "" && local.Used(cfg.DataDir) { // on by itself in older versions
			set.Local = "on"
			_ = set.Save()
		}
		adapters = buildAdapters(cfg, store, localOn(cfg, set))
	}
	if a, ok := adapters[core.PlatformWhatsApp].(*whatsapp.Adapter); ok {
		a.SetLogWriter(logOut)
	}
	defer func() {
		for _, a := range adapters {
			_ = a.Close()
		}
	}()
	if !set.Welcomed && !termenv.HasDarkBackground() {
		set.Mode = "light" // what the first-run picker starts with
	}
	// Asks the terminal questions, so before anything else reads its answers.
	screen := graphics.Open(os.Stdin, os.Stdout)
	screen.Log = log.Printf
	defer screen.Leave()
	cw, ch := screen.Cell()
	log.Printf("pictures: %v, cell %dx%d", screen.Proto, cw, ch)
	opt := tui.Options{Screen: screen.Screen, Config: cfg, Settings: set, Store: store, Adapters: adapters, Demo: demoMode, Version: version, Profile: termenv.EnvColorProfile()}
	if !demoMode {
		opt.Notify = notify.Send
		opt.NewTelegram = func(id int, hash string) core.LiveMessenger { return telegram.New(id, hash, cfg.SessionPath) }
		if opt.LocalName = cfg.LocalName; opt.LocalName == "" {
			opt.LocalName = local.SuggestName()
		}
		if cfg.LocalEnabled {
			opt.NewLocal = func(name string) core.LiveMessenger { return newLocal(name, cfg, store) }
		}
		opt.NewDiscord = func(token string) core.LiveMessenger { return newDiscord(token, cfg, store) }
	}
	if released {
		opt.Updater = update.App{Source: update.Source{Current: version, Keys: update.Keys()}, Store: st}
		defer time.AfterFunc(update.Settled, func() { st.Keep(version) }).Stop()
	}
	model := tui.New(opt)
	if updated {
		model.Tell("Updated to " + version)
	}
	for _, w := range []string{cfg.Warning, errText(setErr), damaged(store.Damaged)} {
		if w != "" {
			model.Warn(w)
		}
	}
	_, err = tea.NewProgram(model.OnGlass(), tea.WithOutput(screen), tea.WithAltScreen(), tea.WithMouseCellMotion(), tea.WithReportFocus(), tea.WithFPS(60)).Run()
	switch {
	case err != nil:
	case model.Restart():
		return restart{st}
	case released:
		st.Keep(version)
	}
	return err
}

func damaged(old string) string {
	if old == "" {
		return ""
	}
	return "The saved chats were damaged, so ZetaChat reads them again from the services. The old file is " + filepath.Base(old)
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

func newDiscord(token string, cfg *config.Config, store *storage.Store) core.LiveMessenger {
	return discord.New(token, store, func() error { return cfg.SaveDiscord("") })
}

// localOn: Local tells the network that it is there, so only the user switches
// it on.
func localOn(cfg *config.Config, set *settings.Settings) bool {
	return cfg.LocalForced || cfg.LocalEnabled && set.Local == "on"
}

func newLocal(name string, cfg *config.Config, store *storage.Store) core.LiveMessenger {
	return local.New(local.Options{DataDir: cfg.DataDir, DisplayName: name, Store: store})
}

// buildAdapters instantiates every enabled platform adapter.
func buildAdapters(cfg *config.Config, store *storage.Store, lan bool) map[core.Platform]core.LiveMessenger {
	out := make(map[core.Platform]core.LiveMessenger, 4)

	if cfg.AppID != 0 && cfg.AppHash != "" {
		out[core.PlatformTelegram] = telegram.New(
			cfg.AppID, cfg.AppHash, cfg.SessionPath,
		)
	}
	if cfg.DiscordToken != "" {
		out[core.PlatformDiscord] = newDiscord(cfg.DiscordToken, cfg, store)
	}
	if lan {
		out[core.PlatformLocal] = newLocal(cfg.LocalName, cfg, store)
	}
	if cfg.WhatsAppEnabled {
		out[core.PlatformWhatsApp] = whatsapp.New(
			filepath.Join(cfg.DataDir, "whatsapp.db"),
		)
	}
	return out
}

// runCLI executes a subcommand: chats | open | search | send | whoami | outbox.
func runCLI(args []string) error {
	cmd := args[0]
	if cmd == "help" || cmd == "--help" || cmd == "-h" {
		usage()
		return nil
	}

	if cmd == "version" || cmd == "--version" || cmd == "-v" {
		fmt.Println("zetachat " + version)
		return nil
	}

	// Outbox inspection is local-only: no login, no credentials needed.
	if cmd == "outbox" {
		return cliOutbox(args[1:])
	}

	if !slices.Contains([]string{"chats", "open", "search", "send", "whoami"}, cmd) {
		usage()
		return fmt.Errorf("unknown command %q", cmd)
	}

	cfg, err := load()
	if err != nil {
		return err
	}
	if cfg.AppID == 0 || cfg.AppHash == "" {
		if cfg.Warning != "" {
			return errors.New(cfg.Warning)
		}
		return errors.New("Telegram is not set up: start ZetaChat without a command and open Telegram")
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	adapter := telegram.New(cfg.AppID, cfg.AppHash, cfg.SessionPath)
	adapter.Connect(ctx)
	defer adapter.Close()
	if err := signIn(ctx, adapter); err != nil {
		return fmt.Errorf("sign in: %w", err)
	}

	switch cmd {
	case "chats":
		return cliChats(adapter, args[1:])
	case "open":
		return cliOpen(adapter, args[1:])
	case "search":
		return cliSearch(adapter, args[1:])
	case "send":
		return cliSend(ctx, adapter, args[1:])
	case "whoami":
		fmt.Println(safe.Line(adapter.SelfName()))
		return nil
	default:
		usage()
		return fmt.Errorf("unknown command %q", cmd)
	}
}

// signIn waits for the connection. An account that is not linked yet is asked
// for its phone number, code and password here in the terminal.
func signIn(ctx context.Context, a *telegram.Adapter) error {
	<-a.Ready()
	err := a.AuthErr()
	if !errors.Is(err, core.ErrNeedsLink) {
		return err
	}
	if !isTTY() {
		return errors.New("Telegram is not linked yet: run zetachat and open Telegram first")
	}
	a.StartLink(ctx)
	in := bufio.NewReader(os.Stdin)
	for {
		select {
		case p := <-a.Prompts():
			if p.Error != "" {
				fmt.Fprintln(os.Stderr, p.Error)
			}
			fmt.Fprintf(os.Stderr, "Telegram %s: ", p.Kind)
			var line string
			if p.Kind == core.PromptPassword {
				b, err := term.ReadPassword(os.Stdin.Fd())
				fmt.Fprintln(os.Stderr)
				if err != nil {
					return err
				}
				line = string(b)
			} else if line, err = in.ReadString('\n'); err != nil {
				return err
			}
			p.Reply <- strings.TrimSpace(line)
		case ev := <-a.Events():
			if ev.Kind != core.EventConn {
				continue
			}
			if ev.On {
				return nil
			}
			if ev.Err != nil && !errors.Is(ev.Err, core.ErrNeedsLink) {
				return ev.Err
			}
		}
	}
}

func usage() {
	fmt.Println(`ZetaChat: Telegram, WhatsApp and people on your Wi-Fi, in the terminal.

  zetachat                     open the interface
  zetachat --demo              try it with sample chats, no account needed
  zetachat --version           print the version

These commands use Telegram:
  zetachat chats               list chats          (--json)
  zetachat open <chat>         show recent messages (--json)
  zetachat search <query>      search globally     (--json)
  zetachat send <chat> "<text>" send a message     (--yes to skip confirm)
  zetachat whoami              print the logged-in user
  zetachat outbox              list queued/failed messages (--json)

chat: "u123" | "g123" | "s123" | "@username"`)
}

// flagsJSON reports whether --json was passed and returns remaining args.
func flagsJSON(args []string) (rest []string, jsonOut bool) {
	for _, a := range args {
		switch a {
		case "--json", "-j":
			jsonOut = true
		default:
			rest = append(rest, a)
		}
	}
	return rest, jsonOut
}

func printJSON(v interface{}) {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		fmt.Fprintln(os.Stderr, "zetachat:", safe.Line(err.Error()))
		return
	}
	_, _ = os.Stdout.Write(append(safe.JSON(b), '\n'))
}

func cliChats(adapter *telegram.Adapter, args []string) error {
	rest, jsonOut := flagsJSON(args)
	_ = rest
	chats, err := adapter.Chats()
	if err != nil {
		return err
	}
	if jsonOut {
		printJSON(chats)
		return nil
	}
	for _, c := range chats {
		unread := ""
		if c.UnreadCount > 0 {
			unread = fmt.Sprintf("  [%d unread]", c.UnreadCount)
		}
		fmt.Printf("%-8s %s%s\n", c.ID, safe.Line(c.Name), unread)
	}
	return nil
}

func cliOpen(adapter *telegram.Adapter, args []string) error {
	rest, jsonOut := flagsJSON(args)
	if len(rest) < 1 {
		return errors.New("open requires a chat, e.g. zetachat open @username")
	}
	chatID := resolveChatID(rest[0])
	msgs, err := adapter.Messages(chatID)
	if err != nil {
		return err
	}
	if jsonOut {
		printJSON(msgs)
		return nil
	}
	if len(msgs) == 0 {
		fmt.Println("(no messages)")
		return nil
	}
	for _, m := range msgs {
		mark := "→"
		if m.Out {
			mark = "❯"
		}
		fmt.Printf("%s %-20s %s\n", mark, safe.Line(m.Sender.DisplayName), safe.Line(m.Text))
	}
	return nil
}

func cliSearch(adapter *telegram.Adapter, args []string) error {
	rest, jsonOut := flagsJSON(args)
	if len(rest) < 1 {
		return errors.New("search requires a query, e.g. zetachat search \"hello\"")
	}
	msgs, err := adapter.Search(strings.Join(rest, " "))
	if err != nil {
		return err
	}
	if jsonOut {
		printJSON(msgs)
		return nil
	}
	if len(msgs) == 0 {
		fmt.Println("no results")
		return nil
	}
	for _, m := range msgs {
		fmt.Printf("%-20s %s\n", safe.Line(m.Sender.DisplayName), safe.Line(m.Text))
	}
	return nil
}

func cliSend(ctx context.Context, adapter *telegram.Adapter, args []string) error {
	rest, _ := flagsJSON(args)

	yes := false
	kept := rest[:0]
	for _, a := range rest {
		if a == "--yes" {
			yes = true
		} else {
			kept = append(kept, a)
		}
	}
	rest = kept

	if len(rest) < 2 {
		return errors.New("send requires a chat and a message, e.g. zetachat send @arnav \"hello\"")
	}
	chatRef := rest[0]
	text := strings.Join(rest[1:], " ")

	// Never send silently: require an explicit confirmation.
	if !yes && isTTY() {
		fmt.Printf("Send to %q: %q [y/N] ", chatRef, text)
		var ans string
		if _, err := fmt.Scanln(&ans); err != nil || !strings.EqualFold(ans, "y") {
			return errors.New("send aborted")
		}
	} else if !yes {
		return errors.New("not a terminal; pass --yes to confirm the message")
	}

	chatID := resolveChatID(chatRef)
	if err := adapter.SendMessage(chatID, text); err != nil {
		return err
	}
	fmt.Println("sent ✓")
	return nil
}

// resolveChatID normalizes a chat reference to a core chatID.
func resolveChatID(ref string) string {
	ref = strings.TrimSpace(ref)
	if idRe.MatchString(ref) {
		return ref
	}
	return "@" + strings.TrimPrefix(ref, "@")
}

// idRe matches core chatIDs: "u123", "g123", "s123".
var idRe = regexp.MustCompile(`^[ugs][0-9]+$`)

// isTTY reports whether stdin is an interactive terminal.
func isTTY() bool {
	fi, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}

// cliOutbox lists queued/sending/failed outbox messages from local
// storage only — works offline and without any platform login.
func cliOutbox(args []string) error {
	_, jsonOut := flagsJSON(args)
	cfg, err := config.Default()
	if err != nil {
		return err
	}
	store, err := storage.Open(filepath.Join(cfg.DataDir, "cache.db"))
	if err != nil {
		return err
	}
	defer store.Close()
	items, err := store.ListOutbox()
	if err != nil {
		return err
	}
	if jsonOut {
		type row struct {
			ID         string `json:"id"`
			Platform   string `json:"platform"`
			ChatID     string `json:"chat_id"`
			Text       string `json:"text"`
			Attachment string `json:"attachment,omitempty"`
			Status     string `json:"status"`
			Attempts   int    `json:"attempts"`
			LastError  string `json:"last_error,omitempty"`
			CreatedAt  string `json:"created_at"`
		}
		rows := make([]row, 0, len(items))
		for _, it := range items {
			rows = append(rows, row{
				ID: it.ID, Platform: string(it.Platform), ChatID: it.ChatID,
				Text: it.Text, Attachment: it.Attachment, Status: string(it.Status),
				Attempts: it.Attempts, LastError: it.LastError,
				CreatedAt: it.CreatedAt.Format("2006-01-02T15:04:05Z07:00"),
			})
		}
		printJSON(rows)
		return nil
	}
	if len(items) == 0 {
		fmt.Println("outbox empty — nothing queued")
		return nil
	}
	for _, it := range items {
		mark := "◷"
		if it.Status == core.StatusFailed {
			mark = "!"
		}
		fmt.Printf("%s %-8s %-24s %s", mark, it.Platform, it.ChatID, safe.Line(it.Text))
		if it.Attachment != "" {
			fmt.Printf(" [file: %s]", safe.Line(filepath.Base(it.Attachment)))
		}
		if it.Attempts > 0 {
			fmt.Printf(" (attempts %d)", it.Attempts)
		}
		if it.LastError != "" {
			fmt.Printf(" — %s", safe.Line(it.LastError))
		}
		fmt.Println()
	}
	return nil
}
