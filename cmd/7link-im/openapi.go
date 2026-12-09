package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"sevenlink.im/internal/httpserver"
)

// exportOpenAPI writes the published API document without opening a
// datastore or a listener. The file is replaced atomically.
func exportOpenAPI(args []string) error {
	flags := flag.NewFlagSet("openapi", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	out := flags.String("out", "", "file to write")
	format := flags.String("format", "json", "json or yaml")
	if err := flags.Parse(args); err != nil || *out == "" || flags.NArg() != 0 {
		return fmt.Errorf("usage: 7link-im openapi --out <file> [--format json|yaml]")
	}
	body, err := httpserver.PublishedOpenAPI(*format)
	if err != nil {
		return err
	}
	temp, err := os.CreateTemp(filepath.Dir(*out), ".openapi-*")
	if err != nil {
		return err
	}
	defer os.Remove(temp.Name())
	if _, err := temp.Write(body); err != nil {
		temp.Close()
		return err
	}
	if err := temp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(temp.Name(), 0o644); err != nil {
		return err
	}
	return os.Rename(temp.Name(), *out)
}
