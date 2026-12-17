package catalog

import (
	"context"
	"fmt"
	"net"
	"reflect"
	"testing"

	searchv1 "github.com/prodzombie/quintaedizione.api/api/proto/search/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

type searchServer struct {
	searchv1.UnimplementedSearchServiceServer
	query                 string
	lang                  string
	key                   string
	pageRequests          []string
	failSecondPage        bool
	emptyRevision         bool
	secondRevision        string
	repeatSecondPageToken bool
	pageLanguages         []string
	pageKeys              []string
}

func (s *searchServer) Search(ctx context.Context, req *searchv1.SearchRequest) (*searchv1.SearchResponse, error) {
	s.query = req.GetQuery()
	if md, ok := metadata.FromIncomingContext(ctx); ok {
		if values := md.Get("accept-language"); len(values) > 0 {
			s.lang = values[0]
		}
		if values := md.Get("x-api-key"); len(values) > 0 {
			s.key = values[0]
		}
	}
	return &searchv1.SearchResponse{Items: []*searchv1.SearchResult{{ResourceType: "spell", Slug: "fuoco", Name: "Fuoco"}}}, nil
}

func (s *searchServer) ListSearchDocuments(ctx context.Context, req *searchv1.ListSearchDocumentsRequest) (*searchv1.ListSearchDocumentsResponse, error) {
	if md, ok := metadata.FromIncomingContext(ctx); ok {
		if values := md.Get("accept-language"); len(values) > 0 {
			s.lang = values[0]
		}
		if values := md.Get("x-api-key"); len(values) > 0 {
			s.key = values[0]
		}
		s.pageLanguages = append(s.pageLanguages, md.Get("accept-language")...)
		s.pageKeys = append(s.pageKeys, md.Get("x-api-key")...)
	}
	s.pageRequests = append(s.pageRequests, req.GetPageToken())
	switch req.GetPageToken() {
	case "":
		revision := "rev-55-it"
		if s.emptyRevision {
			revision = ""
		}
		return &searchv1.ListSearchDocumentsResponse{Revision: revision, NextPageToken: "page-2", Items: []*searchv1.SearchDocument{{ResourceType: "spells", Slug: "fireball", Name: "Palla di fuoco", QuickFacts: []*searchv1.QuickFact{{Label: "Livello", Value: "3"}}, Sections: []*searchv1.SearchSection{{SectionId: "higher-level", Heading: "Ai livelli superiori", Text: "1d6"}}}}}, nil
	case "page-2":
		if s.failSecondPage {
			s.failSecondPage = false
			return nil, fmt.Errorf("interrupted page")
		}
		revision, next := "rev-55-it", ""
		if s.secondRevision != "" {
			revision = s.secondRevision
		}
		if s.repeatSecondPageToken && len(s.pageRequests) == 2 {
			next = "page-2"
		}
		return &searchv1.ListSearchDocumentsResponse{Revision: revision, NextPageToken: next, Items: []*searchv1.SearchDocument{{ResourceType: "monsters", Slug: "goblin", Name: "Goblin"}}}, nil
	default:
		return nil, fmt.Errorf("unexpected page token %q", req.GetPageToken())
	}
}

func TestS02InvalidCatalogPaginationDiscardsEveryPage(t *testing.T) {
	for _, test := range []struct {
		name   string
		server *searchServer
	}{
		{name: "missing revision", server: &searchServer{emptyRevision: true}},
		{name: "changed revision", server: &searchServer{secondRevision: "rev-new"}},
		{name: "repeated token", server: &searchServer{repeatSecondPageToken: true}},
	} {
		t.Run(test.name, func(t *testing.T) {
			listener, err := net.Listen("tcp", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			grpcServer := grpc.NewServer()
			searchv1.RegisterSearchServiceServer(grpcServer, test.server)
			go grpcServer.Serve(listener)
			defer grpcServer.Stop()
			client, err := NewSearchClient(context.Background(), listener.Addr().String(), SearchClientOptions{})
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			documents, revision, err := client.ListSearchDocuments(context.Background())
			if err == nil || documents != nil || revision != "" {
				t.Fatalf("invalid snapshot returned revision=%q docs=%#v error=%v", revision, documents, err)
			}
		})
	}
}

func TestS02FailedSnapshotReturnsNoPartialListAndRetriesFromFirstPage(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	server := &searchServer{failSecondPage: true}
	grpcServer := grpc.NewServer()
	searchv1.RegisterSearchServiceServer(grpcServer, server)
	go grpcServer.Serve(listener)
	defer grpcServer.Stop()

	client, err := NewSearchClient(context.Background(), listener.Addr().String(), SearchClientOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()

	partial, _, err := client.ListSearchDocuments(context.Background())
	if err == nil || partial != nil {
		t.Fatalf("interrupted read returned documents=%#v error=%v", partial, err)
	}
	complete, revision, err := client.ListSearchDocuments(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(complete) != 2 || revision != "rev-55-it" || !reflect.DeepEqual(server.pageRequests, []string{"", "page-2", "", "page-2"}) {
		t.Fatalf("retry revision=%q docs=%#v page requests=%v", revision, complete, server.pageRequests)
	}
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

func TestS01SearchClientReadsEverySearchDocumentPage(t *testing.T) {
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

	documents, revision, err := client.ListSearchDocuments(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if revision != "rev-55-it" || len(documents) != 2 || documents[0].Slug != "fireball" || documents[1].Slug != "goblin" {
		t.Fatalf("snapshot revision=%q documents=%#v", revision, documents)
	}
	if !reflect.DeepEqual(server.pageRequests, []string{"", "page-2"}) || !reflect.DeepEqual(server.pageLanguages, []string{"it", "it"}) || !reflect.DeepEqual(server.pageKeys, []string{"fixture-key", "fixture-key"}) {
		t.Fatalf("requests=%v page languages=%v page keys=%v", server.pageRequests, server.pageLanguages, server.pageKeys)
	}
	if len(documents[0].QuickFacts) != 1 || documents[0].QuickFacts[0] != (SearchQuickFact{Label: "Livello", Value: "3"}) || len(documents[0].Sections) != 1 || documents[0].Sections[0].ID != "higher-level" {
		t.Fatalf("document facts or sections were not mapped: %#v", documents[0])
	}
}
