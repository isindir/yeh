package cli_test

import (
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/isindir/yeh/internal/cli"
)

// files returns the content of every file under dir by slash-separated
// relative path.
func files(t *testing.T, dir string) map[string]string {
	t.Helper()
	found := map[string]string{}
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, path)
		found[filepath.ToSlash(rel)] = string(b)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func assertFiles(t *testing.T, dir string, want map[string]string) {
	t.Helper()
	got := files(t, dir)
	for _, name := range slices.Sorted(maps.Keys(want)) {
		if got[name] != want[name] {
			t.Errorf("%s holds %q, want %q", name, got[name], want[name])
		}
	}
	for _, name := range slices.Sorted(maps.Keys(got)) {
		if _, ok := want[name]; !ok {
			t.Errorf("unexpected file %s holding %q", name, got[name])
		}
	}
}

// splitFile is a split file a run should write, in the order it is printed.
type splitFile struct{ name, content string }

// splitStdin runs yeh split in a new directory with stdin and checks that it
// succeeds, writing exactly want to split files named by index alone.
func splitStdin(t *testing.T, stdin string, want ...string) {
	t.Helper()
	files := make([]splitFile, len(want))
	for i, content := range want {
		files[i] = splitFile{fmt.Sprintf("%03d.yaml", i+1), content}
	}
	splitNamed(t, stdin, nil, files...)
}

// splitNamed runs yeh split with args in a new directory with stdin and checks
// that it succeeds, printing the written paths in order and writing exactly
// want.
func splitNamed(t *testing.T, stdin string, args []string, want ...splitFile) {
	t.Helper()
	dir := t.TempDir()
	got := runIn(t, dir, stdin, append([]string{"split"}, args...)...)

	wantFiles := map[string]string{}
	var wantPaths strings.Builder
	for _, f := range want {
		wantFiles[f.name] = f.content
		wantPaths.WriteString(f.name + "\n")
	}
	assertOutput(t, got, wantPaths.String())
	assertFiles(t, dir, wantFiles)
}

func TestSplitNamesKubernetesDocuments(t *testing.T) {
	tests := []struct {
		name, doc, want string
	}{
		{
			name: "kind and name",
			doc:  "apiVersion: v1\nkind: ConfigMap\nmetadata:\n  name: settings\n",
			want: "001-configmap-settings.yaml",
		},
		{
			name: "namespace goes before the name",
			doc:  "kind: Deployment\nmetadata:\n  name: web\n  namespace: shop\n",
			want: "001-deployment-shop-web.yaml",
		},
		{
			name: "every part is lowercased",
			doc:  "kind: Deployment\nmetadata:\n  name: Web\n  namespace: Shop\n",
			want: "001-deployment-shop-web.yaml",
		},
		{
			name: "dashes within a part become underscores so dashes only separate parts",
			doc:  "kind: Deployment\nmetadata:\n  name: core-dns\n  namespace: kube-system\n",
			want: "001-deployment-kube_system-core_dns.yaml",
		},
		{
			name: "runs of dashes and underscores become one underscore",
			doc:  "kind: Deployment\nmetadata:\n  name: web--front__end-_x\n",
			want: "001-deployment-web_front_end_x.yaml",
		},
		{
			name: "path separators cannot leave the output directory",
			doc:  "kind: Secret\nmetadata:\n  name: ../../etc/passwd\n  namespace: 'a\\b'\n",
			want: "001-secret-a_b-etc_passwd.yaml",
		},
		{
			name: "other unsafe characters become one underscore with their neighbours",
			doc:  "kind: My Kind\nmetadata:\n  name: 'app:v2 *new-?'\n",
			want: "001-my_kind-app_v2_new.yaml",
		},
		{
			name: "letters outside ASCII are kept",
			doc:  "kind: ConfigMap\nmetadata:\n  name: Café\n",
			want: "001-configmap-café.yaml",
		},
		{
			name: "letters with separate accent marks are kept whole",
			doc:  "kind: ConfigMap\nmetadata:\n  name: \"cafe\\u0301-bar\"\n",
			want: "001-configmap-cafe\u0301_bar.yaml",
		},
		{
			name: "a namespace with nothing safe in it is left out",
			doc:  "kind: ConfigMap\nmetadata:\n  name: settings\n  namespace: '///'\n",
			want: "001-configmap-settings.yaml",
		},
		{
			name: "a name with nothing safe in it falls back to the index",
			doc:  "kind: ConfigMap\nmetadata:\n  name: '///'\n",
			want: "001.yaml",
		},
		{
			name: "without kind the index is the name",
			doc:  "metadata:\n  name: web\n  namespace: shop\n",
			want: "001.yaml",
		},
		{
			name: "without metadata the index is the name",
			doc:  "kind: Deployment\nspec: {}\n",
			want: "001.yaml",
		},
		{
			name: "without a name the index is the name",
			doc:  "kind: Deployment\nmetadata:\n  namespace: shop\n",
			want: "001.yaml",
		},
		{
			name: "invalid YAML falls back to the index",
			doc:  "kind: Pod\nmetadata:\n  name: web\n  labels: [unclosed\n",
			want: "001.yaml",
		},
		{
			name: "metadata that is not a mapping falls back to the index",
			doc:  "kind: Pod\nmetadata: web\n",
			want: "001.yaml",
		},
		{
			name: "a document that is not a mapping falls back to the index",
			doc:  "- kind: Pod\n  metadata:\n    name: web\n",
			want: "001.yaml",
		},
		{
			name: "comment-only documents are named by the index",
			doc:  "# kind: Pod\n",
			want: "001.yaml",
		},
		{
			name: "directives and comments do not stop names being read",
			doc:  "# Source: chart/templates/svc.yaml\n%YAML 1.2\n---\nkind: Service # the front door\nmetadata:\n  name: web\n",
			want: "001-service-web.yaml",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			splitNamed(t, tt.doc, nil, splitFile{tt.want, tt.doc})
		})
	}
}

