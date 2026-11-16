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
	"flag"
	"fmt"
	"log"
	"os"
	"strings"
)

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

	fileNames, err := ReadFileNames(*dir)
	if err != nil {
		log.Fatal(err)
	}

	errors, unused := ValidateFileNames(fileNames, *ignoreMajor, *ignoreMinorZero)
	// Display errors for any malformed filenames
	if !*quiet {
		fmt.Println(errors)
	}

	// Determine file name changes
	if *renumber {
		ren := ComputeRenames(fileNames, unused)
		if len(ren) > 0 {
			fmt.Println("\nProposed renames: ")
			for _, r := range ren {
				fmt.Printf("%s => %s\n", r.oldName, r.newName)
			}
			if prompt("Rename files?") {
				if err := RenameFiles(ren, *dir); err != nil {
					fmt.Fprintf(os.Stderr, "Error: %v\n", err)
					os.Exit(1)
				}
			}
		} else {
			fmt.Println("\nNo proposed renames.")
		}
	}

	if performAppend {
		ren := ComputeAppend(fileNames, *appendFrom, *appendOnto)
		if len(ren) > 0 {
			fmt.Printf("\nProposed append from %d onto %d:\n", *appendFrom, *appendOnto)
			for _, r := range ren {
				fmt.Printf("%s => %s\n", r.oldName, r.newName)
			}
			if prompt("Rename files?") {
				if err := RenameFiles(ren, *dir); err != nil {
					fmt.Fprintf(os.Stderr, "Error: %v\n", err)
					os.Exit(1)
				}
			}
		} else {
			fmt.Println("\nNo proposed renames for append.")
		}
	}

	if *exportTags {
		fmt.Println("")
		if err := ExportTags(*dir, fileNames, *exportPrefix, *exportMinCount); err != nil {
			log.Fatal(err)
		}
	}

	if *stats {
		fmt.Println("")
		computedStats := ComputeStats(fileNames)
		if *statsSort == "freq" {
			SortStatsByFrequency(computedStats)
		} else {
			SortStatsAlphabetical(computedStats)
		}

		if *statsNames {
			PrintTagMajorVersions(computedStats)
		} else {
			PrintTagCounts(computedStats)
		}
	}
}

// Prompts the user for a yes or no answer
func prompt(q string) bool {
	in := bufio.NewReader(os.Stdin)
	for {
		fmt.Printf("%s (y/n): ", q)
		a, err := in.ReadString('\n')
		if err != nil {
			log.Fatal(err)
		}
		// Replace line endings
		a = strings.TrimSpace(a)
		if len(a) != 1 {
			continue
		}
		switch strings.ToLower(a)[0] {
		case 'y':
			return true
		case 'n':
			return false
		}
	}
}
