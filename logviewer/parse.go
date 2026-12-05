package logviewer

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Entry is one parsed log record.
type Entry struct {
	At      time.Time // zero when the record has no readable time
	IP      string
	Time    string
	Level   string
	Message string
	Fields  []Field
}

// Field is one structured key/value pair of a record.
type Field struct{ Key, Value string }

// maxRead caps how much of a file is parsed; older bytes are skipped.
// ponytail: tail-only read, add streaming + index if files grow past this.
const maxRead = 20 << 20

func readEntries(path string) ([]Entry, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	if st, err := f.Stat(); err == nil && st.Size() > maxRead {
		if _, err := f.Seek(st.Size()-maxRead, io.SeekStart); err != nil {
			return nil, err
		}
	}

	var entries []Entry
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	for sc.Scan() {
		if line := strings.TrimSpace(sc.Text()); line != "" {
			entries = append(entries, parseLine(line))
		}
	}

	return entries, sc.Err()
}

func parseLine(line string) Entry {
	e := parseRecord(line)
	e.At, _ = time.Parse(time.RFC3339Nano, e.Time)
	for i, f := range e.Fields {
		if f.Key == "ip" {
			e.IP = f.Value
			e.Fields = append(e.Fields[:i:i], e.Fields[i+1:]...)
			break
		}
	}

	return e
}

func parseRecord(line string) Entry {
	if strings.HasPrefix(line, "{") {
		if e, ok := parseJSON(line); ok {
			return e
		}
	}
	if e, ok := parseText(line); ok {
		return e
	}

	return Entry{Level: "unknown", Message: line}
}

func parseJSON(line string) (Entry, bool) {
	var m map[string]any
	if json.Unmarshal([]byte(line), &m) != nil {
		return Entry{}, false
	}

	e := Entry{Time: str(m["time"]), Level: normalize(str(m["level"])), Message: str(m["message"])}
	if e.Message == "" {
		e.Message = str(m["msg"])
	}
	for _, k := range []string{"time", "level", "message", "msg"} {
		delete(m, k)
	}
	for _, k := range slices.Sorted(maps.Keys(m)) {
		e.Fields = append(e.Fields, Field{k, str(m[k])})
	}

	return e, e.Level != "" || e.Message != ""
}

func parseText(line string) (Entry, bool) {
	var e Entry
	var found bool
	for _, kv := range splitPairs(line) {
		found = true
		switch kv.Key {
		case "time":
			e.Time = kv.Value
		case "level":
			e.Level = normalize(kv.Value)
		case "msg":
			e.Message = kv.Value
		default:
			e.Fields = append(e.Fields, kv)
		}
	}

	return e, found && e.Level != ""
}

// splitPairs reads slog text output: key=value or key="quoted value".
func splitPairs(s string) []Field {
	var out []Field
	for s = strings.TrimLeft(s, " "); s != ""; s = strings.TrimLeft(s, " ") {
		eq := strings.IndexByte(s, '=')
		if eq <= 0 || strings.ContainsRune(s[:eq], ' ') {
			return out
		}
		key := s[:eq]
		s = s[eq+1:]

		var val string
		if strings.HasPrefix(s, `"`) {
			end := quotedEnd(s)
			if end < 0 {
				return out
			}
			val, _ = strconv.Unquote(s[:end])
			s = s[end:]
		} else {
			sp := strings.IndexByte(s, ' ')
			if sp < 0 {
				sp = len(s)
			}
			val, s = s[:sp], s[sp:]
		}
		out = append(out, Field{key, val})
	}

	return out
}

func quotedEnd(s string) int {
	for i := 1; i < len(s); i++ {
		switch s[i] {
		case '\\':
			i++
		case '"':
			return i + 1
		}
	}

	return -1
}

func normalize(level string) string {
	l := strings.ToLower(level)
	switch l {
	case "warn":
		return "warning"
	}

	return l
}

func str(v any) string {
	switch x := v.(type) {
	case nil:
		return ""
	case string:
		return x
	case time.Time:
		return x.Format(time.RFC3339Nano)
	case map[string]any, []any:
		b, _ := json.Marshal(x)
		return string(b)
	default:
		return fmt.Sprint(x)
	}
}
