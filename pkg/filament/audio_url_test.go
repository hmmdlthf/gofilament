package filament

import "testing"

func TestRecordAudioURLEscapes(t *testing.T) {
	if got := recordAudioURL("/admin/api/resources/t", "a b/c", "voice", -1); got != "/admin/api/resources/t/a%20b%2Fc/audio/voice" {
		t.Errorf("id not escaped: %q", got)
	}
	if got := recordAudioURL("/admin/api/resources/t", "1", "a/b", 2); got != "/admin/api/resources/t/1/audio/a%2Fb?index=2" {
		t.Errorf("name/index: %q", got)
	}
}
