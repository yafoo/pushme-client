package plugin

import (
	"context"
	"strings"
	"testing"
	"time"

	db "PushMe/internal/models"
)

func TestPipelineTransformsMessageInOrder(t *testing.T) {
	p, err := New([]Definition{
		{ID: 1, Title: "prefix", Content: `function (msg, next) { msg.title = "[" + msg.title + "]"; next(); }`},
		{ID: 2, Title: "upper", Content: `function (msg, next) { msg.title = msg.title.toUpperCase(); msg.content += "!"; next(); }`},
	}, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	msg := &db.Msg{Title: "hello", Content: "body", Type: "text"}
	if err := p.Process(context.Background(), msg); err != nil {
		t.Fatal(err)
	}
	if msg.Title != "[HELLO]" || msg.Content != "body!" {
		t.Fatalf("unexpected result: %#v", msg)
	}
}

func TestPipelineFailureLeavesMessageUntouched(t *testing.T) {
	p, err := New([]Definition{
		{ID: 1, Content: `function (msg, next) { msg.title = "changed"; throw new Error("boom"); }`},
	}, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	msg := &db.Msg{Title: "original", Type: "text"}
	if err := p.Process(context.Background(), msg); err == nil {
		t.Fatal("expected an error")
	}
	if msg.Title != "original" {
		t.Fatalf("partial mutation leaked: %q", msg.Title)
	}
}

func TestPipelineTimeoutAndRecovery(t *testing.T) {
	p, err := New([]Definition{
		{ID: 1, Content: `function (msg, next) { while (true) {} }`},
	}, 20*time.Millisecond)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	msg := &db.Msg{Title: "original"}
	if err := p.Process(context.Background(), msg); err == nil {
		t.Fatal("expected timeout")
	}
	if msg.Title != "original" {
		t.Fatalf("mutated after timeout: %q", msg.Title)
	}
	// The runtime was rebuilt after the interrupted call, so another call must
	// return instead of wedging the ingestion pipeline.
	if err := p.Process(context.Background(), msg); err == nil {
		t.Fatal("expected timeout on the rebuilt runtime too")
	}
}

func TestInvalidReloadKeepsPreviousRuntime(t *testing.T) {
	p, err := New([]Definition{{ID: 1, Content: `function (msg, next) { msg.title = "ok"; next(); }`}}, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if err := p.Reload([]Definition{{ID: 1, Content: `function (msg, next) {`}}); err == nil {
		t.Fatal("expected compile error")
	}
	msg := &db.Msg{Title: "old"}
	if err := p.Process(context.Background(), msg); err != nil {
		t.Fatal(err)
	}
	if msg.Title != "ok" {
		t.Fatalf("previous runtime was not retained: %q", msg.Title)
	}
}

func TestPipelineDoesNotExposeBrowserGlobals(t *testing.T) {
	p, err := New([]Definition{{ID: 1, Content: `function (msg, next) { if (typeof fetch !== "undefined" || typeof require !== "undefined") throw new Error("host API exposed"); next(); }`}}, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if err := p.Process(context.Background(), &db.Msg{}); err != nil {
		if !strings.Contains(err.Error(), "host API exposed") {
			t.Fatal(err)
		}
		t.Fatal(err)
	}
}
