// Package sequence parses and lays out Mermaid sequence diagrams.
package sequence

type diagram struct {
	participants []participant
	boxes        []participantBox
	events       []event
	title        caption
	accTitle     string
	description  string
	settings     settings
}

type participant struct {
	name        string
	kind        string
	label       caption
	box         int
	createdAt   int
	destroyedAt int
	used        bool
	links       map[string]any
	properties  map[string]any
	details     string
}

type participantBox struct {
	label caption
	fill  string
}

type caption struct {
	text string
	wrap bool
}

type eventKind uint8

const (
	messageEvent eventKind = iota
	noteEvent
	activateEvent
	deactivateEvent
	openEvent
	branchEvent
	closeEvent
)

type notePlacement uint8

const (
	noteOver notePlacement = iota
	noteLeft
	noteRight
)

type messageMarks uint8

const (
	activateReceiver messageMarks = 1 << iota
	deactivateSender
	connectSender
	connectReceiver
)

// Messages, notes, activation changes and fragment boundaries share a timeline.
// Participant references are indices in first-appearance order. A participant's
// creation and destruction refer to the messages that perform those transitions.
type event struct {
	kind      eventKind
	from, to  int
	label     caption
	arrow     arrow
	marks     messageMarks
	placement notePlacement
	number    string
	block     string
	fill      string
	opening   int
}

type settings struct {
	document                                           bool
	wrap, mirror, showNumbers, hideUnused, rightAngles bool
	actorMargin, actorWidth, actorHeight               float64
	messageGap, noteMargin, boxMargin, wrapWidth       float64
	messageAlign                                       string
}

func readSettings(config map[string]any) settings {
	section, _ := config["sequence"].(map[string]any)
	wrap, _ := section["wrap"].(bool)
	if global, ok := config["wrap"].(bool); ok {
		wrap = global
	}
	mirror, hasMirror := section["mirrorActors"].(bool)
	show, _ := section["showSequenceNumbers"].(bool)
	hide, _ := section["hideUnusedParticipants"].(bool)
	right, _ := section["rightAngles"].(bool)
	align, _ := section["messageAlign"].(string)
	document := section["style"] == "document"
	gap := setting(section, "messageMargin", 35) - 21
	if document {
		// A standard document message occupies 14pt of text plus a 4pt gap.
		gap = setting(section, "messageMargin", 40) - 18
	}
	width := 64.00
	if document {
		width = 80
	}
	return settings{
		document: document,
		wrap:     wrap, mirror: !hasMirror || mirror, showNumbers: show, hideUnused: hide, rightAngles: right,
		actorMargin: setting(section, "actorMargin", 40), actorWidth: setting(section, "width", width),
		actorHeight: setting(section, "height", 0), wrapWidth: setting(section, "width", 160),
		messageGap: max(4, gap),
		noteMargin: setting(section, "noteMargin", 10), boxMargin: setting(section, "boxMargin", 10),
		messageAlign: align,
	}
}

func setting(section map[string]any, key string, fallback float64) float64 {
	var n float64
	switch value := section[key].(type) {
	case float64:
		n = value
	case int:
		n = float64(value)
	default:
		return fallback
	}
	if n >= 0 && n <= 2000 {
		return n
	}
	return fallback
}
