// pages.go counts pages by walking the page tree (ISO 32000-1 §7.7.3). The trailer's /Root names
// the document catalog (§7.7.2), whose /Pages names the root of the tree. From three.pdf:
//
//	1 0 obj
//	<< /Type /Catalog /Pages 2 0 R >>
//	endobj
//	2 0 obj
//	<< /Type /Pages /Kids [3 0 R 4 0 R 5 0 R] /Count 3 >>
//	endobj
//
// A /Type /Pages node is an inner node: /Kids lists its children and /Count states how many pages
// lie below it. A /Type /Page node, such as object 3, is a leaf: one page. CountPages calls walk
// to count the leaves from the root and compares the result with the root's /Count.
//
// Damaged trees are counted, not refused, where the README's "Damaged files: a choice" says so:
// each rule below matches the most common result of the comparison tools in replication/, and
// each use of one is reported as a warning.

package pdf

import (
	"errors"
	"fmt"
	"math"
	"strconv"
)

// CountPages returns the number of pages in the PDF in b and warnings naming any damage it counted
// through. A page is a dictionary reached from the trailer /Root → /Pages, following /Kids, that
// isn't an inner node; CountPages counts those leaves (see walk). It returns an error rather than
// a count when the file is encrypted, has no startxref, /Root or /Pages don't resolve to
// dictionaries, an object on the way doesn't parse, a /Page node has /Kids, an inner node's /Kids
// isn't an array, or the root /Pages has no /Count. A damaged xref (an offset that doesn't hold the object it names, or a startxref or
// /Prev that doesn't land on an xref section) is rebuilt by scanning for object headers.
func CountPages(b []byte) (int, []string, error) {
	d, err := openDocument(b)
	if err != nil {
		return 0, nil, err
	}
	n, err := d.count()
	if errors.Is(err, errXrefDamaged) && !d.rebuilt {
		if err := d.rebuild(); err != nil {
			return 0, nil, err
		}
		n, err = d.count()
	}
	if err != nil {
		return 0, nil, err
	}
	return n, d.warnings, nil
}

// count walks the tree from the catalog's /Pages and checks the root /Count against the walk.
func (d *document) count() (int, error) {
	d.warnings = d.warnings[:d.kept]
	root, err := d.resolve(d.trailer["Root"])
	if err != nil {
		return 0, fmt.Errorf("unresolvable /Root: %w", err)
	}
	cat, ok := root.(Dict)
	if !ok {
		return 0, errors.New("unresolvable /Root")
	}
	top, err := d.resolve(cat["Pages"])
	if err != nil {
		return 0, fmt.Errorf("unresolvable /Pages: %w", err)
	}
	tree, ok := top.(Dict)
	if !ok {
		return 0, errors.New("unresolvable /Pages")
	}
	walked, err := d.walk(cat["Pages"])
	if err != nil {
		return 0, err
	}
	inner, err := d.isInner(tree)
	if err != nil || !inner {
		return walked, err
	}
	cv, err := d.resolve(tree["Count"])
	if err != nil {
		return 0, fmt.Errorf("/Pages /Count: %w", err)
	}
	if cv == nil {
		return 0, errors.New("/Pages has no /Count")
	}
	// Only integer syntax counts as agreeing: /Count 3.0 is a disagreement even with 3 pages.
	if c, ok := asInt(cv); !ok || c != walked || !isNumber(cv) {
		d.warn("/Count %s disagrees with walked tree %d", objString(cv), walked)
	}
	return walked, nil
}

