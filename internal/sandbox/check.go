package sandbox

import (
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	lua "github.com/arnodel/golua/runtime"
)

// Check verifies that code compiles without executing it.
func Check(code string) (err error) {
	defer recoverEngineError(&err)
	r, err := newRuntime(code)
	if err != nil {
		return err
	}

	defer r.Close(&err)
	_, _, err = r.CompileLuaChunk("script", []byte(code))

	return scriptError(err)
}

func newRuntime(code string) (*lua.Runtime, error) {
	const maxCodeBytes = 256 << 10
	if len(code) > maxCodeBytes {
		return nil, errors.New("script exceeds 256 KiB")
	}

	return lua.New(io.Discard), nil
}

func recoverEngineError(err *error) {
	if value := recover(); value != nil {
		*err = errors.New(errorText(fmt.Sprintf("internal script engine error: %v", value)))
	}
}

func errorText(message string) string {
	const maxErrorBytes = 4 << 10
	if len(message) > maxErrorBytes {
		end := maxErrorBytes
		for end > 0 && !utf8.RuneStart(message[end]) {
			end--
		}

		message = strings.Clone(message[:end])
	}

	return strings.ToValidUTF8(message, "")
}
