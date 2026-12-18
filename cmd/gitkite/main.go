package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"gitkite/internal/history"
	"gitkite/internal/workbench"
)

var version = "dev"

func main() {
	showVersion := flag.Bool("version", false, "print build version")
	summary := flag.Bool("summary", false, "read the repository without opening a window")
	flag.Parse()
	if *showVersion {
		fmt.Println("GitKite", version)
		return
	}
	repo := flag.Arg(0)
	if *summary {
		if repo == "" {
			repo = "."
		}
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		commits, err := history.Read(ctx, repo)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		fmt.Printf("%d commits\n", len(commits))
		return
	}
	if err := workbench.Run(repo, version); err != nil {
		log.Fatal(err)
	}
}