// walk counts the leaves of the tree rooted at top. An inner node is /Type /Pages, or has no /Type
// and has /Kids; every other kid is one page, whether it is a /Type /Page, a dictionary of another
// or no /Type, a non-dictionary, or a reference to a free or missing object. A /Type /Page node
// with /Kids is an error, and so is an inner node whose /Kids isn't an array. A node reached twice
// through different parents counts once; a kid that leads back to its own ancestor is a cycle and is
// skipped. The walk is iterative, so tree depth is bounded by memory, not the stack.
func (d *document) walk(top any) (int, error) {
	type frame struct {
		ref   Ref
		isRef bool
		kids  Array
		next  int
	}
	var stack []frame
	seen := map[Ref]bool{}   // every referenced node reached so far
	onPath := map[Ref]bool{} // referenced inner nodes from the root to the current node
	n := 0
	enter := func(o any, root bool) error {
		r, isRef := o.(Ref)
		if isRef {
			if onPath[r] {
				d.warn("cycle in page tree")
				return nil
			}
			if seen[r] {
				return nil
			}
			seen[r] = true
		}
		v, err := d.resolve(o)
		if err != nil {
			return fmt.Errorf("page tree: %w", err)
		}
		node, ok := v.(Dict)
		if !ok {
			d.warn("page tree: kid %s is not a dictionary; counted as a page", kidString(o, v))
			n++
			return nil
		}
		typ, err := d.resolve(node["Type"])
		if err != nil {
			return fmt.Errorf("page tree /Type: %w", err)
		}
		inner, err := d.isInner(node)
		if err != nil {
			return err
		}
		switch {
		case typ == Name("Page") && node["Kids"] != nil:
			return errors.New("page tree: /Page node has /Kids")
		case inner:
			if typ == nil {
				d.warn("page tree: node with /Kids has no /Type; walked as /Pages")
			}
			kv, err := d.resolve(node["Kids"])
			if err != nil {
				return fmt.Errorf("page tree /Kids: %w", err)
			}
			kids, ok := kv.(Array)
			if !ok {
				return errors.New("page tree: /Kids is not an array")
			}
			if isRef {
				onPath[r] = true
			}
			stack = append(stack, frame{ref: r, isRef: isRef, kids: kids})
		default:
			if root {
				d.warn("catalog /Pages is not a /Pages node; counted as one page")
			} else if typ != Name("Page") {
				d.warn("page tree: node with /Type %s counted as a page", typeName(typ))
			}
			n++
		}
		return nil
	}
	if err := enter(top, true); err != nil {
		return 0, err
	}
	for len(stack) > 0 {
		f := &stack[len(stack)-1]
		if f.next == len(f.kids) {
			if f.isRef {
				delete(onPath, f.ref)
			}
			stack = stack[:len(stack)-1]
			continue
		}
		kid := f.kids[f.next]
		f.next++ // before enter, whose append may move the stack
		if err := enter(kid, false); err != nil {
			return 0, err
		}
	}
	return n, nil
}

// isInner reports whether node is an inner page tree node: /Type /Pages, or no /Type and a /Kids.
func (d *document) isInner(node Dict) (bool, error) {
	typ, err := d.resolve(node["Type"])
	if err != nil {
		return false, fmt.Errorf("page tree /Type: %w", err)
	}
	return typ == Name("Pages") || (typ == nil && node["Kids"] != nil), nil
}

// isNumber reports whether o is written with integer syntax.
func isNumber(o any) bool {
	_, ok := o.(Number)
	return ok
}

// objString formats a /Count value as the file wrote it, near enough: 3, 3.0, /Name.
func objString(o any) string {
	switch v := o.(type) {
	case nil:
		return "null"
	case Number:
		return strconv.FormatFloat(float64(v), 'f', -1, 64)
	case Real:
		s := strconv.FormatFloat(float64(v), 'f', -1, 64)
		if float64(v) == math.Trunc(float64(v)) {
			s += ".0"
		}
		return s
	case Name:
		return "/" + string(v)
	}
	return fmt.Sprint(o)
}

// kidString names a kid for a warning: "5 0 R (missing or free)", or the direct value.
func kidString(o, v any) string {
	if r, ok := o.(Ref); ok {
		if v == nil {
			return fmt.Sprintf("%d %d R (missing or free)", r.Num, r.Gen)
		}
		return fmt.Sprintf("%d %d R", r.Num, r.Gen)
	}
	return objString(o)
}

// typeName formats a /Type value for a message.
func typeName(v any) string {
	if v == nil {
		return "missing"
	}
	if n, ok := v.(Name); ok {
		return "/" + string(n)
	}
	return fmt.Sprint(v)
}
