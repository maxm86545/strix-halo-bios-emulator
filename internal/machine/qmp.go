package machine

import (
	"bufio"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"
)

type qmp struct {
	in      io.Writer
	replies chan reply
	mu      sync.Mutex
}

type reply struct {
	Error *struct {
		Desc string `json:"desc"`
	} `json:"error"`
	Event  string         `json:"event"`
	Return jsontext.Value `json:"return"`
}

func newQMP(in io.Writer, out io.Reader, onEvent func(string)) *qmp {
	q := new(qmp)
	q.in, q.replies = in, make(chan reply, 1)
	go func() {
		defer close(q.replies)
		s := bufio.NewScanner(out)
		s.Buffer(nil, 1<<20)
		for s.Scan() {
			var r reply
			switch err := json.Unmarshal(s.Bytes(), &r); {
			case err != nil:
			case r.Event != "":
				onEvent(r.Event)
			case r.Return != nil || r.Error != nil:
				q.replies <- r
			}
		}
	}()
	return q
}

func (q *qmp) call(cmd string, args any) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	m := map[string]any{"execute": cmd}
	if args != nil {
		m["arguments"] = args
	}
	if err := json.MarshalWrite(q.in, m); err != nil {
		return err
	}
	select {
	case r, ok := <-q.replies:
		if !ok {
			return errors.New("QEMU has exited")
		}
		if r.Error != nil {
			return fmt.Errorf("QEMU: %s: %s", cmd, r.Error.Desc)
		}
		return nil
	case <-time.After(30 * time.Second):
		return fmt.Errorf("QEMU does not answer to %s", cmd)
	}
}

type inputEvent struct {
	Data any    `json:"data"`
	Type string `json:"type"`
}

func (q *qmp) key(k string) error {
	names := strings.Split(k, "-")
	keys := make([]inputEvent, 0, len(names))
	for _, c := range names {
		keys = append(keys, inputEvent{Type: "qcode", Data: c})
	}
	return q.call("send-key", map[string]any{"keys": keys})
}

func (q *qmp) screendump(file string) error {
	format := "ppm"
	if strings.HasSuffix(file, ".png") {
		format = "png"
	}
	return q.call("screendump", map[string]any{"filename": file, "format": format})
}

func (q *qmp) input(events ...inputEvent) error {
	return q.call("input-send-event", map[string]any{"events": events})
}
