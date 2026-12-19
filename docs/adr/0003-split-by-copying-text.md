# Split by copying each document's text, not by re-serializing

`yeh split` writes each document to its own split file. Parsing documents and writing them back out with a YAML library would be the obvious way, but it loses what people read and review: comments, quoting, key order, indentation, blank lines and line endings. We copy each document's original lines byte for byte instead, so a split file differs from its part of the input only by dropped bare `---` and `...` lines. A bare `---` after `%YAML` or `%TAG` directives is kept, because directives without one are invalid.

The lexer, not line patterns, decides which lines are markers, directives, comments or content, so a `# ...` line inside a block scalar stays content and a `---` inside a quoted string ends a document just as it does when highlighting. Comment lines between documents go to the document they are written against: a block directly above a directives-end marker, or above the directives before it, goes with the next document; anything separated from it by a blank line stays with the previous one, as does everything when the previous document is only a marker line without content and comments.

## Considered Options

- **Parse and re-serialize with `goccy/go-yaml`.** Rejected: comments and formatting do not survive, and invalid documents could not be split at all.
- **Cut at lines that look like markers.** Rejected: comment lines inside block scalars would move between documents, and the cuts would disagree with highlighting.

## Consequences

Split files keep everything users wrote, invalid YAML included, and nothing is validated or normalized. Comment ownership is a heuristic over adjacency, so a comment block meant for the previous document but written directly above the next marker moves; a blank line keeps it in place.
