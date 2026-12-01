// Command apidocs writes the data of the API reference to a JSON file, for the static reference site
// (see docs/api-reference-site.md). It is the same data as GET /_dolly/api of a fresh server: a fresh
// server has no calls from clients, so the file is the same at each run.
//
//	go run ./cmd/apidocs -o ui/dist-docs/api.json -version v1.2.3   ('make apidocs' runs it)
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/withholm/dolly-cli/graph"
)

func main() {
	out := flag.String("o", "", "the file to write (required)")
	version := flag.String("version", "", "the version of dollycli that the site describes, for example v1.2.3")
	flag.Parse()
	if *out == "" {
		fmt.Fprintln(os.Stderr, "apidocs: give the file to write with -o")
		os.Exit(2)
	}
	if err := write(*out, *version); err != nil {
		fmt.Fprintln(os.Stderr, "apidocs:", err)
		os.Exit(1)
	}
}

func write(path, version string) error {
	data := Data(version)
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

// Data gives the data of the reference, with the version that it describes.
func Data(version string) map[string]any {
	srv := graph.New(graph.NewMemory(graph.Options{Users: 10, Seed: 1}), graph.ServerOptions{})
	data := srv.APIDocsWith(graph.GraphExampleValues) // the site shows calls to the real Graph, not to this data
	data["version"] = version
	return data
}
