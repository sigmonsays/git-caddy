package main

import (
	"os"

	gologging "github.com/sigmonsays/go-logging"
	"github.com/spf13/cobra"
)

func DefaultOptions() *Options {
	opts := &Options{
		ConfigFile:     "repositories.yaml",
		UpdateInterval: 60,
		Section:        "repos",
		LogLevel:       "info",
	}
	return opts
}

func ReadOptions(cmd *cobra.Command, args []string) (*Options, error) {
	opts := DefaultOptions()

	opts.Section, _ = cmd.Flags().GetString("section")
	opts.LogLevel, _ = cmd.Flags().GetString("loglevel")
	opts.UpdateInterval, _ = cmd.Flags().GetInt32("interval")
	opts.Pretend, _ = cmd.Flags().GetBool("pretend")
	opts.ConfigFile, _ = cmd.Flags().GetString("config")
	// only defined on some commands
	opts.Json, _ = cmd.Flags().GetBool("json")
	opts.Discover, _ = cmd.Flags().GetBool("discover")
	opts.Fetch, _ = cmd.Flags().GetBool("fetch")

	if opts.Json {
		cmdStdout = os.Stderr
	}

	if opts.LogLevel != "" {
		gologging.SetLogLevel(opts.LogLevel)
	}
	// config file from -c/--config flag, falling back to first positional arg or default
	if opts.ConfigFile == "" {
		if len(args) > 0 {
			opts.ConfigFile = args[0]
		} else {
			opts.ConfigFile = "repositories.yaml"
		}
	}

	return opts, nil
}

type Options struct {
	LogLevel       string
	Section        string
	ConfigFile     string
	Dir            string
	UpdateInterval int32
	Discover       bool
	Version        bool
	Pretend        bool

	// only show the status of each repository, do not modify anything
	StatusOnly bool

	// only show dirty repositories (uncommitted changes, ahead, or behind upstream)
	DirtyOnly bool

	// run git fetch before checking upstream ahead/behind status
	Fetch bool

	// output json instead of a table
	Json bool
}

func (me *Options) Clone() *Options {
	var opts2 Options
	opts2 = *me
	return &opts2
}
