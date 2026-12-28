package panels

import (
	"xggit/internal/workspacecodec"
	"xggit/internal/workspacesnapshot"
)

func EncodeNotificationHistory(v *[]Record, out *workspacesnapshot.State) {
	out.Notifications = workspacecodec.Slice(*v, encodeRecord)
}

func DecodeNotificationHistory(v *workspacesnapshot.State, out *[]Record) {
	*out = workspacecodec.Slice(v.Notifications, decodeRecord)
}

func encodeRecord(v Record) workspacesnapshot.AppNotificationRecord {
	var out workspacesnapshot.AppNotificationRecord
	out.ID = v.ID
	out.Kind = v.Kind
	out.Message = v.Message
	out.At = v.At
	out.Unread = v.Unread
	return out
}

func decodeRecord(v workspacesnapshot.AppNotificationRecord) Record {
	var out Record
	out.ID = v.ID
	out.Kind = v.Kind
	out.Message = v.Message
	out.At = v.At
	out.Unread = v.Unread
	return out
}
