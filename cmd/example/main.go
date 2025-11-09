package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"time"

	llm "github.com/carnellj/prompt-orchestrator/pkg/client"
	"github.com/carnellj/prompt-orchestrator/pkg/config"
)

type kvCollect map[string]string

func (k kvCollect) String() string {
	pairs := make([]string, 0, len(k))
	for key, value := range k {
		pairs = append(pairs, fmt.Sprintf("%s=%s", key, value))
	}
	return strings.Join(pairs, ",")
}

func (k kvCollect) Set(value string) error {
	parts := strings.SplitN(value, "=", 2)
	if len(parts) != 2 {
		return fmt.Errorf("expected key=value got %q", value)
	}
	k[parts[0]] = parts[1]
	return nil
}

func main() {
	var (
		configPath = flag.String("config", "", "Path to configuration file")
		requestID  = flag.String("request", "", "Request identifier to execute")
		stream     = flag.Bool("stream", false, "Use streaming API if supported")
		timeout    = flag.Duration("timeout", 60*time.Second, "Request timeout")
		prompt     = flag.String("prompt", "", "Prompt override template")
	)

	params := make(kvCollect)
	options := make(kvCollect)

	flag.Var(params, "param", "Request parameter override (repeatable key=value)")
	flag.Var(options, "option", "Provider option override (repeatable key=value)")

	flag.Parse()

	if *configPath == "" || *requestID == "" {
		flag.Usage()
		os.Exit(2)
	}

	cfg, err := config.Load(context.Background(), *configPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	client, err := llm.NewClient(cfg)
	if err != nil {
		log.Fatalf("construct client: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), *timeout)
	defer cancel()

	input := llm.ExecuteInput{
		Parameters:     params,
		Options:        make(map[string]any, len(options)),
		PromptOverride: *prompt,
	}
	for k, v := range options {
		input.Options[k] = v
	}

	if *stream {
		runStream(ctx, client, *requestID, input)
		return
	}
	runExecute(ctx, client, *requestID, input)
}

func runExecute(ctx context.Context, client *llm.Client, requestID string, input llm.ExecuteInput) {
	resp, err := client.Execute(ctx, requestID, input)
	if err != nil {
		log.Fatalf("execute: %v", err)
	}
	fmt.Println(resp.Content)
}

func runStream(ctx context.Context, client *llm.Client, requestID string, input llm.ExecuteInput) {
	stream, err := client.Stream(ctx, requestID, input)
	if err != nil {
		log.Fatalf("stream: %v", err)
	}
	defer stream.Close()

	for {
		chunk, err := stream.Recv()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			log.Fatalf("recv: %v", err)
		}
		if chunk.Done {
			break
		}
		fmt.Print(chunk.Content)
	}
	fmt.Println()
}
