package discord

import (
	"bytes"
	"encoding/json"
	"errors"
	"image"
	"image/png"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/SaiArnav/ZetaChat/core"
	"github.com/SaiArnav/ZetaChat/internal/media"
	"github.com/SaiArnav/ZetaChat/outbox"
)

// A pretend Discord: its HTTP interface, its gateway and its file server.
type fake struct {
	t       *testing.T
	flags   int
	token   string // what it accepts
	refuse  int    // the code that the gateway closes with
	gateway *httptest.Server

	mu     sync.Mutex
	answer map[string]string // "GET /channels/1/messages" → JSON; "404 {…}" for an error
	calls  []call
	ident  map[string]any
	conn   *websocket.Conn
	seq    int
}

type call struct {
	what string // method, path and query
	body []byte
	kind string
}

func (f *fake) RoundTrip(r *http.Request) (*http.Response, error) {
	c := call{what: r.Method + " " + r.URL.RequestURI(), kind: r.Header.Get("Content-Type")}
	c.what = strings.Replace(c.what, "/api/v9", "", 1)
	if r.Body != nil {
		c.body, _ = io.ReadAll(r.Body)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, c)
	say := func(status int, body string) (*http.Response, error) {
		return &http.Response{StatusCode: status, Status: http.StatusText(status), Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	}
	if r.URL.Host == "discord.com" && r.Header.Get("Authorization") != "Bot "+f.token {
		return say(401, `{"message":"401: Unauthorized","code":0}`)
	}
	if r.URL.Host != "discord.com" && r.Header.Get("Authorization") != "" {
		f.t.Error("the token went to the file server")
	}
	switch c.what {
	case "GET /oauth2/applications/@me":
		b, _ := json.Marshal(map[string]any{"id": "900", "name": "Pebble", "flags": f.flags})
		return say(200, string(b))
	case "GET /gateway":
		return say(200, `{"url":"`+strings.Replace(f.gateway.URL, "http", "ws", 1)+`"}`)
	}
	a, ok := f.answer[c.what]
	if !ok {
		a, ok = f.answer[strings.SplitN(c.what, "?", 2)[0]]
	}
	switch {
	case !ok:
		return say(404, `{"message":"Unknown","code":10003}`)
	case a == "":
		return say(204, "")
	case strings.HasPrefix(a, "4"):
		return say(400, a[4:])
	}
	return say(200, a)
}

func (f *fake) serve(w http.ResponseWriter, r *http.Request) {
	up := websocket.Upgrader{}
	c, err := up.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer c.Close()
	_ = c.WriteJSON(map[string]any{"op": 10, "d": map[string]any{"heartbeat_interval": 45000}})
	var id struct {
		Op int            `json:"op"`
		D  map[string]any `json:"d"`
	}
	if c.ReadJSON(&id) != nil {
		return
	}
	f.mu.Lock()
	f.ident, f.conn = id.D, c
	refuse := f.refuse
	f.mu.Unlock()
	if refuse != 0 {
		_ = c.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(refuse, "no"))
		return
	}
	f.send("READY", `{"v":9,"session_id":"s1","user":{"id":"1","username":"pebble","bot":true},"private_channels":[],"guilds":[{"id":"10","unavailable":true}]}`)
	f.send("GUILD_CREATE", server)
	for {
		if _, _, err := c.ReadMessage(); err != nil {
			return
		}
	}
}

func (f *fake) send(event, data string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.seq++
	if err := f.conn.WriteJSON(map[string]any{"op": 0, "s": f.seq, "t": event, "d": json.RawMessage(data)}); err != nil {
		f.t.Errorf("send %s: %v", event, err)
	}
}

func (f *fake) called(prefix string) (out []call) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.calls {
		if strings.HasPrefix(c.what, prefix) {
			out = append(out, c)
		}
	}
	return out
}

