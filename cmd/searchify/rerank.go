package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"os"

	kjarni "github.com/kjarni-ai/kjarni-go"
	"github.com/spektr/searchify/internal/config"
	"github.com/spektr/searchify/internal/rank"
)

type rerankWorkerRequest struct {
	Query     string   `json:"query"`
	Documents []string `json:"documents"`
	TopN      int      `json:"top_n,omitempty"`
}

type rerankWorkerResponse struct {
	Results []rerankWorkerHit `json:"results"`
}

type rerankWorkerHit struct {
	Index int     `json:"index"`
	Score float64 `json:"score"`
}

func runRerank(args []string) {
	fs := flag.NewFlagSet("rerank", flag.ExitOnError)
	fs.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: searchify rerank")
		fmt.Fprintln(os.Stderr, "  Reads JSON on stdin: {\"query\",\"documents\",[\"top_n\"]}")
		fmt.Fprintln(os.Stderr, "  Writes JSON on stdout: {\"results\":[{\"index\",\"score\"},…]}")
		fmt.Fprintln(os.Stderr, "  Used by SEARCHIFY_RERANK_LOCAL_BACKEND=process (loads kjarni in this child only).")
		fmt.Fprintln(os.Stderr, "  Honors SEARCHIFY_EMBED_DEVICE=cpu|gpu (default cpu). Does not require SEARCHIFY_ROOTS.")
	}
	if err := fs.Parse(args); err != nil {
		os.Exit(1)
	}
	if fs.NArg() != 0 {
		fs.Usage()
		os.Exit(1)
	}

	device, err := config.ParseEmbedDevice(os.Getenv(config.EnvEmbedDevice))
	if err != nil {
		fmt.Fprintf(os.Stderr, "rerank: %v\n", err)
		os.Exit(1)
	}

	var req rerankWorkerRequest
	if err := json.NewDecoder(os.Stdin).Decode(&req); err != nil {
		fmt.Fprintf(os.Stderr, "rerank: decode stdin: %v\n", err)
		os.Exit(1)
	}
	if len(req.Documents) == 0 {
		_ = json.NewEncoder(os.Stdout).Encode(rerankWorkerResponse{Results: []rerankWorkerHit{}})
		return
	}
	topN := req.TopN
	if topN <= 0 || topN > len(req.Documents) {
		topN = len(req.Documents)
	}

	fmt.Fprintf(os.Stderr, "rerank: loading cross-encoder (%d document(s), top_n=%d)\n", len(req.Documents), topN)

	r, err := kjarni.NewReranker(kjarni.WithQuiet(true), kjarni.WithDevice(device))
	if err != nil {
		fmt.Fprintf(os.Stderr, "rerank: load model: %v\n", rank.WrapKjarniLoadError(device, err))
		os.Exit(1)
	}
	defer r.Close()

	var ranked []kjarni.RerankResult
	if topN < len(req.Documents) {
		ranked, err = r.RerankTopK(req.Query, req.Documents, topN)
	} else {
		ranked, err = r.Rerank(req.Query, req.Documents)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "rerank: %v\n", err)
		os.Exit(1)
	}

	out := rerankWorkerResponse{Results: make([]rerankWorkerHit, 0, len(ranked))}
	for _, item := range ranked {
		if item.Index < 0 || item.Index >= len(req.Documents) {
			continue
		}
		out.Results = append(out.Results, rerankWorkerHit{
			Index: item.Index,
			Score: float64(item.Score),
		})
	}
	if err := json.NewEncoder(os.Stdout).Encode(out); err != nil {
		fmt.Fprintf(os.Stderr, "rerank: encode stdout: %v\n", err)
		os.Exit(1)
	}
}
