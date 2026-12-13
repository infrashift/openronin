// Copyright (c) HashiCorp, Inc.
// SPDX-License-Identifier: MPL-2.0

package command

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	cueerrors "cuelang.org/go/cue/errors"
	"cuelang.org/go/cue/format"
	"github.com/hashicorp/go-multierror"
	"github.com/posener/complete"

	"github.com/infrashift/openronin/internal/cueconfig"
)

const (
	stdinArg  = "-"
	stdinPath = "<stdin>"
)

// FormatCommand writes CUE files in the canonical format of CUE.
type FormatCommand struct {
	Meta

	errs *multierror.Error

	list         bool
	check        bool
	checkSuccess bool
	recursive    bool
	writeFile    bool
	writeStdout  bool
	paths        []string

	stdin io.Reader
}

// Help returns the help text of the command.
func (*FormatCommand) Help() string {
	helpText := `
Usage: ronin fmt [flags] paths ...

  Writes CUE job files and configuration files in the canonical format of
  CUE. If a path is a directory, the command formats each file in it that has
  the .cue extension.

  If the argument is a dash (-), the command reads the standard input and
  writes the result to the standard output.

Format Options:

  -check
    Checks the format of the files and changes no file. If a file has a
    different format, the exit status is 1. This flag overrides -write.

  -list
    Lists the files that have a different format. The default is true.

  -recursive
    Also formats the files in the subdirectories. By default, the command
    reads only the given directory.

  -write
    Writes the result to the input file. The default is true. The command
    ignores this flag for the standard input.
`

	return strings.TrimSpace(helpText)
}

// Synopsis returns the one line description of the command.
func (*FormatCommand) Synopsis() string {
	return "Rewrites CUE job and configuration files in the canonical format"
}

// AutocompleteArgs returns the predictor of the arguments.
func (*FormatCommand) AutocompleteArgs() complete.Predictor {
	return complete.PredictFiles("*.cue")
}

// AutocompleteFlags returns the flags of the command.
func (*FormatCommand) AutocompleteFlags() complete.Flags {
	return complete.Flags{
		"-check":     complete.PredictNothing,
		"-write":     complete.PredictNothing,
		"-list":      complete.PredictNothing,
		"-recursive": complete.PredictNothing,
	}
}

// Name returns the name of the command.
func (f *FormatCommand) Name() string { return "fmt" }

// Run formats the files and returns the exit status.
func (f *FormatCommand) Run(args []string) int {
	if f.stdin == nil {
		f.stdin = os.Stdin
	}

	flags := f.Meta.FlagSet(f.Name(), FlagSetClient)
	flags.Usage = func() { f.Ui.Output(f.Help()) }
	flags.BoolVar(&f.check, "check", false, "")
	flags.BoolVar(&f.writeFile, "write", true, "")
	flags.BoolVar(&f.list, "list", true, "")
	flags.BoolVar(&f.recursive, "recursive", false, "")

	if err := flags.Parse(args); err != nil {
		return 1
	}
	f.checkSuccess = true
	f.setOutput(flags.Args())
	f.fmt()

	if f.errs != nil {
		f.Ui.Error(f.errs.Error())
		f.Ui.Error(commandErrorText(f))
		return 1
	}
	if !f.checkSuccess {
		return 1
	}
	return 0
}

// setOutput sets the paths and the outputs from the arguments.
func (f *FormatCommand) setOutput(args []string) {
	switch {
	case len(args) == 0:
		f.paths = []string{"."}
	case args[0] == stdinArg:
		f.writeStdout = true
		f.writeFile = false
		f.list = false
	default:
		f.paths = args
	}
	if f.check {
		f.writeFile = false
	}
	if !f.list && !f.writeFile {
		f.writeStdout = true
	}
}

// fmt formats the standard input, or each path.
func (f *FormatCommand) fmt() {
	if len(f.paths) == 0 {
		f.processFile(stdinPath, f.stdin)
		return
	}
	for _, path := range f.paths {
		info, err := os.Stat(path)
		switch {
		case err != nil:
			f.appendError(fmt.Errorf("no file or directory at %s", path))
		case info.IsDir():
			f.processDir(path)
		case isCUEFile(info):
			f.processPath(path)
		default:
			f.appendError(errors.New("ronin fmt can process only .cue files"))
		}
	}
}

// processDir formats each CUE file in the directory root. With -recursive,
// it also formats the files in the subdirectories.
func (f *FormatCommand) processDir(root string) {
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			f.appendError(fmt.Errorf("failed to list directory %s: %w", path, err))
			return nil
		}
		if d.IsDir() {
			if path != root && !f.recursive {
				return filepath.SkipDir
			}
			return nil
		}
		info, err := d.Info()
		if err != nil {
			f.appendError(err)
			return nil
		}
		if isCUEFile(info) {
			f.processPath(path)
		}
		return nil
	})
	if err != nil {
		f.appendError(err)
	}
}

// processPath formats the file at path.
func (f *FormatCommand) processPath(path string) {
	fp, err := os.Open(path) //nolint:gosec // G304: the user names the files to format.
	if err != nil {
		f.appendError(fmt.Errorf("failed to open file %s: %w", path, err))
		return
	}
	f.processFile(path, fp)
	if err = fp.Close(); err != nil {
		f.appendError(fmt.Errorf("failed to close file %s: %w", path, err))
	}
}

// processFile formats the CUE text that it reads from r.
func (f *FormatCommand) processFile(path string, r io.Reader) {
	src, err := io.ReadAll(io.LimitReader(r, cueconfig.MaxTextBytes+1))
	if err != nil {
		f.appendError(fmt.Errorf("failed to read file %s: %w", path, err))
		return
	}
	if len(src) > cueconfig.MaxTextBytes {
		f.appendError(fmt.Errorf("the file %s is larger than %d bytes", path, cueconfig.MaxTextBytes))
		return
	}
	out, err := format.Source(src, format.Simplify())
	if err != nil {
		f.appendError(fmt.Errorf("failed to parse %s: %s", path, strings.TrimSpace(cueerrors.Details(err, nil))))
		return
	}
	if !bytes.Equal(src, out) {
		f.report(path, out)
	}
	if f.writeStdout {
		f.Ui.Output(string(out))
	}
}

// report lists, checks or writes the file at path, which has a different
// format.
func (f *FormatCommand) report(path string, out []byte) {
	if f.list {
		f.Ui.Output(path)
	}
	if f.check {
		f.checkSuccess = false
	}
	if f.writeFile {
		if err := os.WriteFile(path, out, 0o644); err != nil { //nolint:gosec // G306: a job file is not secret, and 0644 is the usual mode of a source file.
			f.appendError(fmt.Errorf("failed to write file %s: %w", path, err))
		}
	}
}

// isCUEFile reports whether file is a regular file with the .cue extension.
func isCUEFile(file fs.FileInfo) bool {
	return !file.IsDir() && filepath.Ext(file.Name()) == ".cue"
}

// appendError adds err to the errors of the command.
func (f *FormatCommand) appendError(err error) {
	f.errs = multierror.Append(f.errs, err)
}
