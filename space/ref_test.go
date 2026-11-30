package space

import "testing"

func TestParseRef(t *testing.T) {
	r, err := ParseRef("at:space/did:plc:asdf123/com.example.group/default")
	if err != nil || r.Authority != "did:plc:asdf123" || r.Type != "com.example.group" || r.Skey != "default" {
		t.Fatalf("%v %+v", err, r)
	}
	if r.String() != "at:space/did:plc:asdf123/com.example.group/default" {
		t.Fatal(r.String())
	}
	if r.RecordURI("did:plc:user1", "app.bsky.feed.post", "3jui7kd54zh2y") != "at:space/did:plc:asdf123/com.example.group/default/did:plc:user1/app.bsky.feed.post/3jui7kd54zh2y" {
		t.Fatal("record uri")
	}
	for _, bad := range []string{
		"at://did:plc:asdf123/space/com.example.group/default", // the pre-November 23 form
		"at:space/user.test/com.example.group/default",
		"at:space/did:plc:asdf123/com.example.group",
		"at:space/did:plc:asdf123/com.example.group/default/extra",
		"at:space/did:plc:asdf123/short/default",
		"at:space/did:plc:asdf123/com.example.group/a b",
		"at:space//did:plc:asdf123/com.example.group/default",
		"did:plc:asdf123/com.example.group/default",
	} {
		if _, err := ParseRef(bad); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}
}

// A did:web authority contains dots and percent-encoded ports.
func TestParseRefDidWeb(t *testing.T) {
	for _, s := range []string{
		"at:space/did:web:example.com/com.example.group/default",
		"at:space/did:web:localhost%3A2583/com.example.group/default",
	} {
		r, err := ParseRef(s)
		if err != nil {
			t.Fatalf("%q: %v", s, err)
		}
		if r.String() != s {
			t.Fatalf("%q round-trips as %q", s, r.String())
		}
	}
}
