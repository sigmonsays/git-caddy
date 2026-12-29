package main

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	gc "github.com/sigmonsays/git-caddy"
)

// These variables are populated by goreleaser when the binary is built.
var (
	version = "dev"
	commit  = "none"
	date    = "unknown"
)

func main() {
	var rootCmd = &cobra.Command{
		Use:   "git-caddy",
		Short: "manage git repositories",
	}

	var runCmd = &cobra.Command{
		Use:   "run",
		Short: "run config file",
		Run: func(cmd *cobra.Command, args []string) {
			summary := NewRunSummary()
			summary.Start()
			defer FinishSummary(summary)
			opts, err := ReadOptions(cmd, args)
			if err != nil {
				ExitError("ReadOptions: %s", err)
			}

			// otherwise, no loop, run repository file
			if gc.FileExists(opts.ConfigFile) {
				err := runRepositoryFile(opts, opts.ConfigFile, summary)
				ExitIfError(err, "run %s: %s", opts.ConfigFile, err)
			}
		},
	}
	runCmd.Flags().BoolP("json", "j", false, "output json")
	rootCmd.AddCommand(runCmd)

	var statusCmd = &cobra.Command{
		Use:   "status",
		Short: "show status of each repository in config file",
		Run: func(cmd *cobra.Command, args []string) {
			summary := NewRunSummary()
			summary.Start()
			defer FinishSummary(summary)
			opts, err := ReadOptions(cmd, args)
			if err != nil {
				ExitError("ReadOptions: %s", err)
			}
			opts.StatusOnly = true

			if gc.FileExists(opts.ConfigFile) {
				err := runRepositoryFile(opts, opts.ConfigFile, summary)
				ExitIfError(err, "status %s: %s", opts.ConfigFile, err)
			}
		},
	}
	statusCmd.Flags().BoolP("json", "j", false, "output json")
	statusCmd.Flags().BoolP("discover", "D", false, "discover repositories")
	rootCmd.AddCommand(statusCmd)

	var dirtyCmd = &cobra.Command{
		Use:   "dirty",
		Short: "find dirty repositories in config file",
		Run: func(cmd *cobra.Command, args []string) {
			summary := NewRunSummary()
			summary.Start()
			defer FinishSummary(summary)
			opts, err := ReadOptions(cmd, args)
			if err != nil {
				ExitError("ReadOptions: %s", err)
			}
			opts.StatusOnly = true
			opts.DirtyOnly = true

			if gc.FileExists(opts.ConfigFile) {
				err := runRepositoryFile(opts, opts.ConfigFile, summary)
				ExitIfError(err, "dirty %s: %s", opts.ConfigFile, err)
			}
		},
	}
	dirtyCmd.Flags().BoolP("json", "j", false, "output json")
	dirtyCmd.Flags().BoolP("discover", "D", false, "discover repositories")
	dirtyCmd.Flags().BoolP("fetch", "f", false, "fetch remotes before checking upstream status")
	rootCmd.AddCommand(dirtyCmd)

	var loopCmd = &cobra.Command{
		Use:   "loop",
		Short: "run config file on a interval",
		Run: func(cmd *cobra.Command, args []string) {
			summary := NewRunSummary()
			summary.Start()
			defer FinishSummary(summary)
			opts, err := ReadOptions(cmd, args)
			if err != nil {
				ExitError("ReadOptions: %s", err)
			}

			err = RunLoop(opts, opts.ConfigFile, summary)
			if err != nil {
				ExitError("run loop: %s", err)
			}
		},
	}
	rootCmd.AddCommand(loopCmd)

	var discoverCmd = &cobra.Command{
		Use:   "discover",
		Short: "discover repositories",
		Run: func(cmd *cobra.Command, args []string) {
			// opts, err := ReadOptions(cmd, args)
			// if err != nil {
			// 	ExitError("ReadOptions: %s", err)
			// }
			wd, err := os.Getwd()
			if err != nil {
				ExitError("Getwd: %s", err)
			}
			err = doDiscovery(wd)
			if err != nil {
				ExitError("Discovery: %s", err)
			}
		},
	}
	rootCmd.AddCommand(discoverCmd)

	var versionCmd = &cobra.Command{
		Use:   "version",
		Short: "print version",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Printf("version %s\n", version)
			fmt.Printf("commit %s\n", commit)
			fmt.Printf("date %s\n", date)
			os.Exit(0)
		},
	}
	rootCmd.AddCommand(versionCmd)

	dopts := DefaultOptions()
	rootCmd.PersistentFlags().StringP("config", "c", "", "config file")
	rootCmd.PersistentFlags().StringP("loglevel", "l", dopts.LogLevel, "log level")
	rootCmd.PersistentFlags().StringP("section", "s", dopts.Section, "section name")
	rootCmd.PersistentFlags().Int32P("interval", "i", int32(dopts.UpdateInterval), "update interval")
	rootCmd.PersistentFlags().BoolP("pretend", "p", dopts.Pretend, "pretend mode")

	err := rootCmd.Execute()
	if err != nil {
		ExitError("%s", err)
	}
}
