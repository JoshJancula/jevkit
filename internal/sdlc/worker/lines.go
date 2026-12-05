package worker

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// linesSink appends LogLine records to one invocation's lines.jsonl. The
// stdout and stderr logs of an invocation share a sink, so their lines
// interleave in order and the size bound covers both.
//
// The file is kept within max bytes. When an append would exceed it, the
// oldest whole lines are dropped down to 7/8 of max first, so the full-file
// rewrite happens once per max/8 bytes of output rather than on every line.
type linesSink struct {
	mu   sync.Mutex
	path string
	max  int64
	file *os.File
	size int64
	refs int
}

var sinks = struct {
	sync.Mutex
	m map[string]*linesSink
}{m: map[string]*linesSink{}}

func openLinesSink(path string, max int) (*linesSink, error) {
	sinks.Lock()
	defer sinks.Unlock()
	if s := sinks.m[path]; s != nil {
		s.refs++
		return s, nil
	}
	// Windows append handles cannot truncate. The shared sink tracks the
	// append offset under its mutex so it can use a writable handle.
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	fi, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	s := &linesSink{path: path, max: int64(max), file: f, size: fi.Size(), refs: 1}
	sinks.m[path] = s
	return s, nil
}

func (s *linesSink) release() error {
	sinks.Lock()
	defer sinks.Unlock()
	if s.refs--; s.refs > 0 {
		return nil
	}
	delete(sinks.m, s.path)
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.file.Close()
}

func (s *linesSink) append(stream, runtime, line string) error {
	entry, err := json.Marshal(LogLine{At: time.Now().UnixNano(), Stream: stream, Text: line, Activity: parseActivity(runtime, line)})
	if err != nil {
		return err
	}
	entry = append(entry, '\n')
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.size+int64(len(entry)) > s.max {
		if err := s.trim(int64(len(entry))); err != nil {
			return err
		}
		if int64(len(entry)) > s.max {
			return nil // a single line larger than the bound is dropped whole
		}
	}
	n, err := s.file.WriteAt(entry, s.size)
	s.size += int64(n)
	return err
}

// trim drops the oldest lines so incoming more bytes fit within 7/8 of max,
// and adds what it dropped to the lines.jsonl.truncated count.
func (s *linesSink) trim(incoming int64) error {
	data := make([]byte, s.size)
	if _, err := s.file.ReadAt(data, 0); err != nil && err != io.EOF {
		return err
	}
	if cut := int64(len(data)) - max(s.max*7/8-incoming, 0); cut > 0 {
		data = data[cut:]
		if end := bytes.IndexByte(data, '\n'); end >= 0 {
			data = data[end+1:]
		} else {
			data = nil
		}
	}
	dropped := s.size - int64(len(data))
	if dropped == 0 {
		return nil
	}
	var prev int64
	if raw, err := os.ReadFile(s.path + ".truncated"); err == nil {
		prev, _ = strconv.ParseInt(strings.TrimSpace(string(raw)), 10, 64)
	}
	if err := os.WriteFile(s.path+".truncated", []byte(strconv.FormatInt(prev+dropped, 10)+"\n"), 0o600); err != nil {
		return err
	}
	// Rewrite in place so readers holding the path keep seeing one file.
	if err := s.file.Truncate(0); err != nil {
		return err
	}
	n, err := s.file.WriteAt(data, 0)
	s.size = int64(n)
	return err
}
