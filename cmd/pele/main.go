package main

import (
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/imuxin/pele-go"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("pele", flag.ContinueOnError)
	flags.SetOutput(stderr)
	output := flags.String("o", "-", "SVG output file, or - for standard output")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "pele [-o output.svg] [input.mmd|-]")
		flags.PrintDefaults()
		fmt.Fprintln(stderr, "Replacing a regular file preserves its permissions. New files use 0666 subject to the process umask.")
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() > 1 {
		flags.Usage()
		return 2
	}
	if err := render(flags.Arg(0), *output, stdin, stdout); err != nil {
		fmt.Fprintln(stderr, "pele:", err)
		return 1
	}
	return 0
}

func render(input, output string, stdin io.Reader, stdout io.Writer) error {
	source, err := readSource(input, stdin)
	if err != nil {
		return err
	}
	result, err := pele.Render(string(source))
	if err != nil {
		return err
	}
	if output == "-" {
		_, err = io.WriteString(stdout, result.SVG)
		return err
	}
	return writeFile(output, result.SVG)
}

func readSource(path string, stdin io.Reader) ([]byte, error) {
	input := stdin
	if path != "" && path != "-" {
		file, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		defer file.Close()
		input = file
	}
	// A UTF-16 code unit occupies at most three UTF-8 bytes in the source.
	return io.ReadAll(io.LimitReader(input, 3*pele.DefaultLimit+1))
}

func writeFile(path, svg string) error {
	info, err := os.Lstat(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	mode := os.FileMode(0o666)
	preserveMode := info != nil && info.Mode().IsRegular()
	if preserveMode {
		mode = 0o600
	}

	staged := filepath.Join(filepath.Dir(path), ".pele-"+rand.Text()+".svg")
	file, err := os.OpenFile(staged, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return err
	}
	defer func() {
		if staged != "" {
			os.Remove(staged)
		}
	}()
	_, err = file.WriteString(svg)
	if err == nil && preserveMode {
		err = file.Chmod(info.Mode().Perm())
	}
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	if err := os.Rename(staged, path); err != nil {
		return err
	}
	staged = ""
	return nil
}
