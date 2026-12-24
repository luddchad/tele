package domain

// BotButtonKind classifies a button inside a Telegram bot keyboard markup.
type BotButtonKind string

const (
	BotButtonCallback BotButtonKind = "callback"
	BotButtonURL      BotButtonKind = "url"
	BotButtonCopy     BotButtonKind = "copy"
	BotButtonReply    BotButtonKind = "reply"
	BotButtonOther    BotButtonKind = "other"
)

// BotButton is one button in an inline or reply keyboard attached to a message.
type BotButton struct {
	Text     string        `json:"text"`
	Kind     BotButtonKind `json:"kind"`
	Data     []byte        `json:"data,omitempty"`
	URL      string        `json:"url,omitempty"`
	CopyText string        `json:"copy_text,omitempty"`
}

// BotButtonRow is one horizontal row of bot buttons.
type BotButtonRow struct {
	Buttons []BotButton `json:"buttons"`
}

// BotCallbackAnswer is Telegram's reply to pressing an inline callback button.
type BotCallbackAnswer struct {
	Message string `json:"message,omitempty"`
	Alert   bool   `json:"alert,omitempty"`
	URL     string `json:"url,omitempty"`
}
