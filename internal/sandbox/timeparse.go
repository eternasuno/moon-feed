package sandbox

import (
	"errors"
	"fmt"
	"strings"
	"time"
	_ "time/tzdata" // Embed IANA time zones for hosts without zone data.

	lua "github.com/arnodel/golua/runtime"
)

const (
	maxTimeTextBytes = 256
	maxZoneNameBytes = 64
)

var errUnknownZone = errors.New("unknown time zone")

func (run *execution) luaTimeParse(t *lua.Thread, c *lua.GoCont) (lua.Cont, error) {
	if err := c.CheckNArgs(2); err != nil {
		return nil, err
	}

	text, textOK := c.Arg(0).TryString()
	layout, layoutOK := c.Arg(1).TryString()
	if !textOK || !layoutOK {
		return nil, errors.New("ctx.time.parse requires text and layout strings")
	}

	if len(layout) > maxTimeTextBytes {
		return nil, errors.New("ctx.time.parse: layout exceeds 256 bytes")
	}

	t.RequireCPU(1 + uint64(len(text)+len(layout))/16)
	loc, err := run.timeParseLocation(c.Arg(2))
	if err != nil {
		return nil, fmt.Errorf("ctx.time.parse: %w", err)
	}

	if len(text) > maxTimeTextBytes {
		return failure(t, c, errors.New("invalid time: text too long")), nil
	}

	parsed, err := time.ParseInLocation(layout, text, loc)
	if err != nil {
		return failure(t, c, fmt.Errorf("invalid time: %w", err)), nil
	}

	return c.PushingNext1(t.Runtime, lua.IntValue(parsed.UnixMilli())), nil
}

func (run *execution) timeParseLocation(arg lua.Value) (*time.Location, error) {
	loc := time.UTC
	err := readOptions(arg, func(name string, value lua.Value) error {
		if name != "tz" {
			return fmt.Errorf("unknown option %q", name)
		}

		zone, ok := value.TryString()
		if !ok {
			return fmt.Errorf("invalid option %q", name)
		}

		var err error
		loc, err = run.zone(zone)

		return err
	})

	return loc, err
}

func (run *execution) zone(name string) (*time.Location, error) {
	if loc, ok := run.zones[name]; ok {
		return loc, nil
	}

	if !validZoneName(name) {
		return nil, errUnknownZone
	}

	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, fmt.Errorf("%w %q", errUnknownZone, name)
	}

	if run.zones == nil {
		run.zones = make(map[string]*time.Location)
	}

	run.zones[name] = loc

	return loc, nil
}

// validZoneName accepts canonical IANA names only, rejecting "Local", host
// aliases such as "localtime", and file paths.
func validZoneName(name string) bool {
	if name == "" || len(name) > maxZoneNameBytes || name == "Local" {
		return false
	}

	for segment := range strings.SplitSeq(name, "/") {
		if segment == "" || segment[0] < 'A' || segment[0] > 'Z' {
			return false
		}

		if strings.ContainsFunc(segment, invalidZoneRune) {
			return false
		}
	}

	return true
}

func invalidZoneRune(r rune) bool {
	return (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') &&
		r != '_' && r != '+' && r != '-'
}
