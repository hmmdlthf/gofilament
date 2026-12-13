package support_test

import (
	"context"
	"testing"

	"github.com/golaravel/gofilament/pkg/support"
	"github.com/golaravel/golaravel/pkg/ai"
)

// freshDefaultService swaps in a new default service for the test and puts
// the previous one back afterwards. The default service is process-wide.
func freshDefaultService(t *testing.T) (*support.Service, *support.MemorySupportStore) {
	t.Helper()
	prev := support.GetDefaultService()
	store := support.NewMemorySupportStore()
	svc := support.NewService(store)
	support.SetDefaultService(svc)
	t.Cleanup(func() { support.SetDefaultService(prev) })
	return svc, store
}

func TestSupportResource_WithProviderReachesTheDefaultService(t *testing.T) {
	ctx := context.Background()
	_, store := freshDefaultService(t)
	fake := ai.NewFake(&ai.Response{Text: "Open Settings, then Team."})

	support.NewSupportResource(support.WithProvider(fake))

	// The panel's chat routes send messages through the default service.
	_, reply, err := support.GetDefaultService().SendUserMessage(ctx, "TKT-OPT-1", "u1", "Ann", "How do I invite people?", "en")
	if err != nil {
		t.Fatalf("send message: %v", err)
	}
	if reply == nil || reply.SenderType != "ai" || reply.Content != "Open Settings, then Team." {
		t.Fatalf("expected the provider's answer, got %+v", reply)
	}
	if tk, _ := store.GetTicket(ctx, "TKT-OPT-1"); tk == nil || tk.Mode != support.ModeAI {
		t.Errorf("expected the ticket to stay with the AI, got %+v", tk)
	}
	if n := len(fake.Requests()); n != 1 {
		t.Errorf("expected 1 provider call, got %d", n)
	}
}

func TestSupportResource_WithSpeechProcessorReachesTheDefaultService(t *testing.T) {
	ctx := context.Background()
	freshDefaultService(t)
	speech := &stubSpeech{text: "Please add a dark mode"}
	audio := []byte{1, 2, 3, 4}

	support.NewSupportResource(
		support.WithProvider(ai.NewFake(&ai.Response{Text: "Noted."})),
		support.WithSpeechProcessor(speech),
	)

	tk, reply, err := support.GetDefaultService().SubmitVoiceFeatureRequest(ctx, support.VoiceFeatureRequest{
		TicketID: "TKT-OPT-2", AudioBytes: audio, MimeType: "audio/webm", Language: "en", UserKey: "u1",
	})
	if err != nil {
		t.Fatalf("voice request: %v", err)
	}
	if len(speech.heard) != 1 {
		t.Fatalf("expected the speech processor to be called once, got %d", len(speech.heard))
	}
	if tk.Voice == nil || tk.Voice.OriginalText != "Please add a dark mode" {
		t.Errorf("expected the transcript on the ticket, got %+v", tk.Voice)
	}
	if reply == nil || reply.Content != "Noted." {
		t.Errorf("expected the provider's reply, got %+v", reply)
	}
}

// The options reach the default service when the resource has a store of its own too.
func TestSupportResource_OptionsWithACustomStore(t *testing.T) {
	ctx := context.Background()
	_, defaultStore := freshDefaultService(t)
	own := support.NewMemorySupportStore()

	support.NewSupportResource(
		support.WithStore(own),
		support.WithProvider(ai.NewFake(&ai.Response{Text: "Hello."})),
	)

	_, reply, err := support.GetDefaultService().SendUserMessage(ctx, "TKT-OPT-3", "u1", "Ann", "Hi", "en")
	if err != nil {
		t.Fatalf("send message: %v", err)
	}
	if reply == nil || reply.SenderType != "ai" {
		t.Fatalf("expected an AI reply, got %+v", reply)
	}
	if tk, _ := defaultStore.GetTicket(ctx, "TKT-OPT-3"); tk == nil {
		t.Error("expected the ticket in the default service's store")
	}
	if tk, _ := own.GetTicket(ctx, "TKT-OPT-3"); tk != nil {
		t.Error("the chat routes' ticket must not land in the resource's own store")
	}
}

// A resource built without the options leaves the default service as it was.
func TestSupportResource_WithoutOptionsChangesNothing(t *testing.T) {
	ctx := context.Background()
	freshDefaultService(t)
	fake := ai.NewFake(&ai.Response{Text: "Still here."})
	support.GetDefaultService().SetProvider(fake)

	support.NewSupportResource(support.WithScope(support.ScopeSuperAdmin))

	_, reply, err := support.GetDefaultService().SendUserMessage(ctx, "TKT-OPT-4", "u1", "Ann", "Hi", "en")
	if err != nil {
		t.Fatalf("send message: %v", err)
	}
	if reply == nil || reply.Content != "Still here." {
		t.Fatalf("expected the provider set earlier to answer, got %+v", reply)
	}
}
