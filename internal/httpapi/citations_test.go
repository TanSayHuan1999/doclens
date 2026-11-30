package httpapi

import (
	"reflect"
	"testing"
)

func TestParseCitations(t *testing.T) {
	cases := []struct {
		in   string
		want []int
	}{
		{"Answer with one cite [1].", []int{1}},
		{"Combined cites [1, 5] and [2].", []int{1, 5, 2}},
		{"Repeated [3] and again [3].", []int{3}},
		{"No citations at all.", nil},
		{"Not a citation: [abc] or [1.5].", nil},
	}
	for _, c := range cases {
		if got := parseCitations(c.in); !reflect.DeepEqual(got, c.want) {
			t.Errorf("parseCitations(%q) = %v, want %v", c.in, got, c.want)
		}
	}
}
