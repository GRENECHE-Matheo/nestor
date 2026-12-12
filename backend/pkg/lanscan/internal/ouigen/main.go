// Command ouigen builds the list of network card makers that lanscan embeds, from the public IEEE registry of MAC
// address blocks. Run it through go generate in the lanscan package:
//
//	go generate ./pkg/lanscan
package main

import (
	"compress/gzip"
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

const registry = "https://standards-oui.ieee.org/oui/oui.csv"

var (
	// bracketed parts of a company name, such as "(Trading)" or "(Shenzhen)", in Latin or full-width brackets.
	bracketed = regexp.MustCompile(`\s*[(（][^)）]*[)）]\s*`)
	// legalWords are the words that end company names without telling who they are.
	legalWords = regexp.MustCompile(`(?i)[\s,.&-]+(` + strings.Join([]string{
		"co", "corp", "corporate", "corporation", "company", "inc", "incorporated", "incorporation", "ltd", "limited",
		"llc", `l\.l\.c`, "gmbh", "ag", "sa", "sas", `s\.a`, `s\.a\.s`, "spa", `s\.p\.a`, "srl", `s\.r\.l`, "sarl", "bv",
		`b\.v`, "nv", `n\.v`, "oy", "ab", "as", "a/s", "kg", "plc", "pty", "pte", "kk", `k\.k`, "intl", "international",
		"technologies", "technology", "tech", "electronics", "electronic", "industries", "industrial", "industry", "ind",
		"manufacturing", "systems", "communications", "communication", "group", "holdings", "trading", "enterprise",
		"enterprises", "semiconductor", "computer", "networks", "global",
	}, "|") + `)[\s,.]*$`)
	// aliases are the names people know a maker by.
	aliases = map[string]string{
		"micro-star":                     "MSI",
		"asustek":                        "ASUS",
		"giga-byte":                      "Gigabyte",
		"hon hai precision":              "Foxconn",
		"hewlett packard":                "HP",
		"hewlett-packard":                "HP",
		"tp-link":                        "TP-Link",
		"signify":                        "Philips Hue",
		"sony interactive entertainment": "PlayStation",
		"allterco robotics":              "Shelly",
		"seiko epson":                    "Epson",
		"sagemcom broadband":             "Sagemcom",
		"raspberry pi foundation":        "Raspberry Pi",
		"brother":                        "Brother",
	}
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: ouigen OUTPUT")
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt) //nolint:forbidigo // Process entry point creates the signal-controlled context.
	defer cancel()
	ctx, cancel = context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, registry, http.NoBody)
	if err != nil {
		return err
	}
	// The registry turns away clients that do not say what they are.
	request.Header.Set("User-Agent", "curl/8.11.0 (ouigen)")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return fmt.Errorf("download the registry: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode != http.StatusOK {
		return fmt.Errorf("download the registry: %s", response.Status)
	}

	lines, err := readRegistry(response.Body)
	if err != nil {
		return err
	}
	return write(args[0], lines)
}

// readRegistry reads the registry's blocks of 24 bits as "PREFIX<tab>Maker" lines, sorted.
func readRegistry(registryCSV io.Reader) ([]string, error) {
	reader := csv.NewReader(registryCSV)
	reader.FieldsPerRecord = -1
	if _, err := reader.Read(); err != nil {
		return nil, fmt.Errorf("read the registry: %w", err)
	}
	var lines []string
	for {
		record, err := reader.Read()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("read the registry: %w", err)
		}
		if len(record) < 3 || record[0] != "MA-L" || len(record[1]) != 6 {
			continue
		}
		if name := shortName(record[2]); name != "" {
			lines = append(lines, strings.ToUpper(record[1])+"\t"+name)
		}
	}
	slices.Sort(lines)
	return lines, nil
}

// shortName is the name people know a maker by: "Micro-Star INTL CO., LTD." gives "MSI".
func shortName(company string) string {
	// A few names of the registry hold broken characters: they are dropped.
	name := strings.Join(strings.Fields(bracketed.ReplaceAllString(strings.ToValidUTF8(company, ""), " ")), " ")
	for {
		shorter := legalWords.ReplaceAllString(name, "")
		if shorter == name || shorter == "" {
			break
		}
		name = shorter
	}
	name = strings.Trim(name, " ,.&-")
	if strings.EqualFold(name, "private") {
		return ""
	}
	if alias, ok := aliases[strings.ToLower(name)]; ok {
		return alias
	}
	return titleCase(name)
}

// titleCase writes the words in capitals longer than four letters with only their first letter in capital:
// "SAGEMCOM" gives "Sagemcom", "QNAP" stays.
func titleCase(name string) string {
	words := strings.Fields(name)
	for i, word := range words {
		if len(word) > 4 && word == strings.ToUpper(word) && word != strings.ToLower(word) {
			parts := strings.Split(strings.ToLower(word), "-")
			for j, part := range parts {
				if first, size := utf8.DecodeRuneInString(part); size > 0 {
					parts[j] = string(unicode.ToUpper(first)) + part[size:]
				}
			}
			words[i] = strings.Join(parts, "-")
		}
	}
	return strings.Join(words, " ")
}

func write(path string, lines []string) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	compressed, err := gzip.NewWriterLevel(file, gzip.BestCompression)
	if err != nil {
		_ = file.Close()
		return err
	}
	if _, err = io.WriteString(compressed, strings.Join(lines, "\n")+"\n"); err != nil {
		_ = compressed.Close()
		_ = file.Close()
		return err
	}
	if err = compressed.Close(); err != nil {
		_ = file.Close()
		return err
	}
	return file.Close()
}
