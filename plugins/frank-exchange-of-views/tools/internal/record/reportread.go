package record

// A SEAT'S PIN IS THE HEAD OF ITS LATEST COMPLETE DELIVERY in a sitting it sat through, a delivery
// outside any sitting counting as sat through (report_delivery; pinSQL is its one statement). The
// delivery writer appends one report_read when it hands a delivery's last item
// into the seat's context, its head the report head the delivery was cut at: the tool's record of
// what reached the seat, never the seat's claim to have read it. A lens never delivered the report at
// the head is ready at it until it is, or retires; a retired lens behind the head is a stale area the
// chair bears changes on.

// ServedPinNote is what moves a lens's pin, as its work list's audit item states it.
const ServedPinNote = "Your pin moves when the report text owed to you this sitting has all been delivered on your work list, in a sitting you sit through; a read through `show report` records nothing"
