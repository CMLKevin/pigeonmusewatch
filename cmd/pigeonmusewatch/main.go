package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/CMLKevin/pigeonmusewatch/internal/config"
	"github.com/CMLKevin/pigeonmusewatch/internal/tui"
	"github.com/CMLKevin/pigeonmusewatch/internal/tui/locale"
	tea "github.com/charmbracelet/bubbletea"
)

const version = "0.1.0"

// preScanLangFlag extracts the last --lang / -lang value from CLI arguments
// before flag.Parse runs so --help / usage text is already localized.
func preScanLangFlag(args []string) string {
	var val string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			break
		}
		if arg == "--lang" || arg == "-lang" {
			if i+1 < len(args) {
				val = args[i+1]
				i++
			}
			continue
		}
		if strings.HasPrefix(arg, "--lang=") {
			val = strings.TrimPrefix(arg, "--lang=")
			continue
		}
		if strings.HasPrefix(arg, "-lang=") {
			val = strings.TrimPrefix(arg, "-lang=")
			continue
		}
	}
	return val
}

func writeUsage(w io.Writer, loc *locale.Bundle, fs *flag.FlagSet) {
	fmt.Fprintln(w, loc.T(locale.KeyCLIUsageHeader))
	fmt.Fprintln(w)
	fmt.Fprintln(w, loc.T(locale.KeyCLIDescription))
	fmt.Fprintln(w)
	fmt.Fprintln(w, loc.T(locale.KeyCLIOptionsHeader))
	fs.VisitAll(func(f *flag.Flag) {
		name := fmt.Sprintf("  --%s", f.Name)
		typeName, usage := flag.UnquoteUsage(f)
		if typeName != "" {
			name += " " + typeName
		}
		defNote := ""
		if f.DefValue != "" && f.DefValue != "false" {
			defNote = loc.Tf(locale.KeyCLIFlagDefault, f.DefValue)
		}
		fmt.Fprintf(w, "%-24s %s%s\n", name, usage, defNote)
	})
}

func main() {
	cfg := config.Load()

	// Resolve locale before flag registration so --help and usage errors are localized.
	preLang := preScanLangFlag(os.Args[1:])
	lang := locale.ResolveFromEnv(preLang, cfg.Lang)
	loc := locale.New(lang)

	fs := flag.NewFlagSet("pigeonmusewatch", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)

	var (
		logDir     = fs.String("log-dir", cfg.LogDir, loc.T(locale.KeyCLIFlagLogDir))
		staleAfter = fs.Duration("stale-after", 15*time.Second, loc.T(locale.KeyCLIFlagStaleAfter))
		langFlag   = fs.String("lang", "", loc.T(locale.KeyCLIFlagLang))
		showVer    = fs.Bool("version", false, loc.T(locale.KeyCLIFlagVersion))
	)
	fs.Usage = func() {
		writeUsage(fs.Output(), loc, fs)
	}

	if err := fs.Parse(os.Args[1:]); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			os.Exit(0)
		}
		os.Exit(2)
	}

	// Re-resolve using the parsed flag value (matches preLang in all valid cases).
	lang = locale.ResolveFromEnv(*langFlag, cfg.Lang)
	loc = locale.New(lang)

	if *showVer {
		fmt.Printf("pigeonmusewatch %s\n", version)
		return
	}

	logPath := filepath.Join(*logDir, config.CommandsLogName)
	model := tui.NewModel(tui.Options{
		LogDir:         *logDir,
		LogPath:        logPath,
		StaleThreshold: *staleAfter,
		Version:        version,
		Lang:           lang,
	})

	p := tea.NewProgram(
		model,
		tea.WithAltScreen(),
		tea.WithMouseCellMotion(),
	)
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, loc.T(locale.KeyCLIError)+"\n", err)
		os.Exit(1)
	}
}
