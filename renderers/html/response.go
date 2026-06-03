package html

// Response is the realm-neutral output of the HTML renderer.
//
// The web adapter maps these fields to HTTP. Acts modify Response as
// they're dispatched.
//
// Redirect, when non-empty, signals the adapter to emit a redirect
// response with Status as the code and Body discarded (typically a
// short "redirecting…" message).
//
// Head holds head-slot values populated by the title act and other
// future siblings. The page wrap reads Head["title"] etc. Last-write-
// wins ordering: a later block emitting the same head-slot overrides
// an earlier one (ACTS-SPEC.md §6 — title is "head-slot, last wins").
type Response struct {
	Status      int
	ContentType string
	Body        string
	Redirect    string
	Head        map[string]string

	// Session and Flash hold queued mutations from the session/flash
	// acts. The adapter performs them on emit. Stubs at the 5.2 floor —
	// session-backing-store is deferred per design.
	Session map[string]any
	Flash   []FlashEntry
}

// FlashEntry is one queued flash message.
type FlashEntry struct {
	Key string
	Msg string
}

// newResponse constructs a Response with sane defaults.
func newResponse() Response {
	return Response{
		Status:      200,
		ContentType: "text/html; charset=utf-8",
		Head:        map[string]string{},
	}
}