// The bot (role 50) sees general, not staff. In news it can only read.
const server = `{"id":"10","name":"Ice Club","icon":"abc","owner_id":"2","member_count":3,"default_message_notifications":0,
"roles":[{"id":"10","name":"@everyone","permissions":"274877975616"},{"id":"51","name":"Admins","permissions":"8"}],
"members":[{"user":{"id":"1","username":"pebble","bot":true},"roles":[]},{"user":{"id":"2","username":"mira","global_name":"Mira","avatar":"m1"},"nick":"Captain","roles":["51"]}],
"channels":[
{"id":"100","type":0,"name":"general","topic":"All about ice","last_message_id":"1100000000000000000"},
{"id":"101","type":0,"name":"staff","permission_overwrites":[{"id":"10","type":0,"allow":"0","deny":"1024"}]},
{"id":"102","type":5,"name":"news","permission_overwrites":[{"id":"10","type":0,"allow":"0","deny":"2048"}]},
{"id":"103","type":2,"name":"Voice"},{"id":"104","type":4,"name":"Things"},{"id":"105","type":15,"name":"Questions"}],
"threads":[{"id":"106","type":11,"name":"How thick is it?","parent_id":"105"}]}`

func init() { reloadAfter, retryAfter = time.Millisecond, 20*time.Millisecond }

type store []core.Chat

func (s store) CachedChatsFor(core.Platform) ([]core.Chat, error) { return s, nil }

const everything = flagContent | flagMembers | flagPresence

func start(t *testing.T, f *fake, kept store) *Adapter {
	t.Helper()
	f.t, f.token = t, "good.token.x"
	if f.answer == nil {
		f.answer = map[string]string{}
	}
	f.gateway = httptest.NewServer(http.HandlerFunc(f.serve))
	a := New("good.token.x", kept, nil)
	a.client.Transport, a.files.Transport = counting{f}, f
	t.Cleanup(func() {
		_ = a.Close()
		f.gateway.CloseClientConnections()
		f.gateway.Close()
	})
	return a
}

// online returns a connected bot whose server has arrived.
func online(t *testing.T, f *fake, kept ...core.Chat) *Adapter {
	t.Helper()
	a := start(t, f, kept)
	a.Connect(t.Context())
	event(t, a, core.EventReload)
	return a
}

func event(t *testing.T, a *Adapter, k core.EventKind) core.Event {
	t.Helper()
	for {
		select {
		case ev := <-a.Events():
			if ev.Kind == k {
				return ev
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("no event %d; error: %v", k, a.AuthErr())
		}
	}
}

func update(t *testing.T, a *Adapter) core.Message {
	t.Helper()
	select {
	case m := <-a.Updates():
		return m
	case <-time.After(10 * time.Second):
		t.Fatal("no message")
	}
	return core.Message{}
}

func byName(cs []core.Chat) map[string]core.Chat {
	out := map[string]core.Chat{}
	for _, c := range cs {
		out[c.Name] = c
	}
	return out
}

func TestOnlyWhatTheBotMaySeeIsAChat(t *testing.T) {
	t.Parallel()
	a := online(t, &fake{flags: everything})
	cs, err := a.Chats()
	if err != nil {
		t.Fatal(err)
	}
	m := byName(cs)
	if len(cs) != 3 || m["#general (Ice Club)"].ID != "100" || m["How thick is it? (Ice Club)"].ID != "106" {
		t.Fatalf("chats = %+v", cs)
	}
	if m["#general (Ice Club)"].ReadOnly || !m["#news (Ice Club)"].ReadOnly || !m["#news (Ice Club)"].IsGroup {
		t.Errorf("news must be read-only, general not: %+v", cs)
	}
	fs, err := a.Folders(t.Context())
	if err != nil || len(fs) != 1 || fs[0].Name != "Ice Club" || !slices.Contains(fs[0].Chats, "100") {
		t.Errorf("folders = %+v, %v", fs, err)
	}
	if a.SelfName() != "pebble" {
		t.Errorf("name = %q", a.SelfName())
	}
}

func TestOnlyAllowedSwitchesAreAskedFor(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		flags int
		want  int
		note  string
	}{
		{0, int(plainIntents), "Message Content is off"},
		{1 << 19, int(plainIntents) | 1<<15, "Server Members is off"},
		{everything, int(plainIntents) | 1<<15 | 1<<1 | 1<<8, "This is a bot"},
	} {
		f := &fake{flags: c.flags}
		a := online(t, f)
		if got := int(f.ident["intents"].(float64)); got != c.want {
			t.Errorf("flags %b: intents %b, want %b", c.flags, got, c.want)
		}
		note, link := a.Guide()
		if !strings.Contains(note, c.note) || !strings.Contains(link, "client_id=900") || strings.Contains(link, "permissions=8&") {
			t.Errorf("guide = %q %q", note, link)
		}
		if c.flags == everything && strings.Contains(note, " off") {
			t.Errorf("nothing is off: %q", note)
		}
	}
}

