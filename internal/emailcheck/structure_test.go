package emailcheck

import "testing"

func TestCheckStructure(t *testing.T) {
	cases := []struct {
		name string
		src  string
		want int
	}{
		{
			name: "balanced",
			src:  `<!DOCTYPE html><html><body><table><tr><td><p>hi</p></td></tr></table></body></html>`,
			want: 0,
		},
		{
			name: "omitted optional p end tag",
			src:  `<p>one<div>two</div>`,
			want: 0,
		},
		{
			name: "omitted optional cell tags",
			src:  `<table><tr><td>one<td>two</table>`,
			want: 0,
		},
		{
			name: "unclosed table",
			src:  `<!DOCTYPE html><html><body><table><tr><td>hi</td></tr></table></body></html>`,
			want: 0,
		},
		{
			name: "missing outer table close",
			src:  `<!DOCTYPE html><html><body><table><tr><td><table><tr><td>hi</td></tr></table></td></tr></body></html>`,
			want: 1,
		},
		{
			name: "misnested div closed by td",
			src:  `<table><tr><td><div>hi</td></tr></table>`,
			want: 1,
		},
		{
			name: "unexpected close",
			src:  `<div></td></div>`,
			want: 1,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := checkStructure([]byte(tc.src))
			if len(got) != tc.want {
				t.Fatalf("got %d findings, want %d: %#v", len(got), tc.want, got)
			}
			for _, f := range got {
				if f.Rule != RuleMalformedHTML || f.Severity != SeverityError {
					t.Fatalf("unexpected finding metadata: %#v", f)
				}
			}
		})
	}
}
