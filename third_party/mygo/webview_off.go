//go:build mygo_nowebview && !ios && !android && !js

package mygo

// webViewBuilt is false in builds with the tag mygo_nowebview, whose
// windows all show native UI (WindowOptions.Content): the backend makes
// no page, so the code that serves a page's custom schemes, its scheme
// downloads and the title bar controls it calls is left out, behind this
// constant. A new path that only pages take goes behind it too.
const webViewBuilt = false
