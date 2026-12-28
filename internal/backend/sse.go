package backend

import (
	"bufio"
	"bytes"
	"io"
)

// ReadEvents calls f with the data of each server-sent event, until f returns
// false, the stream says [DONE], or it ends. done is false if it just ended.
func ReadEvents(r io.Reader, f func(data []byte) bool) (done bool, err error) {
	lines := bufio.NewScanner(r)
	lines.Buffer(nil, 4<<20)
	for lines.Scan() {
		data, ok := bytes.CutPrefix(lines.Bytes(), []byte("data:"))
		if !ok {
			continue
		}
		data = bytes.TrimSpace(data)
		if string(data) == "[DONE]" || !f(data) {
			return true, nil
		}
	}
	return false, lines.Err()
}
