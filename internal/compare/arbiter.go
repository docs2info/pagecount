// Copyright © 2026 Peter Williams. All rights reserved.

package compare

// arbiter.go reads page counts made by an arbiter that saw no tool's output, so that tools can be
// scored against an answer none of them helped to set.

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
)

// Count is the arbiter's answer for one file. Pages is the page count, or -1 when the arbiter
// left it unknown. Test123 is the count the arbiter reported with the user password "test123"
// for an encrypted file it left unknown, or -1 when it reported none. Method and Note are the
// arbiter's own columns, copied as written.
type Count struct {
	Pages, Test123 int
	Method, Note   string
}

// arbiterHeader is the first line of an arbiter counts file.
const arbiterHeader = "sha256\tpages\tmethod\tnote"

// test123 matches the arbiter's note for an encrypted file that opens with the password test123.
var test123 = regexp.MustCompile(`with user password "test123" the xref walk gives (\d+)`)

// ReadArbiter parses tab-separated text from r, with the header sha256, pages, method, note, into
// counts by SHA-256. pages is a count or "unknown". It returns an error for a missing header, a
// row without four columns, a pages value that is neither, or a second row for one SHA-256.
func ReadArbiter(r io.Reader) (map[string]Count, error) {
	sc := bufio.NewScanner(r)
	if !sc.Scan() || sc.Text() != arbiterHeader {
		return nil, errors.New("missing header sha256, pages, method, note")
	}
	a := map[string]Count{}
	for n := 2; sc.Scan(); n++ {
		c := strings.Split(sc.Text(), "\t")
		if len(c) != 4 {
			return nil, fmt.Errorf("line %d: %d columns, want 4", n, len(c))
		}
		k := Count{Pages: -1, Test123: -1, Method: c[2], Note: c[3]}
		switch {
		case IsCount(c[1]):
			k.Pages, _ = strconv.Atoi(c[1])
		case c[1] != "unknown":
			return nil, fmt.Errorf("line %d: pages %q is not a count or unknown", n, c[1])
		}
		if m := test123.FindStringSubmatch(k.Note); m != nil && k.Pages < 0 {
			k.Test123, _ = strconv.Atoi(m[1])
		}
		if _, dup := a[c[0]]; dup {
			return nil, fmt.Errorf("line %d: second row for %s", n, c[0])
		}
		a[c[0]] = k
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("read: %w", err)
	}
	return a, nil
}
