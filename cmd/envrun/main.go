// Command envrun runs a command with environment variables set for it alone, so that the test runner can start the same
// executable under another worker count (MAXON_MAX_PROCS) without the runner's own environment, and so its own width,
// changing. It also has WSL pass the variables on (WSLENV names the ones it forwards), which a Linux executable run through
// wsl.exe needs, and ends the command when the deadline passes, since the runner can end only the process it started and not
// the one that process started:
//
//	envrun [--deadline=MS] [--feed-after=LINE --feed=LINE] NAME=VALUE... command [argument...]
//
// With --feed-after the command's standard input is a pipe that envrun writes nothing to until a line of the command's standard
// output is LINE, and then the line of --feed, and closes it, as maxon's queued input does: maxon's spec runner does this for a test's
// `<!-- stdin: after "LINE" -->`, so that a read that blocked in the kernel completes and the program ends on its own.
//
// The command's output and exit code are envrun's. When the deadline passes envrun ends the command and then waits, so that
// the runner, whose deadline it is, ends envrun and reports the run as timed out as it would for a command with no envrun.
package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const (
	exitUsage      = 2
	exitFailed     = 125
	deadlineFlag   = "--deadline="
	feedAfterFlag  = "--feed-after="
	feedFlag       = "--feed="
	wslEnvironment = "WSLENV"
	wslSeparator   = ":"
)

// assignment splits arg into the name and value of a variable, or reports that it is not one.
func assignment(arg string) (name, value string, ok bool) {
	name, value, ok = strings.Cut(arg, "=")
	if !ok || name == "" {
		return "", "", false
	}
	for i, c := range name {
		letter := c == '_' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z'
		if !letter && (i == 0 || c < '0' || c > '9') {
			return "", "", false
		}
	}
	return name, value, true
}

// forwardedToWSL is the value of WSLENV with names added to those it already forwards.
func forwardedToWSL(current string, names []string) string {
	var forwarded []string
	if current != "" {
		forwarded = strings.Split(current, wslSeparator)
	}
	for _, name := range names {
		found := false
		for _, entry := range forwarded {
			if before, _, _ := strings.Cut(entry, "/"); before == name {
				found = true
			}
		}
		if !found {
			forwarded = append(forwarded, name)
		}
	}
	return strings.Join(forwarded, wslSeparator)
}

// feedAfter copies the command's standard output from out to to, line by line, and writes line and a newline to in and closes
// it, once, when a line it copied, without its line ending, is anchor.
func feedAfter(out io.Reader, to io.Writer, in io.WriteCloser, anchor, line string) {
	reader := bufio.NewReader(out)
	fed := false
	for {
		text, err := reader.ReadString('\n')
		if text != "" {
			io.WriteString(to, text)
			if !fed && strings.TrimRight(text, "\r\n") == anchor {
				fed = true
				io.WriteString(in, line+"\n")
				in.Close()
			}
		}
		if err != nil {
			return
		}
	}
}

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	var deadline time.Duration
	if len(args) > 0 && strings.HasPrefix(args[0], deadlineFlag) {
		ms, err := strconv.Atoi(strings.TrimPrefix(args[0], deadlineFlag))
		if err != nil || ms < 1 {
			fmt.Fprintf(os.Stderr, "envrun: %s takes a number of milliseconds from 1\n", deadlineFlag)
			return exitUsage
		}
		deadline = time.Duration(ms) * time.Millisecond
		args = args[1:]
	}
	var anchor, feed string
	feeds := false
	if len(args) > 1 && strings.HasPrefix(args[0], feedAfterFlag) && strings.HasPrefix(args[1], feedFlag) {
		anchor, feed, feeds = strings.TrimPrefix(args[0], feedAfterFlag), strings.TrimPrefix(args[1], feedFlag), true
		args = args[2:]
	}
	environment := os.Environ()
	var names []string
	for len(args) > 0 {
		name, value, ok := assignment(args[0])
		if !ok {
			break
		}
		environment = append(environment, name+"="+value)
		names = append(names, name)
		args = args[1:]
	}
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: envrun [--deadline=MS] NAME=VALUE... command [argument...]")
		return exitUsage
	}
	environment = append(environment, wslEnvironment+"="+forwardedToWSL(os.Getenv(wslEnvironment), names))
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Env = environment
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	var stdin io.WriteCloser
	var stdout io.ReadCloser
	if feeds {
		var err error
		cmd.Stdin, cmd.Stdout = nil, nil
		if stdin, err = cmd.StdinPipe(); err != nil {
			fmt.Fprintf(os.Stderr, "envrun: %v\n", err)
			return exitFailed
		}
		if stdout, err = cmd.StdoutPipe(); err != nil {
			fmt.Fprintf(os.Stderr, "envrun: %v\n", err)
			return exitFailed
		}
	}
	if err := cmd.Start(); err != nil {
		fmt.Fprintf(os.Stderr, "envrun: %v\n", err)
		return exitFailed
	}
	ended := make(chan error, 1)
	if feeds {
		// The output is read to its end before the wait, which closes the pipes.
		go func() {
			feedAfter(stdout, os.Stdout, stdin, anchor, feed)
			err := cmd.Wait()
			stdin.Close()
			ended <- err
		}()
	} else {
		go func() { ended <- cmd.Wait() }()
	}
	var expired <-chan time.Time
	if deadline > 0 {
		timer := time.NewTimer(deadline)
		defer timer.Stop()
		expired = timer.C
	}
	select {
	case err := <-ended:
		if err == nil {
			return 0
		}
		if exit, ok := err.(*exec.ExitError); ok && exit.ExitCode() >= 0 {
			return exit.ExitCode()
		}
		fmt.Fprintf(os.Stderr, "envrun: %v\n", err)
		return exitFailed
	case <-expired:
		_ = cmd.Process.Kill()
		time.Sleep(time.Hour)
		return exitFailed
	}
}
