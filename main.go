package main

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"time"

	tea "charm.land/bubbletea/v2"
)

func main() {
	var opts options
	flag.BoolVar(&opts.offline, "offline", false, "never call asc, show cached data only")
	flag.BoolVar(&opts.refresh, "refresh", false, "ignore cache age and refetch everything on start")
	flag.BoolVar(&opts.noMouse, "no-mouse", false, "disable mouse capture so the terminal can select text")
	flag.BoolVar(&opts.demo, "demo", false, "show made-up apps and reviews, for screenshots; nothing is fetched, sent or cached")
	days := flag.Int("unanswered-days", 180, "unanswered reviews older than this many days are not counted (0 counts all)")
	flag.Parse()
	unansweredWindow = time.Duration(*days) * 24 * time.Hour
	if opts.demo {
		opts.offline = true
	}

	if !opts.offline {
		if _, err := exec.LookPath("asc"); err != nil {
			fmt.Fprintln(os.Stderr, "ascreview: the asc CLI was not found in PATH (use --offline to browse the cache)")
			os.Exit(1)
		}
	}

	if !opts.demo {
		tightenCachePermissions()
	}

	if _, err := tea.NewProgram(newModel(opts)).Run(); err != nil {
		fmt.Fprintln(os.Stderr, "ascreview:", err)
		os.Exit(1)
	}
}
