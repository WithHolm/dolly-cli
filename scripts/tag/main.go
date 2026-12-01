// Command tag tags the latest local commit (HEAD) with the next semver tag.
// It asks for major, minor, or patch. It does not push: it prints the command.
// Run it with "make tag". It needs only Go and git, so it works on every system.
package main

import (
	"bufio"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

var release = regexp.MustCompile(`^v(\d+)\.(\d+)\.(\d+)$`)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func git(args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	return strings.TrimSpace(string(out)), err
}

func run() error {
	if _, err := git("fetch", "--tags", "--quiet", "origin"); err != nil {
		return fmt.Errorf("git fetch failed: %w", err)
	}
	target, err := git("rev-parse", "HEAD")
	if err != nil {
		return err
	}
	tags, err := git("tag", "--list", "v[0-9]*.[0-9]*.[0-9]*")
	if err != nil {
		return err
	}

	// The highest release tag. A tag with a suffix (v1.2.3-rc1) does not match.
	var v [3]int
	last := "v0.0.0"
	for _, tag := range strings.Fields(tags) {
		m := release.FindStringSubmatch(tag)
		if m == nil {
			continue
		}
		var n [3]int
		for i := range n {
			n[i], _ = strconv.Atoi(m[i+1])
		}
		if n[0] > v[0] || n[0] == v[0] && (n[1] > v[1] || n[1] == v[1] && n[2] > v[2]) {
			v, last = n, tag
		}
	}
	fmt.Println("Latest tag:", last)

	in := bufio.NewReader(os.Stdin)
	kind := ask(in, "Bump major, minor, or patch? [major/minor/patch] ")
	var next string
	switch kind {
	case "major":
		next = fmt.Sprintf("v%d.0.0", v[0]+1)
	case "minor":
		next = fmt.Sprintf("v%d.%d.0", v[0], v[1]+1)
	case "patch":
		next = fmt.Sprintf("v%d.%d.%d", v[0], v[1], v[2]+1)
	default:
		return fmt.Errorf("Answer major, minor, or patch.")
	}

	summary, _ := git("log", "-1", "--format=%h %s", target)
	fmt.Println("Commit:", summary)
	if branches, _ := git("branch", "-r", "--contains", target); branches == "" {
		fmt.Println("Warning: this commit is not pushed. Pushing the tag sends it, but no branch will have it.")
	}
	if ok := ask(in, fmt.Sprintf("Tag it %s? [y/N] ", next)); ok != "y" && ok != "Y" {
		return fmt.Errorf("No tag made.")
	}

	if _, err := git("tag", "-a", next, "-m", next, target); err != nil {
		return err
	}
	fmt.Printf("Tagged %s. Push it (this starts the release):\n  git push origin %s\n", next, next)
	return nil
}

func ask(in *bufio.Reader, prompt string) string {
	fmt.Print(prompt)
	line, _ := in.ReadString('\n')
	return strings.TrimSpace(line)
}
