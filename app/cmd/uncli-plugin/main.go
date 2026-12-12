// Command uncli-plugin is the plugin hub's tooling (decision 0039), for the
// uncli-cli-plugins repository's workflows and for anyone writing a plugin:
//
//	uncli-plugin check <plugins folder>              check every plugin as UNCLI would load it
//	uncli-plugin index <plugins folder> <out.json>   build the hub's index
//	uncli-plugin lock <plugin folder>                make an npm plugin's lockfile afresh
//	uncli-plugin submit <plugins folder> <issue body file> <author>
//	uncli-plugin report <plugins folder> <issue body file> <author> <issue number>
//
// submit and report turn an issue made with the repository's forms into a
// change to a plugin's folder, and print a one-line summary for the pull
// request's title; a problem is printed for the issue's comment and exits 1.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"time"

	"github.com/harvey-withington/uncli/app/internal/hub"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return errors.New("usage: uncli-plugin check|index|lock|submit|report …")
	}
	switch cmd, rest := args[0], args[1:]; {
	case cmd == "check" && len(rest) == 1:
		idx, err := hub.BuildIndex(rest[0], hub.Builtin)
		if err != nil {
			return err
		}
		for _, e := range idx.Plugins {
			fmt.Printf("%-20s %-8s %-8s %s\n", e.ID, e.Install, e.Status, e.CLIVersion)
		}
		return nil
	case cmd == "index" && len(rest) == 2:
		idx, err := hub.BuildIndex(rest[0], hub.Builtin)
		if err != nil {
			return err
		}
		b, err := json.MarshalIndent(idx, "", " ")
		if err != nil {
			return err
		}
		return os.WriteFile(rest[1], append(b, '\n'), 0o644)
	case cmd == "lock" && len(rest) == 1:
		return hub.Lock(rest[0], npmCommand())
	case cmd == "submit" && len(rest) == 3:
		return submit(rest[0], rest[1], rest[2])
	case cmd == "report" && len(rest) == 4:
		return report(rest[0], rest[1], rest[2], rest[3])
	}
	return fmt.Errorf("unknown command or wrong arguments: %q", args)
}

func submit(plugins, bodyFile, by string) error {
	body, err := os.ReadFile(bodyFile)
	if err != nil {
		return err
	}
	f := hub.Fields(string(body))
	if f[hub.FieldManifest] == "" {
		return errors.New("the issue has no manifest: paste the provider.yaml under \"Manifest\"")
	}
	id, isNew, err := hub.ApplySubmission(plugins, hub.Submission{Manifest: []byte(f[hub.FieldManifest] + "\n"),
		Description: f[hub.FieldDescription], Homepage: f[hub.FieldHomepage], By: by})
	if err != nil {
		return err
	}
	dir := filepath.Join(plugins, id)
	if e, err := hub.ReadPlugin(dir, hub.Builtin); err != nil {
		// An npm plugin's lockfile comes from npm, not the issue.
		if lerr := hub.Lock(dir, npmCommand()); lerr != nil {
			return fmt.Errorf("%v (and its lockfile couldn't be made: %v)", err, lerr)
		}
		if _, err := hub.ReadPlugin(dir, hub.Builtin); err != nil {
			return err
		}
	} else if e.Install == "npm" {
		if err := hub.Lock(dir, npmCommand()); err != nil {
			return err
		}
	}
	verb := "Update"
	if isNew {
		verb = "Add"
	}
	fmt.Printf("%s the %s plugin\n", verb, id)
	return nil
}

func report(plugins, bodyFile, by, issue string) error {
	body, err := os.ReadFile(bodyFile)
	if err != nil {
		return err
	}
	n, _ := strconv.Atoi(issue)
	id, r, err := hub.ApplyReport(plugins, hub.Fields(string(body)), by, n, time.Now().UTC())
	if err != nil {
		return err
	}
	how := "works"
	if !r.Works {
		how = "doesn't work"
	}
	fmt.Printf("Report: %s %s (CLI %s, UNCLI %s, %s)\n", id, how, r.CLIVersion, r.UNCLIVersion, r.Platform)
	return nil
}

// npmCommand is npm on PATH (npm.cmd on Windows).
func npmCommand() []string {
	if runtime.GOOS == "windows" {
		return []string{"cmd", "/c", "npm"}
	}
	return []string{"npm"}
}
