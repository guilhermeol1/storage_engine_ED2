package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	"storage-engine/internal/engine"
	"storage-engine/internal/protocol"
)

// Uso esperado (ver seção 6 do enunciado):
//
//	engine init   --data-dir /data
//	engine run    --data-dir /data --input /input/workload.jsonl --output /output/results.jsonl
//	engine verify --data-dir /data
//	engine describe
func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "uso: engine <init|run|verify|describe> [flags]")
		os.Exit(1)
	}

	cmd := os.Args[1]
	args := os.Args[2:]

	var err error
	switch cmd {
	case "init":
		err = runInit(args)
	case "run":
		err = runRun(args)
	case "verify":
		err = runVerify(args)
	case "describe":
		err = runDescribe(args)
	default:
		err = fmt.Errorf("comando desconhecido: %s", cmd)
	}

	if err != nil {
		fmt.Fprintln(os.Stderr, "erro:", err)
		os.Exit(1)
	}
}

func runInit(args []string) error {
	fs := flag.NewFlagSet("init", flag.ExitOnError)
	dataDir := fs.String("data-dir", "", "diretório de dados")
	fs.Parse(args)

	e, err := engine.Open(*dataDir)
	if err != nil {
		return err
	}
	defer e.Close()

	fmt.Println("engine inicializado em", *dataDir)
	return nil
}

func runRun(args []string) error {
	fs := flag.NewFlagSet("run", flag.ExitOnError)
	dataDir := fs.String("data-dir", "", "diretório de dados")
	inputPath := fs.String("input", "", "arquivo de workload (jsonl)")
	outputPath := fs.String("output", "", "arquivo de resultados (jsonl)")
	fs.Parse(args)

	e, err := engine.Open(*dataDir)
	if err != nil {
		return err
	}
	defer e.Close()

	in, err := os.Open(*inputPath)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.Create(*outputPath)
	if err != nil {
		return err
	}
	defer out.Close()

	return protocol.Run(e, in, out)
}

func runVerify(args []string) error {
	fs := flag.NewFlagSet("verify", flag.ExitOnError)
	dataDir := fs.String("data-dir", "", "diretório de dados")
	fs.Parse(args)

	e, err := engine.Open(*dataDir)
	if err != nil {
		return err
	}
	defer e.Close()

	if err := e.Verify(); err != nil {
		return err
	}
	fmt.Println("ok")
	return nil
}

func runDescribe(args []string) error {
	info := map[string]any{
		"name":        "storage-engine",
		"entrega":     1,
		"arquitetura": "append-only log + indice em memoria (map)",
		"linguagem":   "go",
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	return enc.Encode(info)
}
