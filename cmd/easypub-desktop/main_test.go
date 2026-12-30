package main

import (
	"bytes"
	"image/color"
	"image/png"
	"testing"

	"github.com/buglyz/easypub-mygo/internal/desktop"
)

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

func TestAppIconPNG(t *testing.T) {
	raw := desktop.AppIconPNG()
	if len(raw) == 0 {
		t.Fatal("AppIconPNG() returned empty slice")
	}
	img, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("decode AppIconPNG(): %v", err)
	}
	b := img.Bounds()
	if b.Dx() != 256 || b.Dy() != 256 {
		t.Fatalf("icon dimensions = %dx%d, want 256x256", b.Dx(), b.Dy())
	}
	if a := color.NRGBAModel.Convert(img.At(0, 0)).(color.NRGBA).A; a != 0 {
		t.Fatalf("top-left corner alpha = %d, want 0 (transparent)", a)
	}
}
