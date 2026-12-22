package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/JediWattson/gossamer/internal/browser"
	"github.com/JediWattson/gossamer/internal/loader"
	"github.com/JediWattson/gossamer/internal/nativeengine"
	"github.com/JediWattson/gossamer/internal/render"
	"github.com/JediWattson/gossamer/internal/sitecompat"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "gossamer-sitecheck: %v\n", err)
		os.Exit(1)
	}
}

func run(arguments []string, output io.Writer) error {
	flags := flag.NewFlagSet("gossamer-sitecheck", flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	engineName := flags.String("engine", "strand", "JavaScript engine: strand")
	dist := flags.String("dist", "", "serve this production distribution directory")
	domLimit := flags.Int("dom-limit", 200, "maximum DOM dump lines; negative disables the dump")
	timeout := flags.Duration("timeout", 30*time.Second, "site boot timeout")
	settle := flags.Duration("settle", 0, "optional post-navigation task settle duration")
	console := flags.Bool("console", false, "write page console output to stderr")
	traceHTTP := flags.Bool("trace-http", false, "write HTTP requests and response statuses to stderr")
	screenshotPath := flags.String("screenshot", "", "optional PNG output path")
	viewportWidth := flags.Int("viewport-width", render.DefaultViewport.Width, "viewport width in CSS pixels")
	viewportHeight := flags.Int("viewport-height", render.DefaultViewport.Height, "viewport height in CSS pixels")
	expectedPaint := flags.String("expect-paint-sha256", "", "optional required raster SHA-256")
	if err := flags.Parse(arguments); err != nil {
		return err
	}

	var server *httptest.Server
	var rawURL string
	if strings.TrimSpace(*dist) != "" {
		root, err := filepath.Abs(*dist)
		if err != nil {
			return err
		}
		info, err := os.Stat(root)
		if err != nil {
			return fmt.Errorf("inspect dist: %w", err)
		}
		if !info.IsDir() {
			return fmt.Errorf("dist %q is not a directory", root)
		}
		server = httptest.NewServer(http.FileServer(http.Dir(root)))
		defer server.Close()
		rawURL = server.URL + "/"
		if flags.NArg() != 0 {
			return fmt.Errorf("a URL cannot be combined with --dist")
		}
	} else {
		if flags.NArg() != 1 {
			return fmt.Errorf("usage: gossamer-sitecheck [flags] <absolute-http-or-https-url>")
		}
		rawURL = flags.Arg(0)
	}

	var consoleSink func(nativeengine.ConsoleMessage)
	if *console {
		consoleSink = func(message nativeengine.ConsoleMessage) {
			_, _ = fmt.Fprintf(os.Stderr, "[console.%s] %s\n", message.Method, strings.Join(message.Arguments, " "))
		}
	}
	engine, err := selectEngineWithConsole(*engineName, consoleSink)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	var screenshot io.Writer
	var screenshotFile *os.File
	if strings.TrimSpace(*screenshotPath) != "" {
		screenshotFile, err = os.Create(*screenshotPath)
		if err != nil {
			return err
		}
		defer screenshotFile.Close()
		screenshot = screenshotFile
	}
	documentLoader := loader.New(nil)
	if *traceHTTP {
		documentLoader = loader.New(&http.Client{
			Timeout:   30 * time.Second,
			Transport: httpTraceTransport{base: http.DefaultTransport, out: os.Stderr},
		})
	}
	report, runErr := sitecompat.Run(ctx, engine, rawURL, documentLoader, sitecompat.Options{
		EngineName: strings.ToLower(strings.TrimSpace(*engineName)), DOMLimit: *domLimit, Screenshot: screenshot,
		Viewport: render.Viewport{Width: *viewportWidth, Height: *viewportHeight}, ExpectedPaintSHA256: *expectedPaint,
		Settle: *settle,
	})
	encoder := json.NewEncoder(output)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(report); err != nil {
		return errors.Join(runErr, err)
	}
	if runErr != nil {
		return runErr
	}
	if !report.Passed {
		return fmt.Errorf("compatibility gate failed")
	}
	return nil
}

func selectEngine(name string) (browser.Engine, error) {
	return selectEngineWithConsole(name, nil)
}

func selectEngineWithConsole(name string, consoleSink func(nativeengine.ConsoleMessage)) (browser.Engine, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "strand":
		return nativeengine.New(nativeengine.Config{ConsoleSink: consoleSink}), nil
	default:
		return nil, fmt.Errorf("unknown engine %q (want strand)", name)
	}
}

type httpTraceTransport struct {
	base http.RoundTripper
	out  io.Writer
}

func (transport httpTraceTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	started := time.Now()
	response, err := transport.base.RoundTrip(request)
	if err != nil {
		_, _ = fmt.Fprintf(transport.out, "[http] %s %s -> error (%s): %v\n", request.Method, request.URL, time.Since(started).Round(time.Millisecond), err)
		return nil, err
	}
	_, _ = fmt.Fprintf(transport.out, "[http] %s %s -> %d (%s)\n", request.Method, request.URL, response.StatusCode, time.Since(started).Round(time.Millisecond))
	return response, nil
}