func TestSplitNameTemplate(t *testing.T) {
	deployment := "apiVersion: apps/v1\nkind: Deployment\nmetadata:\n  name: web\n  namespace: shop\n"
	tests := []struct {
		name, template, doc, want string
	}{
		{name: "kind", template: "{{.Kind}}", doc: deployment, want: "001-deployment.yaml"},
		{name: "name", template: "{{.Name}}", doc: deployment, want: "001-web.yaml"},
		{name: "namespace", template: "{{.Namespace}}", doc: deployment, want: "001-shop.yaml"},
		{name: "API version", template: "{{.APIVersion}}", doc: deployment, want: "001-apps-v1.yaml"},
		{
			name:     "fields hold the values as written",
			template: `{{if eq .Kind "Deployment"}}deploy{{end}}_{{.Name}}`,
			doc:      deployment,
			want:     "001-deploy_web.yaml",
		},
		{
			name:     "absent fields are empty",
			template: "{{.Kind}}-{{.Namespace}}",
			doc:      "kind: Deployment\nmetadata:\n  name: web\n",
			want:     "001-deployment.yaml",
		},
		{
			name:     "invalid YAML falls back to the index",
			template: "x-{{.Kind}}",
			doc:      "kind: Pod\nlabels: [unclosed\n",
			want:     "001.yaml",
		},
		{
			name:     "whitespace around the rendered name is ignored",
			template: " {{.Name}}.yaml\n",
			doc:      deployment,
			want:     "001-web.yaml",
		},
		{
			name:     "nothing rendered leaves just the index",
			template: "{{.Kind}}",
			doc:      "a: 1\n",
			want:     "001.yaml",
		},
		{
			name:     "the rendered name is lowercased and made safe",
			template: "{{.Namespace}}/{{.Name}} Copy",
			doc:      deployment,
			want:     "001-shop-web-copy.yaml",
		},
		{
			name:     "dashes in the rendered name are kept",
			template: "{{.Namespace}}-{{.Name}}",
			doc:      "kind: Deployment\nmetadata:\n  name: core-dns\n  namespace: kube-system\n",
			want:     "001-kube-system-core-dns.yaml",
		},
		{
			name:     "runs of dashes or of underscores in the rendered name collapse",
			template: "{{.Kind}}--/{{.Name}}__x",
			doc:      deployment,
			want:     "001-deployment-web_x.yaml",
		},
		{name: "a .yaml ending is not doubled", template: "{{.Name}}.yaml", doc: deployment, want: "001-web.yaml"},
		{name: "a .yml ending is kept", template: "{{.Name}}.yml", doc: deployment, want: "001-web.yml"},
		{name: "endings are lowercased too", template: "{{.Name}}.YML", doc: deployment, want: "001-web.yml"},
		{name: "other endings get .yaml", template: "{{.Name}}.json", doc: deployment, want: "001-web.json.yaml"},
		{name: "an ending alone follows the index", template: "{{.Kind}}.yml", doc: "a: 1\n", want: "001.yml"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			splitNamed(t, tt.doc, []string{"--name", tt.template}, splitFile{tt.want, tt.doc})
		})
	}
}

