package main

import "testing"

func TestWriteLineIfs(t *testing.T) {
	long := "\tif a == 0 'zero'\n\t\tn = aVeryLongFunctionName(withAnArgument: a, andAnother: b, andAThird: a, andAFourth: b, andAFifth: a)\n\tend 'zero'\n"
	cases := []struct{ name, in, want string }{
		{"return", "\tif a == 0 'zero'\n\t\treturn 1\n\tend 'zero'\n", "\tif a == 0 then return 1\n"},
		{"an end with no label", "\tif a 'x'\n\t\tn = 1\n\tend\n", "\tif a then n = 1\n"},
		{"a break of another block", "\t\tif i == 5 'stop'\n\t\t\tbreak 'loop'\n\t\tend 'stop'\n", "\t\tif i == 5 then break 'loop'\n"},
		{"a slash in a string", "\tif a 'x'\n\t\tprint(\"a // b\")\n\tend 'x'\n", "\tif a then print(\"a // b\")\n"},
		{"an else", "\tif a 'x'\n\t\tn = 1\n\tend 'x' else 'y'\n\t\tn = 2\n\tend 'y'\n", ""},
		{"two statements", "\tif a 'x'\n\t\tn = 1\n\t\tn = 2\n\tend 'x'\n", ""},
		{"a declaration", "\tif a 'x'\n\t\tlet m = 1\n\tend 'x'\n", ""},
		{"a block try", "\tif a 'x'\n\t\ttry 't'\n\t\t\tf()\n\t\tend 't'\n\tend 'x'\n", ""},
		{"a tuple assignment", "\tif a 'x'\n\t\t(m, let k) = t\n\tend 'x'\n", ""},
		{"a break that names the if", "\tif a 'x'\n\t\tbreak 'x'\n\tend 'x'\n", ""},
		{"an if-try", "\tif try f() 'x'\n\t\tn = 1\n\tend 'x'\n", ""},
		{"a comment after the statement", "\tif a 'x'\n\t\tn = 1 // why\n\tend 'x'\n", ""},
		{"a comment on the end's line", "\tif a 'x'\n\t\tn = 1\n\tend 'x' // why\n", ""},
		{"a statement on two lines", "\tif a 'x'\n\t\tn = match b 'm'\n\t\t\tdefault gives 2\n\t\tend 'm'\n\tend 'x'\n", ""},
		{"wider than the limit", long, ""},
	}
	for _, c := range cases {
		want := c.want
		if want == "" {
			want = c.in
		}
		if got := writeLineIfs(c.in); got != want {
			t.Errorf("%s: got %q, want %q", c.name, got, want)
		}
		if again := writeLineIfs(want); again != want {
			t.Errorf("%s: a second pass wrote %q", c.name, again)
		}
	}
}
