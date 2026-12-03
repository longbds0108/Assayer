package pager

import (
	"strconv"
	"testing"

	"gno.land/p/nt/avl/v0"
	"gno.land/p/nt/uassert/v0"
)

func fill(n int) *avl.Tree {
	t := avl.NewTree()
	for i := 0; i < n; i++ {
		k := strconv.Itoa(1000 + i) // fixed width keeps order numeric
		t.Set(k, i)
	}
	return t
}

func TestClamp(t *testing.T) {
	o, l := Clamp(-5, 0)
	uassert.Equal(t, 0, o)
	uassert.Equal(t, DefaultLimit, l)
	_, l = Clamp(0, 100000)
	uassert.Equal(t, MaxLimit, l)
}

func TestOfForward(t *testing.T) {
	p := Of(fill(45), 20, 20, false)
	uassert.Equal(t, 20, len(p.Items))
	uassert.Equal(t, "1020", p.Items[0].Key)
	uassert.Equal(t, 45, p.Total)
	uassert.True(t, p.HasPrev)
	uassert.True(t, p.HasNext)
	uassert.Equal(t, 2, p.PageNumber())
}

func TestOfReverseLastPage(t *testing.T) {
	p := Of(fill(45), 40, 20, true)
	uassert.Equal(t, 5, len(p.Items))
	uassert.Equal(t, "1004", p.Items[0].Key)
	uassert.False(t, p.HasNext)
}

func TestOfNeverExceedsMax(t *testing.T) {
	p := Of(fill(300), 0, 5000, false)
	uassert.Equal(t, MaxLimit, len(p.Items))
}

func TestOfNilTree(t *testing.T) {
	p := Of(nil, 0, 10, false)
	uassert.Equal(t, 0, len(p.Items))
	uassert.Equal(t, "", p.Nav("x"))
}

func TestParse(t *testing.T) {
	o, l := Parse("posts?page=3&size=10")
	uassert.Equal(t, 20, o)
	uassert.Equal(t, 10, l)

	o, l = Parse("posts")
	uassert.Equal(t, 0, o)
	uassert.Equal(t, DefaultLimit, l)

	o, l = Parse("?page=-2&size=abc")
	uassert.Equal(t, 0, o)
	uassert.Equal(t, DefaultLimit, l)

	_, l = Parse("?size=999999")
	uassert.Equal(t, MaxLimit, l)
}

func TestBase(t *testing.T) {
	uassert.Equal(t, "posts", Base("posts?page=2"))
	uassert.Equal(t, "posts", Base("posts"))
}

func TestNav(t *testing.T) {
	p := Of(fill(45), 20, 20, false)
	nav := p.Nav("board")
	uassert.Equal(t, "\n[« prev](board?page=1&size=20) | page 2/3 | [next »](board?page=3&size=20)\n", nav)

	single := Of(fill(3), 0, 20, false)
	uassert.Equal(t, "", single.Nav("board"))
}

// ---- edge cases ----

func TestOfEmptyTree(t *testing.T) {
	p := Of(avl.NewTree(), 0, 10, true)
	uassert.Equal(t, 0, p.Total)
	uassert.Equal(t, 0, len(p.Items))
	uassert.False(t, p.HasPrev)
	uassert.False(t, p.HasNext)
	uassert.Equal(t, "", p.Nav("x"))
}

func TestOfOffsetPastTheEnd(t *testing.T) {
	p := Of(fill(10), 50, 20, false)
	uassert.Equal(t, 0, len(p.Items))
	uassert.Equal(t, 10, p.Total)
	uassert.True(t, p.HasPrev, "a page past the end can still go back")
	uassert.False(t, p.HasNext)
}

func TestOfExactLastPage(t *testing.T) {
	p := Of(fill(40), 20, 20, false)
	uassert.Equal(t, 20, len(p.Items))
	uassert.Equal(t, "1039", p.Items[19].Key)
	uassert.False(t, p.HasNext, "no empty page after an exact fit")
	uassert.Equal(t, "\n[« prev](b?page=1&size=20) | page 2/2\n", p.Nav("b"))
}

func TestOfReverseFirstPage(t *testing.T) {
	p := Of(fill(45), 0, 3, true)
	uassert.Equal(t, "1044", p.Items[0].Key, "newest key first")
	uassert.Equal(t, "1042", p.Items[2].Key)
	uassert.False(t, p.HasPrev)
	uassert.True(t, p.HasNext)
	uassert.Equal(t, "\npage 1/15 | [next »](b?page=2&size=3)\n", p.Nav("b"))
}

func TestOfClampsBadArguments(t *testing.T) {
	p := Of(fill(5), -3, -1, false)
	uassert.Equal(t, 0, p.Offset)
	uassert.Equal(t, DefaultLimit, p.Limit)
	uassert.Equal(t, 5, len(p.Items))
}

func TestClampKeepsGoodValues(t *testing.T) {
	o, l := Clamp(7, 1)
	uassert.Equal(t, 7, o)
	uassert.Equal(t, 1, l)
	_, l = Clamp(0, MaxLimit)
	uassert.Equal(t, MaxLimit, l)
}

func TestParseEdgeCases(t *testing.T) {
	cases := []struct {
		path          string
		offset, limit int
	}{
		{"?page=0", 0, DefaultLimit}, // page 0 is page 1
		{"?page=2", DefaultLimit, DefaultLimit},
		{"?size=0", 0, DefaultLimit}, // size 0 falls back
		{"?size=-5", 0, DefaultLimit},
		{"?page=2&page=3&size=10", 20, 10}, // the last value wins
		{"?page&size=5", 0, 5},             // a key with no value is skipped
		{"?&&=&page=2&size=1", 1, 1},
		{"?page=1000000&size=100", 99999900, 100},
		{"posts?size=3&page=2", 3, 3}, // order does not matter
		{"", 0, DefaultLimit},
	}
	for _, c := range cases {
		o, l := Parse(c.path)
		uassert.Equal(t, c.offset, o, c.path+" offset")
		uassert.Equal(t, c.limit, l, c.path+" limit")
	}
}

func TestBaseEdgeCases(t *testing.T) {
	uassert.Equal(t, "", Base("?page=2"))
	uassert.Equal(t, "", Base(""))
	uassert.Equal(t, "a", Base("a?b?c"), "only the first ? splits")
}

func TestPageNumberWithoutLimit(t *testing.T) {
	uassert.Equal(t, 1, Page{}.PageNumber())
	uassert.Equal(t, 3, Page{Offset: 40, Limit: 20}.PageNumber())
}
