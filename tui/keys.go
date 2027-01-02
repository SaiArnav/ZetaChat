package tui

// action is something a key does. Keys can be changed in the settings file
// and in Settings.
type action struct {
	id, key, what string
	where         string // help section
}

var actions = []action{
	{"help", "?", "keys and help", "Everywhere"},
	{"commands", "ctrl+k", "commands", "Everywhere"},
	{"search", "ctrl+f", "search messages", "Everywhere"},
	{"settings", ",", "settings", "Everywhere"},
	{"home", "ctrl+g", "home screen", "Everywhere"},
	{"chats", "ctrl+b", "hide or show the chats", "Everywhere"},
	{"details", "ctrl+p", "hide or show the details", "Everywhere"},
	{"update", "ctrl+y", "see a new version of ZetaChat", "Everywhere"},
	{"quit", "ctrl+c", "quit", "Everywhere"},
	{"switch", "tab", "chats or message box", "Chats"},
	{"filter", "u", "all, unread or groups", "Chats"},
	{"find", "/", "find a chat by name", "Chats"},
	{"face", "P", "show the profile photo", "Chats"},
	{"rescan", "r", "look again for people nearby", "Home, chats"},
	{"newline", "alt+enter", "new line", "Writing"},
	{"older", "pgup", "older messages", "Writing"},
	{"newer", "pgdown", "newer messages", "Writing"},
	{"attach", "ctrl+o", "attach a file", "Writing"},
	{"emoji", "ctrl+t", "choose an emoji", "Writing"},
	{"record", "ctrl+r", "record a voice message", "Writing"},
	{"reply", "r", "reply", "On a message"},
	{"react", "+", "react", "On a message"},
	{"open", "o", "open a photo, voice message or file", "On a message"},
	{"save", "s", "save a file to Downloads", "On a message"},
	{"saveas", "S", "save a file in another folder", "On a message"},
	{"stop", "x", "stop a download", "On a message"},
	{"copy", "c", "copy the text", "On a message"},
	{"forward", "f", "forward", "On a message"},
	{"edit", "e", "edit", "On a message"},
	{"delete", "d", "delete", "On a message"},
	{"retry", "t", "send again", "On a message"},
}

func (m *Model) is(key, id string) bool {
	k := m.key(id)
	return key == k || id == "newline" && key == "ctrl+j"
}

func (m *Model) key(id string) string {
	if k := m.set.Keys[id]; k != "" {
		return k
	}
	for _, a := range actions {
		if a.id == id {
			return a.key
		}
	}
	return ""
}
