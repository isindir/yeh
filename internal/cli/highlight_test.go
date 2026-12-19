package cli_test

import "testing"

const (
	reset     = "\x1b[0m"
	keyColor  = "\x1b[91m"
	strColor  = "\x1b[33m"
	numColor  = "\x1b[34m"
	blockText = "\x1b[38;5;251m"
	invalid   = "\x1b[30;101m"
)

func TestHighlightsLineKinds(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "key and string value",
			input: "serviceAccount: hashicorp-consul-server\n",
			want:  keyColor + "serviceAccount" + reset + ": " + strColor + "hashicorp-consul-server" + reset + "\n",
		},
		{
			name:  "url line",
			input: "https://github.com\n",
			want:  strColor + "https://github.com" + reset + "\n",
		},
		{
			name:  "managed fields key with colons",
			input: "f:deployment.kubernetes.io/revision: {}\n",
			want:  keyColor + "f:deployment.kubernetes.io/revision" + reset + ": " + strColor + "{}" + reset + "\n",
		},
		{
			name:  "key with empty value",
			input: "k{\"type\"\"Progressing\"}:\n",
			want:  keyColor + "k{\"type\"\"Progressing\"}" + reset + ": " + strColor + reset + "\n",
		},
		{
			name:  "colon without space is invalid",
			input: "serviceAccount:hashicorp-consul-server\n",
			want:  invalid + "serviceAccount:hashicorp-consul-server" + reset + "\n",
		},
		{
			name:  "value containing a colon and slashes",
			input: "randomValuesNotURL: //6574738:123\n",
			want:  keyColor + "randomValuesNotURL" + reset + ": " + strColor + "//6574738:123" + reset + "\n",
		},
		{
			name:  "list element",
			input: "- apple\n",
			want:  strColor + "- apple" + reset + "\n",
		},
		{
			name:  "list element starting with a dash",
			input: "- -apple\n",
			want:  strColor + "- -apple" + reset + "\n",
		},
		{
			name:  "list element that looks like a comment",
			input: "- this is not a comment\n",
			want:  strColor + "- this is not a comment" + reset + "\n",
		},
		{
			name:  "bare word is invalid",
			input: "apple\n",
			want:  invalid + "apple" + reset + "\n",
		},
		{
			name:  "trailing dash is invalid",
			input: "apple-\n",
			want:  invalid + "apple-" + reset + "\n",
		},
		{
			name:  "booleans in any case",
			input: "a: true\nb: false\nc: False\n",
			want: keyColor + "a" + reset + ": " + numColor + "true" + reset + "\n" +
				keyColor + "b" + reset + ": " + numColor + "false" + reset + "\n" +
				keyColor + "c" + reset + ": " + numColor + "False" + reset + "\n",
		},
		{
			name:  "text that is not boolean",
			input: "a: not boolean\n",
			want:  keyColor + "a" + reset + ": " + strColor + "not boolean" + reset + "\n",
		},
		{
			name:  "integers, decimals and IP addresses",
			input: "a: 657890\nb: 123123.12312\nc: 127.0.0.1\n",
			want: keyColor + "a" + reset + ": " + numColor + "657890" + reset + "\n" +
				keyColor + "b" + reset + ": " + numColor + "123123.12312" + reset + "\n" +
				keyColor + "c" + reset + ": " + numColor + "127.0.0.1" + reset + "\n",
		},
		{
			name:  "text that is not a number",
			input: "a: test not a number\n",
			want:  keyColor + "a" + reset + ": " + strColor + "test not a number" + reset + "\n",
		},
		{
			name:  "indented block scalar after a literal indicator",
			input: "data: |-\n  text\n",
			want:  keyColor + "data" + reset + ": " + strColor + "|-" + reset + "\n" + blockText + "  text" + reset + "\n",
		},
		{
			name:  "indented block scalar after a folded indicator",
			input: "a: something >\n  text\n",
			want:  keyColor + "a" + reset + ": " + strColor + "something >" + reset + "\n" + blockText + "  text" + reset + "\n",
		},
		{
			name:  "indented key after a value without an indicator",
			input: "a: something --\n  b: c\n",
			want:  keyColor + "a" + reset + ": " + strColor + "something --" + reset + "\n" + keyColor + "  b" + reset + ": " + strColor + "c" + reset + "\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := run(t, t.TempDir(), tt.input)

			if got.code != 0 || got.stdout != tt.want || got.stderr != "" {
				t.Errorf("got stdout %q (exit %d, stderr %q), want %q", got.stdout, got.code, got.stderr, tt.want)
			}
		})
	}
}
