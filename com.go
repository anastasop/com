package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
)

const (
	comFilePath = "./.comfile"
)

var (
	dryRun     = flag.Bool("n", false, "dry run, print out actions, but not act")
	silent     = flag.Bool("s", false, "silent, do not print commands before execution")
	failFast   = flag.Bool("f", false, "fail fast, stop immediately if one command fails")
	appendCmds = flag.Bool("a", false, "append new commands to .comfile rather than overwrite it")
	shell      = flag.String("sh", "/bin/sh", "shell to use: sh -c <cmd>")
)

func usage() {
	fmt.Fprintln(os.Stderr, `usage: com <file>...

Com searches through each file named on the command line for the
anchor string /*% or //% or @@% and takes the rest of the line to
be a Unix shell command, which it runs after substituting the
file name for any % characters, and the stem
(the file name minus the last. and any subsequent characters)
for any #'s. For example, if the file junk.c contains the comment

//% cc -o # % -lm -lmalloc

then com junk.c will run cc -o junk junk.c -lm -lmalloc.

Com stashes its argument list in a file called .comfile, so after
running it once, typing com with no arguments will recompile. To
include a literal % or # in the command, write %% or ##.

Flags:`)
	flag.PrintDefaults()
	os.Exit(2)
}

func main() {
	log.SetPrefix("")
	log.SetFlags(0)
	flag.Usage = usage
	flag.Parse()

	var fnames []string
	if flag.NArg() == 0 {
		fnames = filenamesFromComfile()
	} else {
		fnames = flag.Args()
		if !*dryRun {
			filenamesToComfile(fnames)
		}
	}

	for _, fname := range fnames {
		if err := execFile(fname); err != nil {
			log.Fatal(err)
		}
	}
}

// execFile scans file for anchors (/*% //% @@%), extracts and execs the commands.
// Returns errors specific to com, handles command errors internally.
func execFile(fname string) error {
	f, err := os.Open(fname)
	if err != nil {
		return err
	}
	defer f.Close()

	var numCommands int
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := scanner.Text()
		// find the first anchor and treat the rest of the line as command
		ancs := []int{
			strings.Index(line, "/*%"),
			strings.Index(line, "//%"),
			strings.Index(line, "@@%"),
		}
		slices.Sort(ancs)
		if i := slices.IndexFunc(ancs, func(i int) bool { return i >= 0 }); i >= 0 {
			numCommands++
			cmd := makeShellCmd(fname, strings.TrimSpace(line[ancs[i]+3:]))
			if err := execShell(cmd); err != nil {
				if *failFast {
					log.Fatal(err)
				} else {
					log.Println(err)
				}
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("reading %s failed: %w", fname, err)
	}
	if numCommands == 0 {
		return fmt.Errorf("exec %s failed: no command", fname)
	}
	return nil
}

// execShell uses the shell to exec command.
func execShell(shCmd string) error {
	if *dryRun {
		fmt.Println(shCmd)
		return nil
	}
	if !*silent {
		fmt.Println(shCmd)
	}
	cmd := exec.Command(*shell, "-c", shCmd)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

// makeShellCmd expands com special chars (#%), using the filename.
// Substitutes % for the full file name and # for the file name without the extension.
func makeShellCmd(fname, line string) string {
	stem := strings.TrimSuffix(filepath.Base(fname), filepath.Ext(fname))

	var sb strings.Builder
	for i := strings.IndexAny(line, "#%"); i >= 0; i = strings.IndexAny(line, "#%") {
		sb.WriteString(line[:i])
		if i+1 < len(line) && line[i] == line[i+1] {
			sb.WriteByte(line[i])
			line = line[i+2:]
		} else if line[i] == '%' {
			sb.WriteString(fname)
			line = line[i+1:]
		} else if line[i] == '#' {
			sb.WriteString(stem)
			line = line[i+1:]
		}

	}
	sb.WriteString(line)
	return sb.String()
}

// filenamesFromComfile reads comfile for filenames.
func filenamesFromComfile() []string {
	data, err := os.ReadFile(comFilePath)
	if errors.Is(err, fs.ErrNotExist) {
		os.Exit(0)
	}
	if err != nil {
		log.Fatal(err)
	}
	var fnames []string
	for fname := range strings.Lines(string(data)) {
		fnames = append(fnames, strings.TrimSpace(fname))
	}
	return fnames
}

// filenamesToComfile writes filenames to comfile.
func filenamesToComfile(fnames []string) {
	flags := os.O_WRONLY | os.O_CREATE;
	if *appendCmds {
		flags |= os.O_APPEND;
	} else {
		flags |= os.O_TRUNC;
	}

	fout, err := os.OpenFile(comFilePath, flags, 0666)
	if err != nil {
		log.Fatal(err)
	}
	for _, fname := range fnames {
		if n, err := fmt.Fprintln(fout, fname); err != nil || n != len(fname)+1 {
			log.Fatal(err)
		}
	}
	if err := fout.Close(); err != nil {
		log.Fatal(err)
	}
}
