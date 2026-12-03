// Command xezat is a helper tool for your daily packaging tasks with Cygport.
package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/fd00/xezat-go"
	"github.com/fd00/xezat-go/command"
	"github.com/fd00/xezat-go/generator"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

func main() {
	if err := newRootCommand().Execute(); err != nil {
		fmt.Fprintf(os.Stderr, "ERROR: %v\n", err)
		os.Exit(1)
	}
}

// options collects the flags that were set, plus every flag with a default,
// like Thor's options hash.
func options(cmd *cobra.Command) command.Options {
	opts := command.Options{}
	collect := func(f *pflag.Flag) {
		if f.Name == "help" {
			return
		}
		switch f.Value.Type() {
		case "bool":
			v, _ := cmd.Flags().GetBool(f.Name)
			if f.Changed || f.DefValue == "true" {
				opts[f.Name] = v
			}
		default:
			if f.Changed || f.DefValue != "" {
				opts[f.Name] = f.Value.String()
			}
		}
	}
	cmd.Flags().VisitAll(collect)
	cmd.InheritedFlags().VisitAll(collect)
	// Thor spells options with underscores and accepts --no-<flag> for booleans
	for k, v := range opts {
		if strings.HasPrefix(k, "no-") {
			if b, ok := v.(bool); ok && b && cmd.Flags().Lookup(strings.TrimPrefix(k, "no-")) != nil {
				opts[strings.ReplaceAll(strings.TrimPrefix(k, "no-"), "-", "_")] = false
			}
			delete(opts, k)
			continue
		}
		if strings.Contains(k, "-") {
			if _, exists := opts[strings.ReplaceAll(k, "-", "_")]; !exists {
				opts[strings.ReplaceAll(k, "-", "_")] = v
			}
			delete(opts, k)
		}
	}
	return opts
}

func newRootCommand() *cobra.Command {
	root := &cobra.Command{
		Use:           "xezat",
		Short:         "Xezat is a helper tool for your daily packaging tasks with Cygport",
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.PersistentFlags().StringP("config", "c", xezat.ConfigFile(), "specify config")

	root.AddCommand(&cobra.Command{
		Use:   "version",
		Short: "Print version",
		Args:  cobra.NoArgs,
		Run: func(*cobra.Command, []string) {
			fmt.Printf("Xezat %s\n", xezat.Version)
		},
	})

	initCmd := &cobra.Command{
		Use:   "init cygport",
		Short: "Create new cygport",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return command.NewInit(options(cmd), args[0]).Execute()
		},
	}
	initCmd.Flags().String("category", "", "specify category")
	initCmd.Flags().String("description", "", "specify description")
	initCmd.Flags().StringP("inherit", "i", "", "specify cygclasses (comma-separated)")
	initCmd.Flags().BoolP("overwrite", "o", false, "overwrite CYGPORT")
	initCmd.Flags().StringP("repository", "r", "", "specify repository")
	root.AddCommand(initCmd)

	bumpCmd := &cobra.Command{
		Use:   "bump cygport",
		Short: "Bump version (rewrite README)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return command.NewBump(options(cmd), args[0]).Execute()
		},
	}
	bumpCmd.Flags().StringP("message", "m", "", "specify message")
	bumpCmd.Flags().Bool("compiler-detection", true, "detect compilers from source file extensions")
	bumpCmd.Flags().Bool("no-compiler-detection", false, "infer compilers from the built packages instead")
	root.AddCommand(bumpCmd)

	debugCmd := &cobra.Command{Use: "debug", Short: "Debug cygport"}
	debugCmd.AddCommand(&cobra.Command{
		Use:   "variable cygport",
		Short: "Show variables",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			return command.NewDebugVariable(args[0]).Debug()
		},
	})
	root.AddCommand(debugCmd)

	root.AddCommand(&cobra.Command{
		Use:   "doctor",
		Short: "Check your system for potential problems",
		Args:  cobra.NoArgs,
		RunE: func(*cobra.Command, []string) error {
			return command.NewDoctor().Execute()
		},
	})

	generateCmd := &cobra.Command{Use: "generate", Short: "Generate development file"}
	pkgconfigCmd := &cobra.Command{
		Use:   "pkgconfig cygport",
		Short: "Generate *.pc",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return generator.NewPkgconfig(generator.Options(options(cmd)), args[0]).Generate()
		},
	}
	pkgconfigCmd.Flags().BoolP("overwrite", "o", false, "overwrite *.pc")
	pkgconfigCmd.Flags().StringP("srcdir", "s", "", "relative path to Makefile.am / CMakeLists.txt")
	generateCmd.AddCommand(pkgconfigCmd)
	cmakeCmd := &cobra.Command{
		Use:   "cmake cygport",
		Short: "Generate CMakeLists.txt",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return generator.NewCMake(generator.Options(options(cmd)), args[0]).Generate()
		},
	}
	cmakeCmd.Flags().BoolP("overwrite", "o", false, "overwrite CMakeLists.txt")
	cmakeCmd.Flags().StringP("srcdir", "s", "", "relative path to CMakeLists.txt")
	generateCmd.AddCommand(cmakeCmd)
	root.AddCommand(generateCmd)

	portCmd := &cobra.Command{
		Use:   "port cygport",
		Short: "Copy cygport to git repository",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return command.NewPort(options(cmd), args[0]).Execute()
		},
	}
	portCmd.Flags().BoolP("noop", "n", false, "dry run")
	portCmd.Flags().StringP("portdir", "p", "", "specify port directory")
	root.AddCommand(portCmd)

	distCmd := &cobra.Command{
		Use:   "dist cygport",
		Short: "Copy dist directory to release directory",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return command.NewDist(options(cmd), args[0]).Execute()
		},
	}
	distCmd.Flags().BoolP("noop", "n", false, "dry run")
	distCmd.Flags().StringP("distdir", "d", "", "specify dist directory")
	root.AddCommand(distCmd)

	validateCmd := &cobra.Command{
		Use:   "validate cygport",
		Short: "Validate files",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return command.NewValidate(options(cmd), args[0]).Execute()
		},
	}
	validateCmd.Flags().BoolP("ignore", "i", false, "ignore error")
	root.AddCommand(validateCmd)

	root.AddCommand(&cobra.Command{
		Use:   "announce cygport",
		Short: "Show announce",
		Args:  cobra.ExactArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			return command.NewAnnounce(nil, args[0]).Execute()
		},
	})

	root.AddCommand(&cobra.Command{
		Use:   "prep cygport",
		Short: "Fetch and prepare sources",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return command.NewPrep(options(cmd), args[0]).Execute()
		},
	})

	// thor-zsh_completion provides `xezat zsh-completions`
	root.AddCommand(&cobra.Command{
		Use:   "zsh-completions",
		Short: "Print zsh completion script",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return root.GenZshCompletion(cmd.OutOrStdout())
		},
	})
	return root
}