func TestSplitCutsFileNamesToFit255Bytes(t *testing.T) {
	namespace, name := strings.Repeat("n", 63), strings.Repeat("a", 253)
	tests := []struct {
		name, doc string
		args      []string
		want      string
	}{
		{
			name: "the longest Kubernetes names are cut",
			doc:  "kind: ConfigMap\nmetadata:\n  namespace: " + namespace + "\n  name: " + name + "\n",
			want: "001-configmap-" + namespace + "-" + strings.Repeat("a", 172) + ".yaml",
		},
		{
			name: "a cut never splits a character",
			doc:  "kind: ConfigMap\nmetadata:\n  name: x" + strings.Repeat("é", 200) + "\n",
			want: "001-configmap-x" + strings.Repeat("é", 117) + ".yaml",
		},
		{
			name: "a separator left at the cut is dropped",
			doc:  "kind: ConfigMap\nmetadata:\n  name: " + strings.Repeat("a", 235) + "-b\n",
			want: "001-configmap-" + strings.Repeat("a", 235) + ".yaml",
		},
		{
			name: "templated names are cut too, keeping their ending",
			doc:  "kind: ConfigMap\nmetadata:\n  name: " + name + name + "\n",
			args: []string{"--name", "{{.Name}}.yml"},
			want: "001-" + strings.Repeat("a", 247) + ".yml",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if len(tt.want) > 255 {
				t.Fatalf("want is %d bytes long", len(tt.want))
			}
			splitNamed(t, tt.doc, tt.args, splitFile{tt.want, tt.doc})
		})
	}
}

func TestSplitNameTemplateThatDoesNotParseIsAUsageError(t *testing.T) {
	dir := t.TempDir()

	got := runIn(t, dir, "kind: Pod\nmetadata:\n  name: web\n", "split", "--name", "{{.Kind")

	assertUsageError(t, got, "--name")
	assertFiles(t, dir, map[string]string{})
}

func TestSplitNameTemplateThatFailsForAnyDocumentIsAUsageErrorAndWritesNothing(t *testing.T) {
	dir := t.TempDir()
	stdin := "kind: Pod\nmetadata:\n  name: a\n---\nkind: Pod\nmetadata:\n  name: b\n  namespace: shop\n"

	got := runIn(t, dir, stdin, "split", "--name", "{{if .Namespace}}{{.Labels}}{{end}}")

	if got.code != 2 || got.stdout != "" || strings.Contains(got.stderr, "Usage:") {
		t.Errorf("got %+v, want exit 2, empty stdout and no usage", got)
	}
	for _, want := range []string{"yeh: --name", "002", "Labels", "nothing was written"} {
		if !strings.Contains(got.stderr, want) {
			t.Errorf("stderr is missing %q:\n%s", want, got.stderr)
		}
	}
	assertFiles(t, dir, map[string]string{})
}

func TestSplitNamesEachDocumentOfAStreamOnItsOwn(t *testing.T) {
	stdin := "# Source: chart/templates/cm.yaml\n" +
		"kind: ConfigMap\nmetadata:\n  name: settings\n  namespace: shop\n" +
		"---\n" +
		"a: 1\n" +
		"---\n" +
		"kind: Service\nmetadata: {name: \"web\"}   # flow style\n"

	splitNamed(t, stdin, nil,
		splitFile{"001-configmap-shop-settings.yaml", "# Source: chart/templates/cm.yaml\nkind: ConfigMap\nmetadata:\n  name: settings\n  namespace: shop\n"},
		splitFile{"002.yaml", "a: 1\n"},
		splitFile{"003-service-web.yaml", "kind: Service\nmetadata: {name: \"web\"}   # flow style\n"},
	)
}

