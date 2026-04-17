package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/fatih/color"
	"github.com/spf13/cobra"

	"romranch/internal/nsp"
	"romranch/internal/titledb"
)

var (
	green  = color.New(color.FgGreen)
	cyan   = color.New(color.FgCyan)
	red    = color.New(color.FgRed)
	yellow = color.New(color.FgYellow)
	bold   = color.New(color.Bold)
	dim    = color.New(color.Faint)
)

const (
	configDir      = ".config/romranch"
	titledbFile    = "US.en.json"
	versionsFile   = "versions.json"
	titledbURL     = "https://raw.githubusercontent.com/blawar/titledb/master/US.en.json"
	versionsURL    = "https://raw.githubusercontent.com/blawar/titledb/master/versions.json"
)

func configPath(filename string) string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, configDir, filename)
}

func resolveDBPath(flagValue, filename string, flagChanged bool) string {
	if flagChanged {
		return flagValue
	}

	if cp := configPath(filename); cp != "" {
		if _, err := os.Stat(cp); err == nil {
			return cp
		}
	}

	return flagValue
}

func fetchFile(url, dest string) error {
	resp, err := http.Get(url)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
		return err
	}

	f, err := os.Create(dest)
	if err != nil {
		return err
	}
	defer f.Close()

	_, err = io.Copy(f, resp.Body)
	return err
}

func main() {
	var (
		compress     bool
		titledbPath  string
		versionsPath string
		dryRun       bool
		update       bool
	)

	rootCmd := &cobra.Command{
		Use:   "romranch [flags] <file.nsp> [files...]",
		Short: "Rename and compress Nintendo Switch NSP files",
		Long: bold.Sprint("romranch") + dim.Sprint(" — Nintendo Switch ROM manager\n\n") +
			"Parses NSP files, matches them against a TitleDB, and renames\n" +
			"them to a standardized format: " + cyan.Sprint("Name [TitleID][vVersion].nsp"),
		Args:          cobra.MinimumNArgs(0),
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			fmt.Println()

			if update {
				return runUpdate()
			}

			if len(args) == 0 {
				return cmd.Help()
			}

			titledbPath = resolveDBPath(titledbPath, titledbFile, cmd.Flags().Changed("titledb"))
			versionsPath = resolveDBPath(versionsPath, versionsFile, cmd.Flags().Changed("versions"))

			cyan.Print("  ● ")
			fmt.Println("Loading TitleDB...")

			db, err := titledb.Load(titledbPath)
			if err != nil {
				return fmt.Errorf("failed to load titledb: %w", err)
			}

			vdb, err := titledb.LoadVersions(versionsPath)
			if err != nil {
				return fmt.Errorf("failed to load versions db: %w", err)
			}

			green.Print("  ✓ ")
			fmt.Println("TitleDB loaded")
			fmt.Println()

			var errors int
			for i, path := range args {
				if i > 0 {
					fmt.Println()
				}
				if err := processFile(path, db, vdb, compress, dryRun); err != nil {
					red.Printf("  ✗ ")
					fmt.Printf("%s: %s\n", filepath.Base(path), err)
					errors++
				}
			}

			fmt.Println()
			if errors > 0 {
				return fmt.Errorf("%d file(s) failed", errors)
			}
			return nil
		},
	}

	rootCmd.Flags().BoolVarP(&compress, "compress", "c", false, "Apply NSZ compression via nsz (must be installed!)")
	rootCmd.Flags().StringVarP(&titledbPath, "titledb", "t", titledbFile, "Path to TitleDB JSON file")
	rootCmd.Flags().StringVarP(&versionsPath, "versions", "v", versionsFile, "Path to versions JSON file")
	rootCmd.Flags().BoolVarP(&dryRun, "dry-run", "n", false, "Show what would be done without making changes")
	rootCmd.Flags().BoolVarP(&update, "update", "u", false, "Fetch latest TitleDB and versions from GitHub")

	if err := rootCmd.Execute(); err != nil {
		red.Printf("  ✗ ")
		fmt.Println(err)
		os.Exit(1)
	}
}