func TestWrongTokenAsksForAnother(t *testing.T) {
	t.Parallel()
	for name, f := range map[string]*fake{"http": {}, "gateway": {refuse: 4004}} {
		a := start(t, f, nil)
		if name == "http" {
			f.token = "other"
		}
		a.Connect(t.Context())
		if ev := event(t, a, core.EventConn); ev.On || !errors.Is(ev.Err, core.ErrNeedsLink) || !strings.Contains(ev.Err.Error(), "Reset Token") {
			t.Errorf("%s: %+v", name, ev)
		}
		if strings.Contains(a.AuthErr().Error(), "good.token") {
			t.Error("the token is in the error")
		}
		select {
		case <-a.done:
		case <-time.After(5 * time.Second):
			t.Errorf("%s: it goes on asking", name)
		}
	}
}

func TestBrokenConnectionComesBack(t *testing.T) {
	t.Parallel()
	f := &fake{flags: everything}
	a := online(t, f)
	f.mu.Lock()
	_ = f.conn.Close()
	f.mu.Unlock()
	if ev := event(t, a, core.EventConn); ev.On || !errors.Is(ev.Err, core.ErrOffline) {
		t.Fatalf("%+v", ev)
	}
	if ev := event(t, a, core.EventConn); !ev.On {
		t.Fatalf("%+v", ev)
	}
}

