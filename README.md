# yeh

A YAML highlighter and stream splitter for the terminal.

`yeh` colors YAML for reading, jq style: pipe `kubectl`, `helm template` or `kustomize build` output into it and see keys, strings, numbers, comments and the rest in their own colors. Removing the styles from its output gives back the input byte for byte, so blank lines, comments, spacing and line endings stay exactly where they were. `yeh split` writes each document of a stream to its own file, comments included.

`yeh` is a maintained fork of [`yh`](https://github.com/andreazorzetto/yh) and keeps its colors by default.

![kubectl output without and with highlighting](images/comparison.png)

## Install

With [mise](https://mise.jdx.dev):

```sh
mise use github:isindir/yeh      # this project
mise use -g github:isindir/yeh   # everywhere
```

Release archives for linux, darwin and windows on amd64 and arm64 are on the [releases page](https://github.com/isindir/yeh/releases), with a `checksums.txt` and GitHub build provenance attestations. To check an archive you downloaded:

```sh
gh attestation verify yeh_1.0.0_linux_amd64.tar.gz --repo isindir/yeh
```

With Go:

```sh
go install github.com/isindir/yeh@latest
```

## Highlighting

```sh
kubectl get pod alpine -o yaml | yeh
yeh deployment.yaml service.yaml
kubectl get pods -w -o yaml | yeh    # each document shows as soon as it arrives
helm template ./chart | yeh -C | less -R
```

`yeh` reads each file argument in order, or stdin when there is none or the argument is `-`. It exits non-zero when an input cannot be read. Invalid YAML is still shown, with the invalid part flagged.

### Color mode

By default colors are applied only when stdout is a terminal, so redirecting to a file or another tool gives plain text. From highest to lowest precedence:

1. `-C`/`--color-output` always applies colors; `-M`/`--monochrome-output` never does.
2. `color: always` or `color: never` in the config file. `color: auto` is the same as leaving it out.
3. `NO_COLOR` set to any non-empty value turns colors off.
4. Otherwise, colors are on when stdout is a terminal.

Run `yeh -h` for every flag.

## Config file

`yeh` reads its config file from the first of:

1. `--config PATH`
2. `YEH_CONFIG`
3. `$XDG_CONFIG_HOME/yeh/config.yaml`, when `XDG_CONFIG_HOME` is an absolute path
4. `~/.config/yeh/config.yaml`

A missing file at one of the last two locations is fine. A missing file named by `--config` or `YEH_CONFIG`, an invalid file, or an unknown element or color is an error.

The config file sets the color mode and restyles elements. This one spells out the default theme, with every element:

```yaml
color: auto             # auto, always or never
theme:
  key:          {fg: bright-red}             # includes the merge key <<
  string:       {fg: yellow}                 # plain and quoted
  number:       {fg: blue}
  bool:         {fg: blue}
  null:         {fg: blue}                   # null and ~
  comment:      {fg: 245}
  block-scalar: {fg: 251}                    # content after | or >
  anchor:       {fg: cyan}
  alias:        {fg: cyan}
  tag:          {fg: magenta}
  document:     {fg: 240}                    # ---, ... and directives
  indicator:    {}                           # - : ? , [ ] { } | >
  invalid:      {fg: black, bg: bright-red}
```

Each style takes `fg`, `bg`, `bold`, `italic` and `underline`. A color is a name (`black`, `red`, `green`, `yellow`, `blue`, `magenta`, `cyan`, `white`, or any of them prefixed with `bright-`), a 256-color number from 0 to 255, or `"#rrggbb"`, quoted because an unquoted `#` starts a comment. Elements you leave out keep their default style, so a config only needs what you change:

```yaml
theme:
  key: {fg: "#ff8700", bold: true}
  comment: {fg: bright-black, italic: true}
```

## Splitting

```sh
helm template ./chart | yeh split -o out
kustomize build overlays/prod | yeh split -o prod --force
yeh split -o out a.yaml b.yaml
```

`yeh split` writes each document to its own split file as an exact copy of its original text, and prints the path of each file it writes. Bare `---` and `...` lines are dropped, except a `---` that follows `%YAML` or `%TAG` directives. Comments go with the document they belong to:

- comments after a `---`, such as helm's `# Source:` lines, stay with that document;
- a block of comments directly above a `---` goes with the next document, and one separated from it by a blank line stays with the previous document;
- comments that both follow one `---` and sit directly above the next stay with the first, as a document holding only comments;
- comments before the first `---` belong to the first document.

Documents holding only whitespace are skipped; documents holding only comments are written.

Split files are named `NNN-<kind>-<namespace>-<name>.yaml` from each document's `kind` and `metadata`, with the namespace only when it is set. `NNN` is the index of the split file among those written, counting from 1 and continuing across several inputs. Names are lowercased and made safe for the file system. Documents without a `kind` or a `metadata.name`, or that are not valid YAML, are named `NNN.yaml`:

```console
$ helm template ./chart | yeh split -o out
out/001-service-shop-web.yaml
out/002-deployment-shop-web.yaml
out/003.yaml
```

`--name` takes a Go template for the part after `NNN-`, using `.Kind`, `.Name`, `.Namespace` and `.APIVersion`. `.yaml` is added unless the name already ends in `.yaml` or `.yml`:

```sh
yeh split --name '{{.Namespace}}/{{.Kind}}-{{.Name}}' -o out in.yaml   # out/001-shop-service-web.yaml
```

Either way, names longer than 255 bytes, the limit of most file systems, are cut short before their ending. If reading a document's `kind` and `metadata` crashes, that document is named `NNN.yaml` and a warning is printed; if cutting an input into documents crashes, the run stops before anything is written.

Split files go to the current directory, or to `-o`/`--output-dir DIR`, which is created if missing. Every split file is checked before any is written: when one already exists, nothing is written unless `--force` is given. An error while writing, such as a full disk, stops the run and leaves the split files already written, whose paths have been printed. Run `yeh split -h` for the details.

## Development

Tools are pinned in `mise.toml`. Run `mise install`, then `mise run test`, `lint`, `vuln`, `build` or `snapshot`, the last of which builds the release archives into `dist/` without publishing them. `mise run clean` removes `bin/` and `dist/`. `mise tasks` describes each one. CI runs the same tasks.

## Releasing

Pushing a tag such as `v1.0.0` runs the release workflow: it installs the tools through mise, runs the tests, lint and vulnerability scan, builds a draft GitHub release with goreleaser, attests the archives' build provenance, and then publishes the release. Tags with a suffix such as `v1.1.0-rc.1` are published as prereleases. Release notes list the Conventional Commits since the previous release, grouped by type; a final release is compared with the previous final release and a prerelease with the previous tag.

## Credits and license

`yeh` is a fork of [`yh`](https://github.com/andreazorzetto/yh) by Andrea Zorzetto, used under the [Apache License 2.0](LICENSE). `yeh` is released under the same license.
