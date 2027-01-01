//go:build mygo_nowebview && !ios && !android && !js

package mygo

import (
	"net/http"
	"testing"

	"github.com/egoist/mygo/protocol"
)

// Built with mygo_nowebview, the backends make no page, so nothing serves
// a page's schemes or binds the title bar's controls (webViewBuilt), and
// the linker leaves out the scheme and file serving and tsgen. The fake
// backend still makes a window without Content, which stands in for a
// page here; the tests of what pages use skip (needsPages). That the code
// is left out, scheme downloads' too, CI checks in the binary.
func TestNoWebViewServesNoScheme(t *testing.T) {
	served := false
	if err := protocol.HandleFunc("noweb", func(w http.ResponseWriter, r *http.Request) { served = true }); err != nil {
		t.Fatal(err)
	}
	defer protocol.Unhandle("noweb")
	_, fw := testWindow(t, WindowOptions{})
	rec := request(t, fw, "GET", "noweb://localhost/", nil)
	if rec.status != http.StatusNotFound || served {
		t.Errorf("a scheme request: status %d, served %v; want 404 and not served", rec.status, served)
	}
	// The frontend's scheme, which every page window handles, too.
	if rec := request(t, fw, "GET", frontendScheme+"://localhost/", nil); rec.status != http.StatusNotFound {
		t.Errorf("the frontend's scheme: status %d, want 404", rec.status)
	}
}

func TestNoWebViewBindsNoTitleBar(t *testing.T) {
	testWindow(t, WindowOptions{})
	ipc.Lock()
	_, bound := ipc.methods["mygo:window.Minimize"]
	ipc.Unlock()
	if bound {
		t.Error("the title bar's controls were bound in a build without web views")
	}
}
