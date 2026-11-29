package cmd

import (
	"strings"
	"testing"
)

func TestReadPasswordStdin(t *testing.T) {
	for _, tc := range []struct {
		name, in, want string
		wantErr        bool
	}{
		{name: "line ending removed", in: "s3cret\n", want: "s3cret"},
		{name: "windows line ending removed", in: "s3cret\r\n", want: "s3cret"},
		{name: "no line ending", in: "s3cret", want: "s3cret"},
		{name: "only the first line", in: "s3cret\nnext\n", want: "s3cret"},
		{name: "spaces are part of it", in: " s3 cret \n", want: " s3 cret "},
		{name: "empty", in: "", wantErr: true},
		{name: "empty line", in: "\n", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := readPasswordStdin(strings.NewReader(tc.in))
			if tc.wantErr {
				if err == nil {
					t.Fatalf("got %q, want an error", got)
				}
				return
			}
			if err != nil || got != tc.want {
				t.Fatalf("got %q, %v; want %q", got, err, tc.want)
			}
		})
	}
}

func TestValidateOutput(t *testing.T) {
	for _, ok := range []string{"", "table", "json", "yaml"} {
		if err := validateOutput(ok); err != nil {
			t.Errorf("validateOutput(%q) = %v, want nil", ok, err)
		}
	}
	for _, bad := range []string{"jsno", "JSON", "wide", "yml"} {
		if err := validateOutput(bad); err == nil {
			t.Errorf("validateOutput(%q) = nil, want an error", bad)
		}
	}
}
