# ing2ofx

Converts ING (www.ing.nl) CSV exports to OFX files that programs like GnuCash
can import.

A command-line Go port of [chmistry/ing2ofx](https://github.com/chmistry/ing2ofx) (Python, by Arie van
Dobben)

## Build

```bash
make
```

`make test` runs the tests and `make check` adds the formatting check and
`go vet`. Without make: `go build -o ing2ofx .`

GitHub Actions (`.github/workflows/ci.yml`) tests and builds the program on
Linux, macOS and Windows and keeps each binary as a build artifact.

## Usage

```
usage: ing2ofx [-h] [-o OUTFILE] [-d DIR] [-c] [-b] csvfile

positional arguments:
  csvfile                A csvfile to process

options:
  -h, --help             show this help message and exit
  -o, --outfile OUTFILE  Output filename
  -d, --directory DIR    Directory to store output, default is ./ofx
  -c, --convert          Ignored: the decimal comma is always converted to a dot
  -b, --convert-date     Convert dates with dd-mm-yyyy notation to yyyymmdd
```

The OFX file is written to `DIR` and overwrites an existing file. On success
the program prints:

```
TRANSACTIONS: 349
IN:           test2.csv
OUT:          ofx/test2.ofx
```

Exit codes: 0 success, 1 conversion failed, 2 usage error.

## Differences from the Python original

- Amounts are always written with a decimal point and without thousands
  separators (`1.234,56` becomes `1234.56`). The original only did this with
  `-c`, and without it GnuCash imported `100,00` as 10000. `-c` is still
  accepted and does nothing.
- Exports with English column headers ("Date", "Name / Description", ...,
  with "Debit" / "Credit") are read as well as the Dutch ones.
- Comma separated and semicolon separated exports are both read (detected from
  the header line); a UTF-8 byte order mark is skipped.
- `&`, `<` and `>` are escaped properly (`&amp;`; the original wrote `&amp`).
- Accounts are written in order of first appearance (the original's order
  varied from run to run).
- The output name replaces only a `.csv` extension, not every "csv" in the name.
- A missing column or a date that is not yyyymmdd gives an error message with
  the line number instead of a traceback.

Transaction IDs (FITID) are built exactly as the original does, so files from
both versions deduplicate against each other on import.

## Test

```bash
go test ./...
```

`testdata/sample.ofx` was produced by the original script from
`testdata/sample.csv` (made-up data); the Go output must match it byte for byte.

## Licence

MIT. See `LICENSE`.

## Releases

Pushing a version tag publishes a GitHub Release
(`.github/workflows/release.yml`):

```bash
git tag v1.0.0
git push origin v1.0.0
```

The release holds one archive per platform (Linux and macOS on amd64 and
arm64, Windows on amd64), each with the program, this README and the licence,
plus a `SHA256SUMS` file. `bash .github/package.sh v1.0.0 dist` builds the
same archives locally.