// The owner switches something off in the Developer Portal while connected.
func TestChangedSwitchesAreReadAgain(t *testing.T) {
	t.Parallel()
	f := &fake{flags: everything}
	a := online(t, f)
	f.mu.Lock()
	f.flags, f.refuse = 0, 4014
	_ = f.conn.Close()
	f.mu.Unlock()
	for { // the first loss, then the refusal
		if ev := event(t, a, core.EventConn); ev.Err != nil && strings.Contains(ev.Err.Error(), "switch") {
			break
		}
	}
	f.mu.Lock()
	f.refuse = 0
	f.mu.Unlock()
	for ev := event(t, a, core.EventConn); !ev.On; ev = event(t, a, core.EventConn) {
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if got := int(f.ident["intents"].(float64)); got != int(plainIntents) {
		t.Errorf("it still asks for what is off: %b", got)
	}
}

func TestLiveMessagesAreCountedAndRead(t *testing.T) {
	t.Parallel()
	f := &fake{flags: everything}
	a := online(t, f)
	f.send("MESSAGE_CREATE", `{"id":"500","channel_id":"100","guild_id":"10","type":0,"content":"hi <@1>, see <#102> <:fish:77> <@&51>","timestamp":"2026-12-29T10:00:00Z",
		"author":{"id":"2","username":"mira","global_name":"Mira"},"member":{"nick":"Captain"},"mentions":[{"id":"1","username":"pebble"}]}`)
	m := update(t, a)
	if m.Text != "hi @pebble, see #news :fish: @Admins" || m.Sender.DisplayName != "Captain" || !m.MentionsMe || m.Out || m.ChatID != "100" {
		t.Errorf("%+v", m)
	}
	c, ok := a.Chat("100")
	if !ok || c.UnreadCount != 1 || c.LastMessage == nil || c.LastMessage.ID != "500" {
		t.Errorf("chat = %+v", c)
	}
	_ = a.MarkChatRead("100", "500")
	if c, _ = a.Chat("100"); c.UnreadCount != 0 {
		t.Errorf("still %d unread", c.UnreadCount)
	}
	// Nothing comes from where the bot has no right to look, or from voice.
	f.send("MESSAGE_CREATE", `{"id":"501","channel_id":"103","guild_id":"10","content":"voice","author":{"id":"2","username":"mira"}}`)
	f.send("MESSAGE_CREATE", `{"id":"502","channel_id":"900","content":"hello bot","author":{"id":"3","username":"jun","global_name":"Jun","avatar":"j1"}}`)
	if m = update(t, a); m.ID != "502" {
		t.Errorf("got %+v", m)
	}
	if c, ok = a.Chat("900"); !ok || c.IsGroup || c.Name != "Jun" || c.UnreadCount != 1 {
		t.Errorf("direct chat = %+v", c)
	}
	f.send("MESSAGE_UPDATE", `{"id":"500","channel_id":"100","guild_id":"10","content":"hi there","edited_timestamp":"2026-12-29T10:01:00Z","author":{"id":"2","username":"mira"}}`)
	if ev := event(t, a, core.EventEdited); ev.Text != "hi there" || ev.MessageIDs[0] != "500" {
		t.Errorf("%+v", ev)
	}
	f.send("MESSAGE_DELETE", `{"id":"500","channel_id":"100","guild_id":"10"}`)
	if ev := event(t, a, core.EventDeleted); ev.MessageIDs[0] != "500" || ev.ChatID != "100" {
		t.Errorf("%+v", ev)
	}
	f.send("TYPING_START", `{"channel_id":"100","guild_id":"10","user_id":"2","timestamp":1}`)
	if ev := event(t, a, core.EventTyping); ev.User.DisplayName != "Captain" || !ev.On {
		t.Errorf("%+v", ev)
	}
	f.send("PRESENCE_UPDATE", `{"user":{"id":"3"},"guild_id":"10","status":"idle"}`)
	if ev := event(t, a, core.EventPresence); ev.ChatID != "900" || !ev.On {
		t.Errorf("%+v", ev)
	}
}

func TestWhatZetaChatKnowsAboutAChatStays(t *testing.T) {
	t.Parallel()
	old := time.Unix(1_600_000_000, 0)
	a := online(t, &fake{flags: everything},
		core.Chat{ID: "100", IsGroup: true, Pinned: true, MutedUntil: core.MuteForever, UpdatedAt: old},
		core.Chat{ID: "102", IsGroup: true, UnreadCount: 4, UpdatedAt: old},
		core.Chat{ID: "900", Name: "Jun", UpdatedAt: old})
	for range 2 { // asking twice must not count twice
		cs, err := a.Chats()
		if err != nil {
			t.Fatal(err)
		}
		m := byName(cs)
		if g := m["#general (Ice Club)"]; !g.Pinned || g.MutedUntil != core.MuteForever {
			t.Errorf("general = %+v", g)
		}
		if n := m["#news (Ice Club)"].UnreadCount; n != 4 {
			t.Errorf("news has %d unread", n)
		}
		if j, ok := m["Jun"]; !ok || j.IsGroup {
			t.Errorf("Discord has no list of direct chats, so the known one must stay: %+v", cs)
		}
	}
	b := online(t, &fake{flags: everything}, core.Chat{ID: "100", IsGroup: true, UpdatedAt: old})
	cs, _ := b.Chats()
	if !byName(cs)["#general (Ice Club)"].MarkedUnread {
		t.Error("something was written while ZetaChat was closed")
	}
}

const history = `[
{"id":"503","channel_id":"100","type":19,"content":"yes","timestamp":"2026-12-29T10:03:00Z","author":{"id":"1","username":"pebble"},"referenced_message":{"id":"502","channel_id":"100","content":"cold?","author":{"id":"2","username":"mira"}},"message_reference":{"message_id":"502"}},
{"id":"502","channel_id":"100","content":"cold?","timestamp":"2026-12-29T10:02:00Z","author":{"id":"2","username":"mira"},"reactions":[{"count":2,"me":true,"emoji":{"id":null,"name":"👍"}},{"count":1,"me":false,"emoji":{"id":"77","name":"fish"}}]},
{"id":"501","channel_id":"100","content":"","timestamp":"2026-12-29T10:01:00Z","author":{"id":"2","username":"mira"},"attachments":[
 {"id":"a1","filename":"ice.png","content_type":"image/png","size":70,"width":40,"height":30,"url":"https://cdn.discordapp.com/attachments/1/old.png"},
 {"id":"a2","filename":"clip.mp4","content_type":"video/mp4","size":9000000},{"id":"a3","filename":"voice-message.ogg","content_type":"audio/ogg","waveform":"AAA=","duration_secs":3.2}],
 "sticker_items":[{"id":"s1","name":"wave","format_type":1},{"id":"s2","name":"dance","format_type":3}]},
{"id":"500","channel_id":"100","type":7,"content":"","timestamp":"2026-12-29T10:00:00Z","author":{"id":"3","username":"jun"}},
{"id":"499","channel_id":"100","content":"","timestamp":"2026-12-29T09:00:00Z","author":{"id":"3","username":"jun"},"message_reference":{"type":1,"message_id":"9","channel_id":"8"},"message_snapshots":[{"message":{"content":"from afar","type":0}}]},
{"id":"498","channel_id":"100","content":"","timestamp":"2026-12-29T08:00:00Z","author":{"id":"3","username":"jun"}}]`

func TestHistoryIsTranslated(t *testing.T) {
	t.Parallel()
	f := &fake{flags: flagMembers, answer: map[string]string{"GET /channels/100/messages": history}}
	a := online(t, f)
	ms, err := a.Messages("100")
	if err != nil || len(ms) != 6 {
		t.Fatalf("%d messages, %v", len(ms), err)
	}
	if ms[0].Text != "(hidden: Message Content is off for this bot)" {
		t.Errorf("hidden text = %q", ms[0].Text)
	}
	if !ms[1].Forwarded || ms[1].Text != "from afar" {
		t.Errorf("forwarded = %+v", ms[1])
	}
	if ms[2].Text != "joined the server" {
		t.Errorf("joining = %q", ms[2].Text)
	}
	var kinds []core.AttachmentKind
	for _, x := range ms[3].Attachments {
		kinds = append(kinds, x.Kind)
	}
	if !slices.Equal(kinds, []core.AttachmentKind{core.KindPhoto, core.KindVideo, core.KindVoice, core.KindSticker, core.KindSticker}) || ms[3].Text != "" || ms[3].Attachments[4].MimeType != "application/json" {
		t.Errorf("attachments = %v, text %q", kinds, ms[3].Text)
	}
	if r := ms[4].Reactions; len(r) != 2 || r[0] != (core.Reaction{Emoji: "👍", Count: 2, Mine: true}) || r[1].Emoji != ":fish:" {
		t.Errorf("reactions = %+v", r)
	}
	if q := ms[5].ReplyTo; q == nil || q.Text != "cold?" || q.Sender != "Captain" || !ms[5].Out {
		t.Errorf("reply = %+v", ms[5])
	}
	if _, start, err := a.Older(t.Context(), "100", core.Message{ID: "498"}); err != nil || !start || len(f.called("GET /channels/100/messages?before=498&limit=100")) != 1 {
		t.Errorf("older: start %v, %v", start, err)
	}
	if _, err := a.Around(t.Context(), "100", "777"); !errors.Is(err, core.ErrGone) {
		t.Errorf("a message that is gone: %v", err)
	}
	if _, err := a.Search("ice"); !errors.Is(err, core.ErrUnsupported) {
		t.Errorf("search without Message Content: %v", err)
	}
}

func TestReactions(t *testing.T) {
	t.Parallel()
	f := &fake{flags: everything, answer: map[string]string{
		"GET /channels/100/messages":                                      history,
		"PUT /channels/100/messages/502/reactions/fish:77/@me":            "",
		"DELETE /channels/100/messages/502/reactions/%F0%9F%91%8D/@me":    "",
		"PUT /channels/100/messages/502/reactions/%E2%9D%A4%EF%B8%8F/@me": `400 {"code":10014,"message":"Unknown Emoji"}`,
		"PUT /channels/100/messages/502/reactions/%E2%9D%A4/@me":          "",
	}}
	a := online(t, f)
	if _, err := a.Messages("100"); err != nil {
		t.Fatal(err)
	}
	if err := a.React("100", "502", ":fish:"); err != nil { // one that is there already, of the server's own
		t.Error(err)
	}
	if len(f.called("DELETE /channels/100/messages/502/reactions")) != 1 {
		t.Error("the bot's old reaction stayed")
	}
	if err := a.React("100", "502", "❤️"); err != nil {
		t.Error(err)
	}
	f.send("MESSAGE_REACTION_ADD", `{"user_id":"1","message_id":"502","channel_id":"100","guild_id":"10","emoji":{"id":"77","name":"fish"}}`)
	ev := event(t, a, core.EventReaction)
	if len(ev.Reactions) != 2 || ev.Reactions[1] != (core.Reaction{Emoji: ":fish:", Count: 2, Mine: true}) {
		t.Errorf("%+v", ev.Reactions)
	}
	f.send("MESSAGE_REACTION_REMOVE_ALL", `{"message_id":"502","channel_id":"100"}`)
	if ev = event(t, a, core.EventReaction); ev.Reactions == nil || len(ev.Reactions) != 0 {
		t.Errorf("%+v", ev.Reactions)
	}
}

func TestSending(t *testing.T) {
	t.Parallel()
	f := &fake{flags: everything, answer: map[string]string{
		"POST /channels/100/messages": `{"id":"600","channel_id":"100","content":"ok","timestamp":"2026-12-29T11:00:00Z","author":{"id":"1","username":"pebble"}}`}}
	a := online(t, f)
	send := func(o core.Outgoing) map[string]any {
		t.Helper()
		n := len(f.called("POST"))
		o.ChatID, o.ClientID = "100", "local-1"
		m, err := a.Deliver(o)
		if err != nil || m.ID != "600" || !m.Out || m.ClientID != "local-1" {
			t.Fatalf("%+v, %v", m, err)
		}
		c := f.called("POST")[n]
		b := c.body
		if kind, p, _ := mime.ParseMediaType(c.kind); kind == "multipart/form-data" {
			form, err := multipart.NewReader(bytes.NewReader(c.body), p["boundary"]).ReadForm(1 << 20)
			if err != nil {
				t.Fatal(err)
			}
			b = []byte(form.Value["payload_json"][0])
			if h := form.File["files[0]"]; len(h) != 1 || h[0].Filename != "ice.png" || h[0].Header.Get("Content-Type") != "image/png" {
				t.Errorf("file = %+v", form.File)
			}
		}
		var out map[string]any
		if err := json.Unmarshal(b, &out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	p := send(core.Outgoing{Text: "hi @Ann Lee and @Ann @everyone", ReplyTo: "502", Mentions: []core.Mention{{ID: "7", Name: "Ann"}, {ID: "8", Name: "Ann Lee"}}})
	if p["content"] != "hi <@8> and <@7> @everyone" || p["enforce_nonce"] != true || len(p["nonce"].(string)) > 25 {
		t.Errorf("%v", p)
	}
	if parse := p["allowed_mentions"].(map[string]any)["parse"].([]any); len(parse) != 1 || parse[0] != "users" {
		t.Errorf("everyone would be called: %v", parse)
	}
	if r := p["message_reference"].(map[string]any); r["message_id"] != "502" || r["fail_if_not_exists"] != false {
		t.Errorf("reply = %v", r)
	}
	if again := send(core.Outgoing{Text: "x"}); again["nonce"] != p["nonce"] {
		t.Error("a retry must have the same number")
	}
	path := filepath.Join(t.TempDir(), "ice.png")
	var b bytes.Buffer
	_ = png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 8, 8)))
	if err := os.WriteFile(path, b.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	var done, total int64
	if p = send(core.Outgoing{Text: "look", Attachment: path, Progress: func(d, n int64) { done, total = d, n }}); p["content"] != "look" {
		t.Errorf("caption = %v", p)
	}
	if total == 0 || done != total {
		t.Errorf("progress %d of %d", done, total)
	}
	_, err := a.Deliver(core.Outgoing{ChatID: "100", Text: strings.Repeat("a", 2001)})
	if err == nil || !outbox.IsPermanent(err) || !strings.Contains(err.Error(), "2000") {
		t.Errorf("too long: %v", err)
	}
	f.mu.Lock()
	f.answer["POST /channels/100/messages"] = `400 {"code":50013,"message":"Missing Permissions"}`
	f.mu.Unlock()
	if _, err = a.Deliver(core.Outgoing{ChatID: "100", Text: "a"}); !outbox.IsPermanent(err) || !strings.Contains(err.Error(), "no permission") {
		t.Errorf("no rights: %v", err)
	}
}

func TestFilesGetAFreshLink(t *testing.T) {
	t.Parallel()
	f := &fake{flags: everything, answer: map[string]string{
		"GET /channels/100/messages":     history,
		"GET /channels/100/messages/501": `{"id":"501","channel_id":"100","author":{"id":"2"},"attachments":[{"id":"a1","filename":"ice.png","url":"https://cdn.discordapp.com/attachments/1/new.png"}]}`,
		"GET /attachments/1/new.png":     "picture",
		"GET /stickers/s1.png":           "sticker",
		"GET /avatars/2/m1.png":          "face",
		"GET /icons/10/abc.png":          "icon",
	}}
	a := online(t, f)
	ms, err := a.Messages("100")
	if err != nil {
		t.Fatal(err)
	}
	q, path := ms[3], filepath.Join(t.TempDir(), "x")
	want := func(s string, err error) {
		t.Helper()
		if b, _ := os.ReadFile(path); err != nil || string(b) != s {
			t.Errorf("got %q, %v; want %q", b, err, s)
		}
	}
	want("picture", a.Download(t.Context(), q, q.Attachments[0], path))
	want("sticker", a.Download(t.Context(), q, q.Attachments[3], path))
	if err := a.Download(t.Context(), q, q.Attachments[1], path); !errors.Is(err, core.ErrGone) {
		t.Errorf("a file that was taken out: %v", err)
	}
	if _, err := a.Preview(t.Context(), q, q.Attachments[1], path); err == nil {
		t.Error("a whole video came without being asked for")
	}
	// Faces: people by their photo, channels by their server's.
	f.answer["GET /users/2"] = `{"id":"2","username":"mira","avatar":"m1"}`
	delete(a.people, "2")
	v, err := a.Avatar(t.Context(), "2", "", false, path)
	want("face", err)
	n := len(f.called("GET /avatars"))
	if v2, _ := a.Avatar(t.Context(), "2", v, false, path); v2 != v || len(f.called("GET /avatars")) != n {
		t.Error("the same photo came again")
	}
	_, err = a.Avatar(t.Context(), "100", "", true, path)
	want("icon", err)
	if len(f.called("GET /icons/10/abc.png?size=1024")) != 1 {
		t.Error("the large picture was not asked for")
	}
}

func TestSearchAndMembers(t *testing.T) {
	t.Parallel()
	f := &fake{flags: everything, answer: map[string]string{
		"GET /guilds/10/messages/search": `{"total_results":2,"messages":[[{"id":"502","channel_id":"100","content":"cold?","author":{"id":"2","username":"mira"}}],[{"id":"1","channel_id":"101","content":"secret","author":{"id":"2","username":"mira"}}]]}`,
		"GET /guilds/10/members":         `[{"user":{"id":"2","username":"mira"},"nick":"Captain","roles":["51"]},{"user":{"id":"1","username":"pebble"},"roles":[]}]`,
	}}
	a := online(t, f)
	ms, err := a.Search("cold & ice")
	if err != nil || len(ms) != 1 || ms[0].ID != "502" || len(f.called("GET /guilds/10/messages/search?content=cold+%26+ice&limit=25")) != 1 {
		t.Errorf("%+v, %v, %v", ms, err, f.called("GET /guilds"))
	}
	g, err := a.Group("100")
	if err != nil || g.Total != 3 || len(g.Members) != 2 || !g.Members[0].Owner || !g.Members[0].Admin || !g.Members[1].Self || !strings.Contains(g.Description, "All about ice") {
		t.Errorf("%+v, %v", g, err)
	}
	_, _ = a.Group("102")
	if n := len(f.called("GET /guilds/10/members")); n != 1 {
		t.Errorf("the list was read %d times", n)
	}
}

func TestLogoutForgets(t *testing.T) {
	t.Parallel()
	f := &fake{flags: everything}
	a := online(t, f)
	gone := false
	a.forget = func() error { gone = true; return nil }
	if err := a.Logout(); err != nil || !gone || a.token != "" || !errors.Is(a.AuthErr(), core.ErrNeedsLink) {
		t.Errorf("%v, gone %v", err, gone)
	}
	if _, err := a.Deliver(core.Outgoing{ChatID: "100", Text: "x"}); !errors.Is(err, core.ErrOffline) {
		t.Errorf("%v", err)
	}
}

func TestFileLargerThanAnnounced(t *testing.T) {
	t.Parallel()
	f := &fake{flags: everything, answer: map[string]string{
		"GET /channels/100/messages/501": `{"id":"501","channel_id":"100","author":{"id":"2"},"attachments":[{"id":"a1","filename":"ice.png","size":70,"url":"https://cdn.discordapp.com/attachments/1/new.png"}]}`,
		"GET /attachments/1/new.png":     strings.Repeat("x", 3<<20),
		"GET /stickers/s1.png":           strings.Repeat("x", 9<<20),
	}}
	a := online(t, f)
	path := filepath.Join(t.TempDir(), "x")
	for _, att := range []core.Attachment{{ID: "a1"}, {ID: "s1", Ref: "sticker"}} {
		err := a.Download(t.Context(), core.Message{ID: "501", ChatID: "100"}, att, path)
		if st, e := os.Stat(path); !errors.Is(err, media.ErrMore) || e != nil || st.Size() > 6<<20 {
			t.Errorf("%s: %v", att.ID, err)
		}
	}
}
