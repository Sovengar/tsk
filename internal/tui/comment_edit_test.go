package tui

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"tsk/internal/model"
)

// e on a selected comment opens the external editor, because the one-line row
// truncates the body: the editor is the only place where a long comment can be
// read. Without a selection e still edits the description.
func TestDetailEWithASelectedCommentEditsTheComment(t *testing.T) {
	m := newDetailModel(t, 2)
	m.detailCommentSel = 1

	m, cmd := press(m, "e")
	if cmd == nil {
		t.Fatal("e with a comment selected must launch the editor")
	}
	if m.descEditOpen {
		t.Error("e with a comment selected must not open the description editor")
	}
	if !m.detailOpen {
		t.Error("the detail must stay open")
	}
}

func TestDetailEWithoutSelectionEditsTheDescription(t *testing.T) {
	m := newDetailModel(t, 1)

	next, cmd := press(m, "e")
	if cmd == nil && !next.descEditOpen {
		t.Error("e with no comment selected must open the description editor")
	}
	if !next.descEditOpen {
		t.Errorf("descEditOpen = false, want the inline description editor")
	}
}

// The edited body reaches the DB and comes back as a patch for the row on
// screen, with the selection where the person left it.
func TestUpdateCommentWritesTheBodyAndKeepsTheSelection(t *testing.T) {
	m := newDetailModel(t, 3)
	taskID := m.detailTask.ID
	target := m.detailComments[1]

	msg := mustMsg(t, m.updateCommentCmd(taskID, target.ID, "edited", 1))
	patched, ok := msg.(commentUpdatedMsg)
	if !ok {
		t.Fatalf("the message is %T, want commentUpdatedMsg", msg)
	}
	if patched.sel != 1 || patched.body != "edited" {
		t.Errorf("the message carries sel %d and body %q, want 1 and edited", patched.sel, patched.body)
	}

	m = applyMsg(t, m, patched)
	if len(m.detailComments) != 3 {
		t.Fatalf("comments = %d, want 3", len(m.detailComments))
	}
	if m.detailComments[1].Body != "edited" {
		t.Errorf("body = %q, want edited", m.detailComments[1].Body)
	}

	stored, _ := m.database.ListComments(taskID)
	if stored[1].Body != "edited" {
		t.Errorf("body in the DB = %q, want edited", stored[1].Body)
	}
}

// The patch is only applied where it belongs: another task, another row, or a
// closed detail must not end up with a body that is not theirs.
func TestCommentUpdatedMsgPatchesOnlyItsOwnRow(t *testing.T) {
	newModel := func() *Model { return newDetailModel(t, 2) }

	t.Run("another task", func(t *testing.T) {
		m := newModel()
		before := m.detailComments[0].Body
		next, _ := m.Update(commentUpdatedMsg{taskID: m.detailTask.ID + 1, body: "other", sel: 0})
		m = asModel(next)
		if m.detailComments[0].Body != before {
			t.Errorf("body = %q, a message of another task changed it", m.detailComments[0].Body)
		}
	})

	t.Run("a row out of range", func(t *testing.T) {
		m := newModel()
		before := m.detailComments[0].Body
		next, _ := m.Update(commentUpdatedMsg{taskID: m.detailTask.ID, body: "other", sel: 9})
		m = asModel(next)
		if m.detailComments[0].Body != before {
			t.Errorf("body = %q, an out-of-range row changed it", m.detailComments[0].Body)
		}
	})

	t.Run("detail closed", func(t *testing.T) {
		m := newModel()
		before := m.detailComments[0].Body
		taskID := m.detailTask.ID
		m.detailOpen = false
		next, _ := m.Update(commentUpdatedMsg{taskID: taskID, body: "other", sel: 0})
		m = asModel(next)
		if m.detailComments[0].Body != before {
			t.Errorf("body = %q, a closed detail changed it", m.detailComments[0].Body)
		}
	})

	t.Run("no task open", func(t *testing.T) {
		m := newModel()
		before := m.detailComments[0].Body
		taskID := m.detailTask.ID
		m.detailTask = nil
		next, _ := m.Update(commentUpdatedMsg{taskID: taskID, body: "other", sel: 0})
		m = asModel(next)
		if m.detailComments[0].Body != before {
			t.Errorf("body = %q, a message with no open task changed it", m.detailComments[0].Body)
		}
	})
}

// The update failure sends no message: the list keeps what it shows.
func TestUpdateCommentWithAClosedDB(t *testing.T) {
	m := newDetailModel(t, 1)
	taskID := m.detailTask.ID
	if err := m.database.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}

	if msg := m.updateCommentCmd(taskID, m.detailComments[0].ID, "x", 0)(); msg != nil {
		t.Errorf("a failed update returned %T, want nil", msg)
	}
}

