package settings

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/castwright/spritewright/internal/avatars"
)

const commandKey = "commands.commands.<id>."

// docs/settings.md lists every key with its default and range. This reads its
// tables and compares them with the code, both ways.
func TestDocsListEverySetting(t *testing.T) {
	b, err := os.ReadFile("../../docs/settings.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range docProblems(string(b)) {
		t.Error(p)
	}
}

// The check itself has to notice drift, and not mind Windows line endings.
func TestDocsCheckNotices(t *testing.T) {
	b, err := os.ReadFile("../../docs/settings.md")
	if err != nil {
		t.Fatal(err)
	}
	page := strings.ReplaceAll(string(b), "\r\n", "\n")
	if p := docProblems(strings.ReplaceAll(page, "\n", "\r\n")); len(p) > 0 {
		t.Errorf("with CRLF: %v", p)
	}
	for name, tc := range map[string]struct{ old, new, want string }{
		"missing key":     {"| `avatars.raid_party` |", "| `avatars.raid` |", "avatars.raid_party: not in the page"},
		"unknown key":     {"| `emotes.chat` |", "| `emotes.chatty` |", "emotes.chatty: in the page, not in the code"},
		"default":         {"| `avatars.idle_minutes` | `10` |", "| `avatars.idle_minutes` | `15` |", "avatars.idle_minutes: default"},
		"range":           {"| 0–50 |", "| 1–50 |", "avatars.raid_party: range"},
		"cooldown range":  {"| 0–3600 | Seconds before anyone can.", "| 0–60 | Seconds before anyone can.", commandKey + "global_cooldown: range"},
		"choice":          {"`everyone` or `subscribers`", "`everyone` only", "avatars.spawn: subscribers"},
		"level":           {"`moderator` or `broadcaster`", "or `moderator`", commandKey + "level: broadcaster"},
		"event effect":    {"| `cheer` | `sparkle` |", "| `cheer` | `coins` |", "event cheer"},
		"command default": {"| `jump` | `jump` | `true` | `everyone` | `5` | `0` |", "| `jump` | `jump` | `true` | `everyone` | `9` | `0` |", "command jump"},
		"effect":          {"`hearts` and `coins`;", "`hearts`;", "effect coins"},
	} {
		if !strings.Contains(page, tc.old) {
			t.Errorf("%s: the page has no %q to change", name, tc.old)
			continue
		}
		got := strings.Join(docProblems(strings.Replace(page, tc.old, tc.new, 1)), "\n")
		if !strings.Contains(got, tc.want) {
			t.Errorf("%s: problems %q lack %q", name, got, tc.want)
		}
	}
}

// docProblems is everything that page and the code disagree on.
func docProblems(page string) (out []string) {
	bad := func(f string, a ...any) { out = append(out, fmt.Sprintf(f, a...)) }
	page = strings.ReplaceAll(page, "\r\n", "\n")
	section := func(heading string) string {
		_, rest, ok := strings.Cut(page, "\n### "+heading+"\n")
		if !ok {
			bad("no section called %q", heading)
		}
		rest, _, _ = strings.Cut(rest, "\n#")
		return rest
	}

	documented := map[string][]string{}
	for _, name := range []string{"Source", "Avatars", "Commands", "Emotes", "Questwright", "Viewer panel"} {
		maps.Copy(documented, rows(section(name)))
	}
	defaults := map[string]any{}
	leaves("", reflect.ValueOf(Defaults()), defaults)
	for _, key := range slices.Sorted(maps.Keys(defaults)) {
		def := defaults[key]
		row, ok := documented[key]
		if !ok || len(row) < 3 {
			bad("%s: not in the page", key)
			continue
		}
		// These have tables of their own.
		if key != "avatars.event_effects" && key != "commands.commands" && !strings.HasPrefix(key, commandKey) {
			want, _ := json.Marshal(def)
			if !sameJSON(row[1], want) {
				bad("%s: default is %s, the page says %s", key, want, row[1])
			}
		}
		if _, isInt := def.(int); isInt {
			if want := rangeOf(key); row[2] != want {
				bad("%s: range is %s, the page says %s", key, want, row[2])
			}
		}
	}
	for _, key := range slices.Sorted(maps.Keys(documented)) {
		if _, ok := defaults[key]; !ok {
			bad("%s: in the page, not in the code", key)
		}
	}

	choices := func(key string, cell int, names ...string) {
		for _, n := range names {
			if row := documented[key]; len(row) <= cell || !strings.Contains(row[cell], "`"+n+"`") {
				bad("%s: %s isn't listed as a choice", key, n)
			}
		}
	}
	choices("avatars.spawn", 2, avatars.SpawnEveryone, avatars.SpawnSubscribers)
	choices("avatars.redemptions", 3, avatars.ActionJump, avatars.ActionAttack, avatars.ActionDance, avatars.ActionSit)
	choices(commandKey+"level", 2, slices.Sorted(maps.Keys(levels))...)

	effects := section("Event effects")
	intro, _, _ := strings.Cut(effects, "\n|")
	for _, name := range slices.Sorted(maps.Keys(avatars.DefaultEffects)) {
		if !strings.Contains(intro, "`"+name+"`") {
			bad("effect %s isn't listed", name)
		}
	}
	events := map[string][]string{}
	for event, effect := range Defaults().Avatars.EventEffects {
		events[event] = []string{event, effect}
	}
	sameRows(bad, "event", events, rows(effects))

	commands := map[string][]string{}
	for id, c := range Defaults().Commands.Commands {
		commands[id] = []string{id, c.Word, fmt.Sprint(c.Enabled), c.Level, fmt.Sprint(c.UserCooldown), fmt.Sprint(c.GlobalCooldown)}
	}
	sameRows(bad, "command", commands, rows(section("Command defaults")))
	return out
}