func TestSplitWritesEachDocumentToItsOwnFile(t *testing.T) {
	splitStdin(t, "a: 1\n---\nb: 2\n", "a: 1\n", "b: 2\n")
}

func TestSplitWritesToTheOutputDirectoryCreatingIt(t *testing.T) {
	for _, flag := range []string{"-o", "--output-dir"} {
		t.Run(flag, func(t *testing.T) {
			dir := t.TempDir()

			got := runIn(t, dir, "a: 1\n---\nb: 2\n", "split", flag, "out/nested")

			assertOutput(t, got, "out/nested/001.yaml\nout/nested/002.yaml\n")
			assertFiles(t, dir, map[string]string{"out/nested/001.yaml": "a: 1\n", "out/nested/002.yaml": "b: 2\n"})
		})
	}
}

func TestSplitIndexesDocumentsOfAllInputsInOrder(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "a.yaml", "a: 1\n---\na: 2\n")
	writeFile(t, dir, "b.yaml", "b: 1\n")

	got := runIn(t, dir, "s: 1\n", "split", "-o", "out", "a.yaml", "-", "b.yaml")

	assertOutput(t, got, "out/001.yaml\nout/002.yaml\nout/003.yaml\nout/004.yaml\n")
	assertFiles(t, filepath.Join(dir, "out"), map[string]string{
		"001.yaml": "a: 1\n", "002.yaml": "a: 2\n", "003.yaml": "s: 1\n", "004.yaml": "b: 1\n",
	})
}

func TestSplitWidensTheIndexWhenThereAreMoreThan999Documents(t *testing.T) {
	for _, tt := range []struct {
		count       int
		first, last string
	}{
		{999, "001.yaml", "999.yaml"},
		{1000, "0001.yaml", "1000.yaml"},
	} {
		t.Run(fmt.Sprint(tt.count), func(t *testing.T) {
			dir := t.TempDir()

			got := runIn(t, dir, strings.Repeat("---\nx: 1\n", tt.count), "split")

			paths := strings.Fields(got.stdout)
			if got.code != 0 || len(paths) != tt.count || paths[0] != tt.first || paths[len(paths)-1] != tt.last {
				t.Fatalf("got exit %d and %d paths, want exit 0 and %s to %s", got.code, len(paths), tt.first, tt.last)
			}
			if n := len(files(t, dir)); n != tt.count {
				t.Errorf("wrote %d files, want %d", n, tt.count)
			}
		})
	}
}

func TestSplitOutputDirectoryThatIsAFileFailsBeforeWritingAnything(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "out", "not a directory\n")

	got := runIn(t, dir, "a: 1\n", "split", "-o", "out")

	if got.code != 1 || got.stdout != "" || !strings.Contains(got.stderr, "out") || strings.Contains(got.stderr, "already exists") {
		t.Errorf("got %+v, want exit 1 with an error naming out that is not about existing files", got)
	}
	assertFiles(t, dir, map[string]string{"out": "not a directory\n"})
}

func TestSplitForceReplacesASymlinkInsteadOfWritingThroughIt(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "target.txt", "keep me\n")
	if err := os.Symlink("target.txt", filepath.Join(dir, "001.yaml")); err != nil {
		t.Skip("symlinks unavailable:", err)
	}

	got := runIn(t, dir, "a: 1\n", "split", "--force")

	assertOutput(t, got, "001.yaml\n")
	assertFiles(t, dir, map[string]string{"001.yaml": "a: 1\n", "target.txt": "keep me\n"})
}

func TestSplitForceFailsBeforeWritingAnythingWhenATargetIsADirectory(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "002.yaml"), 0o700); err != nil {
		t.Fatal(err)
	}

	got := runIn(t, dir, "a: 1\n---\nb: 2\n", "split", "--force")

	if got.code != 1 || got.stdout != "" || !strings.Contains(got.stderr, "002.yaml") {
		t.Errorf("got %+v, want exit 1 with an error naming 002.yaml", got)
	}
	assertFiles(t, dir, map[string]string{})
}

