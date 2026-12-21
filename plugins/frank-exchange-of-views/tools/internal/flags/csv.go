package flags

import (
	"fmt"
	"strings"

	"github.com/spf13/pflag"
)

// CSV is a comma-separated list flag: --ids G4,G7.
//
// It is a type rather than a strings.Split at each call site because the record
// format has an opinion the split does not: these fields are ALWAYS present in
// the event, as an array, even when empty. An act that names none
// records an empty array rather than omitting the key — absence would read as "unknown"
// where the truth is "none".
//
// So Value() always returns a non-nil slice, and Given() answers the separate
// question of whether the seat passed the flag at all.
type CSV struct {
	items []string
	set   bool
	// item parses each item when the list holds values of one kind: ids (IDList), or the words of a
	// closed set (enumhelp.List).
	item func() pflag.Value
}

// IDList is a CSV whose every item is an id of one shape, refused at parse and stored as the shape
// stores it: a token whole, where the shape takes one, is stored as the bare id.
//
// A LIST OF IDS LEFT UNSHAPED SAYS SOMETHING FALSE. Its items reach the record's existence checks as
// typed, so a token passed whole was told the record lacks an act it holds: what
// the record lacks is an id spelled that way. An item that is not an id at all is not an id the
// record lacks, and shape is what tells the two apart.
func IDList(item func() *ShapedValue) *CSV {
	return ListOf(func() pflag.Value { return item() })
}

// ListOf is a CSV whose every item is parsed by the value item returns, and stored as that value
// spells it.
func ListOf(item func() pflag.Value) *CSV { return &CSV{item: item} }

func (c *CSV) String() string {
	if c == nil {
		return ""
	}
	return strings.Join(c.items, ",")
}

// Set takes the flag's one value; a second occurrence never reaches it (FirstRepeat). AN EMPTY ITEM
// IS REFUSED: "G1,,G2" and "G1," name an item that is not there, and dropping it silently records a
// list other than the one typed. The empty value is the list with no items, stated. Space around an
// item is not part of it.
func (c *CSV) Set(s string) error {
	// A FRESH SLICE: Value() hands it out without copying, and seat.SetList stores it straight into
	// the record payload.
	var items []string
	if strings.TrimSpace(s) == "" {
		c.items, c.set = items, true
		return nil
	}
	for _, part := range strings.Split(s, ",") {
		t := strings.TrimSpace(part)
		if t == "" {
			return fmt.Errorf("%q holds an empty item: name each item, separated by single commas", s)
		}
		if c.item != nil {
			v := c.item()
			if err := v.Set(t); err != nil {
				return err
			}
			t = v.String()
		}
		items = append(items, t)
	}
	c.items, c.set = items, true
	return nil
}

func (c *CSV) Type() string { return "list" }

// Value is always a real slice, never nil — see the type comment.
func (c *CSV) Value() []string {
	if c == nil || c.items == nil {
		return []string{}
	}
	return c.items
}

func (c *CSV) Given() bool { return c != nil && c.set }
