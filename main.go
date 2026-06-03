// tomba-tech: detect the technology stack of any domain using the
// Tomba Technology Finder API.
//
// This CLI is also a working reference for calling the Tomba REST API
// directly from Go — no SDK, just net/http. The equivalent curl call:
//
//   curl -G 'https://api.tomba.io/v1/technology' \
//        --data-urlencode 'domain=stripe.com' \
//        -H "X-Tomba-Key: $TOMBA_KEY" \
//        -H "X-Tomba-Secret: $TOMBA_SECRET"
package main

import (
	"bufio"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/olekukonko/tablewriter"
)

const (
	version     = "0.1.0"
	apiBase     = "https://api.tomba.io/v1"
	httpTimeout = 30 * time.Second
)

type outputFormat int

const (
	outputTable outputFormat = iota
	outputJSON
	outputCSV
)

type row struct {
	Domain   string `json:"domain"`
	Tech     string `json:"technology"`
	Slug     string `json:"slug"`
	Category string `json:"category"`
	Website  string `json:"website"`
}

type technologyResp struct {
	Domain string `json:"domain"`
	Data   []struct {
		Slug       string `json:"slug"`
		Name       string `json:"name"`
		Website    string `json:"website"`
		Categories []struct {
			Name string `json:"name"`
			Slug string `json:"slug"`
		} `json:"categories"`
	} `json:"data"`
	Errors *struct {
		Type    string `json:"type"`
		Message string `json:"message"`
		Code    int    `json:"code"`
	} `json:"errors,omitempty"`
}

type client struct {
	key    string
	secret string
	http   *http.Client
}

func newClient(key, secret string) *client {
	return &client{
		key:    key,
		secret: secret,
		http:   &http.Client{Timeout: httpTimeout},
	}
}

func (c *client) technology(ctx context.Context, domain string) (*technologyResp, error) {
	q := url.Values{"domain": {domain}}
	endpoint := apiBase + "/technology?" + q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("X-Tomba-Key", c.key)
	req.Header.Set("X-Tomba-Secret", c.secret)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "tomba-tech/"+version)

	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	var out technologyResp
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("parse response: %w (body: %s)", err, truncate(string(body), 200))
	}
	if out.Errors != nil {
		return nil, fmt.Errorf("api: %s (%d)", out.Errors.Message, out.Errors.Code)
	}
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("http %d: %s", resp.StatusCode, truncate(string(body), 200))
	}
	return &out, nil
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

func main() {
	var (
		asJSON      = flag.Bool("json", false, "output as JSON")
		asCSV       = flag.Bool("csv", false, "output as CSV")
		showVersion = flag.Bool("version", false, "print version and exit")
	)
	flag.Usage = usage
	flag.Parse()

	if *showVersion {
		fmt.Println(version)
		return
	}

	format := outputTable
	if *asJSON {
		format = outputJSON
	} else if *asCSV {
		format = outputCSV
	}

	domains, err := readDomains(flag.Args())
	if err != nil {
		fatal(err)
	}
	if len(domains) == 0 {
		usage()
		os.Exit(2)
	}

	key, secret, err := credentials()
	if err != nil {
		fatal(err)
	}

	cli := newClient(key, secret)
	rows, errs := collect(cli, domains)
	if err := render(rows, format); err != nil {
		fatal(err)
	}

	if len(errs) > 0 {
		for _, e := range errs {
			fmt.Fprintf(os.Stderr, "warn: %s\n", e)
		}
		os.Exit(1)
	}
}

func credentials() (string, string, error) {
	key := strings.TrimSpace(os.Getenv("TOMBA_KEY"))
	secret := strings.TrimSpace(os.Getenv("TOMBA_SECRET"))
	if key == "" || secret == "" {
		return "", "", errors.New("set TOMBA_KEY and TOMBA_SECRET environment variables (get one at https://app.tomba.io/auth/register)")
	}
	return key, secret, nil
}

func readDomains(args []string) ([]string, error) {
	out := make([]string, 0, len(args))
	for _, a := range args {
		if d := strings.TrimSpace(a); d != "" {
			out = append(out, d)
		}
	}
	if len(out) > 0 {
		return out, nil
	}
	stat, err := os.Stdin.Stat()
	if err != nil {
		return nil, fmt.Errorf("inspect stdin: %w", err)
	}
	if (stat.Mode() & os.ModeCharDevice) != 0 {
		return out, nil
	}
	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		if d := strings.TrimSpace(scanner.Text()); d != "" {
			out = append(out, d)
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("read stdin: %w", err)
	}
	return out, nil
}

func collect(cli *client, domains []string) ([]row, []error) {
	var rows []row
	var errs []error
	ctx := context.Background()
	for _, d := range domains {
		resp, err := cli.technology(ctx, d)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", d, err))
			continue
		}
		for _, t := range resp.Data {
			cat := ""
			if len(t.Categories) > 0 {
				cat = t.Categories[0].Name
			}
			rows = append(rows, row{
				Domain:   d,
				Tech:     t.Name,
				Slug:     t.Slug,
				Category: cat,
				Website:  t.Website,
			})
		}
	}
	return rows, errs
}

func render(rows []row, format outputFormat) error {
	switch format {
	case outputJSON:
		enc := json.NewEncoder(os.Stdout)
		enc.SetIndent("", "  ")
		return enc.Encode(rows)

	case outputCSV:
		w := csv.NewWriter(os.Stdout)
		if err := w.Write([]string{"domain", "technology", "slug", "category", "website"}); err != nil {
			return err
		}
		for _, r := range rows {
			if err := w.Write([]string{r.Domain, r.Tech, r.Slug, r.Category, r.Website}); err != nil {
				return err
			}
		}
		w.Flush()
		return w.Error()

	default:
		t := tablewriter.NewWriter(os.Stdout)
		t.SetHeader([]string{"Domain", "Technology", "Category", "Website"})
		t.SetAutoWrapText(false)
		t.SetBorder(false)
		for _, r := range rows {
			t.Append([]string{r.Domain, r.Tech, r.Category, r.Website})
		}
		t.Render()
		return nil
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, `tomba-tech %s — detect the technology stack of any domain

USAGE
  tomba-tech [flags] <domain> [domain...]
  echo <domain> | tomba-tech [flags]

FLAGS
  --json       output as JSON
  --csv        output as CSV
  --version    print version

EXAMPLES
  tomba-tech stripe.com
  tomba-tech --json stripe.com github.com
  cat domains.txt | tomba-tech --csv > techs.csv

ENVIRONMENT
  TOMBA_KEY     your Tomba API key   (https://app.tomba.io/auth/register)
  TOMBA_SECRET  your Tomba API secret

EQUIVALENT CURL
  curl -G 'https://api.tomba.io/v1/technology' \
       --data-urlencode 'domain=stripe.com' \
       -H "X-Tomba-Key: $TOMBA_KEY" \
       -H "X-Tomba-Secret: $TOMBA_SECRET"
`, version)
}

func fatal(err error) {
	fmt.Fprintf(os.Stderr, "error: %s\n", err)
	os.Exit(1)
}
