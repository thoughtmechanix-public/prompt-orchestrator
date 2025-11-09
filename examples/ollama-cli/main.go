package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	llm "github.com/carnellj/prompt-orchestrator/pkg/client"
	"github.com/carnellj/prompt-orchestrator/pkg/config"

	_ "github.com/carnellj/prompt-orchestrator/pkg/providers/ollama"
)

func main() {
	var (
		configPath = flag.String("config", defaultConfigPath(), "Path to the Ollama configuration JSON")
		requestID  = flag.String("request", "ollama-chat", "Request identifier to execute")
		stream     = flag.Bool("stream", false, "Stream responses if the provider supports it")
		timeout    = flag.Duration("timeout", 2*time.Minute, "Overall request timeout")
		system     = flag.String("system", "", "Override the system prompt")
		prompt     = flag.String("prompt", "", "User prompt (falls back to stdin if empty)")
	)
	flag.Parse()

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

	message := *prompt
	if message == "" {
		message, err = readStdin()
		if err != nil {
			log.Fatalf("read prompt: %v", err)
		}
		if message == "" {
			log.Fatal("prompt is empty: provide -prompt or pipe text on stdin")
		}
	}

	params := map[string]string{"query": message}
	if *system != "" {
		params["system"] = *system
	}

	input := llm.ExecuteInput{
		Parameters: params,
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
	fmt.Println(strings.TrimSpace(resp.Content))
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

func readStdin() (string, error) {
	info, err := os.Stdin.Stat()
	if err != nil {
		return "", err
	}
	if (info.Mode() & os.ModeCharDevice) != 0 {
		return "", nil
	}
	reader := bufio.NewReader(os.Stdin)
	data, err := io.ReadAll(reader)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(data)), nil
}

func defaultConfigPath() string {
	exe, err := os.Executable()
	if err != nil {
		return "config.json"
	}
	return filepath.Join(filepath.Dir(exe), "config.json")
}
