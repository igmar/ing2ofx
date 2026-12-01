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
)

const usage = `usage: ing2ofx [-h] [-o OUTFILE] [-d DIR] [-c] [-b] csvfile

This program converts ING (www.ing.nl) CSV files to OFX format. The default
output filename is the input filename with the extension .ofx.

positional arguments:
  csvfile                A csvfile to process

options:
  -h, --help             show this help message and exit
  -o, --outfile OUTFILE  Output filename
  -d, --directory DIR    Directory to store output, default is ./ofx
  -c, --convert          Ignored: the decimal comma is always converted to a dot
  -b, --convert-date     Convert dates with dd-mm-yyyy notation to yyyymmdd
`

type config struct {
	csvFile string
	outFile string
	dir     string
	opts    Options
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	cfg, err := parseArgs(args)
	if errors.Is(err, flag.ErrHelp) {
		fmt.Fprint(stdout, usage)
		return 0
	}
	if err != nil {
		fmt.Fprintf(stderr, "ing2ofx: %v\n\n%s", err, usage)
		return 2
	}

	count, outPath, err := convertFile(cfg, time.Now())
	if err != nil {
		fmt.Fprintf(stderr, "ing2ofx: %v\n", err)
		return 1
	}
	fmt.Fprintf(stdout, "TRANSACTIONS: %d\n", count)
	fmt.Fprintf(stdout, "IN:           %s\n", cfg.csvFile)
	fmt.Fprintf(stdout, "OUT:          %s\n", outPath)
	return 0
}

// parseArgs accepts the options before, after or between the csvfile.
func parseArgs(args []string) (config, error) {
	cfg := config{}
	fs := flag.NewFlagSet("ing2ofx", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}
	for _, name := range []string{"o", "outfile"} {
		fs.StringVar(&cfg.outFile, name, "", "")
	}
	for _, name := range []string{"d", "directory"} {
		fs.StringVar(&cfg.dir, name, "ofx", "")
	}
	// Accepted for compatibility with the original; the decimal comma is
	// always converted.
	var ignored bool
	for _, name := range []string{"c", "convert"} {
		fs.BoolVar(&ignored, name, false, "")
	}
	for _, name := range []string{"b", "convert-date", "convert_date"} {
		fs.BoolVar(&cfg.opts.ConvertDate, name, false, "")
	}

	var positional []string
	for len(args) > 0 {
		if err := fs.Parse(args); err != nil {
			return cfg, err
		}
		args = fs.Args()
		if len(args) > 0 {
			positional = append(positional, args[0])
			args = args[1:]
		}
	}
	switch len(positional) {
	case 0:
		return cfg, errors.New("no csvfile given")
	case 1:
		cfg.csvFile = positional[0]
		return cfg, nil
	default:
		return cfg, fmt.Errorf("unexpected argument %q", positional[1])
	}
}

// convertFile converts cfg.csvFile and returns the number of transactions and
// the path of the OFX file written. An existing file is overwritten.
func convertFile(cfg config, now time.Time) (int, string, error) {
	in, err := os.Open(cfg.csvFile)
	if err != nil {
		return 0, "", err
	}
	defer in.Close()

	transactions, err := ReadCSV(in, cfg.opts)
	if err != nil {
		return 0, "", fmt.Errorf("%s: %w", cfg.csvFile, err)
	}

	if err := os.MkdirAll(cfg.dir, 0o755); err != nil {
		return 0, "", err
	}
	outPath := filepath.Join(cfg.dir, outputName(cfg))
	out, err := os.Create(outPath)
	if err != nil {
		return 0, "", err
	}
	if err := WriteOFX(out, transactions, now); err != nil {
		out.Close()
		return 0, "", err
	}
	if err := out.Close(); err != nil {
		return 0, "", err
	}
	return len(transactions), outPath, nil
}

// outputName gives the OFX file name: the -o name, or else the base name of
// the csvfile, with a .csv extension replaced by .ofx (.CSV by .OFX).
func outputName(cfg config) string {
	name := cfg.outFile
	explicit := name != ""
	if !explicit {
		name = filepath.Base(cfg.csvFile)
	}
	ext := filepath.Ext(name)
	switch {
	case ext == ".CSV":
		return strings.TrimSuffix(name, ext) + ".OFX"
	case strings.EqualFold(ext, ".csv"):
		return strings.TrimSuffix(name, ext) + ".ofx"
	case explicit:
		return name
	default:
		return name + ".ofx"
	}
}
