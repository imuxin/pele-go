package main

import (
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/imuxin/pele-go"
	"github.com/imuxin/pele-go/token"
	"github.com/imuxin/pele-go/token/preset"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("pele", flag.ContinueOnError)
	flags.SetOutput(stderr)
	output := flags.String("o", "-", "SVG output file, or - for standard output")
	themeName := flags.String("theme", "", "built-in theme ID or group: "+availableThemeIDs()+" (groups: pele, agy; default pele-light)")
	edgeStyle := flags.String("edge", "", "edge geometry override: smooth, orthogonal, step, linear (default: theme default)")
	clusterStyle := flags.String("cluster", "", "subgraph style override: tinted, header (default: theme default)")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "pele [-o output.svg] [-theme name] [-edge style] [-cluster style] [input.mmd|-]")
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
	theme, err := resolveTheme(*themeName)
	if err != nil {
		fmt.Fprintln(stderr, "pele:", err)
		return 2
	}
	theme, err = applyDiagramOverrides(theme, *edgeStyle, *clusterStyle)
	if err != nil {
		fmt.Fprintln(stderr, "pele:", err)
		return 2
	}
	if err := render(flags.Arg(0), *output, theme, stdin, stdout); err != nil {
		fmt.Fprintln(stderr, "pele:", err)
		return 1
	}
	return 0
}

func resolveTheme(name string) (*token.Theme, error) {
	key := strings.ToLower(strings.TrimSpace(name))
	if key == "" {
		return nil, nil
	}
	if theme, ok := preset.ByID(name); ok {
		return theme, nil
	}
	if theme, ok := preset.Registry().ByGroupMode(key, token.ModeLight); ok {
		return theme, nil
	}
	return nil, fmt.Errorf("unknown theme %q (available: %s)", name, availableThemeIDs())
}

func applyDiagramOverrides(base *token.Theme, edgeName, clusterName string) (*token.Theme, error) {
	var (
		edge       token.EdgeStyle
		hasEdge    bool
		cluster    token.ClusterStyle
		hasCluster bool
	)
	if strings.TrimSpace(edgeName) != "" {
		style, ok := token.ParseEdgeStyle(edgeName)
		if !ok {
			return nil, fmt.Errorf("unknown edge style %q (available: smooth, orthogonal, step, linear)", edgeName)
		}
		edge, hasEdge = style, true
	}
	if strings.TrimSpace(clusterName) != "" {
		style, ok := token.ParseClusterStyle(clusterName)
		if !ok {
			return nil, fmt.Errorf("unknown cluster style %q (available: tinted, header)", clusterName)
		}
		cluster, hasCluster = style, true
	}
	if !hasEdge && !hasCluster {
		return base, nil
	}
	if base == nil {
		base = token.Default()
	}
	cloned := base.Clone()
	if hasEdge {
		cloned.Diagram.EdgeStyle = edge
	}
	if hasCluster {
		cloned.Diagram.ClusterStyle = cluster
	}
	return cloned, nil
}

func availableThemeIDs() string {
	all := preset.All()
	ids := make([]string, len(all))
	for i, theme := range all {
		ids[i] = theme.ID
	}
	return strings.Join(ids, ", ")
}

func render(input, output string, theme *token.Theme, stdin io.Reader, stdout io.Writer) error {
	source, err := readSource(input, stdin)
	if err != nil {
		return err
	}
	result, err := pele.Render(string(source), pele.Options{Theme: theme})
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