func runUpdate() error {
	downloads := []struct {
		name string
		url  string
		file string
	}{
		{"TitleDB", titledbURL, titledbFile},
		{"Versions", versionsURL, versionsFile},
	}

	for _, dl := range downloads {
		dest := configPath(dl.file)
		if dest == "" {
			return fmt.Errorf("could not determine home directory")
		}

		cyan.Printf("  ● ")
		fmt.Printf("Fetching %s...\n", dl.name)

		if err := fetchFile(dl.url, dest); err != nil {
			red.Printf("  ✗ ")
			fmt.Printf("Failed to fetch %s: %s\n", dl.name, err)
			return err
		}

		green.Printf("  ✓ ")
		fmt.Printf("Saved to %s\n", dest)
	}

	fmt.Println()
	green.Print("  ✓ ")
	fmt.Println("Databases updated")
	fmt.Println()
	return nil
}

func processFile(path string, db *titledb.DB, vdb *titledb.VersionDB, compress, dryRun bool) error {
	bold.Printf("  ▸ ")
	fmt.Println(filepath.Base(path))

	meta, err := nsp.ParseMetadata(path)
	if err != nil {
		return fmt.Errorf("parse failed: %w", err)
	}

	dim.Printf("    Title ID  ")
	fmt.Println(meta.TitleID)
	dim.Printf("    Version   ")
	fmt.Printf("v%d\n", meta.Version)

	entry := db.Lookup(meta.TitleID)
	if entry == nil {
		return fmt.Errorf("title %s not found in database", meta.TitleID)
	}

	dim.Printf("    Name      ")
	fmt.Println(entry.Name)

	name := sanitizeFilename(entry.Name)
	ext := ".nsp"
	if compress {
		ext = ".nsz"
	}

	releaseDate := vdb.LookupDate(meta.TitleID, meta.Version)
	var newName string
	if releaseDate != "" {
		dim.Printf("    Released  ")
		fmt.Println(releaseDate)
		newName = fmt.Sprintf("%s [%s][v%d][%s]%s", name, meta.TitleID, meta.Version, releaseDate, ext)
	} else {
		newName = fmt.Sprintf("%s [%s][v%d]%s", name, meta.TitleID, meta.Version, ext)
	}
	dir := filepath.Dir(path)
	newPath := filepath.Join(dir, newName)

	if path == newPath {
		green.Printf("  ✓ ")
		fmt.Println("Already named correctly")
		return nil
	}

	if _, err := os.Stat(newPath); err == nil {
		return fmt.Errorf("destination already exists: %s", newName)
	}

	if dryRun {
		yellow.Printf("  → ")
		fmt.Printf("Would rename to %s\n", newName)
		return nil
	}

	if compress {
		if err := compressNSZ(path, dir); err != nil {
			return fmt.Errorf("compression failed: %w", err)
		}

		nszSource := strings.TrimSuffix(path, filepath.Ext(path)) + ".nsz"
		if _, err := os.Stat(nszSource); err != nil {
			nszSource = path + ".nsz"
			if _, err := os.Stat(nszSource); err != nil {
				return fmt.Errorf("nsz output not found after compression")
			}
		}

		if err := os.Rename(nszSource, newPath); err != nil {
			return fmt.Errorf("renaming compressed file: %w", err)
		}

		green.Printf("  ✓ ")
		fmt.Printf("Compressed and renamed to %s\n", newName)
	} else {
		if err := os.Rename(path, newPath); err != nil {
			return fmt.Errorf("rename failed: %w", err)
		}

		green.Printf("  ✓ ")
		fmt.Printf("Renamed to %s\n", newName)
	}

	return nil
}

func compressNSZ(path, outputDir string) error {
	cyan.Printf("  ● ")
	fmt.Println("Compressing with NSZ...")

	cmd := exec.Command("nsz", "-C", path, "-o", outputDir, "-V")
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	return cmd.Run()
}

func sanitizeFilename(name string) string {
	r := strings.NewReplacer(
		":", " -",
		"/", "-",
		"\\", "-",
		"*", "",
		"?", "",
		"\"", "",
		"<", "",
		">", "",
		"|", "",
	)
	return strings.TrimSpace(r.Replace(name))
}