func TestSplitRefusesToOverwriteFilesAndWritesNothing(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "002.yaml", "mine\n")
	writeFile(t, dir, "003.yaml", "also mine\n")

	got := runIn(t, dir, "a: 1\n---\nb: 2\n---\nc: 3\n", "split")

	if got.code != 1 || got.stdout != "" {
		t.Errorf("got %+v, want exit 1 and empty stdout", got)
	}
	for _, want := range []string{"002.yaml", "003.yaml", "--force"} {
		if !strings.Contains(got.stderr, want) {
			t.Errorf("stderr is missing %q:\n%s", want, got.stderr)
		}
	}
	assertFiles(t, dir, map[string]string{"002.yaml": "mine\n", "003.yaml": "also mine\n"})
}

func TestSplitForceOverwritesFiles(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "001.yaml", "a much longer file than the document\n")

	got := runIn(t, dir, "a: 1\n", "split", "--force")

	assertOutput(t, got, "001.yaml\n")
	assertFiles(t, dir, map[string]string{"001.yaml": "a: 1\n"})
}

func TestSplitUnreadableInputFailsBeforeWritingAnything(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "a.yaml", "a: 1\n")

	got := runIn(t, dir, "", "split", "a.yaml", "missing.yaml")

	if got.code != 1 || got.stdout != "" || !strings.Contains(got.stderr, "missing.yaml") {
		t.Errorf("got %+v, want exit 1 with an error naming missing.yaml", got)
	}
	assertFiles(t, dir, map[string]string{"a.yaml": "a: 1\n"})
}

func TestSplitPanicWhileSplittingFailsBeforeWritingAnything(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "a.yaml", "a: 1\n")
	cli.PanicWhileSplitting(t, "boom")

	got := runIn(t, dir, "boom: 1\n", "split", "-o", "out", "a.yaml", "-")

	want := result{code: 1, stderr: "yeh: -: could not split: injected failure\n"}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
	assertFiles(t, dir, map[string]string{"a.yaml": "a: 1\n"})
}

func TestSplitPanicWhileNamingNamesTheDocumentByIndexWithAWarning(t *testing.T) {
	dir := t.TempDir()
	cli.PanicWhileNaming(t, "boom")
	stdin := "kind: Pod\nmetadata:\n  name: a\n---\nkind: Pod\nmetadata:\n  name: boom\n"

	got := runIn(t, dir, stdin, "split")

	want := result{
		stdout: "001-pod-a.yaml\n002.yaml\n",
		stderr: "yeh: warning: document 002: could not read its kind and metadata, so it is named 002.yaml: injected failure\n",
	}
	if got != want {
		t.Errorf("got %+v, want %+v", got, want)
	}
	assertFiles(t, dir, map[string]string{
		"001-pod-a.yaml": "kind: Pod\nmetadata:\n  name: a\n",
		"002.yaml":       "kind: Pod\nmetadata:\n  name: boom\n",
	})
}

func TestSplitHelpDescribesItsFlags(t *testing.T) {
	got := run(t, "", "split", "--help")

	if got.code != 0 || got.stderr != "" {
		t.Fatalf("got %+v, want exit 0 and empty stderr", got)
	}
	for _, want := range []string{
		"Usage: yeh split [flags] [FILE...]", "-o, --output-dir DIR", "--force", "stdin",
		"NNN-<kind>-<namespace>-<name>.yaml", "NNN.yaml",
		"--name TPL", ".Kind", ".Name", ".Namespace", ".APIVersion", ".yml",
		"a single _", "a single -", "255 bytes", "checked before any is written", "full disk",
	} {
		if !strings.Contains(got.stdout, want) {
			t.Errorf("split usage is missing %q:\n%s", want, got.stdout)
		}
	}
}

func TestSplitUnknownFlagPrintsUsageAndFails(t *testing.T) {
	got := run(t, "a: 1\n", "split", "--bogus")

	if got.code != 2 || got.stdout != "" || !strings.Contains(got.stderr, "Usage: yeh split") {
		t.Errorf("got %+v, want exit 2 with the split usage on stderr", got)
	}
}

