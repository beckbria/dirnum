// dirnum reads the list of files in a directory and asserts that they are numbered in ascending order.
// If they are not, it lists the out-of-order file names.
// Supported groupings:
// 0000.jpg, 0001.jpg, etc.
// 0000-0.jpg, 0000-1.jpg, etc. - Minor versions for grouped files
// 0000-note.jpg, 0000-0-note.jpg, etc. - Text annotations on file names
// 0000-note-second note.jpg - Secondary description strings on file names
package main

import (
	"bufio"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
)

var stdinReader = bufio.NewReader(os.Stdin)

type runConfig struct {
	dir             string
	quiet           bool
	ignoreMajor     bool
	ignoreMinorZero bool
	renumber        bool
	stats           bool
	statsSort       string
	statsNames      bool
	exportTags      bool
	exportPrefix    string
	exportMinCount  int
	appendFrom      int
	appendOnto      int
}

func main() {
	dir := flag.String("dir", "", "The directory to analyze (mandatory)")
	quiet := flag.Bool("quiet", false, "Do not print validation errors encountered")
	ignoreMajor := flag.Bool("ignoremajor", true, "Do not print warnings for skips in the major version numbering")
	ignoreMinorZero := flag.Bool("ignoreminorzero", true, "Do not print warnings for minor numbering skipping zero")
	renumber := flag.Bool("renumber", true, "Renumber files to fill in gaps in major numbers")
	stats := flag.Bool("stats", false, "Generate statistics on file naming")
	statsSort := flag.String("stats-sort", "alpha", "Sort order for stats: 'alpha' (alphabetical) or 'freq' (frequency)")
	statsNames := flag.Bool("stats-names", false, "Print tags and the major versions where they appear instead of counts")
	exportTags := flag.Bool("export-tags", false, "Export files into subdirectories based on their tags")
	exportPrefix := flag.String("export-prefix", "", "Optional prefix to filter tags for export")
	exportMinCount := flag.Int("export-min-count", 0, "Only export tags that appear at least this many times")
	appendFrom := flag.Int("append-from", -1, "The major version number to move files from")
	appendOnto := flag.Int("append-onto", -1, "The major version number to append files onto")
	flag.Parse()

	if *exportTags {
		isRenumberSet := false
		flag.Visit(func(f *flag.Flag) {
			if f.Name == "renumber" {
				isRenumberSet = true
			}
		})
		if !isRenumberSet {
			*renumber = false
		}
	}

	performAppend := *appendFrom >= 0 && *appendOnto >= 0

	if performAppend {
		// If append is executing, disable standard renumbering unless explicitly asked?
		// Usually we skip standard renumbering to avoid conflating the operations
		*renumber = false
	}

	if *dir == "" {
		fmt.Fprintf(os.Stderr, "Usage: %s\n", os.Args[0])
		flag.PrintDefaults()
		os.Exit(1)
	}

	cfg := runConfig{
		dir:             *dir,
		quiet:           *quiet,
		ignoreMajor:     *ignoreMajor,
		ignoreMinorZero: *ignoreMinorZero,
		renumber:        *renumber,
		stats:           *stats,
		statsSort:       *statsSort,
		statsNames:      *statsNames,
		exportTags:      *exportTags,
		exportPrefix:    *exportPrefix,
		exportMinCount:  *exportMinCount,
		appendFrom:      *appendFrom,
		appendOnto:      *appendOnto,
	}

	if err := run(cfg, stdinReader, os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}

func run(cfg runConfig, in *bufio.Reader, out io.Writer) error {
	performAppend := cfg.appendFrom >= 0 && cfg.appendOnto >= 0

	fileNames, err := ReadFileNames(cfg.dir)
	if err != nil {
		return err
	}

	validationErrors, unused := ValidateFileNames(fileNames, cfg.ignoreMajor, cfg.ignoreMinorZero)
	// Display errors for any malformed filenames
	if !cfg.quiet {
		fmt.Fprintln(out, validationErrors)
		hasActions := cfg.renumber || performAppend || cfg.exportTags || cfg.stats
		if len(validationErrors) > 0 && hasActions {
			proceed, err := promptReader(in, out, "Errors were found. Proceed?", true)
			if err != nil {
				return err
			}
			if !proceed {
				return nil
			}
		}
	}

	// Determine file name changes
	if cfg.renumber {
		ren := ComputeRenames(fileNames, unused)
		if len(ren) > 0 {
			fmt.Fprintln(out, "\nProposed renames: ")
			for _, r := range ren {
				fmt.Fprintf(out, "%s => %s\n", r.oldName, r.newName)
			}
			confirmed, err := promptReader(in, out, "Rename files?", false)
			if err != nil {
				return err
			}
			if confirmed {
				if err := RenameFiles(ren, cfg.dir); err != nil {
					return err
				}
			}
		} else {
			fmt.Fprintln(out, "\nNo proposed renames.")
		}
	}

	if performAppend {
		ren := ComputeAppend(fileNames, cfg.appendFrom, cfg.appendOnto)
		if len(ren) > 0 {
			fmt.Fprintf(out, "\nProposed append from %d onto %d:\n", cfg.appendFrom, cfg.appendOnto)
			for _, r := range ren {
				fmt.Fprintf(out, "%s => %s\n", r.oldName, r.newName)
			}
			confirmed, err := promptReader(in, out, "Rename files?", false)
			if err != nil {
				return err
			}
			if confirmed {
				if err := RenameFiles(ren, cfg.dir); err != nil {
					return err
				}
			}
		} else {
			fmt.Fprintln(out, "\nNo proposed renames for append.")
		}
	}

	if cfg.exportTags {
		fmt.Fprintln(out, "")
		if err := ExportTags(cfg.dir, fileNames, cfg.exportPrefix, cfg.exportMinCount); err != nil {
			return err
		}
	}

	if cfg.stats {
		fmt.Fprintln(out, "")
		computedStats := ComputeStats(fileNames)
		if cfg.statsSort == "freq" {
			SortStatsByFrequency(computedStats)
		} else {
			SortStatsAlphabetical(computedStats)
		}

		if cfg.statsNames {
			PrintTagMajorVersions(computedStats)
		} else {
			PrintTagCounts(computedStats)
		}
	}

	return nil
}

// Prompts the user for a yes or no answer
func prompt(q string) bool {
	res, err := promptReader(stdinReader, os.Stdout, q, false)
	if err != nil {
		log.Fatal(err)
	}
	return res
}

func promptReader(in *bufio.Reader, out io.Writer, q string, defaultNo bool) (bool, error) {
	suffix := "(y/n)"
	if defaultNo {
		suffix = "(y/N)"
	}
	for {
		fmt.Fprintf(out, "%s %s: ", q, suffix)
		a, err := in.ReadString('\n')
		if err != nil && (!errors.Is(err, io.EOF) || len(a) == 0) {
			if errors.Is(err, io.EOF) && defaultNo {
				return false, nil
			}
			return false, err
		}
		// Replace line endings
		a = strings.TrimSpace(a)
		if len(a) == 0 {
			if defaultNo {
				return false, nil
			}
			continue
		}
		switch strings.ToLower(a) {
		case "y", "yes":
			return true, nil
		case "n", "no":
			return false, nil
		}
	}
}
