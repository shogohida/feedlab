package main

import (
	"log"
	"net/http"
	"os"

	"feedlab/internal/api"
	"feedlab/internal/socialgraph"
	"feedlab/web"
)

func main() {
	graph := socialgraph.NewSynthetic(socialgraph.DefaultConfig())
	a := api.New(graph, 800)

	mux := http.NewServeMux()
	mux.Handle("/api/", a.Routes())
	mux.Handle("/", http.FileServer(http.FS(web.Assets)))

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}
	log.Printf("feedlab listening on :%s", port)
	if err := http.ListenAndServe(":"+port, mux); err != nil {
		log.Fatal(err)
	}
}
