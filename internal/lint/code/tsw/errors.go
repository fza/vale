package tsw

import "errors"

// ErrNotBuilt is what a build made with the vale_nocode tag reports in place
// of a grammar: it carries no runtime, so comments are read by their
// delimiters instead.
var ErrNotBuilt = errors.New("grammar support is not in this build")

// ErrNotForkGrammar is a grammar module built from upstream Vale's shim,
// which lacks the node operations this fork's code readers call. The fork's
// own release publishes modules that carry them.
var ErrNotForkGrammar = errors.New("module lacks the fza node operations; run 'vale sync' with this build to install the fork's grammars")
