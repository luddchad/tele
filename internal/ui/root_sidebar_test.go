package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/sorokin-vladimir/tele/internal/domain"
	"github.com/sorokin-vladimir/tele/internal/store"
)

func TestToggleSidebar_CollapsesAndRestores(t *testing.T) {
	st := store.NewMemory()
	st.SetChat(domain.Chat{ID: 7, Title: "Alice"})
	m := newRootInternal(st, 50).WithScreen(ScreenMain)
	model, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 40})
	rm := model.(RootModel)
	rm.setFolders([]domain.FolderFilter{{ID: 1, Title: "Work"}})

	beforeView := rm.View().Content
	if !strings.Contains(beforeView, "[0] Folders") || !strings.Contains(beforeView, "[1] Chats") {
		t.Fatalf("expected folders and chats visible before toggle")
	}

	// Press 'z' to collapse Folders + Chats sidebar.
	model, _ = rm.handleMainKey(tea.KeyPressMsg{Code: 'z', Text: "z"})
	rm = model.(RootModel)
	if !rm.sidebarHidden {
		t.Fatal("expected sidebarHidden to be true after pressing z")
	}
	if rm.focus != FocusChat {
		t.Fatalf("expected focus on FocusChat when sidebar collapsed, got %v", rm.focus)
	}
	lay := rm.currentLayout()
	if lay.hasFolders {
		t.Fatal("expected hasFolders to be false while sidebar is hidden")
	}
	if lay.messages.Width != 98 {
		t.Fatalf("expected full-width chat (98), got %d", lay.messages.Width)
	}
	if r, _, _ := rm.hitTest(5, 5); r != regionMessages {
		t.Fatalf("expected left-side click to hit regionMessages when collapsed, got %v", r)
	}
	collapsedView := rm.View().Content
	if strings.Contains(collapsedView, "[0] Folders") || strings.Contains(collapsedView, "[1] Chats") {
		t.Fatalf("expected folders and chats hidden in collapsed view")
	}

	// Focusing chatlist ('1') automatically unhides the sidebar.
	model, _ = rm.handleMainKey(tea.KeyPressMsg{Code: '1', Text: "1"})
	rm = model.(RootModel)
	if rm.sidebarHidden {
		t.Fatal("expected focusing chatlist to automatically unhide sidebar")
	}
	if rm.focus != FocusChatList {
		t.Fatalf("expected focus on FocusChatList, got %v", rm.focus)
	}

	// Collapse again, then press 'z' to restore.
	model, _ = rm.handleMainKey(tea.KeyPressMsg{Code: 'z', Text: "z"})
	rm = model.(RootModel)
	if !rm.sidebarHidden {
		t.Fatal("expected sidebarHidden true on second toggle")
	}
	model, _ = rm.handleMainKey(tea.KeyPressMsg{Code: 'z', Text: "z"})
	rm = model.(RootModel)
	if rm.sidebarHidden {
		t.Fatal("expected sidebarHidden false after toggling z back")
	}
}