func TestSplitDocuments(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  []string
	}{
		{
			name:  "comments after a directives-end marker stay with that document",
			input: "---\n# Source: a.yaml\na: 1\n---\n# Source: b.yaml\nb: 2\n",
			want:  []string{"# Source: a.yaml\na: 1\n", "# Source: b.yaml\nb: 2\n"},
		},
		{
			name:  "a comment block directly above a directives-end marker goes with the next document",
			input: "a: 1\n# about b\n# more\n---\nb: 2\n",
			want:  []string{"a: 1\n", "# about b\n# more\nb: 2\n"},
		},
		{
			name:  "comments separated from the next marker by a blank line stay with the previous document",
			input: "a: 1\n# about a\n\n---\nb: 2\n",
			want:  []string{"a: 1\n# about a\n\n", "b: 2\n"},
		},
		{
			name:  "of comments around a blank line only the block touching the marker moves",
			input: "a: 1\n# about a\n\n# about b\n---\nb: 2\n",
			want:  []string{"a: 1\n# about a\n\n", "# about b\nb: 2\n"},
		},
		{
			name:  "comments before the first marker belong to the first document",
			input: "# file header\n\n# section\n---\na: 1\n---\nb: 2\n",
			want:  []string{"# file header\n\n# section\na: 1\n", "b: 2\n"},
		},
		{
			name:  "directives go with the document they precede, which keeps its marker to stay valid",
			input: "a: 1\n...\n%YAML 1.2\n%TAG !e! tag:e.com,2000:\n---\nb: !e!x 2\n",
			want:  []string{"a: 1\n", "%YAML 1.2\n%TAG !e! tag:e.com,2000:\n---\nb: !e!x 2\n"},
		},
		{
			name:  "comments above directives go with them",
			input: "a: 1\n...\n# about b\n%YAML 1.2\n\n---\nb: 2\n",
			want:  []string{"a: 1\n", "# about b\n%YAML 1.2\n\n---\nb: 2\n"},
		},
		{
			name:  "a comment block below a marker that carries content goes with the next document",
			input: "--- {a: 1}\n# about b\n---\nb: 2\n",
			want:  []string{"--- {a: 1}\n", "# about b\nb: 2\n"},
		},
		{
			name:  "comments below a marker that carries only a comment stay with it",
			input: "--- # note\n# more\n---\nb: 2\n",
			want:  []string{"--- # note\n# more\n", "b: 2\n"},
		},
		{
			name:  "a byte order mark does not change ownership",
			input: "\ufeff# header\n---\na: 1\n---\nb: 2\n",
			want:  []string{"\ufeff# header\na: 1\n", "b: 2\n"},
		},
		{
			name:  "a bare marker after a byte order mark is dropped",
			input: "\ufeff---\na: 1\n---\nb: 2\n",
			want:  []string{"a: 1\n", "b: 2\n"},
		},
		{
			name:  "empty input writes nothing",
			input: "",
			want:  nil,
		},
		{
			name:  "directives-end markers with content are kept",
			input: "--- |\n  text\n--- !tag\nx: 1\n--- # note\ny: 2\n",
			want:  []string{"--- |\n  text\n", "--- !tag\nx: 1\n", "--- # note\ny: 2\n"},
		},
		{
			name:  "bare markers are dropped whatever their line ending",
			input: "a: 1\r\n...  \r\n---\t\r\nb: 2\r\n...",
			want:  []string{"a: 1\r\n", "b: 2\r\n"},
		},
		{
			name:  "a document after a document-end marker needs no directives-end marker",
			input: "a: 1\n...\n# about b\nb: 2\n",
			want:  []string{"a: 1\n", "# about b\nb: 2\n"},
		},
		{
			name:  "comment lines inside a block scalar are content",
			input: "script: |\n  # step one\n  run\n---\nb: 2\n",
			want:  []string{"script: |\n  # step one\n  run\n", "b: 2\n"},
		},
		{
			name:  "whitespace-only documents are skipped",
			input: "---\n---\n\n  \n---\na: 1\n---\n",
			want:  []string{"a: 1\n"},
		},
		{
			name:  "comment-only documents are written",
			input: "a: 1\n---\n# just a note\n---\nb: 2\n",
			want:  []string{"a: 1\n", "# just a note\n", "b: 2\n"},
		},
		{
			name:  "missing final newline stays missing",
			input: "a: 1\n---\nb: 2",
			want:  []string{"a: 1\n", "b: 2"},
		},
		{
			name:  "invalid YAML is still split",
			input: "a: [unclosed\n---\nb: c: d\n",
			want:  []string{"a: [unclosed\n", "b: c: d\n"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			splitStdin(t, tt.input, tt.want...)
		})
	}
}
