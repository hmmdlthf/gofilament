package support

import (
	"github.com/golaravel/golaravel/pkg/ai"
	gsupport "github.com/golaravel/golaravel/pkg/support"
)

// Provider is the chat model that answers support messages (GoLaravel's
// ai.Provider). Build one with GoLaravel's pkg/ai/anthropic, or implement its
// one method yourself; ai.NewFake gives a scripted one for tests.
type Provider = ai.Provider

// HTTPSpeechConfig configures NewHTTPSpeechProcessor.
type HTTPSpeechConfig = gsupport.HTTPSpeechConfig

// HTTPSpeechProcessor transcribes audio with an OpenAI-compatible
// transcription endpoint.
type HTTPSpeechProcessor = gsupport.HTTPSpeechProcessor

// ErrorEvent reports a provider, budget, speech or store failure to the
// service's event listeners (Service.OnEvent), so it can be logged.
type ErrorEvent = gsupport.ErrorEvent

// Errors returned by the voice flow. The service wraps them: test with errors.Is.
var (
	// ErrVoiceNotConfigured: a voice request arrived and no speech processor is set.
	ErrVoiceNotConfigured = gsupport.ErrVoiceNotConfigured
	// ErrEmptyTranscript: nothing was heard in the recording.
	ErrEmptyTranscript = gsupport.ErrEmptyTranscript
)

// NewHTTPSpeechProcessor returns a speech processor for any OpenAI-compatible
// transcription endpoint. URL and Model are required.
func NewHTTPSpeechProcessor(cfg HTTPSpeechConfig) (*HTTPSpeechProcessor, error) {
	return gsupport.NewHTTPSpeechProcessor(cfg)
}

// NewDefaultSpeechProcessor returns a speech processor that fails with
// ErrVoiceNotConfigured until SetCustomHandler gives it a function.
func NewDefaultSpeechProcessor() *DefaultSpeechProcessor {
	return gsupport.NewDefaultSpeechProcessor()
}