// An empty body is refused by the DB, and the person who deleted every line
// does not want to find an empty comment: the model ignores the message.
func TestCommentEditedMsgWithAnEmptyBodyChangesNothing(t *testing.T) {
	m := newDetailModel(t, 1)
	before := m.detailComments[0].Body

	next, _ := m.Update(commentEditedMsg{taskID: m.detailTask.ID, commentID: m.detailComments[0].ID, body: "   ", sel: 0})
	m = asModel(next)
	if m.detailComments[0].Body != before {
		t.Errorf("body = %q, want %q unchanged", m.detailComments[0].Body, before)
	}
}

func TestCommentEditedMsgReloadsTheComments(t *testing.T) {
	m := newDetailModel(t, 1)
	taskID := m.detailTask.ID
	target := m.detailComments[0]

	next, cmd := m.Update(commentEditedMsg{taskID: taskID, commentID: target.ID, body: "new body", sel: 0})
	m = asModel(next)
	if cmd == nil {
		t.Fatal("a non-empty body must reload the comments")
	}
	m = applyMsg(t, m, mustMsg(t, cmd))
	if m.detailComments[0].Body != "new body" {
		t.Errorf("body = %q, want new body", m.detailComments[0].Body)
	}
}

func TestCommentEditCallback(t *testing.T) {
	comment := model.Comment{ID: 3, TaskID: 7}

	t.Run("the editor wrote something", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "comment.md")
		if err := os.WriteFile(path, []byte("  trimmed  "), 0o600); err != nil {
			t.Fatal(err)
		}

		msg := commentEditCallback(comment, path, 2)(nil)
		edited, ok := msg.(commentEditedMsg)
		if !ok {
			t.Fatalf("the message is %T, want commentEditedMsg", msg)
		}
		if edited.body != "trimmed" {
			t.Errorf("body = %q, want %q", edited.body, "trimmed")
		}
		if edited.commentID != 3 || edited.taskID != 7 || edited.sel != 2 {
			t.Errorf("the message carries (%d, %d, %d), want (7, 3, 2)",
				edited.taskID, edited.commentID, edited.sel)
		}
	})

	t.Run("the editor failed", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "comment.md")
		if err := os.WriteFile(path, []byte("kept"), 0o600); err != nil {
			t.Fatal(err)
		}

		msg := commentEditCallback(comment, path, 1)(errors.New("editor died"))
		edited, ok := msg.(commentEditedMsg)
		if !ok {
			t.Fatalf("the message is %T, want commentEditedMsg", msg)
		}
		if edited.err == nil {
			t.Error("the failure of the editor was not carried out")
		}
		if edited.body != "" {
			t.Errorf("body = %q, want empty when the editor failed", edited.body)
		}
		if edited.commentID != 3 || edited.taskID != 7 || edited.sel != 1 {
			t.Errorf("the failed message carries (%d, %d, %d), want (7, 3, 1)",
				edited.taskID, edited.commentID, edited.sel)
		}
	})
}

// The editor command is built when the Cmd is created, so this half can be
// checked without a terminal: the temp file is written with the old body and a
// Cmd comes back.
func TestEditCommentCmdLaunchesTheEditor(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)

	cmd := editCommentCmd(model.Comment{ID: 1, TaskID: 2, Body: "old"}, "vi /tmp/x", 0)
	if cmd == nil {
		t.Fatal("no command for a valid temp dir")
	}

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 {
		t.Fatalf("temp files = %d, want 1", len(entries))
	}
	data, err := os.ReadFile(filepath.Join(dir, entries[0].Name()))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "old" {
		t.Errorf("the editor got %q, want the old body", string(data))
	}
}

func TestEditCommentCmdErrors(t *testing.T) {
	t.Run("without a temp dir", func(t *testing.T) {
		t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "does-not-exist"))

		msg := mustMsg(t, editCommentCmd(model.Comment{ID: 1, TaskID: 2}, "vi /tmp/x", 3))
		edited, ok := msg.(commentEditedMsg)
		if !ok {
			t.Fatalf("the message is %T, want commentEditedMsg", msg)
		}
		if edited.err == nil {
			t.Error("without a temp directory there was no error")
		}
		if edited.taskID != 2 || edited.sel != 3 {
			t.Errorf("the message carries task %d and sel %d, want 2 and 3", edited.taskID, edited.sel)
		}
	})

	t.Run("the write fails", func(t *testing.T) {
		restore := replaceTemp(t, func(string, string) (tempFile, error) {
			return &failingFile{name: livePath(t), errWrite: errInjected}, nil
		})
		defer restore()

		msg := mustMsg(t, editCommentCmd(model.Comment{ID: 1, TaskID: 2}, "vi /tmp/x", 0))
		edited, ok := msg.(commentEditedMsg)
		if !ok {
			t.Fatalf("the message is %T, want commentEditedMsg", msg)
		}
		if !errors.Is(edited.err, errInjected) {
			t.Errorf("err = %v, want the injected one", edited.err)
		}
	})
}
