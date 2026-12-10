package sandbox

import (
	"errors"
	"time"

	lua "github.com/arnodel/golua/runtime"
)

const maxSleepSeconds = 60

var errSleepNumber = errors.New("ctx.sleep: seconds must be a number")

func (run *execution) luaSleep(_ *lua.Thread, c *lua.GoCont) (lua.Cont, error) {
	if err := c.Check1Arg(); err != nil {
		return nil, errSleepNumber
	}

	duration, err := sleepDuration(c.Arg(0))
	if err != nil {
		return nil, err
	}

	if err := run.ctx.Err(); err != nil {
		return nil, err
	}

	if deadline, ok := run.ctx.Deadline(); ok && duration > time.Until(deadline) {
		return nil, errors.New("ctx.sleep: exceeds the run deadline")
	}

	if duration == 0 {
		return c.Next(), nil
	}

	err = run.host.Sleep(run.ctx, duration)
	if err := run.ctx.Err(); err != nil {
		return nil, err
	}

	if err != nil {
		return nil, err
	}

	return c.Next(), nil
}

func sleepDuration(value lua.Value) (time.Duration, error) {
	if value.Type() != lua.IntType && value.Type() != lua.FloatType {
		return 0, errSleepNumber
	}

	seconds, _ := lua.ToFloat(value)

	// The negated form also rejects NaN.
	if !(seconds >= 0 && seconds <= maxSleepSeconds) {
		return 0, errors.New("ctx.sleep: seconds must be between 0 and 60")
	}

	return time.Duration(seconds * float64(time.Second)), nil
}
