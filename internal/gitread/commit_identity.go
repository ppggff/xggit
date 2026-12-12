package gitread

import (
	"encoding/json/jsontext"
	jsonv2 "encoding/json/v2"
	"slices"
)

// CommitIdentity contains only the extra fields supplied by a full Git
// record. Summary rows carry the author's display name and time inline.
type CommitIdentity struct {
	Email, Committer, CommitterEmail string
	CommitTime                       int64
}

// Identity returns a value so copies of a published commit can share the
// underlying metadata without exposing writable storage.
func (c Commit) Identity() CommitIdentity {
	if c.identity == nil {
		return CommitIdentity{}
	}
	return *c.identity
}

func (c Commit) WithIdentity(id CommitIdentity) Commit {
	c.identity = nil
	if id != (CommitIdentity{}) {
		c.identity = &id
	}
	return c
}

// Keep the original JSON shape and field order for exports and fingerprints.
// A decoded record must never inherit the runtime's reuse authorization.
type commitRecord struct {
	SummaryOnly                                       bool `json:",omitempty"`
	Shallow                                           bool
	OID                                               string
	Parents                                           []string
	Author, Email, Committer, CommitterEmail, Message string
	Time, CommitTime                                  int64
}

func (c Commit) record() commitRecord {
	id := c.Identity()
	return commitRecord{
		SummaryOnly: c.SummaryOnly, Shallow: c.Shallow, OID: c.OID, Parents: c.Parents,
		Author: c.Author, Email: id.Email, Committer: id.Committer, CommitterEmail: id.CommitterEmail,
		Message: c.Message, Time: c.Time, CommitTime: id.CommitTime,
	}
}

func (c Commit) MarshalJSONTo(enc *jsontext.Encoder) error {
	return jsonv2.MarshalEncode(enc, c.record())
}

func (c *Commit) UnmarshalJSONFrom(dec *jsontext.Decoder) error {
	v := c.record()
	// Decoding over a copy must not reuse a published parent array.
	v.Parents = slices.Clone(v.Parents)
	if err := jsonv2.UnmarshalDecode(dec, &v); err != nil {
		return err
	}
	*c = Commit{
		SummaryOnly: v.SummaryOnly, Shallow: v.Shallow, OID: v.OID, Parents: v.Parents,
		Author: v.Author, Time: v.Time, Message: v.Message,
	}.WithIdentity(CommitIdentity{Email: v.Email, Committer: v.Committer, CommitterEmail: v.CommitterEmail, CommitTime: v.CommitTime})
	return nil
}
