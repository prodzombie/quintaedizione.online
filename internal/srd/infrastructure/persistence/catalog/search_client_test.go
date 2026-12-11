package catalog

import (
	"context"
	"net"
	"testing"

	searchv1 "github.com/prodzombie/quintaedizione.api/api/proto/search/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

type searchServer struct {
	searchv1.UnimplementedSearchServiceServer
	query string
	lang  string
	key   string
}

func (s *searchServer) Search(ctx context.Context, req *searchv1.SearchRequest) (*searchv1.SearchResponse, error) {
	s.query = req.GetQuery()
	if md, ok := metadata.FromIncomingContext(ctx); ok {
		s.lang = md.Get("accept-language")[0]
		s.key = md.Get("x-api-key")[0]
	}
	return &searchv1.SearchResponse{Items: []*searchv1.SearchResult{{ResourceType: "spell", Slug: "fuoco", Name: "Fuoco"}}}, nil
}

func TestSearchClientSendsItalianQueryAndMapsResults(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := &searchServer{}
	grpcServer := grpc.NewServer()
	searchv1.RegisterSearchServiceServer(grpcServer, server)
	go grpcServer.Serve(listener)
	defer grpcServer.Stop()

	client, err := NewSearchClient(context.Background(), listener.Addr().String(), SearchClientOptions{APIKey: "fixture-key"})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	results, err := client.Search(context.Background(), "fuo")
	if err != nil {
		t.Fatal(err)
	}
	if server.query != "fuo" || server.lang != "it" || server.key != "fixture-key" {
		t.Fatalf("server received query=%q language=%q key=%q", server.query, server.lang, server.key)
	}
	if len(results) != 1 || results[0].Slug != "fuoco" || results[0].ResourceType != "spell" {
		t.Fatalf("unexpected results: %#v", results)
	}
}