func sameRows(bad func(string, ...any), what string, code, page map[string][]string) {
	for _, k := range slices.Sorted(maps.Keys(code)) {
		if !slices.Equal(code[k], page[k]) {
			bad("%s %s: the code has %q, the page %q", what, k, code[k], page[k])
		}
	}
	for _, k := range slices.Sorted(maps.Keys(page)) {
		if _, ok := code[k]; !ok {
			bad("%s %s: in the page, not in the code", what, k)
		}
	}
}

// rows is a section's table rows by their first cell, which is always code. A
// cell that's one piece of code loses its backticks.
func rows(section string) map[string][]string {
	out := map[string][]string{}
	for line := range strings.Lines(section) {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "| `") {
			continue
		}
		var cells []string
		for cell := range strings.SplitSeq(strings.Trim(line, "|"), "|") {
			cell = strings.TrimSpace(cell)
			if inner := strings.Trim(cell, "`"); cell == "`"+inner+"`" && !strings.Contains(inner, "`") {
				cell = inner
			}
			cells = append(cells, cell)
		}
		out[cells[0]] = cells
	}
	return out
}

// leaves collects every key under v, dotted, with its value. A map is one key;
// the commands' fields are listed once, for all of them.
func leaves(prefix string, v reflect.Value, out map[string]any) {
	for f, fv := range v.Fields() {
		name, _, _ := strings.Cut(f.Tag.Get("json"), ",")
		if fv.Kind() == reflect.Struct {
			leaves(prefix+name+".", fv, out)
			continue
		}
		out[prefix+name] = fv.Interface()
		if fv.Type() == reflect.TypeFor[map[string]CommandSpec]() {
			leaves(commandKey, reflect.ValueOf(CommandSpec{}), out)
		}
	}
}

func sameJSON(cell string, want []byte) bool {
	var a, b any
	return json.Unmarshal([]byte(cell), &a) == nil && json.Unmarshal(want, &b) == nil && reflect.DeepEqual(a, b)
}

var rangeMessage = regexp.MustCompile(`: -1; must be (\d+) to (\d+)$`)

// rangeOf is a number's range as the page writes it, got from Validate by
// setting the number to -1, which none of them allow.
func rangeOf(key string) string {
	s := Defaults()
	if field, ok := strings.CutPrefix(key, commandKey); ok {
		c := s.Commands.Commands["jump"]
		setInt(reflect.ValueOf(&c).Elem(), field)
		s.Commands.Commands["jump"] = c
		key = "commands.jump." + field
	} else {
		setInt(reflect.ValueOf(&s).Elem(), key)
	}
	for _, e := range s.Validate() {
		if m := rangeMessage.FindStringSubmatch(e); m != nil && strings.HasPrefix(e, key+":") {
			return m[1] + "–" + m[2]
		}
	}
	return "missing: Validate takes anything"
}

// setInt sets the field at a dotted key to -1.
func setInt(v reflect.Value, key string) {
	name, rest, more := strings.Cut(key, ".")
	for f, fv := range v.Fields() {
		if tag, _, _ := strings.Cut(f.Tag.Get("json"), ","); tag != name {
			continue
		}
		if more {
			setInt(fv, rest)
		} else {
			fv.SetInt(-1)
		}
	}
}

// The page says a command in the file needs all five of its keys.
func TestPartialCommandIsRefused(t *testing.T) {
	path := t.TempDir() + "/config.json"
	if err := os.WriteFile(path, []byte(`{"commands": {"commands": {"jump": {"word": "hop"}}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), "commands.jump.level") {
		t.Errorf("a command with only a word: %v; docs/settings.md says it needs every key", err)
	}
}
