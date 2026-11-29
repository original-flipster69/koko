package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/original-flipster69/koko/internal/cli"
	"github.com/original-flipster69/koko/internal/ui"
)

var version = "dev"

var BuildVersion = ""

func init() {
	if BuildVersion != "" {
		version = BuildVersion
	}
}

func main() {
	provider := flag.String("provider", "", "LLM provider: anthropic, mistral, ollama")
	model := flag.String("model", "", "Model name to use")
	llmUrl := flag.String("llm-url", "", "URL for LLM API (useful for local LLMs)")
	sandbox := flag.String("sandbox", "", "Sandbox root directory (defaults to cwd)")
	outputMode := flag.String("output", "", "CLI output mode: full, info (default), minimal, or quiet")
	showVersion := flag.Bool("version", false, "Print version and exit")
	verbose := flag.Bool("verbose", false, "Enable verbose (debug) logging")
	flag.BoolVar(verbose, "v", false, "Enable verbose (debug) logging")
	flag.Parse()

	if *showVersion {
		fmt.Println(version)
		return
	}

	logLevel := "info"
	if *verbose {
		logLevel = "debug"
	}

	if err := cli.Run(cli.Flags{
		Provider:   *provider,
		Model:      *model,
		LlmURL:     *llmUrl,
		Sandbox:    *sandbox,
		Version:    version,
		LogLevel:   logLevel,
		OutputMode: *outputMode,
	}); err != nil {
		fmt.Fprintln(os.Stderr, ui.DefaultScheme().Error(err.Error()))
		os.Exit(1)
	}
}
