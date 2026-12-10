//go:build ignore

// Run from this repository with:
// go run tools/setup_go_short_import.go --project /path/to/go/project
package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const shortModule = "paper3281"
const localDir = ".paper3281-sdk"

type moduleFile struct {
	Module struct {
		Path string
	}
	Require []struct {
		Path    string
		Version string
	}
	Replace []struct {
		Old struct {
			Path    string
			Version string
		}
		New struct {
			Path    string
			Version string
		}
	}
}

func goCommand(goBinary, project string, args ...string) ([]byte, error) {
	command := exec.Command(goBinary, args...)
	command.Dir = project
	output, err := command.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("go %s failed: %s", strings.Join(args, " "), strings.TrimSpace(string(output)))
	}
	return output, nil
}

func copyFile(from, to string) error {
	input, err := os.Open(from)
	if err != nil {
		return err
	}
	defer input.Close()
	output, err := os.OpenFile(to, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err = io.Copy(output, input); err != nil {
		output.Close()
		return err
	}
	return output.Close()
}

func existingConfig(goBinary, project string) error {
	output, err := goCommand(goBinary, project, "mod", "edit", "-json")
	if err != nil {
		return err
	}
	var config moduleFile
	if err := json.Unmarshal(output, &config); err != nil {
		return fmt.Errorf("could not read project go.mod: %w", err)
	}
	if config.Module.Path == shortModule {
		return errors.New("project module path already uses paper3281")
	}
	for _, entry := range config.Require {
		if entry.Path == shortModule && entry.Version != "v0.0.0" {
			return errors.New("project already requires a different paper3281 version")
		}
	}
	for _, entry := range config.Replace {
		if entry.Old.Path == shortModule && (entry.Old.Version != "" || entry.New.Path != "./"+localDir || entry.New.Version != "") {
			return errors.New("project already has a different paper3281 replacement")
		}
	}
	return nil
}

func snapshot(goBinary, source, project string) error {
	destination := filepath.Join(project, localDir)
	info, err := os.Lstat(destination)
	if err == nil {
		if !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
			return errors.New("existing paper3281 SDK path is not a directory")
		}
		marker, markerErr := os.ReadFile(filepath.Join(destination, ".paper3281-setup"))
		if markerErr != nil || string(marker) != "local SDK snapshot\n" {
			return errors.New("existing paper3281 SDK directory was not created by this installer")
		}
		return nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	resolvedProject, err := filepath.EvalSymlinks(project)
	if err != nil {
		return err
	}
	stage, err := os.MkdirTemp(project, ".paper3281-stage-")
	if err != nil {
		return err
	}
	resolvedStage, err := filepath.EvalSymlinks(stage)
	if err != nil {
		return err
	}
	relative, err := filepath.Rel(resolvedProject, resolvedStage)
	if err != nil || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return errors.New("SDK staging directory is outside the project")
	}
	defer os.RemoveAll(stage)
	entries, err := os.ReadDir(source)
	if err != nil {
		return err
	}
	count := 0
	for _, entry := range entries {
		name := entry.Name()
		if name != "go.mod" && name != "LICENSE" && (!strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go")) {
			continue
		}
		if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			return fmt.Errorf("SDK source entry %q is not a regular file", name)
		}
		if err := copyFile(filepath.Join(source, name), filepath.Join(stage, name)); err != nil {
			return err
		}
		if strings.HasSuffix(name, ".go") {
			count++
		}
	}
	if count == 0 {
		return errors.New("SDK source has no Go files")
	}
	if _, err := goCommand(goBinary, stage, "mod", "edit", "-module="+shortModule); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(stage, ".paper3281-setup"), []byte("local SDK snapshot\n"), 0o644); err != nil {
		return err
	}
	return os.Rename(stage, destination)
}

func run() error {
	projectFlag := flag.String("project", "", "Go project directory containing go.mod")
	sourceFlag := flag.String("source", ".", "paper3281 Go SDK source directory")
	goFlag := flag.String("go", "go", "Go executable")
	flag.Parse()
	if *projectFlag == "" {
		return errors.New("pass --project with a Go project directory")
	}
	project, err := filepath.Abs(*projectFlag)
	if err != nil {
		return err
	}
	source, err := filepath.Abs(*sourceFlag)
	if err != nil {
		return err
	}
	if _, err := os.Stat(filepath.Join(project, "go.mod")); err != nil {
		return errors.New("project needs a go.mod; run go mod init first")
	}
	if _, err := os.Stat(filepath.Join(source, "go.mod")); err != nil {
		return errors.New("SDK source needs a go.mod")
	}
	if _, err := os.Stat(filepath.Join(source, "LICENSE")); err != nil {
		return errors.New("SDK source needs a LICENSE")
	}
	if err := existingConfig(*goFlag, project); err != nil {
		return err
	}
	if err := snapshot(*goFlag, source, project); err != nil {
		return err
	}
	if _, err := goCommand(*goFlag, project, "mod", "edit", "-require="+shortModule+"@v0.0.0", "-replace="+shortModule+"=./"+localDir); err != nil {
		return err
	}
	if _, err := goCommand(*goFlag, project, "list", shortModule); err != nil {
		return err
	}
	fmt.Println("paper3281 short import is ready")
	return nil
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "paper3281 setup:", err)
		os.Exit(1)
	}
}
