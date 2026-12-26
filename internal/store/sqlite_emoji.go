package store

import (
	"encoding/json"
	"strings"

	"github.com/sorokin-vladimir/tele/internal/domain"
	"go.uber.org/zap"
)

func (s *SQLiteStore) EmojiKeywords(langCode string) (domain.EmojiKeywordsPack, bool) {
	lang := strings.ToLower(strings.TrimSpace(langCode))
	if lang == "" {
		lang = "en"
	}
	var data []byte
	err := s.db.QueryRow(`SELECT data FROM emoji_keywords WHERE lang_code = ?`, lang).Scan(&data)
	if err != nil {
		return domain.EmojiKeywordsPack{}, false
	}
	var pack domain.EmojiKeywordsPack
	if err := json.Unmarshal(data, &pack); err != nil {
		return domain.EmojiKeywordsPack{}, false
	}
	return pack, true
}

func (s *SQLiteStore) SetEmojiKeywords(pack domain.EmojiKeywordsPack) {
	lang := strings.ToLower(strings.TrimSpace(pack.LangCode))
	if lang == "" {
		lang = "en"
	}
	pack.LangCode = lang
	data, err := json.Marshal(pack)
	if err != nil {
		s.log.Error("marshal emoji keywords failed", zap.Error(err))
		return
	}
	_, err = s.db.Exec(`INSERT OR REPLACE INTO emoji_keywords (lang_code, data) VALUES (?, ?)`, lang, data)
	if err != nil {
		s.log.Error("persist emoji keywords failed", zap.Error(err))
	}
}
