package main

import "testing"

func TestFirstLaunchPathArg(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{
			name: "empty",
			args: nil,
			want: "",
		},
		{
			name: "macos launch services psn flag only",
			args: []string{"-psn_0_123456"},
			want: "",
		},
		{
			name: "macos psn flag followed by file path",
			args: []string{"-psn_0_123456", "/Users/alice/book.txt"},
			want: "/Users/alice/book.txt",
		},
		{
			name: "windows path argument",
			args: []string{`D:\Books\novel.txt`},
			want: `D:\Books\novel.txt`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := firstLaunchPathArg(tc.args); got != tc.want {
				t.Fatalf("firstLaunchPathArg(%v) = %q, want %q", tc.args, got, tc.want)
			}
		})
	}
}
