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
	prov := flag.String("provider", "", "LLM provider: anthropic, mistral, ollama")
	model := flag.String("model", "", "Model name to use")
	url := flag.String("llm-url", "", "URL for LLM API (useful for local LLMs)")
	sb := flag.String("sandbox", "", "Sandbox root directory (defaults to cwd)")
	ver := flag.Bool("version", false, "Print version and exit")
	v := flag.Bool("verbose", false, "Enable verbose (debug) logging")
	flag.BoolVar(v, "v", false, "Enable verbose (debug) logging")
	flag.Parse()

	if *ver {
		fmt.Println(version)
		return
	}

	level := "info"
	if *v {
		level = "debug"
	}

	if err := cli.Run(cli.Flags{
		Provider: *prov,
		Model:    *model,
		LlmURL:   *url,
		Sandbox:  *sb,
		Version:  version,
		LogLevel: level,
	}); err != nil {
		fmt.Fprintln(os.Stderr, ui.DefaultScheme().Error(err.Error()))
		os.Exit(1)
	}
}
