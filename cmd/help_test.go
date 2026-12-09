package cmd

import "testing"

func TestCLICommandForHelp(t *testing.T) {
	cases := []struct {
		args []string
		want string
	}{
		{[]string{"apply"}, "apply"},
		{[]string{"console", "read"}, "read"},
		{[]string{"cycle~"}, ""},
		{[]string{"help"}, ""},
		{[]string{"console", "nosuch"}, ""},
	}
	for _, c := range cases {
		got := cliCommand(c.args)
		name := ""
		if got != nil {
			name = got.Name()
		}
		if name != c.want {
			t.Errorf("cliCommand(%v) = %q, want %q", c.args, name, c.want)
		}
	}
}
